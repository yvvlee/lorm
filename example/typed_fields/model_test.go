package typedfields

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/yvvlee/lorm"
	"github.com/yvvlee/lorm/builder"
	"github.com/yvvlee/lorm/example/internal/exampleutil"
)

func members(t *testing.T) *lorm.Engine {
	t.Helper()
	engine, cleanup, err := exampleutil.NewSQLiteEngine(`CREATE TABLE members (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 age INTEGER DEFAULT 27,
 active BOOLEAN DEFAULT TRUE,
 bio TEXT DEFAULT 'first',
 profile TEXT
 )`)
	if exampleutil.IsSQLiteDriverUnavailable(err) {
		t.Skip(err)
	}
	require.NoError(t, err)
	t.Cleanup(cleanup)
	return engine
}

func TestPartialWrite(t *testing.T) {
	e := members(t)
	ctx := t.Context()
	c := Member_Cols()
	m := &Member{
		Active:  lorm.Value(false),
		Bio:     lorm.Null[string](),
		Profile: lorm.Value(map[string]string{"key": "value"}),
	}
	_, err := e.Insert[*Member]().AddModel(m).RequireIDBackfill().Exec(ctx)
	require.NoError(t, err)
	require.Positive(t, m.ID)
	part, err := e.Query[*Member]().Select(c.ID(), c.Age(), c.Bio()).ID(m.ID).Get(ctx)
	require.NoError(t, err)
	require.Equal(t, lorm.Value(27), part.Age)
	require.True(t, part.Active.IsUnset())
	require.True(t, part.Bio.IsNull())
	part.Age.Set(0)
	part.Bio.Set("")
	_, err = e.Update[*Member]().SetModel(part).Exec(ctx)
	require.NoError(t, err)
	got, err := e.Query[*Member]().Where(c.AgeEq(0)).Where(c.ActiveEq(false)).Get(ctx)
	require.NoError(t, err)
	require.NotNil(t, got)
	require.Equal(t, lorm.Value(""), got.Bio)
	require.Equal(t, m.Profile, got.Profile)
	count, err := e.Update[*Member]().Where(c.IDIn(m.ID)).SetFields(c.SetBioNull(), c.SetActive(true), c.SetProfileNull()).Exec(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
	got, err = e.Query[*Member]().Where(c.ProfileIsNull()).Where(c.BioIsNull()).Get(ctx)
	require.NoError(t, err)
	require.NotNil(t, got)
	require.True(t, got.Profile.IsNull())
	require.Equal(t, lorm.Value(true), got.Active)
}

func TestWriteValidation(t *testing.T) {
	e := members(t)
	ctx := t.Context()
	c := Member_Cols()
	_, err := e.Insert[*Member]().AddModel(new(Member)).Exec(ctx)
	require.ErrorContains(t, err, "no columns")
	a := &Member{Age: lorm.Value(0)}
	b := &Member{Bio: lorm.Value("")}
	_, err = e.Insert[*Member]().BatchSize(1).AddModels(a, b).Exec(ctx)
	require.ErrorContains(t, err, "different column shape")
	rows, err := e.Query[*Member]().Find(ctx)
	require.NoError(t, err)
	require.Empty(t, rows)
	count, err := e.Insert[*Member]().AddModels(a, &Member{Age: lorm.Null[int]()}).Exec(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 2, count)
	_, _, err = e.Update[*Member]().SetFields().ToSql()
	require.Error(t, err)
	_, _, err = e.Update[*Member]().SetModel(new(Member)).ToSql()
	require.Error(t, err)
	_, _, err = e.Update[*Member]().SetFields(c.SetAge(2)).SetModel(a).ToSql()
	require.ErrorContains(t, err, "cannot be mixed")
	_, _, err = e.Update[*Member]().SetModel(a).SetFields(c.SetAge(2)).ToSql()
	require.ErrorContains(t, err, "cannot be mixed")
	_, err = e.Update[*Member]().SetFields(c.SetAge(2)).Exec(ctx)
	require.ErrorContains(t, err, "WHERE")
	_, args, err := e.Update[*Member]().SetFields(c.SetAge(0), c.SetBioNull()).Set(c.Active(), false).SetMap(map[string]any{c.Profile(): nil}).ToSql()
	require.NoError(t, err)
	require.Equal(t, []any{0, nil, false, nil}, args)
}

func TestPredicates(t *testing.T) {
	c := Member_Cols().WithAlias("m")
	require.Equal(t, "age", c.SetAge(1).Column)
	require.Equal(t, "m.age", c.Age())
	require.Equal(t, "age", Member_Cols().Age())
	got := []builder.Sqlizer{
		c.AgeEq(1), c.AgeNotEq(1), c.AgeGt(1), c.AgeGte(1), c.AgeLt(1), c.AgeLte(1),
		c.AgeIn(1, 2), c.AgeNotIn(1, 2), c.AgeBetween(1, 2), c.BioLike("A%"), c.BioNotLike("B%"),
		c.AgeIsNull(), c.AgeIsNotNull(), c.AgeIn(), c.AgeNotIn(),
	}
	want := []builder.Sqlizer{
		builder.Eq{"m.age": 1}, builder.NotEq{"m.age": 1}, builder.Gt("m.age", 1), builder.Gte("m.age", 1), builder.Lt("m.age", 1), builder.Lte("m.age", 1),
		builder.In("m.age", []int{1, 2}), builder.NotIn("m.age", []int{1, 2}), builder.Between("m.age", 1, 2), builder.Like("m.bio", "A%"), builder.NotLike("m.bio", "B%"),
		builder.IsNull("m.age"), builder.IsNotNull("m.age"), builder.In("m.age", []int{}), builder.NotIn("m.age", []int{}),
	}
	for i, p := range got {
		sql, args, err := p.ToSql()
		require.NoError(t, err)
		query, values, err := want[i].ToSql()
		require.NoError(t, err)
		require.Equal(t, query, sql)
		require.Equal(t, values, args)
	}
}

func BenchmarkTypedUpdate(b *testing.B) {
	e, cleanup, err := exampleutil.NewSQLiteEngine("CREATE TABLE members (age INTEGER)")
	if exampleutil.IsSQLiteDriverUnavailable(err) {
		b.Skip(err)
	}
	if err != nil {
		b.Fatal(err)
	}
	defer cleanup()
	c := Member_Cols()
	b.Run("Set", func(b *testing.B) {
		for b.Loop() {
			_, _, err = e.Update[*Member]().Set(c.Age(), 0).Set(c.Active(), false).ID(42).ToSql()
		}
		require.NoError(b, err)
	})
	b.Run("SetFields", func(b *testing.B) {
		for b.Loop() {
			_, _, err = e.Update[*Member]().SetFields(c.SetAge(0), c.SetActive(false)).ID(42).ToSql()
		}
		require.NoError(b, err)
	})
	b.Run("SetMap", func(b *testing.B) {
		for b.Loop() {
			_, _, err = e.Update[*Member]().SetMap(map[string]any{
				c.Age():    0,
				c.Active(): false,
			}).ID(42).ToSql()
		}
		require.NoError(b, err)
	})
}

func TestFieldAliasAndConcurrentPlans(t *testing.T) {
	e := members(t)
	c := Member_Cols()
	for i := range 8 {
		t.Run(string(rune('A'+i)), func(t *testing.T) {
			t.Parallel()
			aliased := c.WithAlias("m")
			query, _, err := e.Query[*Member]().From("members AS m").Where(builder.Or{
				aliased.AgeGt(i),
				aliased.BioIsNull(),
			}).ToSql()
			require.NoError(t, err)
			require.Contains(t, query, `"m"."age"`)
			require.Equal(t, "age", c.Age())
			m := &Member{ID: int64(i + 1)}
			m.Active.Set(false)
			plan := m.LormBeforeInsert(lorm.HookTime{})
			require.Equal(t, []string{"id", "active"}, plan.Columns)
			_, args, err := e.Update[*Member]().SetModel(m).ToSql()
			require.NoError(t, err)
			require.Equal(t, []any{false, m.ID}, args)
		})
	}
}
