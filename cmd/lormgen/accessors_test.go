package main

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/yvvlee/lorm/names"
)

func compileAccessors(t *testing.T, dir string, source string) (string, error) {
	t.Helper()
	writeFile(t, filepath.Join(dir, "check.go"), "package validation\nimport orm \"github.com/yvvlee/lorm\"\nfunc check(s *orm.UpdateStmt[*User]) {\nc:=User_Cols()\n"+source+"\n}\n")
	cmd := exec.Command("go", "test", "-mod=mod", ".")
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	return string(output), err
}

func TestTypedColumnCompilation(t *testing.T) {
	info, err := extractSource(t, `package validation
import (
 orm "github.com/yvvlee/lorm"
 "database/sql"
)
type Years = orm.Field[int]
type User struct {
 orm.UnimplementedTable
 Age Years
 Enabled bool
 Email *string
 Score sql.Null[int64]
}
type Order struct {
 orm.UnimplementedTable
 Age int
}
`)
	require.NoError(t, err)
	g := NewGenerator(new(names.SnakeMapper), new(names.SnakeMapper), "lorm", "")
	dir := filepath.Dir(info.SourcePath)
	writeFile(t, g.generatedFilePath(info.SourcePath), generatedHeader+"\npackage validation\nimport orm \"github.com/yvvlee/lorm\"\nvar old orm.ColumnValue\n")
	require.NoError(t, g.Generate([]string{info.SourcePath}))
	out, err := compileAccessors(t, dir, `
 s.SetFields(c.SetAge(0),c.SetAgeNull(),c.SetEmail(nil),c.SetScoreNull()).Where(c.ScoreGt(1)).Where(c.EmailLike("%"))
 var _ orm.BeforeInsertHook = new(User)
 `)
	require.NoError(t, err, out)
	out, err = compileAccessors(t, dir, `
 c.SetAge("18")
 c.AgeEq("18")
 c.EnabledGt(true)
 c.AgeLike("1")
 c.SetEnabledNull()
 s.SetFields(Order_Cols().SetAge(1))
 `)
	require.Error(t, err)
	for _, fragment := range []string{"c.SetAge", "c.AgeEq", "EnabledGt undefined", "AgeLike undefined", "SetEnabledNull undefined", "Order_Cols().SetAge"} {
		require.Contains(t, out, fragment)
	}
}

func TestGeneratedMethodConflicts(t *testing.T) {
	for _, field := range []string{"AgeEq", "SetAge", "SetAgeNull", "AgeNull"} {
		_, err := extractSource(t, "package validation\nimport \"github.com/yvvlee/lorm\"\ntype User struct {\nlorm.UnimplementedTable\nAge lorm.Field[int]\n"+field+" int\n}")
		require.ErrorContains(t, err, "same column accessor")
	}
}

func TestUnsupportedFieldDeclarations(t *testing.T) {
	for _, field := range []string{"*lorm.Field[int]", "lorm.Field[*int]", "lorm.Field[lorm.Field[int]]", "lorm.Field[int] `lorm:\"id,primary_key\"`"} {
		_, err := extractSource(t, "package validation\nimport \"github.com/yvvlee/lorm\"\ntype User struct {\nlorm.UnimplementedTable\nID "+field+"\n}")
		require.ErrorContains(t, err, "Field")
	}
}
