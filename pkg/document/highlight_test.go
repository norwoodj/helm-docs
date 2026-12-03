package document

import (
	"html"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/norwoodj/helm-docs/pkg/helm"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHighlightExample(t *testing.T) {
	viper.Set("values-file", "values.yaml")
	t.Cleanup(viper.Reset)

	root, err := filepath.Abs("../../example-charts")
	require.NoError(t, err)
	info, err := helm.ParseChartInformation(filepath.Join(root, "highlighted-values"), helm.ChartValuesDocumentationParsingConfig{})
	require.NoError(t, err)
	tpl, err := newChartDocumentationTemplate(info, root, []string{"README.md.gotmpl"}, "flat-square")
	require.NoError(t, err)
	data, err := getChartTemplateData(info, "", nil, true, false)
	require.NoError(t, err)

	var out strings.Builder
	require.NoError(t, tpl.Execute(&out, data))

	defaults := make(map[string]string)
	rows := regexp.MustCompile(`(?s)<td>(\w+)</td>\s*<td>\w+</td>\s*<td>(<pre .*?</pre>)\s*</td>`).FindAllStringSubmatch(out.String(), -1)
	for _, row := range rows {
		assert.Contains(t, row[2], `<span style="`)
		text := regexp.MustCompile(`<[^>]+>`).ReplaceAllString(row[2], "")
		defaults[row[1]] = strings.TrimSpace(html.UnescapeString(text))
	}
	assert.Equal(t, map[string]string{
		"controller": "replicas: 2",
		"query":      "SELECT * FROM `order`",
		"message":    "\"use `order` table\"",
		"name":       "`name` or `fullname`",
		"fullname":   "`name` or `release`",
		"namespace":  "`\"default\"`",
		"filter":     "nil",
	}, defaults)
	for _, tag := range []string{"<!DOCTYPE", "<html", "<head", "<body", "<style"} {
		assert.NotContains(t, strings.ToLower(out.String()), strings.ToLower(tag))
	}
}
