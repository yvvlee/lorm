package lorm

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/yvvlee/lorm/builder"
	"github.com/yvvlee/lorm/names"
)

// IgnoreStrategy defines how INSERT IGNORE is expressed in different SQL dialects.
type IgnoreStrategy uint8

const (
	// IgnoreKeyword uses "INSERT IGNORE INTO ..." (MySQL/MariaDB default).
	IgnoreKeyword IgnoreStrategy = iota
	// IgnoreOrKeyword uses "INSERT OR IGNORE INTO ..." (SQLite).
	IgnoreOrKeyword
	// IgnoreConflictSuffix appends "ON CONFLICT DO NOTHING" (PostgreSQL).
	IgnoreConflictSuffix
)

// DialectConfig holds SQL dialect behavior used by an Engine.
type DialectConfig struct {
	// PlaceholderFormat specifies the format of placeholders used in SQL queries (e.g. ?, $1, :1).
	PlaceholderFormat builder.PlaceholderFormat
	// Escaper escapes table names and column names.
	Escaper names.Escaper
	// SupportsReturning indicates whether the dialect supports RETURNING clauses.
	SupportsReturning bool
	// SupportsLastInsertID indicates whether the dialect supports LastInsertId.
	SupportsLastInsertID bool
	// SupportsForUpdate indicates whether the dialect supports FOR UPDATE.
	SupportsForUpdate bool
	// IgnoreStrategy defines the dialect-specific INSERT IGNORE syntax.
	IgnoreStrategy IgnoreStrategy
}

// Config holds engine settings assembled from Option values.
type Config struct {
	// driverName is the name of the database driver (e.g. "mysql", "postgres", etc.)
	driverName string
	// Dialect holds SQL dialect behavior for generated statements.
	Dialect DialectConfig
	// logger is the logger instance used for logging database operations
	logger Logger
	// logSQLArgs controls whether SQL argument values are included in engine logs
	logSQLArgs bool
	// maxIdleConns is the maximum number of idle connections in the connection pool
	maxIdleConns int
	// maxIdleConnsSet distinguishes an explicit zero from the database/sql default.
	maxIdleConnsSet bool
	// maxOpenConns is the maximum number of open connections to the database
	maxOpenConns int
	// connMaxLifetime is the maximum amount of time a connection may be reused
	connMaxLifetime time.Duration
	// connMaxIdleTime is the maximum amount of time a connection may be idle
	connMaxIdleTime    time.Duration
	maxOpenConnsSet    bool
	connMaxLifetimeSet bool
	connMaxIdleTimeSet bool
}

// Option mutates Config during engine construction.
type Option func(*Config)

func newConfig(ctx context.Context, db *sql.DB, driverName string, options []Option) (*Config, error) {
	dialect, err := detectDialectConfig(ctx, db, driverName)
	if err != nil {
		return nil, err
	}
	config := &Config{
		driverName: driverName,
		Dialect:    dialect,
		logger:     defaultLogger,
	}
	for _, option := range options {
		option(config)
	}
	return config, nil
}

// WithDialectConfig replaces all dialect settings, including detected defaults.
//
// Parameters: dialect specifies the complete dialect configuration.
// Returns: an option applied after runtime detection, in caller-supplied order.
// Throws: none.
func WithDialectConfig(dialect DialectConfig) Option {
	return func(c *Config) {
		c.Dialect = dialect
	}
}

// WithPlaceholderFormat sets the placeholder format
func WithPlaceholderFormat(format builder.PlaceholderFormat) Option {
	return func(c *Config) {
		c.Dialect.PlaceholderFormat = format
	}
}

// WithEscaper sets the escaper
func WithEscaper(escaper names.Escaper) Option {
	return func(c *Config) {
		c.Dialect.Escaper = escaper
	}
}

// WithSupportsReturning overrides RETURNING support detection.
//
// Parameters: enabled forces the desired RETURNING behavior.
// Returns: an option applied after runtime detection, in caller-supplied order.
// Throws: none.
func WithSupportsReturning(enabled bool) Option {
	return func(c *Config) {
		c.Dialect.SupportsReturning = enabled
	}
}

// WithSupportsLastInsertID overrides LastInsertId support detection.
func WithSupportsLastInsertID(enabled bool) Option {
	return func(c *Config) {
		c.Dialect.SupportsLastInsertID = enabled
	}
}

// WithSupportsForUpdate overrides FOR UPDATE support detection.
func WithSupportsForUpdate(enabled bool) Option {
	return func(c *Config) {
		c.Dialect.SupportsForUpdate = enabled
	}
}

// WithMaxIdleConns sets the maximum number of idle connections
func WithMaxIdleConns(maxIdleConns int) Option {
	return func(c *Config) {
		c.maxIdleConns = maxIdleConns
		c.maxIdleConnsSet = true
	}
}

// WithMaxOpenConns sets the maximum number of open connections
func WithMaxOpenConns(maxOpenConns int) Option {
	return func(c *Config) {
		c.maxOpenConns = maxOpenConns
		c.maxOpenConnsSet = true
	}
}

// WithConnMaxLifetime sets the maximum lifetime of a connection
func WithConnMaxLifetime(connMaxLifetime time.Duration) Option {
	return func(c *Config) {
		c.connMaxLifetime = connMaxLifetime
		c.connMaxLifetimeSet = true
	}
}

// WithConnMaxIdleTime sets the maximum idle time of a connection
func WithConnMaxIdleTime(connMaxIdleTime time.Duration) Option {
	return func(c *Config) {
		c.connMaxIdleTime = connMaxIdleTime
		c.connMaxIdleTimeSet = true
	}
}

// WithLogger sets the logger. A nil logger disables logging without adding
// timing or field-construction overhead to SQL execution.
func WithLogger(logger Logger) Option {
	return func(c *Config) {
		c.logger = logger
	}
}

// WithLogSQLArgs controls whether engine logs include SQL argument values.
func WithLogSQLArgs(enabled bool) Option {
	return func(c *Config) {
		c.logSQLArgs = enabled
	}
}

// WithIgnoreStrategy overrides the insert-ignore syntax.
// Parameters: strategy selects the dialect syntax.
// Returns: an engine option.
// Throws: none.
func WithIgnoreStrategy(strategy IgnoreStrategy) Option {
	return func(c *Config) { c.Dialect.IgnoreStrategy = strategy }
}

func validateOptions(options []Option) error {
	for i, option := range options {
		if option == nil {
			return fmt.Errorf("lorm: option at index %d is nil", i)
		}
	}
	return nil
}
