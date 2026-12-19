package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"

	log "github.com/sirupsen/logrus"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
)

func chartArchive(t *testing.T, files map[string]string) string {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for path, contents := range files {
		require.NoError(t, tw.WriteHeader(&tar.Header{Name: "chart/" + path, Size: int64(len(contents)), Mode: 0o644}))
		_, err := tw.Write([]byte(contents))
		require.NoError(t, err)
	}
	require.NoError(t, tw.Close())
	require.NoError(t, gz.Close())
	return buf.String()
}

func TestVendoredDependencyValues(t *testing.T) {
	t.Setenv("HELM_DOCS_INCLUDE_IGNORED_VALUES", "")
	t.Cleanup(viper.Reset)
	root := t.TempDir()
	write := func(path, contents string) {
		t.Helper()
		path = filepath.Join(root, path)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(contents), 0o644))
	}
	write("Chart.yaml", `apiVersion: v2
name: parent
version: 1.0.0
dependencies:
  - {name: cache, alias: fast, version: "~1.2", repository: "oci://example.invalid/charts"}
  - {name: web, repository: "https://example.invalid"}
  - {name: stale, version: "2.x", repository: "http://example.invalid"}
  - {name: missing, version: "1.0.0", repository: "http://example.invalid"}
  - {name: broken, version: "1.0.0", repository: "https://example.invalid"}
  - {name: ambiguous, version: "1.x", repository: "https://example.invalid"}
`)
	write("values-dev.yaml", `# -- Server settings
# @notationType -- yaml
server:
  # -- Admin port
  # @ignored internal only
  adminPort: 8080
`)
	write("charts/web/Chart.yaml", "apiVersion: v2\nname: web\nversion: 2.1.0\n")
	write("charts/web/values-dev.yaml", "port: 8080\n")
	write("charts/stale/Chart.yaml", "apiVersion: v2\nname: stale\nversion: 1.0.0\n")
	write("charts/stale/values-dev.yaml", "unexpected: true\n")
	write("charts/cache-1.2.1.tgz", chartArchive(t, map[string]string{
		"Chart.yaml": `apiVersion: v2
name: cache
version: 1.2.1
dependencies:
  - {name: db, alias: store, version: "1.x", repository: "file://./subcharts/db"}
  - {name: metrics, version: "1.x"}
`,
		"values.yaml":                "# size -- Cache capacity\nsize: 42\n# secret -- Cache secret\n# @ignore\nsecret: hidden\n",
		"charts/metrics/Chart.yaml":  "apiVersion: v2\nname: metrics\nversion: 1.0.0\n",
		"charts/metrics/values.yaml": "interval: 15\n",
		"subcharts/db/Chart.yaml":    "apiVersion: v2\nname: db\nversion: 1.0.0\n",
		"subcharts/db/values.yaml":   "unexpected: true\n",
		"charts/db-1.0.0.tgz": chartArchive(t, map[string]string{
			"Chart.yaml":  "apiVersion: v2\nname: db\nversion: 1.0.0\n",
			"values.yaml": "# -- Store address\nhost: localhost\n",
		}),
	}))
	for file, metadata := range map[string]string{
		"cache-1.2.2":     "name: other\nversion: 1.2.2",
		"cache-1.2.3":     "name: cache\nversion: 2.0.0",
		"cache-1.3.0":     "name: cache\nversion: 1.3.0",
		"ambiguous-1.0.0": "name: ambiguous\nversion: 1.0.0",
	} {
		write("charts/"+file+".tgz", chartArchive(t, map[string]string{
			"Chart.yaml":  "apiVersion: v2\n" + metadata + "\n",
			"values.yaml": "unexpected: true\n",
		}))
	}
	write("charts/cache-1.2.4.tgz", chartArchive(t, map[string]string{
		"Chart.yaml":  "apiVersion: v2\nname: cache\nversion: 1.2.4\n",
		"values.yaml": "- unexpected\n",
	}))
	write("charts/ambiguous/Chart.yaml", "apiVersion: v2\nname: ambiguous\nversion: 1.1.0\n")
	write("charts/ambiguous/values-dev.yaml", "unexpected: true\n")
	write("charts/broken-1.0.0.tgz", "bad archive")

	var warnings bytes.Buffer
	prev := log.StandardLogger().Out
	t.Cleanup(func() { log.SetOutput(prev) })
	log.SetOutput(&warnings)
	cmd, err := newHelmDocsCommand(helmDocs)
	require.NoError(t, err)
	args := []string{"-c", root, "-g", root, "-f", "values-dev.yaml", "-u", "--log-level", "warn"}
	cmd.SetArgs(args)
	require.NoError(t, cmd.Execute())
	readme, err := os.ReadFile(filepath.Join(root, "README.md"))
	require.NoError(t, err)
	for _, expected := range []string{"web.port", "fast.size", "Cache capacity", "fast.store.host", "Store address", "fast.metrics.interval"} {
		require.Contains(t, string(readme), expected)
	}
	require.NotContains(t, string(readme), "unexpected")
	require.NotContains(t, string(readme), "adminPort")
	require.NotContains(t, string(readme), "fast.secret")
	for _, expected := range []string{"missing", "stale", "broken-1.0.0.tgz", "ambiguous matches", "cache-1.2.2.tgz", "cache-1.2.3.tgz", "cache-1.2.4.tgz"} {
		require.Contains(t, warnings.String(), expected)
	}

	cmd, err = newHelmDocsCommand(helmDocs)
	require.NoError(t, err)
	cmd.SetArgs(append(args, "--include-ignored-values", "-o", "INTERNAL.md"))
	require.NoError(t, cmd.Execute())
	internal, err := os.ReadFile(filepath.Join(root, "INTERNAL.md"))
	require.NoError(t, err)
	require.Contains(t, string(internal), "server.adminPort")
	require.Contains(t, string(internal), "fast.secret")
	require.Contains(t, string(internal), "Cache secret")
	require.NotContains(t, string(internal), "@ignore")
}
