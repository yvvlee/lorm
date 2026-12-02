package main

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/yvvlee/lorm/names"
)

func TestDiscoverySkipsImplicitDirectoriesAndNormalizesPaths(t *testing.T) {
	root := t.TempDir()
	model := filepath.Join(root, "model.go")
	writeFile(t, model, "package model\n")
	for _, name := range []string{"vendor", "testdata", ".hidden", "_private"} {
		writeFile(t, filepath.Join(root, name, "model.go"), "package model\n")
	}
	files, err := argsToFiles([]string{root + "/...", filepath.Join(root, ".", "model.go")})
	require.NoError(t, err)
	require.Equal(t, []string{model}, files)
	explicit := filepath.Join(root, "testdata", "model.go")
	files, err = argsToFiles([]string{explicit})
	require.NoError(t, err)
	require.Equal(t, []string{explicit}, files)
}

func TestGeneratedFileProtectsHandwrittenAndPreservesMtime(t *testing.T) {
	path := filepath.Join(t.TempDir(), "model_gen.go")
	writeFile(t, path, "package handwritten\n")
	output := generatedFile{
		path:    path,
		content: []byte(generatedHeader + "\npackage model\n"),
	}
	require.ErrorContains(t, output.write(), "non-Lorm")
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "package handwritten\n", string(content))
	require.NoError(t, os.Remove(path))
	require.NoError(t, output.write())
	stamp := time.Unix(1000, 0)
	require.NoError(t, os.Chtimes(path, stamp, stamp))
	require.NoError(t, output.write())
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, stamp, info.ModTime())
	files, err := filepath.Glob(filepath.Join(filepath.Dir(path), ".lormgen-*"))
	require.NoError(t, err)
	require.Empty(t, files)
}

func TestGeneratorQuotesStringsAndIgnoresLocalModels(t *testing.T) {
	column := "quote\"slash\\tick`line\n"
	source := "package validation\nimport \"github.com/yvvlee/lorm\"\n" +
		"type User struct { lorm.UnimplementedTable; Value string " + strconv.Quote("lorm:"+strconv.Quote(column)) + " }\n" +
		"func local() { type Local struct { lorm.UnimplementedTable; Name string }; _ = Local{} }\n" +
		"var anonymous = func() { type Hidden struct { lorm.UnimplementedTable; Name string }; _ = Hidden{} }\n"
	info, err := extractSource(t, source)
	require.NoError(t, err)
	require.Len(t, info.Structs, 1)
	require.Equal(t, "User", info.Structs[0].Name)
	require.Equal(t, column, info.Structs[0].Fields[0].DBField)
	require.Equal(t, "model.go", info.Path)
	require.True(t, filepath.IsAbs(info.SourcePath))
	generator := NewGenerator(new(names.SnakeMapper), new(names.SnakeMapper), "lorm", "")
	output, err := generator.renderFile(info)
	require.NoError(t, err)
	require.Equal(t, filepath.Dir(info.SourcePath), filepath.Dir(output.path))
	require.Contains(t, string(output.content), strconv.Quote(column))
	before := wd
	wd = t.TempDir()
	t.Cleanup(func() { wd = before })
	again, err := generator.renderFile(info)
	require.NoError(t, err)
	require.Equal(t, output, again)
	generator.fileSuffix = "../bad"
	_, err = generator.renderFile(info)
	require.ErrorContains(t, err, "path separators")
}

func TestGeneratePreflightsEveryTargetBeforeWriting(t *testing.T) {
	info, err := extractSource(t, "package validation\nimport \"github.com/yvvlee/lorm\"\ntype User struct { lorm.UnimplementedTable; Name string }\n")
	require.NoError(t, err)
	dir := filepath.Dir(info.SourcePath)
	other := filepath.Join(dir, "z.go")
	writeFile(t, other, "package validation\nimport \"github.com/yvvlee/lorm\"\ntype Other struct { lorm.UnimplementedTable; Name string }\n")
	writeFile(t, filepath.Join(dir, "z_lorm_gen.go"), "package validation\n// handwritten\n")
	generator := NewGenerator(new(names.SnakeMapper), new(names.SnakeMapper), "lorm", "")
	require.ErrorContains(t, generator.Generate([]string{info.SourcePath, other}), "non-Lorm")
	_, err = os.Stat(filepath.Join(dir, "model_lorm_gen.go"))
	require.ErrorIs(t, err, os.ErrNotExist)
}
