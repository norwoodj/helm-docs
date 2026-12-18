package document

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/norwoodj/helm-docs/pkg/helm"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestToHTML_ValueDescription(t *testing.T) {
	f := func(description, expected string) {
		t.Helper()
		root := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(root, "README.md.gotmpl"), []byte(`
{{ define "chart.valueDescriptionColumnRenderHtml" -}}
{{ default .AutoDescription .Description | toHTML }}
{{- end }}

{{ template "chart.valuesSectionHtml" . }}
`), 0o600))

		info := helm.ChartDocumentationInfo{ChartDirectory: root}
		tpl, err := newChartDocumentationTemplate(info, root, []string{"README.md.gotmpl"}, "flat-square")
		require.NoError(t, err)

		var out strings.Builder
		require.NoError(t, tpl.Execute(&out, chartTemplateData{
			ChartDocumentationInfo: info,
			Values:                 []valueRow{{Key: "key", AutoDescription: description}},
		}))
		assert.Contains(t, out.String(), "<td>"+expected+"\n</td>")
	}

	f("**Preview** with --dry-run", "<p><strong>Preview</strong> with --dry-run</p>")
	f("**Preview** with `--dry-run`", "<p><strong>Preview</strong> with <code>--dry-run</code></p>")
	f("a --- b", "<p>a --- b</p>")
	f(`[site](https://example.org/?"s"(b)h)`, `<p><a href="https://example.org/?&quot;s&quot;(b)h" target="_blank">site</a></p>`)
	f("- item\n> quote", "<ul>\n<li>item</li>\n</ul>\n\n<blockquote>\n<p>quote</p>\n</blockquote>")
}
