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

func TestWhereMultiplePredicates(t *testing.T) {
	engine := &Engine{
		config: &Config{
			Dialect: DialectConfig{
				Escaper:           names.NewQuoter('"', '"'),
				PlaceholderFormat: builder.Dollar,
			},
		},
	}
	a := builder.Gt("u.age", 18)
	b := builder.Eq{"u.active": true}
	c := builder.Or{
		builder.Eq{"u.group": "admin"},
		builder.IsNull("u.group"),
	}
	list := []builder.Sqlizer{a, b, c}
	query := engine.Query[*fixtureModel]().Select("id")
	update := engine.Update[*fixtureModel]().Set("age", 25)
	deletion := engine.Delete[*fixtureModel]()
	checkGroupedWhere(t, query.Clone().And(list...), query.Clone().Where(a, b, c))
	checkGroupedWhere(t, update.Clone().And(list...), update.Where(a, b, c))
	checkGroupedWhere(t, deletion.Clone().And(list...), deletion.Where(a, b, c))
	checkGroupedWhere(t, query.Clone().And(list...), query.Clone().Where(list))
	checkGroupedWhere(t, query.Clone().And(list...), query.Clone().Where(a, map[string]any(b), c))
	checkGroupedWhere(t, query.Clone().And(b, a), query.Clone().Where(map[string]any(b), a))
	sql, args, err := query.Where("age > ? AND active = ?", 18, true).ToSql()
	require.NoError(t, err)
	require.Contains(t, sql, "age > $1 AND active = $2")
	require.Equal(t, []any{18, true}, args)
}

func TestWhereRejectsInvalidExtraArguments(t *testing.T) {
	engine := &Engine{config: &Config{}}
	p := builder.Eq{"id": 1}
	_, _, err := engine.Query[*fixtureModel]().Where(p, "active = ?", true).ToSql()
	require.ErrorContains(t, err, "Where argument 2")
	_, err = engine.Update[*fixtureModel]().Set("age", 0).Where(p, nil).Exec(t.Context())
	require.ErrorContains(t, err, "Where argument 2")
	_, err = engine.Delete[*fixtureModel]().Where(p, builder.IsNull("deleted"), 123).Exec(t.Context())
	require.ErrorContains(t, err, "Where argument 3")
}
