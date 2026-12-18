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
