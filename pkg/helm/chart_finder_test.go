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
}
