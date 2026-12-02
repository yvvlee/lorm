package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSourceSelectionHonorsBuildContext(t *testing.T) {
	dir := t.TempDir()
	model := filepath.Join(dir, "model.go")
	require.NoError(t, os.WriteFile(model, []byte("package model\n"), 0600))
	tool := filepath.Join(dir, "tool.go")
	require.NoError(t, os.WriteFile(tool, []byte("// Copyright test\n\n//go:build ignore\n\npackage main\n"), 0600))
	files, err := argsToFiles([]string{dir})
	require.NoError(t, err)
	require.Equal(t, []string{model}, files)
	generator := new(Generator)
	files, err = generator.packageSourceFiles([]string{model})
	require.NoError(t, err)
	require.Equal(t, []string{model}, files)
	packages, err := generator.load([]string{model})
	require.NoError(t, err)
	require.Len(t, packages, 1)
	require.Equal(t, "model", packages[0].Name)
	require.True(t, isSourceFile(model, ""))
	require.False(t, isSourceFile("model_test.go", ""))
	require.False(t, isSourceFile("model_lorm_gen.go", ""))
}

func TestBuildSelectionReportsMalformedConstraint(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "model.go")
	require.NoError(t, os.WriteFile(path, []byte("//go:build (\n\npackage model\n"), 0600))
	_, err := argsToFiles([]string{dir})
	require.Error(t, err)
}

// Directory discovery uses the host target, while explicit Generator inputs retain
// the existing cross-target generation behavior.
func TestDiscoverySkipsInactivePlatformFiles(t *testing.T) {
	dir := t.TempDir()
	otherOS := "windows"
	if runtime.GOOS == otherOS {
		otherOS = "linux"
	}
	active := filepath.Join(dir, "model.go")
	inactive := filepath.Join(dir, "model_"+otherOS+".go")
	require.NoError(t, os.WriteFile(active, []byte("package model"), 0600))
	require.NoError(t, os.WriteFile(inactive, []byte("package model"), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "legacy.go"), []byte("// +build ignore\n\npackage main"), 0600))
	files, err := argsToFiles([]string{dir})
	require.NoError(t, err)
	require.Equal(t, []string{active}, files)
}
