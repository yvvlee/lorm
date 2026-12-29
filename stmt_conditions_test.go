package lorm

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/yvvlee/lorm/builder"
	"github.com/yvvlee/lorm/names"
)

func TestStatementConditionShortcuts(t *testing.T) {
	for _, escaper := range []names.Escaper{names.NoEscaper, names.NewQuoter('`', '`'), names.NewQuoter('"', '"')} {
		checkConditionShortcuts(t, escaper)
	}
}

func checkConditionShortcuts(t *testing.T, escaper names.Escaper) {
	t.Helper()
	engine := &Engine{
		config: &Config{
			Dialect: DialectConfig{
				Escaper:           escaper,
				PlaceholderFormat: builder.Dollar,
			},
		},
	}
	now := time.Unix(100, 0)
	predicates := []builder.Sqlizer{
		builder.Eq{"u.group": nil},
		builder.NotEq{"u.id": 1},
		builder.Gt("age", 18),
		builder.Gte("created", now),
		builder.Lt("score", 9.5),
		builder.Lte("name", "z"),
		builder.In("id", []int{2, 3}),
		builder.NotIn("id", []int{}),
		builder.Like("name", "%a%"),
		builder.NotLike("name", "%b%"),
		builder.IsNull("deleted"),
		builder.IsNotNull("created"),
		builder.Between("age", 20, 30),
	}
	expected := engine.Query[*fixtureModel]().Select("id")
	for _, predicate := range predicates {
		expected.Where(predicate)
	}
	expectedSQL, expectedArgs, err := expected.ToSql()
	require.NoError(t, err)
	where := expectedSQL[strings.Index(expectedSQL, " WHERE "):]
	query := engine.Query[*fixtureModel]().Select("id").Eq("u.group", nil).NotEq("u.id", 1).Gt("age", 18).Gte("created", now).Lt("score", 9.5).Lte("name", "z").In("id", []int{2, 3}).NotIn("id", []int{}).Like("name", "%a%").NotLike("name", "%b%").IsNull("deleted").IsNotNull("created").Between("age", 20, 30)
	update := engine.Update[*fixtureModel]().Set("age", builder.Expr("age")).Eq("u.group", nil).NotEq("u.id", 1).Gt("age", 18).Gte("created", now).Lt("score", 9.5).Lte("name", "z").In("id", []int{2, 3}).NotIn("id", []int{}).Like("name", "%a%").NotLike("name", "%b%").IsNull("deleted").IsNotNull("created").Between("age", 20, 30)
	deletion := engine.Delete[*fixtureModel]().Eq("u.group", nil).NotEq("u.id", 1).Gt("age", 18).Gte("created", now).Lt("score", 9.5).Lte("name", "z").In("id", []int{2, 3}).NotIn("id", []int{}).Like("name", "%a%").NotLike("name", "%b%").IsNull("deleted").IsNotNull("created").Between("age", 20, 30)
	for _, stmt := range []builder.Sqlizer{query, update, deletion} {
		sql, args, err := stmt.ToSql()
		require.NoError(t, err)
		require.True(t, strings.HasSuffix(sql, where), sql)
		require.Equal(t, expectedArgs, args)
	}
}

func TestShortcutEqualityKeepsBoundValues(t *testing.T) {
	engine := &Engine{config: &Config{}}
	bytes := []byte("value")
	query, args, err := engine.Query[*fixtureModel]().Select("id").Eq("name", bytes).Eq("deleted", nil).ToSql()
	require.NoError(t, err)
	require.Contains(t, query, "(name = ?) AND (deleted = ?)")
	require.Equal(t, []any{bytes, nil}, args)
	_, _, err = engine.Query[*testNoPrimaryKeyModel]().ID(1).Eq("name", "a").ToSql()
	require.ErrorContains(t, err, "primary key")
}

func TestAndMatchesGroupedWhere(t *testing.T) {
	engine := &Engine{
		config: &Config{
			Dialect: DialectConfig{
				Escaper:           names.NewQuoter('"', '"'),
				PlaceholderFormat: builder.Dollar,
			},
		},
	}
	conditions := []builder.Sqlizer{
		builder.Gte("age", 18),
		builder.Or{
			builder.Eq{"u.group": "admin"},
			builder.IsNull("deleted"),
		},
	}
	for _, group := range [][]builder.Sqlizer{nil, conditions[:1], conditions} {
		want := builder.And(group)
		query := engine.Query[*fixtureModel]().Select("id").Eq("active", true)
		update := engine.Update[*fixtureModel]().Set("name", "Alice")
		deletion := engine.Delete[*fixtureModel]()
		checkGroupedWhere(t, query.Clone().Where(want), query.And(group...))
		checkGroupedWhere(t, update.Clone().Where(want), update.And(group...))
		checkGroupedWhere(t, deletion.Clone().Where(want), deletion.And(group...))
	}
}

func checkGroupedWhere(t *testing.T, want, got builder.Sqlizer) {
	t.Helper()
	expected, values, err := want.ToSql()
	require.NoError(t, err)
	sql, args, err := got.ToSql()
	require.NoError(t, err)
	require.Equal(t, expected, sql)
	require.Equal(t, values, args)
}
