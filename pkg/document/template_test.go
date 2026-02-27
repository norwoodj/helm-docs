package document

import (
	"bytes"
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

func renderTemplate(t *testing.T, templateName string, templateBody string, data interface{}) string {
	t.Helper()

	tpl, err := template.New("values").Funcs(util.FuncMap()).Parse(templateBody)
	require.NoError(t, err)

	var buf bytes.Buffer
	require.NoError(t, tpl.ExecuteTemplate(&buf, templateName, data))

	return buf.String()
}

func TestValuesTable_DefaultValue(t *testing.T) {
	tests := []struct {
		name         string
		def          string
		notationType string
		want         string
	}{
		{
			name: "string",
			def:  "`\"bar\"`",
			want: "`\"bar\"`",
		},
		{
			name: "int",
			def:  "`42`",
			want: "`42`",
		},
		{
			name: "float",
			def:  "`3.14`",
			want: "`3.14`",
		},
		{
			name: "bool",
			def:  "`true`",
			want: "`true`",
		},
		{
			name: "object",
			def:  "`{\"admin\":true,\"name\":\"root\"}`",
			want: "<pre lang=\"json\">{<br/>  \"admin\": true,<br/>  \"name\": \"root\"<br/>}</pre>",
		},
		{
			name: "list",
			def:  "`[\"a\",\"b\",\"c\"]`",
			want: "<pre lang=\"json\">[<br/>  \"a\",<br/>  \"b\",<br/>  \"c\"<br/>]</pre>",
		},
		{
			name: "null",
			def:  "`nil`",
			want: "`nil`",
		},
		{
			name: "empty object",
			def:  "`{}`",
			want: "`{}`",
		},
		{
			name: "plain text",
			def:  "Some <b>text</b>",
			want: "Some <b>text</b>",
		},
		{
			name: "html escape",
			def:  "`{\"a\":\"This <span>HTML tag</span> should be escaped\"}`",
			want: "<pre lang=\"json\">{<br/>  \"a\": \"This &lt;span&gt;HTML tag&lt;/span&gt; should be escaped\"<br/>}</pre>",
		},
		{
			name: "unicode",
			def:  "`{\"a\":\"\\u003chtml\\u003e\\u003c/html\\u003e\"}`",
			want: "<pre lang=\"json\">{<br/>  \"a\": \"&lt;html&gt;&lt;/html&gt;\"<br/>}</pre>",
		},
		{
			name:         "custom",
			def:          "This is a custom default value with\nan <span>HTML tag</span> that should not be escaped",
			notationType: "custom",
			want:         "<pre lang=\"custom\">This is a custom default value with<br/>an <span>HTML tag</span> that should not be escaped</pre>",
		},
		{
			name:         "tpl",
			def:          "- name: DEBUG\n  value: {{ .Values.global.debug | quote }}",
			notationType: "tpl",
			want:         "<pre lang=\"tpl\">some.key: |<br/>  - name: DEBUG<br/>    value: {{ .Values.global.debug | quote }}</pre>",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows := []valueRow{{
				Key:          "some.key",
				Default:      tt.def,
				NotationType: tt.notationType,
			}}
			data := chartTemplateData{
				Values:   rows,
				Sections: sections{},
			}
			out := renderTemplate(t, "chart.valuesTable", getValuesTableTemplates(), data)
			assert.Contains(t, out, tt.want)
		})
		t.Run(tt.name+" with sections", func(t *testing.T) {
			rows := []valueRow{{
				Key:          "some.key",
				Default:      tt.def,
				NotationType: tt.notationType,
				Section:      "Some Section",
			}}
			data := chartTemplateData{
				Sections: sections{
					Sections: []section{
						{
							SectionName:  "Some Section",
							SectionItems: rows,
						},
					},
				},
			}
			out := renderTemplate(t, "chart.valuesTable", getValuesTableTemplates(), data)
			assert.Contains(t, out, tt.want)
		})
	}
}
