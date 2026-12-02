package lorm

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/yvvlee/lorm/builder"
	"github.com/yvvlee/lorm/names"
)

// Engine wraps a sql.DB and the driver-specific behavior lorm needs.
// An Engine should be created once per database and used as a global singleton.
// Do not copy an Engine value; transaction isolation relies on pointer identity.
type Engine struct {
	config                   *Config
	db                       *sql.DB
	logger                   Logger
	defaultSelectProjections sync.Map
}

// NewEngine opens a database pool and detects SQLite RETURNING support before
// applying options. Use NewEngineContext to bound initialization with a deadline.
//
// Parameters: driverName is a registered SQL driver; dsn is its data source;
// option overrides detected defaults in the order supplied.
// Returns: an initialized engine, or nil and an initialization error.
// Throws: none.
func NewEngine(driverName, dsn string, option ...Option) (*Engine, error) {
	return NewEngineContext(context.Background(), driverName, dsn, option...)
}

// NewEngineContext opens a database pool using ctx for both the connectivity
// check and SQLite version detection. Detection errors close the pool.
//
// Parameters: ctx controls initialization; driverName is a registered SQL driver;
// dsn is its data source; option overrides detected defaults in the order supplied.
// Returns: an initialized engine, or nil and a connection or detection error.
// Throws: none.
func NewEngineContext(ctx context.Context, driverName, dsn string, option ...Option) (*Engine, error) {
	if err := validateOptions(option); err != nil {
		return nil, err
	}
	db, err := connect(ctx, driverName, dsn)
	if err != nil {
		return nil, err
	}
	config, err := newConfig(ctx, db, driverName, option)
	if err != nil {
		return nil, errors.Join(err, db.Close())
	}
	engine := &Engine{
		config: config,
		db:     db,
		logger: config.logger,
	}
	engine.init()
	return engine, nil
}

// NewEngineWithDB creates an engine around an existing database pool.
// It does not ping the pool. SQLite initialization queries its version.
// Failure leaves the pool open; on success Engine.Close closes the shared pool.
//
// Parameters: ctx controls dialect detection; db is the existing pool;
// driverName selects its SQL dialect; option overrides detected defaults.
// Returns: an initialized engine, or a dialect detection error.
// Throws: none.
func NewEngineWithDB(ctx context.Context, db *sql.DB, driverName string, option ...Option) (*Engine, error) {
	if err := validateOptions(option); err != nil {
		return nil, err
	}
	if db == nil {
		return nil, errors.New("lorm: NewEngineWithDB requires a non-nil database pool")
	}
	config, err := newConfig(ctx, db, driverName, option)
	if err != nil {
		return nil, err
	}
	engine := &Engine{
		config: config,
		db:     db,
		logger: config.logger,
	}
	engine.init()
	return engine, nil
}

// DB returns the underlying database pool.
//
// Parameters: none.
// Returns: the shared pool; closing it also affects this engine.
// Throws: none.
func (e *Engine) DB() *sql.DB {
	return e.db
}

// Close closes the underlying database pool.
func (e *Engine) Close() error {
	return e.db.Close()
}

func (e *Engine) init() {
	if e.config.maxIdleConnsSet {
		e.db.SetMaxIdleConns(e.config.maxIdleConns)
	}
	if e.config.maxOpenConnsSet {
		e.db.SetMaxOpenConns(e.config.maxOpenConns)
	}
	if e.config.connMaxLifetimeSet {
		e.db.SetConnMaxLifetime(e.config.connMaxLifetime)
	}
	if e.config.connMaxIdleTimeSet {
		e.db.SetConnMaxIdleTime(e.config.connMaxIdleTime)
	}
}

// Placeholder returns the placeholder format configured for the engine.
func (e *Engine) Placeholder() builder.PlaceholderFormat {
	if e.config.Dialect.PlaceholderFormat == nil {
		return builder.Question
	}
	return e.config.Dialect.PlaceholderFormat
}

// Escaper returns the identifier escaper configured for the engine.
func (e *Engine) Escaper() names.Escaper {
	if e.config.Dialect.Escaper == nil {
		return names.NoEscaper
	}
	return e.config.Dialect.Escaper
}

// DriverName returns the configured database driver name.
func (e *Engine) DriverName() string {
	return e.config.driverName
}

// SupportsReturning returns true if the database driver supports RETURNING clause
func (e *Engine) SupportsReturning() bool {
	return e.config.Dialect.SupportsReturning
}

// SupportsLastInsertId returns true if the database driver supports LastInsertId
func (e *Engine) SupportsLastInsertId() bool {
	return e.config.Dialect.SupportsLastInsertID
}

// SupportsForUpdate returns true if the database driver supports FOR UPDATE.
func (e *Engine) SupportsForUpdate() bool {
	return e.config.Dialect.SupportsForUpdate
}

// IgnoreStrategy returns the configured insert-ignore strategy for the dialect.
func (e *Engine) IgnoreStrategy() IgnoreStrategy {
	return e.config.Dialect.IgnoreStrategy
}

func (e *Engine) session(ctx context.Context) *session {
	if s, ok := ctx.Value(engineSessionKey{engine: e}).(*session); ok {
		return s
	}
	return &session{engine: e}
}

func (e *Engine) isTransactionSession(ctx context.Context) bool {
	s, ok := ctx.Value(engineSessionKey{engine: e}).(*session)
	return ok && s != nil && s.engine == e && s.tx != nil
}

type engineSessionKey struct{ engine *Engine }
type sessionIDKey struct{ engine *Engine }

// TX runs fn in a transaction and reuses the current session for nested calls.
// Unfinished transactions are rolled back on exit, including panic and runtime.Goexit.
func (e *Engine) TX(ctx context.Context, fn func(context.Context) error) error {
	return e.tx(ctx, nil, fn)
}

// TXWithOptions runs fn in a transaction using the provided sql.TxOptions.
//
// Nested calls still reuse the existing transaction from the incoming context.
func (e *Engine) TXWithOptions(ctx context.Context, opts *sql.TxOptions, fn func(context.Context) error) error {
	return e.tx(ctx, opts, fn)
}

func (e *Engine) tx(ctx context.Context, opts *sql.TxOptions, fn func(context.Context) error) error {
	// If a transaction is currently open, reuse the existing session
	if _, ok := ctx.Value(engineSessionKey{engine: e}).(*session); ok {
		return fn(ctx)
	}
	if e.logger == nil {
		return e.txWithoutLogging(ctx, opts, fn)
	}
	tx, err := e.db.BeginTx(ctx, opts)
	if err != nil {
		e.logger.ErrorContext(ctx, "BEGIN TRANSACTION failed", "err", err)
		return err
	}
	var sessionID string
	defer func() {
		p := recover()
		// Rollback also covers Goexit. An already completed transaction returns
		// sql.ErrTxDone without issuing another database operation.
		rbErr := tx.Rollback()
		if p != nil {
			e.logger.ErrorContext(ctx, "ROLLBACK (panic)", "sessionID", sessionID, "panic", p, "rbErr", rbErr)
			panic(p)
		}
		if errors.Is(rbErr, sql.ErrTxDone) {
			return
		}
		if rbErr != nil {
			e.logger.ErrorContext(ctx, "ROLLBACK failed", "sessionID", sessionID, "rbErr", rbErr)
		} else {
			e.logger.InfoContext(ctx, "ROLLBACK", "sessionID", sessionID)
		}
	}()
	sessionID = uuid.NewString()
	e.logger.InfoContext(ctx, "BEGIN TRANSACTION", "sessionID", sessionID)

	s := &session{engine: e, tx: tx}
	innerCtx := context.WithValue(ctx, engineSessionKey{engine: e}, s)
	innerCtx = context.WithValue(innerCtx, sessionIDKey{engine: e}, sessionID)
	if err = fn(innerCtx); err != nil {
		rbErr := tx.Rollback()
		if errors.Is(rbErr, sql.ErrTxDone) {
			return err
		}
		if rbErr != nil {
			e.logger.ErrorContext(ctx, "ROLLBACK failed", "sessionID", sessionID, "err", err, "rbErr", rbErr)
			return errors.Join(err, rbErr)
		}
		e.logger.InfoContext(ctx, "ROLLBACK", "sessionID", sessionID, "err", err)
		return err
	}
	err = tx.Commit()
	if err != nil {
		e.logger.ErrorContext(ctx, "COMMIT failed", "sessionID", sessionID, "err", err)
	} else {
		e.logger.InfoContext(ctx, "COMMIT", "sessionID", sessionID)
	}
	return err
}

func (e *Engine) txWithoutLogging(ctx context.Context, opts *sql.TxOptions, fn func(context.Context) error) (err error) {
	tx, err := e.db.BeginTx(ctx, opts)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	s := &session{engine: e, tx: tx}

	innerCtx := context.WithValue(ctx, engineSessionKey{engine: e}, s)
	if err = fn(innerCtx); err != nil {
		rbErr := tx.Rollback()
		if errors.Is(rbErr, sql.ErrTxDone) {
			return err
		}
		if rbErr != nil {
			return errors.Join(err, rbErr)
		}
		return err
	}
	return tx.Commit()
}

// Exec executes a statement against the current session or transaction.
func (e *Engine) Exec(ctx context.Context, query string, args ...any) (result sql.Result, err error) {
	query, err = e.prepareSQL(query, args)
	if err != nil {
		return
	}

	if e.logger == nil {
		return e.session(ctx).execPrepared(ctx, query, args...)
	}
	startTime := time.Now()
	defer func() {
		if err != nil {
			e.logger.ErrorContext(ctx, "SQL execute error", e.sqlLogFields(ctx, query, args, err, time.Since(startTime))...)
			return
		}
		e.logger.InfoContext(ctx, "SQL execute success", e.sqlLogFields(ctx, query, args, nil, time.Since(startTime))...)
	}()
	result, err = e.session(ctx).execPrepared(ctx, query, args...)
	return
}

// SQL executes a raw query against the current session or transaction.
func (e *Engine) SQL(ctx context.Context, query string, args ...any) (rows *sql.Rows, err error) {
	query, err = e.prepareSQL(query, args)
	if err != nil {
		return
	}

	if e.logger == nil {
		return e.session(ctx).queryPrepared(ctx, query, args...)
	}
	startTime := time.Now()
	defer func() {
		if err != nil {
			e.logger.ErrorContext(ctx, "SQL execute error", e.sqlLogFields(ctx, query, args, err, time.Since(startTime))...)
			return
		}
		e.logger.InfoContext(ctx, "SQL execute success", e.sqlLogFields(ctx, query, args, nil, time.Since(startTime))...)
	}()
	rows, err = e.session(ctx).queryPrepared(ctx, query, args...)
	return
}

// Exist reports whether the query returns at least one row.
func (e *Engine) Exist(ctx context.Context, query string, args ...any) (exist bool, err error) {
	query, err = e.prepareSQL(query, args)
	if err != nil {
		return
	}

	if e.logger == nil {
		return e.session(ctx).existPrepared(ctx, query, args...)
	}
	startTime := time.Now()
	defer func() {
		if err != nil {
			e.logger.ErrorContext(ctx, "SQL execute error", e.sqlLogFields(ctx, query, args, err, time.Since(startTime))...)
			return
		}
		e.logger.InfoContext(ctx, "SQL execute success", e.sqlLogFields(ctx, query, args, nil, time.Since(startTime))...)
	}()
	exist, err = e.session(ctx).existPrepared(ctx, query, args...)
	return
}

func (e *Engine) sessionIDFromContext(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(sessionIDKey{engine: e}).(string)
	return id, ok && id != ""
}

func (e *Engine) sqlLogFields(ctx context.Context, query string, args []any, err error, elapsed time.Duration) []any {
	fields := make([]any, 0, 10)
	if sessionID, ok := e.sessionIDFromContext(ctx); ok {
		fields = append(fields, "sessionID", sessionID)
	}
	fields = append(fields, "SQL", query)
	if err != nil {
		fields = append(fields, "err", err)
	}
	if e.config != nil && e.config.logSQLArgs {
		fields = append(fields, "args", args)
	}
	fields = append(fields, "latency", elapsed.Seconds())
	return fields
}

// connect to a database and verify with a ping.
func connect(ctx context.Context, driverName, dataSourceName string) (*sql.DB, error) {
	db, err := sql.Open(driverName, dataSourceName)
	if err != nil {
		return nil, err
	}
	if err = db.PingContext(ctx); err != nil {
		err = errors.Join(err, db.Close())
		return nil, err
	}
	return db, nil
}

// Placeholder returns the default placeholder format for a driver name.
func Placeholder(driverName string) builder.PlaceholderFormat {
	return DefaultDialectConfig(driverName).PlaceholderFormat
}

// Escaper returns the default identifier escaper for a driver name.
func Escaper(driverName string) names.Escaper {
	return DefaultDialectConfig(driverName).Escaper
}

// DefaultDialectConfig returns static driver defaults. SQLite RETURNING stays
// disabled here; engine initialization detects it before applying options.
//
// Parameters: driverName selects the built-in dialect defaults.
// Returns: the static dialect configuration without opening a database.
// Throws: none.
func DefaultDialectConfig(driverName string) DialectConfig {
	switch driverName {
	case //PostgreSQL
		"postgres", "postgresql", "pgx", "pq", "pq-timeouts", "cloudsqlpostgres", "nrpostgres", "cockroach", "crdb-postgres":
		return DialectConfig{
			PlaceholderFormat:    builder.Dollar,
			Escaper:              names.NewQuoter('"', '"'),
			SupportsReturning:    true,
			SupportsLastInsertID: false,
			SupportsForUpdate:    true,
			IgnoreStrategy:       IgnoreConflictSuffix,
		}
	case //SQLite
		"sqlite", "sqlite3":
		return DialectConfig{
			PlaceholderFormat:    builder.Question,
			Escaper:              names.NewQuoter('"', '"'),
			SupportsReturning:    false,
			SupportsLastInsertID: true,
			SupportsForUpdate:    false,
			IgnoreStrategy:       IgnoreOrKeyword,
		}
	case //MySQL, MariaDB
		"mysql", "mariadb":
		return DialectConfig{
			PlaceholderFormat:    builder.Question,
			Escaper:              names.NewQuoter('`', '`'),
			SupportsReturning:    false,
			SupportsLastInsertID: true,
			SupportsForUpdate:    true,
			IgnoreStrategy:       IgnoreKeyword,
		}
	default:
		return DialectConfig{
			PlaceholderFormat:    builder.Question,
			Escaper:              names.NoEscaper,
			SupportsReturning:    false,
			SupportsLastInsertID: true,
			SupportsForUpdate:    false,
			IgnoreStrategy:       IgnoreKeyword,
		}
	}
}

// Execer executes SQL statements with context.
type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// Querier executes SQL queries with context.
type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// DBProxy is the common interface shared by *sql.DB and *sql.Tx.
type DBProxy interface {
	Execer
	Querier
}

// ScannerValuer combines the standard database read and write conversion interfaces.
type ScannerValuer interface {
	sql.Scanner
	driver.Valuer
}

func (e *Engine) prepareSQL(query string, args []any) (string, error) {
	if len(args) == 0 {
		return query, nil
	}
	return e.Placeholder().ReplacePlaceholders(query)
}
