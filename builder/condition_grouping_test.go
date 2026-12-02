package builder

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRawPredicatesKeepTheirGrouping(t *testing.T) {
	for _, raw := range []string{"a = ? OR b = ?", "a = ?\nor\tb = ?", "(a = ?) OR (b = ?)"} {
		query, args, err := Select("id").From("items").Where(raw, 1, 2).Where("tenant = ?", 3).ToSql()
		require.NoError(t, err)
		require.Equal(t, "SELECT id FROM items WHERE ("+raw+") AND (tenant = ?)", query)
		require.Equal(t, []any{1, 2, 3}, args)
	}
}

func TestExpressionOperandsKeepTheirGrouping(t *testing.T) {
	raw := Expr("a = ? OR b = ?", 1, 2)
	query, args, err := And{raw, Eq{"tenant": 3}}.ToSql()
	require.NoError(t, err)
	require.Equal(t, "((a = ? OR b = ?) AND (tenant = ?))", query)
	require.Equal(t, []any{1, 2, 3}, args)
	query, _, err = Or{Eq{"a": 1, "b": 2}, Expr("c = ?", 3)}.ToSql()
	require.NoError(t, err)
	require.Equal(t, "((a = ? AND b = ?) OR (c = ?))", query)
	query, _, err = Select("tenant").From("items").GroupBy("tenant").Having(raw).Having("COUNT(*) > ?", 3).ToSql()
	require.NoError(t, err)
	require.Equal(t, "SELECT tenant FROM items GROUP BY tenant HAVING (a = ? OR b = ?) AND (COUNT(*) > ?)", query)
}
