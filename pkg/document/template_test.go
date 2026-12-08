package document

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"text/template"

	"github.com/norwoodj/helm-docs/pkg/helm"
	"github.com/norwoodj/helm-docs/pkg/util"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetDocumentationTemplate(t *testing.T) {
	tpl, err := getDocumentationTemplate(".", ".", []string{"testdata/nonexistent.md.gotmpl"})

	require.NoError(t, err)
	assert.Equal(t, defaultDocumentationTemplate, tpl)
}

func TestGetDocumentationTemplate_LoadDefaultOnNotFound(t *testing.T) {
	tpl, err := getDocumentationTemplate(".", ".", []string{
		"testdata/README.md.gotmpl",
		"testdata/nonexistent.md.gotmpl",
		"testdata/README2.md.gotmpl",
	})

	const expected = "hello\nhello again\n" + defaultDocumentationTemplate

	require.NoError(t, err)
	assert.Equal(t, expected, tpl)
}

func renderTemplates(t *testing.T, templates map[string]string, templateFiles []string) (string, error) {
	t.Helper()
	root := t.TempDir()
	chartDir := filepath.Join(root, "chart")
	require.NoError(t, os.Mkdir(chartDir, 0o755))
	for name, content := range templates {
		require.NoError(t, os.WriteFile(filepath.Join(root, name), []byte(content), 0o600))
	}

	info := helm.ChartDocumentationInfo{ChartDirectory: chartDir}
	info.Version = "2.3.4"
	tpl, err := newChartDocumentationTemplate(info, root, templateFiles, "flat-square")
	require.NoError(t, err)

	var out strings.Builder
	err = tpl.Execute(&out, chartTemplateData{ChartDocumentationInfo: info})
	return out.String(), err
}

func TestInclude(t *testing.T) {
	out, err := renderTemplates(t, map[string]string{
		"_shared.gotmpl":   `{{ define "shared.major" }}{{ $version := include "chart.version" . | semver }}major={{ $version.Major }}{{ end }}`,
		"README.md.gotmpl": `{{ include "shared.major" . | upper }}`,
	}, []string{"./_shared.gotmpl", "./README.md.gotmpl"})

	require.NoError(t, err)
	assert.Equal(t, "MAJOR=2", out)
}

func TestInclude_RepeatedCalls(t *testing.T) {
	out, err := renderTemplates(t, map[string]string{
		"README.md.gotmpl": `{{ range until 1100 }}{{ $v := include "chart.version" $ }}{{ if ne $v "2.3.4" }}unexpected{{ end }}{{ end }}done`,
	}, []string{"./README.md.gotmpl"})

	require.NoError(t, err)
	assert.Contains(t, out, "done")
	assert.NotContains(t, out, "unexpected")
}

func TestInclude_UnknownTemplate(t *testing.T) {
	_, err := renderTemplates(t, map[string]string{
		"README.md.gotmpl": `{{ include "unknown" . }}`,
	}, []string{"./README.md.gotmpl"})

	assert.ErrorContains(t, err, `"unknown"`)
}

func TestInclude_RecursionLimit(t *testing.T) {
	_, err := renderTemplates(t, map[string]string{
		"_shared.gotmpl":   `{{ define "loop" }}{{ include "loop" . }}{{ end }}`,
		"README.md.gotmpl": `{{ include "loop" . }}`,
	}, []string{"./_shared.gotmpl", "./README.md.gotmpl"})

	require.ErrorContains(t, err, "rendering template has a nested reference name: loop")
	assert.Less(t, len(err.Error()), 1000)
}

func TestValuesTableEscapesPipeInMarkdownCells(t *testing.T) {
	tmpl := template.New("test").Funcs(util.FuncMap())
	_, err := tmpl.Parse(getValuesTableTemplates())
	require.NoError(t, err)

	data := chartTemplateData{
		Values: []valueRow{
			{
				Key:         "command",
				Type:        "string",
				Default:     "`\"a|b\"`",
				Description: "matches a|b",
			},
		},
	}

	var md strings.Builder
	require.NoError(t, tmpl.ExecuteTemplate(&md, "chart.valuesTableMd", data))
	assert.Contains(t, md.String(), "| command | string | `\"a\\|b\"` | matches a\\|b |")

	var html strings.Builder
	require.NoError(t, tmpl.ExecuteTemplate(&html, "chart.valuesTableHtml", data))
	assert.Contains(t, html.String(), "<td>matches a|b</td>")
	assert.NotContains(t, html.String(), "\\|")
}
