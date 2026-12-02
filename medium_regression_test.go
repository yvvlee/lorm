package lorm

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/yvvlee/lorm/builder"
)

func TestEngineContextIsolationAndExecutedSQLLogging(t *testing.T) {
	recorder := newCaptureSQLRecorder()
	logger := new(recordingLogger)
	first := newCaptureSQLEngine(t, recorder, false, logger)
	second := newCaptureSQLEngine(t, newCaptureSQLRecorder(), false, nil)
	first.config.Dialect.PlaceholderFormat = builder.Dollar
	ctx := context.WithValue(context.Background(), sessionIDKey{engine: first}, "first-session")
	_, found := second.sessionIDFromContext(ctx)
	require.False(t, found)
	require.NoError(t, first.TX(ctx, func(txCtx context.Context) error {
		require.NotSame(t, first.session(txCtx), second.session(txCtx))
		_, err := first.Exec(txCtx, "SELECT ??, ?", 7)
		require.NoError(t, err)
		rows, err := first.SQL(txCtx, "SELECT ??, ?", 7)
		require.NoError(t, err)
		require.NoError(t, rows.Close())
		_, err = first.Exist(txCtx, "SELECT ??, ?", 7)
		return err
	}))
	calls := recorder.Calls()
	require.Len(t, calls, 3)
	for _, call := range calls {
		require.Equal(t, "SELECT ?, $1", call.query)
	}
	for _, entry := range logger.Entries() {
		if entry.msg == "SQL execute success" {
			require.Equal(t, calls[0].query, logValue(entry.args, "SQL"))
		}
	}
}

func TestExplicitZeroPoolOptionsAndNilOption(t *testing.T) {
	original := newCaptureSQLEngine(t, newCaptureSQLRecorder(), false, nil)
	original.db.SetMaxOpenConns(9)
	engine, err := NewEngineWithDB(context.Background(), original.db, "mysql", WithMaxOpenConns(0), WithConnMaxLifetime(0), WithConnMaxIdleTime(0), WithIgnoreStrategy(IgnoreConflictSuffix))
	require.NoError(t, err)
	require.Zero(t, engine.db.Stats().MaxOpenConnections)
	require.True(t, engine.config.connMaxLifetimeSet)
	require.True(t, engine.config.connMaxIdleTimeSet)
	require.Equal(t, time.Duration(0), engine.config.connMaxLifetime)
	require.Equal(t, IgnoreConflictSuffix, engine.config.Dialect.IgnoreStrategy)
	_, err = NewEngineWithDB(context.Background(), original.db, "mysql", WithLogger(nil), nil)
	require.ErrorContains(t, err, "index 1")
	require.NoError(t, original.db.Ping())
}

func TestInsertIgnoreIsIdempotentAndResets(t *testing.T) {
	engine := newCaptureSQLEngine(t, newCaptureSQLRecorder(), false, nil)
	engine.config.Dialect.IgnoreStrategy = IgnoreConflictSuffix
	statement := engine.Insert[*reservedWordModel]().Ignore().Ignore()
	statement.builder.Into("t").Columns("a").Values(1)
	clone := statement.Clone().Ignore()
	query, _, err := clone.builder.ToSql()
	require.NoError(t, err)
	require.Equal(t, "INSERT INTO t (a) VALUES (?) ON CONFLICT DO NOTHING", query)
	statement.reset()
	require.False(t, statement.ignore)
	statement.Ignore()
	statement.builder.Into("t").Columns("a").Values(2)
	query, _, err = statement.builder.ToSql()
	require.NoError(t, err)
	require.Equal(t, "INSERT INTO t (a) VALUES (?) ON CONFLICT DO NOTHING", query)
}
