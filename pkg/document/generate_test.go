package document

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/norwoodj/helm-docs/pkg/helm"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestApplyMarkDownFormat_SingleTrailingNewline(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"hello", "hello\n"},
		{"hello\n", "hello\n"},
		{"hello\n\n", "hello\n"},
		{"hello\n\n\n", "hello\n"},
		{"", ""},
		{"\n\n", ""},
		{"hello\r\n", "hello\r\n"},
		{"first\r\nsecond\r\n\r\n", "first\r\nsecond\r\n"},
		{"one \nspace", "one\nspace\n"},
		{"hard  \nbreak", "hard  \nbreak\n"},
		{"keep   \nthree", "keep   \nthree\n"},
		{" \n", ""},
		{"  \n", " \n"},
		{"a\n  \nb", "a\n \nb\n"},
	} {
		buf := bytes.NewBufferString(tc.input)
		result := applyMarkDownFormat(*buf)
		assert.Equalf(t, tc.want, result.String(), "input %q", tc.input)
	}
}

func TestEmptyValuesDocument(t *testing.T) {
	viper.Set("values-file", "values.yaml")
	t.Cleanup(viper.Reset)
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "Chart.yaml"), []byte("apiVersion: v2\nname: empty\nversion: 0.1.0\n"), 0o600))
	rowsFor := func(input string) ([]valueRow, error) {
		t.Helper()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "values.yaml"), []byte(input), 0o600))
		info, err := helm.ParseChartInformation(dir, helm.ChartValuesDocumentationParsingConfig{StrictMode: true})
		require.NoError(t, err)
		return getUnsortedValueRows(info.ChartValues, info.ChartValuesDescriptions)
	}

	for _, input := range []string{
		"", "---", "---\n...\n",
		"# Header\n--- # Empty\n# No defaults\n",
		"--- # Empty\n# No defaults\n... # End\n",
	} {
		rows, err := rowsFor(input)
		assert.NoError(t, err, "input %q", input)
		assert.Empty(t, rows, "input %q", input)
	}
	for _, input := range []string{"null", "~", `""`, "[]", "!", "  ---", "---\n---\nkey: value"} {
		_, err := rowsFor(input)
		assert.ErrorContains(t, err, "values file must resolve to a map", "input %q", input)
	}
}

func TestChartAnnotations(t *testing.T) {
	viper.Set("values-file", "values.yaml")
	viper.Set("output-file", "README.md")
	t.Cleanup(viper.Reset)
	root := t.TempDir()
	const chart = "apiVersion: v2\nname: app\nversion: 1.0.0\n"
	const template = `status=[{{ index .Annotations "chart.kubee/status" }}]`
	require.NoError(t, os.WriteFile(filepath.Join(root, "README.md.gotmpl"), []byte(template), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "values.yaml"), []byte("{}\n"), 0o600))

	for _, tc := range []struct{ annotations, want string }{
		{"annotations:\n  chart.kubee/status: stable\n", "status=[stable]\n"},
		{"", "status=[]\n"},
	} {
		require.NoError(t, os.WriteFile(filepath.Join(root, "Chart.yaml"), []byte(chart+tc.annotations), 0o600))
		info, err := helm.ParseChartInformation(root, helm.ChartValuesDocumentationParsingConfig{})
		require.NoError(t, err)
		require.NoError(t, GenerateDocumentation(info, root, []string{"README.md.gotmpl"}, false, "", "flat-square", nil, true))
		readme, err := os.ReadFile(filepath.Join(root, "README.md"))
		require.NoError(t, err)
		assert.Equal(t, tc.want, string(readme))
	}
}

func TestExtraSectionPreservesMarkdownHardBreak(t *testing.T) {
	viper.Set("values-file", "values.yaml")
	viper.Set("output-file", "README.md")
	t.Cleanup(viper.Reset)

	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "Chart.yaml"), []byte("apiVersion: v2\nname: spacing\ndescription: spacing\nversion: 0.1.0\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, "values.yaml"), []byte(strings.Join([]string{
		"# @extra -- Spacing",
		"# single-trail ",
		"# double-trail  ",
		"enabled: true",
		"",
	}, "\n")), 0o644))

	info, err := helm.ParseChartInformation(root, helm.ChartValuesDocumentationParsingConfig{})
	require.NoError(t, err)
	PrintDocumentation(info, root, []string{"README.md.gotmpl"}, false, "", "flat-square", nil, true)

	readme, err := os.ReadFile(filepath.Join(root, "README.md"))
	require.NoError(t, err)
	assert.Contains(t, string(readme), "double-trail  \n")
	assert.Contains(t, string(readme), "single-trail\n")
	assert.NotContains(t, string(readme), "single-trail \n")
}
