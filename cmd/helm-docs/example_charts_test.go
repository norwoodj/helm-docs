// SPDX-License-Identifier: Apache-2.0

package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
)

func copyExampleCharts(t *testing.T, charts ...string) string {
	t.Helper()
	viper.Reset()
	t.Cleanup(viper.Reset)
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "HELM_DOCS_") {
			key, _, _ := strings.Cut(entry, "=")
			t.Setenv(key, "")
		}
	}
	root := t.TempDir()
	for _, chart := range charts {
		source := filepath.Join("..", "..", "example-charts", chart)
		require.NoError(t, os.CopyFS(filepath.Join(root, chart), os.DirFS(source)))
	}
	return root
}

func exampleFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(data)
}

func TestExampleCheck(t *testing.T) {
	root := copyExampleCharts(t, "value-annotations", "empty-values-comments", "yaml-merge-keys", "custom-template-features", "umbrella")
	crds := filepath.Join(root, "crds")
	require.NoError(t, os.Mkdir(crds, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(crds, "Chart.yaml"), []byte("apiVersion: v2\nname: crds\nversion: 0.1.0\n"), 0o600))
	shared := exampleFile(t, filepath.Join("..", "..", "example-charts", "_templates.gotmpl"))
	require.NoError(t, os.WriteFile(filepath.Join(root, "_templates.gotmpl"), []byte(shared), 0o600))

	args := []string{"-t", "./_templates.gotmpl", "-t", "README.md.gotmpl", "-u"}
	runCheckCommand(t, root, 0, io.Discard, args...)
	require.NoFileExists(t, filepath.Join(crds, "README.md"))
	require.NoFileExists(t, filepath.Join(root, "umbrella", "charts", "library", "README.md"))

	checkArgs := append(args, "--check", "--diff")
	var out strings.Builder
	runCheckCommand(t, root, 0, &out, checkArgs...)
	require.Empty(t, out.String())

	path := filepath.Join(root, "value-annotations", "README.md")
	require.NoError(t, os.WriteFile(path, []byte("stale\n"), 0o600))
	runCheckCommand(t, root, 2, &out, checkArgs...)
	require.Contains(t, out.String(), "--- a/value-annotations/README.md\n+++ b/value-annotations/README.md\n@@ ")
	require.Contains(t, out.String(), "-stale")
	require.Equal(t, "stale\n", exampleFile(t, path))
}

func TestExampleNullDefault(t *testing.T) {
	root := copyExampleCharts(t, "value-annotations")
	path := filepath.Join(root, "value-annotations", "README.md")
	runCheckCommand(t, root, 0, io.Discard)
	rows := strings.Split(exampleFile(t, path), "\n")
	require.Contains(t, rows, "| workers | int | `nil` | Number of workers, or null to use the available CPU count. | 4 |")

	runCheckCommand(t, root, 0, io.Discard, "--null-default=null")
	rows = strings.Split(exampleFile(t, path), "\n")
	require.Contains(t, rows, "| workers | int | `null` | Number of workers, or null to use the available CPU count. | 4 |")

	stderr := runCheckCommand(t, root, 1, io.Discard, "--null-default=unknown")
	require.Contains(t, stderr, "invalid --null-default value")
}

func TestExampleParentDefaults(t *testing.T) {
	root := copyExampleCharts(t, "value-annotations")
	path := filepath.Join(root, "value-annotations", "README.md")
	runCheckCommand(t, root, 0, io.Discard)
	rows := strings.Split(exampleFile(t, path), "\n")
	require.Contains(t, rows, "| listener | object | `{\"host\":\"localhost\",\"port\":8080}` | HTTP listener settings. |")

	runCheckCommand(t, root, 0, io.Discard, "--omit-parent-defaults")
	rows = strings.Split(exampleFile(t, path), "\n")
	require.Contains(t, rows, "| listener | object |  | HTTP listener settings. |")
	require.Contains(t, rows, "| listener.host | string | `\"localhost\"` | Address to bind. |")
	require.Contains(t, rows, "| listener.port | int | `8080` | Port to listen on. |")
	require.Contains(t, rows, "| labels | object | `{\"team\":\"platform\"}` | Labels passed through to the workload. |")
}

func TestExampleStrictChildren(t *testing.T) {
	root := copyExampleCharts(t, "value-annotations")
	runCheckCommand(t, root, 0, io.Discard, "-x")
	path := filepath.Join(root, "value-annotations", "values.yaml")
	values := strings.Replace(exampleFile(t, path), "# @strict-skip-children\n", "", 1)
	require.NoError(t, os.WriteFile(path, []byte(values), 0o600))
	stderr := runCheckCommand(t, root, 1, io.Discard, "-x")
	require.Contains(t, stderr, "labels.team")
	runCheckCommand(t, root, 0, io.Discard, "-x", "--strict-skip-children")
}

func TestExampleSections(t *testing.T) {
	root := copyExampleCharts(t, "sections")
	path := filepath.Join(root, "sections", "values.yaml")
	readme := filepath.Join(root, "sections", "README.md")
	// The original sections already appear in alphabetical order.
	values := exampleFile(t, path) + "\n# -- Publish audit logs.\n# @section -- Audit\naudit: true\n"
	require.NoError(t, os.WriteFile(path, []byte(values), 0o600))
	runCheckCommand(t, root, 0, io.Discard, "-s", "file", "-r", "file")
	require.Regexp(t, "(?s)### Some Section.*### Special Attention.*### Audit", exampleFile(t, readme))
	runCheckCommand(t, root, 0, io.Discard, "-s", "file", "-r", "alphanum")
	require.Regexp(t, "(?s)### Audit.*### Some Section.*### Special Attention", exampleFile(t, readme))

	const inherited = `# @section -- Network
listener:
  # -- HTTP port.
  port: 8080
# -- Enable debugging.
debug: false
`
	require.NoError(t, os.WriteFile(path, []byte(inherited), 0o600))
	runCheckCommand(t, root, 0, io.Discard, "-x", "--inherit-sections")
	doc := exampleFile(t, readme)
	require.Regexp(t, "(?s)### Network.*listener[.]port.*### Other Values.*debug", doc)
	require.NotContains(t, doc, "| listener |")
}

func TestExampleIgnoredValues(t *testing.T) {
	root := copyExampleCharts(t, "ignored-values-example")
	path := filepath.Join(root, "ignored-values-example", "README.md")
	runCheckCommand(t, root, 0, io.Discard)
	hidden := exampleFile(t, path)
	runCheckCommand(t, root, 0, io.Discard, "--include-ignored-values")
	shown := exampleFile(t, path)
	for _, key := range []string{"internalConfig", "ignoredConfig"} {
		require.NotContains(t, hidden, key)
		require.Contains(t, shown, key)
	}
}

func TestExampleVersions(t *testing.T) {
	root := copyExampleCharts(t, "no-requirements")
	path := filepath.Join(root, "no-requirements", "README.md")
	oldVersion, oldCLI := version, cliVersion
	t.Cleanup(func() { version, cliVersion = oldVersion, oldCLI })
	version, cliVersion = resolveVersions("1.2.3", "")
	runCheckCommand(t, root, 0, io.Discard, "--chart-version", "9.9.9-rc1")
	doc := exampleFile(t, path)
	require.Contains(t, doc, "![Version: 9.9.9-rc1]")
	require.Contains(t, doc, "[helm-docs v1.2.3]")
	runCheckCommand(t, root, 0, io.Discard, "--skip-footer-version")
	doc = exampleFile(t, path)
	require.Contains(t, doc, "Autogenerated from chart metadata using [helm-docs](https://github.com/norwoodj/helm-docs)")
	require.NotContains(t, doc, "v1.2.3")
	runCheckCommand(t, root, 0, io.Discard, "--skip-version-footer")
	require.NotContains(t, exampleFile(t, path), "Autogenerated from chart metadata")

	root = copyExampleCharts(t, "no-requirements", "value-annotations")
	stderr := runCheckCommand(t, root, 1, io.Discard, "--chart-version", "9.9.9-rc1")
	require.Contains(t, stderr, "--chart-version requires exactly one selected chart, got 2")
}

func TestExampleMissingTemplates(t *testing.T) {
	root := copyExampleCharts(t, "sections", "no-requirements")
	path := filepath.Join(root, "no-requirements", "README.md")
	sections := filepath.Join(root, "sections", "README.md")
	require.NoError(t, os.WriteFile(path, []byte("original"), 0o600))
	require.NoError(t, os.Remove(sections))
	stderr := runCheckCommand(t, root, 1, io.Discard, "--require-template-files", "-t", "README.md.gotmpl")
	require.Contains(t, stderr, filepath.Join("no-requirements", "README.md.gotmpl"))
	require.Equal(t, "original", exampleFile(t, path))
	require.Contains(t, exampleFile(t, sections), "# Sections")

	// Give the shared template visible output even when the local template is missing.
	shared := exampleFile(t, filepath.Join("..", "..", "example-charts", "_templates.gotmpl")) + `{{ template "extra.banner" . }}`
	require.NoError(t, os.WriteFile(filepath.Join(root, "_templates.gotmpl"), []byte(shared), 0o600))
	runCheckCommand(t, root, 0, io.Discard, "--skip-missing-templates", "-t", "./_templates.gotmpl", "-t", "README.md.gotmpl")
	require.Equal(t, "Default banner from _templates.gotmpl\n", exampleFile(t, path))
	require.Contains(t, exampleFile(t, sections), "Default banner from _templates.gotmpl# Sections")
}

func TestExampleDelimiters(t *testing.T) {
	root := copyExampleCharts(t, "no-requirements")
	dir := filepath.Join(root, "no-requirements")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "README.md.gotmpl"), []byte("[[ .Name ]] {{ .Values.example }}"), 0o600))
	runCheckCommand(t, root, 0, io.Discard, "--template-left-delimiter", "[[", "--template-right-delimiter", "]]")
	require.Equal(t, "no-requirements {{ .Values.example }}\n", exampleFile(t, filepath.Join(dir, "README.md")))
}

func TestExampleStrictMode(t *testing.T) {
	root := copyExampleCharts(t, "yaml-merge-keys", "value-annotations", "empty-values-comments")
	runCheckCommand(t, root, 0, io.Discard, "-x")
	merged := exampleFile(t, filepath.Join(root, "yaml-merge-keys", "README.md"))
	require.NotContains(t, merged, "<<")
	rows := strings.Split(merged, "\n")
	require.Contains(t, rows, "| fallback.port | int | `9090` | Fallback HTTP port. |")
	require.Contains(t, rows, "| public.port | int | `8080` | HTTP port. |")
	require.Contains(t, rows, "| internal.port | int | `8080` | HTTP port. |")
	require.Contains(t, rows, "| internal.metrics | bool | `true` | Enable metrics. |")
	require.Contains(t, rows, "| internal.replicas | int | `1` | Number of internal replicas. |")

	annotations := exampleFile(t, filepath.Join(root, "value-annotations", "README.md"))
	require.Contains(t, annotations, "### General\n\n| Key | Type | Default | Description | Example |\n")
	require.Contains(t, annotations, "### Advanced\n\n| Key | Type | Default | Description |\n")
	require.Contains(t, annotations, "### Other Values\n\n| Key | Type | Default | Description |\n")
	for line := range strings.SplitSeq(annotations, "\n") {
		if strings.HasPrefix(line, "|") {
			require.Truef(t, strings.HasSuffix(line, "|"), "unclosed table row: %q", line)
		}
	}
	empty := exampleFile(t, filepath.Join(root, "empty-values-comments", "README.md"))
	require.NotContains(t, empty, "## Values")

	root = copyExampleCharts(t, "helm-3")
	stderr := runCheckCommand(t, root, 1, io.Discard, "-x")
	require.Contains(t, stderr, "values without documentation")
	require.Contains(t, stderr, "controller.name")
}
