package builder

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestRequiredExpressionsRejectNilAndEmpty(t *testing.T) {
	cases := []Sqlizer{
		Alias(nil, "x"), Alias(Expr(""), "x"),
		Select("1").FromSelect(nil, "x"), Update("t").Set("x", 1).FromSelect(nil, "x"),
		Select("1").PrefixExpr(nil), Select("1").SuffixExpr(nil), Select("1").WithExpr(nil), Select("1").LockExpr(nil),
		Insert("t").Values(1).Prefix(""), Delete("t").SuffixExpr(nil), Update("t").Set("x", 1).PrefixExpr(nil),
		Select("1").From(""), Select("1").GroupBy(""), Select("1").OrderBy(""),
		Eq{"x": Expr("")}, NotEq{"x": Expr("")},
	}
	for _, expression := range cases {
		_, _, err := expression.ToSql()
		require.Error(t, err, "%T", expression)
	}
	require.Contains(t, DebugSqlizer(nil), "error")
	query, _, err := Select("1").Where(nil).ToSql()
	require.NoError(t, err)
	require.Equal(t, "SELECT 1", query)
}

func TestEqSubqueryAndInsertArity(t *testing.T) {
	query, args, err := Eq{"id": Select("id").From("users").Where("name = ?", "A")}.ToSql()
	require.NoError(t, err)
	require.Equal(t, "id = (SELECT id FROM users WHERE name = ?)", query)
	require.Equal(t, []any{"A"}, args)
	_, _, err = Insert("t").Columns("a", "b").Values(1).ToSql()
	require.Error(t, err)
	_, _, err = Insert("t").Values(1).Values(2, 3).ToSql()
	require.Error(t, err)
	_, _, err = Insert("t").Values().ToSql()
	require.NoError(t, err)
}

func TestExistRemovesLocksAndSimpleOrdering(t *testing.T) {
	source := Select("name AS n").From("t").OrderBy("n").Lock("FOR UPDATE").Offset(2).Limit(0)
	query, _, err := source.ToExistBuilder(true).ToSql()
	require.NoError(t, err)
	require.Equal(t, "SELECT 1 FROM t LIMIT 0 OFFSET 2", query)
	query, _, err = source.ToExistBuilder(false).ToSql()
	require.NoError(t, err)
	require.NotContains(t, query, "FOR UPDATE")
	original, _, err := source.ToSql()
	require.NoError(t, err)
	require.Contains(t, original, "FOR UPDATE")
}

type singleRenderExpression struct {
	calls    int
	argument Sqlizer
}

func (expression *singleRenderExpression) ToSql() (string, []any, error) {
	expression.calls++
	return "coalesce(?, ??)", []any{expression.argument}, nil
}

func TestEqualityRendersChildOnceWithoutReinterpretingArguments(t *testing.T) {
	child := &singleRenderExpression{
		argument: Expr("must remain an argument"),
	}
	sql, args, err := Eq{"x": child}.ToSql()
	require.NoError(t, err)
	require.Equal(t, 1, child.calls)
	require.Equal(t, "x = coalesce(?, ??)", sql)
	require.Equal(t, []any{child.argument}, args)
}
