package document

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/norwoodj/helm-docs/pkg/helm"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStandaloneTypeAcrossCommentBlocks(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)

	for _, tc := range []struct {
		name, legacy, local, value, wantType, wantDefault, wantNotation string
		generated                                                       bool
	}{
		{
			"reviewer_null",
			"# port -- Service port.\n# @type -- string",
			"# -- (int) Port number.",
			"null", "int", "`nil`", "", true,
		},
		{
			"non_null",
			"# port -- Service port.\n# @type -- string",
			"# -- (int) Port number.",
			"80", "int", "`80`", "", true,
		},
		{
			"object",
			"# port -- Service port.\n# @type -- string",
			"# -- (object/custom) Port number.",
			"{enabled: true}", "object/custom", "`{\"enabled\":true}`", "", true,
		},
		{
			"list",
			"# port -- Service port.\n# @type -- string",
			"# -- (list/custom) Port number.",
			"[1, 2]", "list/custom", "`[1,2]`", "", true,
		},
		{
			"legacy_inline_wins",
			"# port -- (int) Service port.",
			"# -- Port number.\n# @type -- string",
			"null", "int", "`nil`", "", true,
		},
		{
			"both_inline_legacy_wins",
			"# port -- (string) Service port.",
			"# -- (int) Port number.",
			"null", "string", "`nil`", "", true,
		},
		{
			"both_tags_legacy_wins",
			"# port -- Service port.\n# @type -- string",
			"# -- Port number.\n# @type -- int",
			"null", "string", "`nil`", "", true,
		},
		{
			"local_tag_without_legacy_type",
			"# port -- Service port.",
			"# -- Port number.\n# @type -- int",
			"null", "int", "`nil`", "", true,
		},
		{
			"local_inline_with_notation",
			"# port -- Service port.\n# @type -- string",
			"# -- (int) Port number.\n# @notationType -- yaml",
			"80", "int", "80", "yaml", false,
		},
		{
			"legacy_tag_with_notation",
			"# port -- Service port.\n# @type -- int",
			"# -- Port number.\n# @notationType -- yaml",
			"80", "int", "80", "yaml", false,
		},
		{
			"notation_only",
			"# port -- Service port.",
			"# -- Port number.\n# @notationType -- yaml",
			"80", "yaml", "80", "yaml", false,
		},
		{
			"explicit_default",
			"# port -- Service port.\n# @type -- string\n# @default -- custom",
			"# -- (int) Port number.",
			"null", "int", "custom", "", false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()

			info, err := helm.ParseArchivedChart(root, map[string][]byte{
				filepath.Join(root, "Chart.yaml"): []byte("apiVersion: v2\nname: demo\nversion: 0.1.0\n"),
				filepath.Join(root, "values.yaml"): []byte(
					tc.legacy + "\n\n" + tc.local + "\nport: " + tc.value + "\n"),
			})
			require.NoError(t, err)

			rows, err := getSortedValuesTableRows(
				info.ChartValues.Content[0],
				info.ChartValuesDescriptions,
			)
			require.NoError(t, err)
			require.Len(t, rows, 1)

			row := rows[0]
			require.Equal(t, "port", row.Key)

			assert.Equal(t, tc.wantType, row.Type,
				"cross-block type precedence")
			assert.Equal(t, tc.wantDefault, row.Default)
			assert.Equal(t, tc.wantNotation, row.NotationType)
			assert.Equal(t, tc.generated, row.IsDefaultGenerated)
			assert.Equal(t, "Service port.", row.Description)
			assert.Equal(t, "Port number.", row.AutoDescription)

			tpl, err := newChartDocumentationTemplate(
				info, root, nil, "flat-square",
			)
			require.NoError(t, err)

			data := chartTemplateData{Values: rows}
			var md, html strings.Builder

			require.NoError(t,
				tpl.ExecuteTemplate(&md, "chart.valuesTableMd", data))
			require.NoError(t,
				tpl.ExecuteTemplate(&html, "chart.valuesTableHtml", data))

			assert.Contains(t, md.String(),
				"| port | "+tc.wantType+" | "+tc.wantDefault+" | Service port. |",
				"Markdown type precedence")

			assert.Contains(t, html.String(),
				"<td>port</td>\n\t\t\t<td>"+tc.wantType+"</td>",
				"HTML type precedence")

			assert.NotContains(t, md.String(), "@type --")
			assert.NotContains(t, html.String(), "@type --")
		})
	}
}
