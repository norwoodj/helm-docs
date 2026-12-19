// SPDX-License-Identifier: Apache-2.0

package helm

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFindChartDirectoriesIgnoreScope(t *testing.T) {
	repo, external := t.TempDir(), t.TempDir()
	require.NoError(t, exec.Command("git", "init", "-q", repo).Run())
	t.Chdir(repo)
	t.Cleanup(viper.Reset)
	for _, parent := range []string{"app", "other", ".git", external} {
		dir := filepath.Join(parent, "charts", "demo")
		require.NoError(t, os.MkdirAll(dir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "Chart.yaml"), nil, 0o600))
	}

	nested := filepath.Join("app", ".helmdocsignore")
	viper.Set("ignore-file", nested)
	for _, rule := range []string{"demo", "charts/", "Chart.yaml"} {
		require.NoError(t, os.WriteFile(nested, []byte(rule), 0o600))
		dirs, err := FindChartDirectories(".")
		require.NoError(t, err)
		assert.Equal(t, []string{filepath.Join("other", "charts", "demo")}, dirs, "rule %q", rule)
	}

	viper.Set("ignore-file", ".helmdocsignore")
	require.NoError(t, os.WriteFile(".helmdocsignore", []byte("demo"), 0o600))
	dirs, err := FindChartDirectories(external)
	require.NoError(t, err)
	assert.Empty(t, dirs)

	t.Chdir(external)
	ignoreFile := filepath.Join(repo, ".helmdocsignore")
	require.NoError(t, os.WriteFile(ignoreFile, []byte("app/charts/demo"), 0o600))
	viper.Set("ignore-file", ignoreFile)
	dirs, err = FindChartDirectories(repo)
	require.NoError(t, err)
	assert.Equal(t, []string{filepath.Join("other", "charts", "demo")}, dirs)
}

func TestFindChartDirectoriesSymlinkedRoot(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	require.NoError(t, exec.Command("git", "init", "-q", repo).Run())
	for _, name := range []string{"keep", "skip"} {
		dir := filepath.Join(repo, "real", "charts", name)
		require.NoError(t, os.MkdirAll(dir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "Chart.yaml"), nil, 0o644))
	}
	require.NoError(t, os.WriteFile(filepath.Join(repo, ".helmdocsignore"), []byte("alias/charts/skip\nreal/charts/keep\n"), 0o644))
	if err := os.Symlink(filepath.Join(repo, "real"), filepath.Join(repo, "alias")); err != nil {
		t.Skipf("symlinks not supported: %v", err)
	}

	t.Chdir(repo)
	viper.Set("ignore-file", ".helmdocsignore")
	t.Cleanup(viper.Reset)

	dirs, err := FindChartDirectories("alias")
	require.NoError(t, err)
	assert.Equal(t, []string{filepath.Join("charts", "keep")}, dirs)

	dirs, err = FindChartDirectories(filepath.Join("alias", "charts"))
	require.NoError(t, err)
	assert.Equal(t, []string{"keep"}, dirs)

	external := filepath.Join(tmp, "external")
	require.NoError(t, os.Symlink(repo, external))
	dirs, err = FindChartDirectories(external)
	require.NoError(t, err)
	assert.Equal(t, []string{filepath.Join("real", "charts", "skip")}, dirs)

	ignoreFile := filepath.Join(external, "real", ".helmdocsignore")
	require.NoError(t, os.WriteFile(ignoreFile, []byte("charts/skip\n"), 0o644))
	viper.Set("ignore-file", ignoreFile)
	dirs, err = FindChartDirectories("real")
	require.NoError(t, err)
	assert.Equal(t, []string{filepath.Join("charts", "keep")}, dirs)
}
