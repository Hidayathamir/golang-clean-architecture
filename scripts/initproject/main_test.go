package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func write(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), mode))
}

func readTree(t *testing.T) map[string]string {
	t.Helper()
	files := map[string]string{}
	require.NoError(t, filepath.WalkDir(".", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "bin" {
				return filepath.SkipDir
			}
			return nil
		}
		content, err := os.ReadFile(path)
		files[path] = string(content)
		return err
	}))
	return files
}

func TestFailedGenerationRestoresTemplate(t *testing.T) {
	t.Chdir(t.TempDir())
	require.NoError(t, exec.Command("git", "init", "-q").Run())
	write(t, "go.mod", "module "+templateModule+"\n", 0o644)
	write(t, "README.md", "# "+templateTitle+"\n\n"+bootstrapStart+"\nsetup\n"+bootstrapEnd+"\n\nrest\n", 0o644)
	write(t, markerFile, "marker\n", 0o644)
	write(t, "internal/app.go", "package app // "+templateModule+"\n", 0o600)
	write(t, "internal/mock/MockOld.go", "old mock\n", 0o644)
	write(t, "api/swagger.json", "old docs\n", 0o644)
	write(t, "Makefile", "generate:\n\trm -rf internal/mock\n\tmkdir -p internal/mock\n\techo new > internal/mock/MockNew.go\nswag:\n\techo formatted >> internal/app.go\n\ttest ! -e bin/broken\n\techo new > api/swagger.json\n", 0o644)
	write(t, "bin/moq", "#!/bin/sh\n", 0o755)
	write(t, "bin/swag", "#!/bin/sh\n", 0o755)
	write(t, "bin/broken", "", 0o644)
	bin, err := filepath.Abs("bin")
	require.NoError(t, err)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	before := readTree(t)

	err = run("video-app", "example.com/me/video-app", "")
	require.ErrorContains(t, err, "the template was restored")
	require.Equal(t, before, readTree(t))
	info, err := os.Stat("internal/app.go")
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	require.NoError(t, os.Remove("bin/broken"))
	require.NoError(t, run("video-app", "example.com/me/video-app", ""))
	after := readTree(t)
	require.NotContains(t, after, markerFile)
	require.Equal(t, "module example.com/me/video-app\n", after["go.mod"])
	require.NotContains(t, after["README.md"], "setup")
	require.Equal(t, "new\n", after["internal/mock/MockNew.go"])
	require.ErrorContains(t, run("video-app", "example.com/me/video-app", ""), "already initialized")
}
