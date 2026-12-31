package document

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/norwoodj/helm-docs/pkg/helm"
	log "github.com/sirupsen/logrus"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadTemplateFiles(t *testing.T) {
	contents, useDefault, err := readTemplateFiles(".", ".", []string{"testdata/nonexistent.md.gotmpl"})

	require.NoError(t, err)
	assert.Empty(t, contents)
	assert.True(t, useDefault)
}

func TestReadTemplateFiles_LoadDefaultOnNotFound(t *testing.T) {
	contents, useDefault, err := readTemplateFiles(".", ".", []string{
		"testdata/README.md.gotmpl",
		"testdata/nonexistent.md.gotmpl",
		"testdata/README2.md.gotmpl",
	})

	require.NoError(t, err)
	assert.Equal(t, []string{"hello\n", "hello again\n"}, contents)
	assert.True(t, useDefault)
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
	if err != nil {
		return "", err
	}

	var out strings.Builder
	err = tpl.Execute(&out, chartTemplateData{ChartDocumentationInfo: info})
	return out.String(), err
}

func TestTemplateFileOverridesBlock(t *testing.T) {
	out, err := renderTemplates(t, map[string]string{
		"base.gotmpl":  `before[{{ block "title" . }}default{{ end }}]`,
		"chart.gotmpl": `{{ define "title" }}v{{ include "chart.version" . }}{{ end }}after`,
	}, []string{"./base.gotmpl", "./chart.gotmpl"})

	require.NoError(t, err)
	assert.Equal(t, "before[v2.3.4]after", out)
}

func TestCustomDelimitersWithBlockOverride(t *testing.T) {
	viper.Set("template-left-delimiter", "<%")
	viper.Set("template-right-delimiter", "%>")
	t.Cleanup(viper.Reset)
	out, err := renderTemplates(t, map[string]string{
		"base.gotmpl":  `before[<% block "title" . %>default<% end %>]`,
		"chart.gotmpl": `<% define "title" %>v<% include "chart.version" . %><% end %>after`,
	}, []string{"./base.gotmpl", "./chart.gotmpl"})

	require.NoError(t, err)
	assert.Equal(t, "before[v2.3.4]after", out)

	out, err = renderTemplates(t, nil, []string{"missing.gotmpl"})
	require.NoError(t, err)
	assert.Contains(t, out, "![Version: 2.3.4]")
}

func TestDuplicateDefinitionsInOneTemplateFile(t *testing.T) {
	_, err := renderTemplates(t, map[string]string{
		"base.gotmpl":  `{{ block "title" . }}default{{ end }}`,
		"chart.gotmpl": `{{ define "title" }}one{{ end }}{{ define "title" }}two{{ end }}`,
	}, []string{"./base.gotmpl", "./chart.gotmpl"})

	require.ErrorContains(t, err, `multiple definition of template "title"`)
}

func TestMultilineDefaultInMarkdownTable(t *testing.T) {
	root := t.TempDir()
	const override = `{{ define "chart.valueDefaultColumnRenderMd" }}{{ .MultilineDefault }}{{ end }}
{{ template "chart.valuesTableMd" . }}`
	require.NoError(t, os.WriteFile(filepath.Join(root, "README.md.gotmpl"), []byte(override), 0o600))
	info := helm.ChartDocumentationInfo{ChartDirectory: root}
	tpl, err := newChartDocumentationTemplate(info, root, []string{"README.md.gotmpl"}, "flat-square")
	require.NoError(t, err)
	data := chartTemplateData{Values: []valueRow{
		{Key: "ids", Default: "`[9007199254740993,\"<a|b>\"]`", IsDefaultGenerated: true},
		{Key: "explicit", Default: "`[1,2]`", AutoDefault: "ignored"},
		{Key: "config", NotationType: "tpl", Default: "foo:\r\n  {{ .x | quote }}\r\n"},
		{Key: "pipes", AutoDefault: `a|b \| c \\| d`},
		{Key: "options", NotationType: "yaml", Default: "key: value\n"},
	}}
	var out strings.Builder
	require.NoError(t, tpl.Execute(&out, data))
	assert.Contains(t, out.String(), `| <pre lang="json">[<br/>  9007199254740993,<br/>  &#34;&lt;a&#124;b&gt;&#34;<br/>]</pre> |`)
	assert.Contains(t, out.String(), "| `[1,2]` |")
	assert.Contains(t, out.String(), `| <pre lang="tpl">config: &#124;<br/>  foo:<br/>    {{ .x &#124; quote }}</pre> |`)
	assert.Contains(t, out.String(), `| a\|b \| c \\\| d |`)
	assert.Contains(t, out.String(), `| <pre lang="yaml">key: value</pre> |`)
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

func captureDocumentWarnings(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prevOut := log.StandardLogger().Out
	prevLevel := log.GetLevel()
	log.SetOutput(&buf)
	log.SetLevel(log.WarnLevel)
	t.Cleanup(func() {
		log.SetOutput(prevOut)
		log.SetLevel(prevLevel)
	})
	return &buf
}

func TestNewChartDocumentationTemplate_WarnsWhenOnlyDefinitionsLoaded(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "shared.gotmpl"), []byte(`{{ define "chart.header" }}Header{{ end }}`), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "local.gotmpl"), []byte(`{{ define "chart.description" }}Desc{{ end }}`), 0o600))

	buf := captureDocumentWarnings(t)
	info := helm.ChartDocumentationInfo{ChartDirectory: dir}
	tpl, err := newChartDocumentationTemplate(info, dir, []string{"shared.gotmpl", "local.gotmpl"}, "flat-square")
	require.NoError(t, err)
	assert.Contains(t, buf.String(), "have no document body")

	var out strings.Builder
	require.NoError(t, tpl.Execute(&out, chartTemplateData{ChartDocumentationInfo: info}))
	assert.Empty(t, out.String())

	buf.Reset()
	_, err = newChartDocumentationTemplate(info, dir, []string{"shared.gotmpl", "missing.gotmpl"}, "flat-square")
	require.NoError(t, err)
	assert.Empty(t, buf.String())
}

func TestRequirementsTableConditions(t *testing.T) {
	viper.Set("values-file", "values.yaml")
	t.Cleanup(viper.Reset)
	const dependencies = `dependencies:
  - name: common
    version: 1.0.0
  - name: redis
    alias: cache
    version: 2.0.0
    condition: cache.enabled,global.cache.enabled
`
	for _, version := range []string{"v1", "v2"} {
		t.Run(version, func(t *testing.T) {
			root := t.TempDir()
			chart := "apiVersion: " + version + "\nname: app\nversion: 1.0.0\n"
			if version == "v1" {
				require.NoError(t, os.WriteFile(filepath.Join(root, "requirements.yaml"), []byte(dependencies), 0o600))
			} else {
				chart += dependencies
			}
			require.NoError(t, os.WriteFile(filepath.Join(root, "Chart.yaml"), []byte(chart), 0o600))
			require.NoError(t, os.WriteFile(filepath.Join(root, "values.yaml"), []byte("cache: {enabled: false}\n"), 0o600))
			info, err := helm.ParseChartInformation(root, helm.ChartValuesDocumentationParsingConfig{})
			require.NoError(t, err)
			data, err := getChartTemplateData(info, "", nil, true)
			require.NoError(t, err)
			tpl, err := newChartDocumentationTemplate(info, root, nil, "flat-square")
			require.NoError(t, err)

			var out strings.Builder
			require.NoError(t, tpl.ExecuteTemplate(&out, "chart.requirementsTable", data))
			assert.Equal(t, `| Repository | Name | Version | Condition |
|------------|------|---------|-----------|
|  | common | 1.0.0 |  |
|  | cache(redis) | 2.0.0 | cache.enabled,global.cache.enabled |`, out.String())
		})
	}
}

func TestValuesTableExamples(t *testing.T) {
	viper.Set("values-file", "values.yaml")
	t.Cleanup(viper.Reset)
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "Chart.yaml"), []byte("apiVersion: v2\nname: examples\nversion: 1.0.0\n"), 0o600))
	const values = `# -- Choose a|b or c\|d
# @section -- Settings
# @default -- a|b\|c
# @example   --   a|b \| c
name: ""
# pattern -- Match a|b
pattern: "a|b"
# -- (int|string) Target port
foo|bar: 8080
# other -- Optional
# @example -- <value>
other: null
enabled: true
`
	require.NoError(t, os.WriteFile(filepath.Join(root, "values.yaml"), []byte(values), 0o600))
	info, err := helm.ParseChartInformation(root, helm.ChartValuesDocumentationParsingConfig{})
	require.NoError(t, err)
	assert.NotContains(t, info.ChartValuesDescriptions, "@example")
	data, err := getChartTemplateData(info, "", nil, true)
	require.NoError(t, err)
	tpl, err := newChartDocumentationTemplate(info, root, nil, "flat-square")
	require.NoError(t, err)

	var out strings.Builder
	require.NoError(t, tpl.ExecuteTemplate(&out, "chart.valuesTableMd", data))
	assert.Contains(t, out.String(), "| Key | Type | Default | Description | Example |")
	assert.Contains(t, out.String(), `| name | string | a\|b\|c | Choose a\|b or c\|d | a\|b \| c |`)
	assert.Contains(t, out.String(), "| pattern | string | `\"a\\|b\"` | Match a\\|b |  |")
	assert.Contains(t, out.String(), `| foo\|bar | int\|string |`)
	assert.Contains(t, out.String(), "| Optional | <value> |")
	assert.Contains(t, out.String(), "| enabled | bool | `true` |  |  |")

	out.Reset()
	require.NoError(t, tpl.ExecuteTemplate(&out, "chart.valuesTableHtml", data))
	assert.Contains(t, out.String(), "<th>Example</th>")
	assert.Contains(t, out.String(), `<td>Choose a|b or c\|d</td>`)
	assert.Contains(t, out.String(), `"a|b"`)
	assert.Contains(t, out.String(), "<td>foo|bar</td>")
	assert.Contains(t, out.String(), "<td>int|string</td>")
	assert.Contains(t, out.String(), "<td><pre>&lt;value&gt;</pre></td>")
}

func TestValuesTableExampleColumnBySection(t *testing.T) {
	viper.Set("values-file", "values.yaml")
	viper.Set("sort-values-order", FileSortOrder)
	viper.Set("sort-sections-order", FileSortOrder)
	t.Cleanup(viper.Reset)

	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "Chart.yaml"), []byte("apiVersion: v2\nname: examples\nversion: 1.0.0\n"), 0o600))
	const values = `# -- Enable the feature
# @section -- Settings
enabled: true
# -- Log format
# @section -- Settings
# @example -- text
format: json
# -- Color the log
# @section -- Settings
color: false
# -- Number of replicas
# @section -- Scaling
replicas: 1
# -- Log level
level: info
`
	const custom = `{{ range .Sections.Sections }}{{ .SectionName }}={{ $.HasExampleColumn }};{{ end }}`
	tests := []struct {
		name, values string
		columns      []bool
	}{
		{"default without example", values, []bool{true, false, false}},
		{"default with example", strings.Replace(values, "level: info", "# @example -- debug\nlevel: info", 1), []bool{true, false, true}},
		{"unsectioned", strings.NewReplacer("# @section -- Settings\n", "", "# @section -- Scaling\n", "").Replace(values), []bool{true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.NoError(t, os.WriteFile(filepath.Join(root, "values.yaml"), []byte(tt.values), 0o600))
			info, err := helm.ParseChartInformation(root, helm.ChartValuesDocumentationParsingConfig{})
			require.NoError(t, err)
			data, err := getChartTemplateData(info, "", nil, true)
			require.NoError(t, err)
			assert.True(t, data.HasExampleColumn)
			tpl, err := newChartDocumentationTemplate(info, root, nil, "flat-square")
			require.NoError(t, err)

			var out strings.Builder
			for _, format := range []struct {
				name, heading, exampleHeader string
			}{
				{"chart.valuesTableMd", "### ", "| Example |"},
				{"chart.valuesTableHtml", "<h3>", "<th>Example</th>"},
			} {
				out.Reset()
				require.NoError(t, tpl.ExecuteTemplate(&out, format.name, data))
				tables := strings.Split(out.String(), format.heading)
				if len(tt.columns) > 1 {
					require.Empty(t, strings.TrimSpace(tables[0]))
					tables = tables[1:]
				}
				require.Len(t, tables, len(tt.columns), format.name)
				for i, wantExample := range tt.columns {
					table := tables[i]
					assert.Equal(t, wantExample, strings.Contains(table, format.exampleHeader), "%s table %d", format.name, i+1)
					columns := 4
					if wantExample {
						columns++
					}
					if format.name == "chart.valuesTableHtml" {
						assert.Equal(t, columns*strings.Count(table, "<tr>"), strings.Count(table, "<td>"), table)
					} else {
						for _, line := range strings.Split(table, "\n") {
							if strings.HasPrefix(line, "|") {
								assert.Equal(t, columns+1, strings.Count(line, "|"), line)
							}
						}
					}
				}
			}

			if len(tt.columns) > 1 {
				out.Reset()
				_, err = tpl.New("custom").Parse(custom)
				require.NoError(t, err)
				require.NoError(t, tpl.ExecuteTemplate(&out, "custom", data))
				assert.Equal(t, "Settings=true;Scaling=true;", out.String())
			}
		})
	}
}

func TestValuesTableEmptyDefault(t *testing.T) {
	viper.Reset()
	viper.Set("values-file", "values.yaml")
	viper.Set("sort-values-order", AlphaNumSortOrder)
	viper.Set("sort-sections-order", FileSortOrder)
	t.Cleanup(viper.Reset)
	buf := captureDocumentWarnings(t)

	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "Chart.yaml"), []byte("apiVersion: v2\nname: defaults\nversion: 1.0.0\n"), 0o600))
	const values = `# -- Resource requests and limits
# @default --
resources:
  # -- Resource limits
  limits: {}
# -- Extra CLI arguments
` + "# @default -- \n" + `extraArgs: ["--debug"]
# -- (int) Optional replica count
# @default --
replicas:
# -- Templated config
# @notationType -- tpl
# @default --
tplConfig: "{{ .Release.Name }}"
# -- Optional templated command
# @notationType -- tpl
optionalTpl: ""
# -- Empty string control
emptyString: ""
# legacyObject -- Legacy parent object
# @default --
legacyObject:
  # legacyObject.enabled -- Enable legacy mode
  enabled: true
`
	require.NoError(t, os.WriteFile(filepath.Join(root, "values.yaml"), []byte(values), 0o600))
	info, err := helm.ParseChartInformation(root, helm.ChartValuesDocumentationParsingConfig{StrictMode: true})
	require.NoError(t, err)
	assert.NotContains(t, info.ChartValuesDescriptions, "@default")
	assert.True(t, info.ChartValuesDescriptions["legacyObject"].HasDefault)
	data, err := getChartTemplateData(info, "", nil, true)
	require.NoError(t, err)
	assert.Empty(t, buf.String())

	rowsByKey := make(map[string]valueRow, len(data.Values))
	for _, row := range data.Values {
		rowsByKey[row.Key] = row
	}
	emptyDefaults := []struct {
		key, valueType, description string
	}{
		{"resources", "object", "Resource requests and limits"},
		{"extraArgs", "list", "Extra CLI arguments"},
		{"replicas", "int", "Optional replica count"},
		{"tplConfig", "tpl", "Templated config"},
		{"optionalTpl", "tpl", "Optional templated command"},
		{"legacyObject", "object", "Legacy parent object"},
	}
	for _, expected := range emptyDefaults {
		require.Contains(t, rowsByKey, expected.key)
		row := rowsByKey[expected.key]
		assert.Equal(t, "", row.Default, expected.key)
		assert.Equal(t, "", row.AutoDefault, expected.key)
		assert.False(t, row.IsDefaultGenerated, expected.key)
	}
	for key, expected := range map[string]string{
		"resources.limits":     "`{}`",
		"emptyString":          "`\"\"`",
		"legacyObject.enabled": "`true`",
	} {
		require.Contains(t, rowsByKey, key)
		assert.True(t, rowsByKey[key].IsDefaultGenerated, key)
		assert.Equal(t, expected, rowsByKey[key].Default, key)
	}

	tpl, err := newChartDocumentationTemplate(info, root, nil, "flat-square")
	require.NoError(t, err)
	var markdown, multiline, html strings.Builder
	require.NoError(t, tpl.ExecuteTemplate(&markdown, "chart.valuesTableMd", data))
	require.NoError(t, tpl.ExecuteTemplate(&html, "chart.valuesTableHtml", data))
	const override = `{{ define "chart.valueDefaultColumnRenderMd" }}{{ .MultilineDefault }}{{ end }}`
	_, err = tpl.Parse(override)
	require.NoError(t, err)
	require.NoError(t, tpl.ExecuteTemplate(&multiline, "chart.valuesTableMd", data))

	for _, expected := range emptyDefaults {
		line := "| " + expected.key + " | " + expected.valueType + " |  | " + expected.description + " |"
		assert.Contains(t, markdown.String(), line)
		assert.Contains(t, multiline.String(), line)
		assert.Contains(t, html.String(), "<td>"+expected.key+"</td>\n\t\t\t<td>"+expected.valueType+"</td>\n\t\t\t<td></td>")
	}
	assert.Contains(t, markdown.String(), "| resources.limits | object | `{}` | Resource limits |")
	assert.Contains(t, markdown.String(), "| emptyString | string | `\"\"` | Empty string control |")
	assert.Contains(t, markdown.String(), "| legacyObject.enabled | bool | `true` | Enable legacy mode |")
	assert.NotContains(t, html.String(), "<pre lang=\"\">\n\n</pre>")
	assert.NotContains(t, html.String(), "tplConfig: |")
	assert.NotContains(t, html.String(), "optionalTpl: |")
	assert.Contains(t, html.String(), "<td>emptyString</td>\n\t\t\t<td>string</td>\n\t\t\t<td><pre lang=\"json\">\n\"\"\n</pre>\n</td>")
	assert.Contains(t, html.String(), "<td>resources.limits</td>\n\t\t\t<td>object</td>\n\t\t\t<td><pre lang=\"json\">\n{}\n</pre>\n</td>")
}

func TestStandaloneTypeTagTables(t *testing.T) {
	root := t.TempDir()
	files := map[string][]byte{
		filepath.Join(root, "Chart.yaml"): []byte("apiVersion: v2\nname: demo\nversion: 0.1.0\n"),
		filepath.Join(root, "values.yaml"): []byte(`service:
  # -- Fixed NodePort number.
  # @type -- int
  nodePort: null

  # -- Port number with explicit type tag.
  # @type -- int/port
  port: 80

  # -- (string) Inline type takes precedence over @type.
  # @type -- int
  inlineWins: null

  # -- @type takes precedence over @notationType.
  # @type -- int
  # @notationType -- yaml
  tagWins: 443

  # service.legacyPort -- Legacy NodePort number.
  # @type -- int
  legacyPort: null
`),
	}

	info, err := helm.ParseArchivedChart(root, files)
	require.NoError(t, err)

	rows, err := getSortedValuesTableRows(info.ChartValues.Content[0], info.ChartValuesDescriptions)
	require.NoError(t, err)

	tpl, err := newChartDocumentationTemplate(info, root, nil, "flat-square")
	require.NoError(t, err)

	data := chartTemplateData{Values: rows}
	var md, html strings.Builder
	require.NoError(t, tpl.ExecuteTemplate(&md, "chart.valuesTableMd", data))
	require.NoError(t, tpl.ExecuteTemplate(&html, "chart.valuesTableHtml", data))

	mdOut := md.String()
	assert.Contains(t, mdOut, "| service.nodePort | int | `nil` | Fixed NodePort number. |")
	assert.Contains(t, mdOut, "| service.port | int/port | `80` | Port number with explicit type tag. |")
	assert.Contains(t, mdOut, "| service.inlineWins | string | `nil` | Inline type takes precedence over @type. |")
	assert.Contains(t, mdOut, "| service.tagWins | int | 443 | @type takes precedence over @notationType. |")
	assert.Contains(t, mdOut, "| service.legacyPort | int | `nil` | Legacy NodePort number. |")
	assert.NotContains(t, mdOut, "@type --")

	htmlOut := html.String()
	assert.Contains(t, htmlOut, "<td>service.nodePort</td>")
	assert.Contains(t, htmlOut, "<td>int</td>")
	assert.Contains(t, htmlOut, "<td>Fixed NodePort number.</td>")
	assert.Contains(t, htmlOut, "<td>int/port</td>")
	assert.Contains(t, htmlOut, "<pre lang=\"json\">\n80\n</pre>")
	assert.Contains(t, htmlOut, "<pre lang=\"yaml\">\n443\n</pre>")
	assert.NotContains(t, htmlOut, "<pre lang=\"int/port\">")
	assert.NotContains(t, htmlOut, "@type --")
}

func TestNullDefaultHTML(t *testing.T) {
	root := t.TempDir()
	info := helm.ChartDocumentationInfo{ChartDirectory: root}
	tpl, err := newChartDocumentationTemplate(info, root, nil, "flat-square")
	require.NoError(t, err)

	for _, nullDefault := range []string{"nil", "null"} {
		t.Run(nullDefault, func(t *testing.T) {
			viper.Set("null-default", nullDefault)
			t.Cleanup(viper.Reset)
			rows, err := getSortedValuesTableRows(parseYamlValues("port: null"), nil)
			require.NoError(t, err)

			var out strings.Builder
			require.NoError(t, tpl.ExecuteTemplate(&out, "chart.valuesTableHtml", chartTemplateData{Values: rows}))
			assert.Contains(t, out.String(), "<pre lang=\"json\">\nnull\n</pre>")
		})
	}
}
