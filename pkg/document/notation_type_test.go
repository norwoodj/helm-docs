package document

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/norwoodj/helm-docs/pkg/helm"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
)

func TestNotationTypeFormatsScalarAndStructuredDefaults(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "Chart.yaml"), []byte("apiVersion: v2\nname: notation\nversion: 1.0.0\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "values.yaml"), []byte(`# -- (int) Count
# @notationType -- yaml
count: 33

# -- (float) Whole float
# @notationType -- yaml
wholeFloat: 1.0 # inline comment should not leak

# -- Fractional float
# @notationType -- yaml
ratio: 1.5

# -- (float) Infinite float
# @notationType -- yaml
limit: .inf

# -- Custom notation float
# @notationType -- custom
customFloat: 2.5

# -- (bool) Enabled
# @notationType -- yaml
enabled: true

# -- (object) Config
# @notationType -- yaml
config:
  key: value
`), 0o600))
	viper.Set("values-file", "values.yaml")
	t.Cleanup(viper.Reset)

	info, err := helm.ParseChartInformation(dir, helm.ChartValuesDocumentationParsingConfig{})
	require.NoError(t, err)

	rows, err := getUnsortedValueRows(info.ChartValues, info.ChartValuesDescriptions, false)
	require.NoError(t, err)
	require.Len(t, rows, 7)

	require.Equal(t, "int", rows[0].Type)
	require.Equal(t, "33", rows[0].Default)

	require.Equal(t, "float", rows[1].Type)
	require.Equal(t, "1.0", rows[1].Default)

	require.Equal(t, "yaml", rows[2].Type)
	require.Equal(t, "1.5", rows[2].Default)

	require.Equal(t, "float", rows[3].Type)
	require.Equal(t, ".inf", rows[3].Default)

	require.Equal(t, "custom", rows[4].Type)
	require.Equal(t, "2.5", rows[4].Default)

	require.Equal(t, "bool", rows[5].Type)
	require.Equal(t, "true", rows[5].Default)

	require.Equal(t, "object", rows[6].Type)
	require.Equal(t, "key: value\n", rows[6].Default)
}
