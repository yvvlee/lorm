package lorm

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"time"

	"github.com/yvvlee/lorm/builder"
)

// DefaultInsertBatchSize is the maximum number of models per INSERT by default.
const DefaultInsertBatchSize = 1000

func newInsertBuilder[T Table](engine *Engine) *builder.InsertBuilder {
	var t T
	return builder.Insert(engine.Escaper().Escape(t.TableName()))
}

func newInsertStmt[T Table](engine *Engine) *InsertStmt[T] {
	return &InsertStmt[T]{
		engine:  engine,
		builder: newInsertBuilder[T](engine),
	}
}

// Insert builds an INSERT statement for pointer table P.
func (e *Engine) Insert[P TablePointer[M], M any]() *InsertStmt[P] {
	return newInsertStmt[P](e)
}

// InsertStmt is a fluent INSERT builder for table T.
type InsertStmt[T Table] struct {
	engine            *Engine
	builder           *builder.InsertBuilder
	models            []T
	err               error
	requireIDBackfill bool
	batchSize         int
	ignore            bool
}

func (s *InsertStmt[T]) reset() {
	s.builder = newInsertBuilder[T](s.engine)
	s.models = nil
	s.err = nil
	s.requireIDBackfill = false
	s.batchSize = 0
	s.ignore = false
}

// Clone returns a copy of the statement state. Terminal methods still reset
// only the statement they are called on.
func (s *InsertStmt[T]) Clone() *InsertStmt[T] {
	return &InsertStmt[T]{
		engine:            s.engine,
		builder:           s.builder.Clone(),
		models:            append([]T(nil), s.models...),
		err:               s.err,
		requireIDBackfill: s.requireIDBackfill,
		batchSize:         s.batchSize,
		ignore:            s.ignore,
	}
}

// AddModel appends a model to the insert batch. The model must not be nil.
func (s *InsertStmt[T]) AddModel(model T) *InsertStmt[T] {
	s.models = append(s.models, model)
	return s
}

// AddModels appends models to the insert batch. Models must not be nil.
func (s *InsertStmt[T]) AddModels(models ...T) *InsertStmt[T] {
	s.models = append(s.models, models...)
	return s
}

// BatchSize sets the maximum number of models per INSERT. Size must be positive.
// The default is DefaultInsertBatchSize. Split batches run in one transaction.
// RequireIDBackfill always executes one model per statement.
func (s *InsertStmt[T]) BatchSize(size int) *InsertStmt[T] {
	if size <= 0 {
		s.err = fmt.Errorf("lorm: insert batch size must be positive, got %d", size)
		return s
	}
	s.batchSize = size
	return s
}

// Ignore enables the dialect's native conflict-ignore behavior.
func (s *InsertStmt[T]) Ignore() *InsertStmt[T] {
	if s.ignore {
		return s
	}
	s.ignore = true
	switch s.engine.IgnoreStrategy() {
	case IgnoreConflictSuffix:
		s.builder.Suffix("ON CONFLICT DO NOTHING")
	case IgnoreOrKeyword:
		s.builder.StatementKeyword("INSERT OR IGNORE")
	default:
		s.builder.StatementKeyword("INSERT IGNORE")
	}
	return s
}

// RequireIDBackfill requires driver support whenever a model needs a generated ID.
// Multi-model inserts execute one statement per model so each ID has an
// unambiguous destination.
func (s *InsertStmt[T]) RequireIDBackfill() *InsertStmt[T] {
	s.requireIDBackfill = true
	return s
}

// Exec executes the INSERT and backfills unambiguous generated primary keys.
func (s *InsertStmt[T]) Exec(ctx context.Context) (rowsAffected int64, err error) {
	defer s.reset()
	if s.err != nil {
		return 0, s.err
	}
	if len(s.models) == 0 {
		return 0, nil
	}

	now := time.Now()
	plans := make([]InsertPlan, len(s.models))
	var sharedColumns []string
	if _, hasHook := any(s.models[0]).(BeforeInsertHook); !hasHook {
		descriptor := s.models[0].LormModelDescriptor()
		if descriptor == nil {
			return 0, fmt.Errorf("lorm: prepare insert model at index 0: model %T returned a nil descriptor", s.models[0])
		}
		sharedColumns = descriptor.AllFields()
	}
	for i, model := range s.models {
		plans[i], err = prepareInsertPlan(model, now, sharedColumns)
		if err != nil {
			return 0, fmt.Errorf("lorm: prepare insert model at index %d: %w", i, err)
		}
		if err := validateInsertPlan(plans[i], i); err != nil {
			return 0, err
		}
		if i > 0 && !sameInsertShape(plans[0], plans[i]) {
			return 0, fmt.Errorf("lorm: insert plan at index %d has a different column shape: got %v, expected %v", i, plans[i].Columns, plans[0].Columns)
		}
	}

	if s.requireIDBackfill && hasGeneratedInsertPlan(plans) && !s.engine.SupportsReturning() && !s.engine.SupportsLastInsertId() {
		return 0, fmt.Errorf("lorm: required ID backfill is not supported by driver %q", s.engine.DriverName())
	}
	if len(plans) > 1 && s.requireIDBackfill {
		return s.execBatches(ctx, plans, 1, true)
	}
	if len(plans) == 1 {
		return s.execPlans(ctx, s.builder, s.models, plans, plans[0].AutoIncrementZero)
	}
	batchSize := s.batchSize
	if batchSize == 0 {
		batchSize = DefaultInsertBatchSize
	}
	if len(plans) > batchSize {
		return s.execBatches(ctx, plans, batchSize, false)
	}
	return s.execPlans(ctx, s.builder, s.models, plans, false)
}

func validateInsertPlan(plan InsertPlan, index int) error {
	if len(plan.Columns) != len(plan.Values) {
		return fmt.Errorf(
			"lorm: insert plan at index %d has %d columns and %d values",
			index,
			len(plan.Columns),
			len(plan.Values),
		)
	}
	if len(plan.Columns) == 0 {
		return fmt.Errorf("lorm: insert plan at index %d has no columns", index)
	}
	if plan.AutoIncrementZero && plan.AutoIncrementColumn == "" {
		return fmt.Errorf("lorm: insert plan at index %d marks an empty auto-increment column as zero", index)
	}
	return nil
}

func hasGeneratedInsertPlan(plans []InsertPlan) bool {
	for _, plan := range plans {
		if plan.AutoIncrementZero {
			return true
		}
	}
	return false
}

func sameInsertShape(left, right InsertPlan) bool {
	return left.AutoIncrementColumn == right.AutoIncrementColumn &&
		left.AutoIncrementZero == right.AutoIncrementZero &&
		slices.Equal(left.Columns, right.Columns)
}

func (s *InsertStmt[T]) execBatches(ctx context.Context, plans []InsertPlan, batchSize int, backfillID bool) (rowsAffected int64, err error) {
	err = s.engine.TX(ctx, func(txCtx context.Context) error {
		for start := 0; start < len(plans); {
			end := start + min(batchSize, len(plans)-start)
			rows, execErr := s.execPlans(
				txCtx,
				s.builder.Clone(),
				s.models[start:end],
				plans[start:end],
				backfillID && plans[start].AutoIncrementZero,
			)
			if execErr != nil {
				return execErr
			}
			rowsAffected += rows
			start = end
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return rowsAffected, nil
}

func (s *InsertStmt[T]) execPlans(
	ctx context.Context,
	insertBuilder *builder.InsertBuilder,
	models []T,
	plans []InsertPlan,
	backfillID bool,
) (rowsAffected int64, err error) {
	afterHook, hasAfterHook := any(models[0]).(AfterInsertHook)
	if backfillID && hasAfterHook && s.engine.SupportsReturning() {
		return s.execWithReturning(ctx, insertBuilder, afterHook, plans[0])
	}

	result, err := s.execInsert(ctx, insertBuilder, plans)
	if err != nil {
		return 0, err
	}
	rowsAffected, err = result.RowsAffected()
	if err != nil {
		return 0, err
	}

	if backfillID && hasAfterHook && rowsAffected > 0 && s.engine.SupportsLastInsertId() {
		generatedID, idErr := result.LastInsertId()
		if idErr != nil {
			return 0, idErr
		}
		if err = afterHook.LormAfterInsert(InsertResult{
			RowsAffected:   rowsAffected,
			GeneratedID:    generatedID,
			HasGeneratedID: true,
		}); err != nil {
			return 0, err
		}
	}
	return rowsAffected, nil
}

func (s *InsertStmt[T]) execInsert(
	ctx context.Context,
	insertBuilder *builder.InsertBuilder,
	plans []InsertPlan,
) (sql.Result, error) {
	first := plans[0]
	escaper := s.engine.Escaper()
	columns := make([]string, len(first.Columns))
	for i, column := range first.Columns {
		columns[i] = escaper.Escape(column)
	}

	insertBuilder.Columns(columns...)
	for i, plan := range plans {
		if !sameInsertShape(first, plan) {
			return nil, fmt.Errorf("lorm: insert plan at index %d has a different column shape: got %v, expected %v", i, plans[i].Columns, plans[0].Columns)
		}
		insertBuilder.Values(plan.Values...)
	}

	query, args, err := insertBuilder.ToSql()
	if err != nil {
		return nil, err
	}
	return s.engine.Exec(ctx, query, args...)
}

func (s *InsertStmt[T]) execWithReturning(
	ctx context.Context,
	insertBuilder *builder.InsertBuilder,
	afterHook AfterInsertHook,
	plan InsertPlan,
) (rowsAffected int64, err error) {
	escaper := s.engine.Escaper()
	columns := make([]string, len(plan.Columns))
	for i, column := range plan.Columns {
		columns[i] = escaper.Escape(column)
	}
	insertBuilder.Columns(columns...).Values(plan.Values...).Returning(escaper.Escape(plan.AutoIncrementColumn))

	query, args, err := insertBuilder.ToSql()
	if err != nil {
		return 0, err
	}
	rows, err := s.engine.SQL(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err = rows.Err(); err != nil {
			return 0, err
		}
		return 0, nil
	}
	var generatedID int64
	if err = rows.Scan(&generatedID); err != nil {
		return 0, err
	}
	if rows.Next() {
		return 0, fmt.Errorf("lorm: single-row insert returned more than one generated ID")
	}
	if err = rows.Err(); err != nil {
		return 0, err
	}
	if err = afterHook.LormAfterInsert(InsertResult{
		RowsAffected:   1,
		GeneratedID:    generatedID,
		HasGeneratedID: true,
	}); err != nil {
		return 0, err
	}
	return 1, nil
}

// columns overrides the INSERT column list for package-internal extensions.
func (s *InsertStmt[T]) columns(columns ...string) *InsertStmt[T] {
	s.builder.Columns(columns...)
	return s
}

// values appends a raw VALUES row to the underlying builder.
func (s *InsertStmt[T]) values(values ...any) *InsertStmt[T] {
	s.builder.Values(values...)
	return s
}

func (s *InsertStmt[T]) Prefix(sql string, args ...any) *InsertStmt[T] {
	s.builder.Prefix(sql, args...)
	return s
}

func (s *InsertStmt[T]) PrefixExpr(expr builder.Sqlizer) *InsertStmt[T] {
	s.builder.PrefixExpr(expr)
	return s
}

func (s *InsertStmt[T]) Suffix(sql string, args ...any) *InsertStmt[T] {
	s.builder.Suffix(sql, args...)
	return s
}

func (s *InsertStmt[T]) SuffixExpr(expr builder.Sqlizer) *InsertStmt[T] {
	s.builder.SuffixExpr(expr)
	return s
}
