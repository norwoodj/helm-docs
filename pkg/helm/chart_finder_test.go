// SPDX-License-Identifier: Apache-2.0

package helm

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFindChartDirectoriesSymlinkedRoot(t *testing.T) {
	tmp := t.TempDir()
	chartDir := filepath.Join(tmp, "real", "mychart")
	require.NoError(t, os.MkdirAll(chartDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(chartDir, "Chart.yaml"), []byte("apiVersion: v2\nname: mychart\nversion: 0.1.0\n"), 0o644))

	link := filepath.Join(tmp, "link")
	if err := os.Symlink(filepath.Join(tmp, "real"), link); err != nil {
		t.Skipf("symlinks not supported: %v", err)
	}

	dirs, err := FindChartDirectories(link)
	require.NoError(t, err)
	assert.Equal(t, []string{"mychart"}, dirs)
}

func TestFindChartDirectoriesSymlinkedParentKeepsIgnoreRules(t *testing.T) {
	tmp := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(tmp, ".git"), 0o755))
	for _, name := range []string{"keep", "skip"} {
		dir := filepath.Join(tmp, "real", "charts", name)
		require.NoError(t, os.MkdirAll(dir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "Chart.yaml"), []byte("apiVersion: v2\nname: "+name+"\nversion: 0.1.0\n"), 0o644))
	}
	require.NoError(t, os.WriteFile(filepath.Join(tmp, ".helmdocsignore"), []byte("alias/charts/skip\n"), 0o644))
	if err := os.Symlink(filepath.Join(tmp, "real"), filepath.Join(tmp, "alias")); err != nil {
		t.Skipf("symlinks not supported: %v", err)
	}

	t.Chdir(tmp)
	viper.Set("ignore-file", ".helmdocsignore")
	t.Cleanup(func() { viper.Set("ignore-file", "") })

	dirs, err := FindChartDirectories(filepath.Join(tmp, "alias", "charts"))
	require.NoError(t, err)
	assert.Equal(t, []string{"keep"}, dirs)
}
