package lorm

import (
	"context"
	"errors"

	"github.com/yvvlee/lorm/builder"
)

func newDeleteBuilder[T Table](engine *Engine) *builder.DeleteBuilder {
	var t T
	return builder.Delete(engine.Escaper().Escape(t.TableName()))
}

// Delete builds a DELETE statement for table T.
func (e *Engine) Delete[T Table]() *DeleteStmt[T] {
	return &DeleteStmt[T]{
		engine:  e,
		builder: newDeleteBuilder[T](e),
	}
}

// DeleteStmt is a fluent DELETE builder for table T.
type DeleteStmt[T Table] struct {
	engine           *Engine
	builder          *builder.DeleteBuilder
	allowGlobalWrite bool
	err              error
}

func (s *DeleteStmt[T]) reset() {
	s.builder = newDeleteBuilder[T](s.engine)
	s.allowGlobalWrite = false
	s.err = nil
}

// Clone returns a copy of the statement state. Terminal methods still reset
// only the statement they are called on.
func (s *DeleteStmt[T]) Clone() *DeleteStmt[T] {
	return &DeleteStmt[T]{
		engine:           s.engine,
		builder:          s.builder.Clone(),
		allowGlobalWrite: s.allowGlobalWrite,
		err:              s.err,
	}
}

// ToSql returns the query and arguments using the engine's placeholder format.
// It does not execute or reset the statement. Exec still checks write guards.
func (s *DeleteStmt[T]) ToSql() (string, []any, error) {
	if s.err != nil {
		return "", nil, s.err
	}
	return statementSQL(s.engine, s.builder)
}

// Exec executes the built DELETE statement.
func (s *DeleteStmt[T]) Exec(ctx context.Context) (rowsAffected int64, err error) {
	defer s.reset()
	if s.err != nil {
		return 0, s.err
	}
	query, args, hasWhere, err := s.builder.ToSqlWithWhere()
	if err != nil {
		return 0, err
	}
	if !s.allowGlobalWrite && !hasWhere {
		return 0, errors.New("lorm.Delete().Exec() requires a WHERE clause or AllowGlobalWrite()")
	}
	result, err := s.engine.Exec(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// From overrides the target table name.
func (s *DeleteStmt[T]) From(from string) *DeleteStmt[T] {
	s.builder.From(from)
	return s
}

// Prefix adds an expression to the beginning of the query.
func (s *DeleteStmt[T]) Prefix(sql string, args ...any) *DeleteStmt[T] {
	s.builder.Prefix(sql, args...)
	return s
}

// PrefixExpr adds an expression to the very beginning of the query.
func (s *DeleteStmt[T]) PrefixExpr(expr builder.Sqlizer) *DeleteStmt[T] {
	s.builder.PrefixExpr(expr)
	return s
}

// Where combines multiple predicates with AND.
// Parameters: pass SQL with bound arguments, predicates (Sqlizer or map), or a []builder.Sqlizer.
// Returns: the statement for chaining.
// Throws: none. Invalid predicates are reported by ToSql or Exec.
func (s *DeleteStmt[T]) Where(pred any, args ...any) *DeleteStmt[T] {
	if s.err == nil {
		s.err = applyWhere(s.engine.Escaper(), s.builder, pred, args)
	}
	return s
}

// ID adds a single-column primary key predicate using the model metadata.
func (s *DeleteStmt[T]) ID(id any) *DeleteStmt[T] {
	if s.err != nil {
		return s
	}
	var t T
	descriptor := t.LormModelDescriptor()
	if descriptor == nil {
		s.err = errors.New("lorm.Delete().ID() model descriptor is nil")
		return s
	}
	escaper := s.engine.Escaper()
	if len(descriptor.PrimaryKeys) != 1 {
		s.err = errors.New("lorm.Delete().ID() only supports tables with single-column primary keys")
		return s
	}
	s.builder.Where(builder.Eq{escaper.Escape(descriptor.PrimaryKeys[0]): id})
	return s
}

// AllowGlobalWrite explicitly permits a DELETE without a restrictive WHERE clause.
func (s *DeleteStmt[T]) AllowGlobalWrite() *DeleteStmt[T] {
	s.allowGlobalWrite = true
	return s
}

// OrderBy adds ORDER BY expressions to the query.
func (s *DeleteStmt[T]) OrderBy(orderBys ...string) *DeleteStmt[T] {
	s.builder.OrderBy(orderBys...)
	return s
}

// Asc appends columns in ascending order, quoting each column identifier.
// Columns must be names, not SQL expressions. Use OrderBy for expressions.
func (s *DeleteStmt[T]) Asc(columns ...string) *DeleteStmt[T] {
	for _, column := range columns {
		s.builder.OrderBy(s.engine.Escaper().Escape(column) + " ASC")
	}
	return s
}

// Desc appends columns in descending order, quoting each column identifier.
// Columns must be names, not SQL expressions. Use OrderBy for expressions.
func (s *DeleteStmt[T]) Desc(columns ...string) *DeleteStmt[T] {
	for _, column := range columns {
		s.builder.OrderBy(s.engine.Escaper().Escape(column) + " DESC")
	}
	return s
}

// Limit sets a LIMIT clause on the query.
func (s *DeleteStmt[T]) Limit(limit uint64) *DeleteStmt[T] {
	s.builder.Limit(limit)
	return s
}

// Offset sets a OFFSET clause on the query.
func (s *DeleteStmt[T]) Offset(offset uint64) *DeleteStmt[T] {
	s.builder.Offset(offset)
	return s
}

// Suffix adds an expression to the end of the query.
func (s *DeleteStmt[T]) Suffix(sql string, args ...any) *DeleteStmt[T] {
	s.builder.Suffix(sql, args...)
	return s
}

// SuffixExpr adds an expression to the end of the query.
func (s *DeleteStmt[T]) SuffixExpr(expr builder.Sqlizer) *DeleteStmt[T] {
	s.builder.SuffixExpr(expr)
	return s
}
