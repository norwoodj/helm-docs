package helm_test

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

func captureWarnings(t *testing.T) *bytes.Buffer {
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

func TestParseCommentStopsAtExtra(t *testing.T) {
	key, c := helm.ParseComment([]string{
		"# -- List of persistent volume claims to create.",
		"# For very long comments, break them into multiple lines.",
		"# @default -- the chart will construct this list internally unless specified",
		"# @extra -- Volume Claim Template",
		"# The volume claim template is used to create a `PersistentVolumeClaim`.",
	})
	assert.Equal(t, "", key)
	assert.Equal(t, "List of persistent volume claims to create. For very long comments, break them into multiple lines.", c.Description)
	assert.Equal(t, "the chart will construct this list internally unless specified", c.Default)
}

func TestParseCommentSkipsDoubleHashNotes(t *testing.T) {
	_, c := helm.ParseComment([]string{
		"# -- Notification context.",
		"## Set per environment.",
		"# ## Examples",
		"##   region: east",
	})
	assert.Equal(t, "Notification context. ## Examples", c.Description)
}

func TestParseCommentSkipsSchemaAnnotations(t *testing.T) {
	for _, firstLine := range []string{"# -- Port.", "# service.port -- Port."} {
		_, c := helm.ParseComment([]string{
			firstLine,
			"  #  @schema\ttype: integer",
			"# @schema",
			"# See @schema for details.",
			"# @schemaVersion is separate.",
			"# @schema: literal text.",
			"# @default -- 80",
			"# @raw",
			"# @schema -- literal",
		})
		assert.Equal(t, "Port. See @schema for details. @schemaVersion is separate. @schema: literal text.\n@schema -- literal", c.Description)
		assert.Equal(t, "80", c.Default)
	}
}

func TestParseCommentEmpty(t *testing.T) {
	key, c := helm.ParseComment(nil)
	assert.Equal(t, "", key)
	assert.Equal(t, helm.ChartValueDescription{}, c)
}

func TestParseCommentPreservesFlagsAndQuotedPaths(t *testing.T) {
	t.Run("new-style comment with inline flags", func(t *testing.T) {
		key, c := helm.ParseComment([]string{
			"# -- Pass --debug and --verbose to the server.",
		})
		assert.Equal(t, "", key)
		assert.Equal(t, "Pass --debug and --verbose to the server.", c.Description)
	})

	t.Run("legacy named comment with inline flags", func(t *testing.T) {
		key, c := helm.ParseComment([]string{
			"# extraArgs -- Pass --debug and --verbose to the server.",
		})
		assert.Equal(t, "extraArgs", key)
		assert.Equal(t, "Pass --debug and --verbose to the server.", c.Description)
	})

	t.Run("quoted legacy key containing delimiter", func(t *testing.T) {
		key, c := helm.ParseComment([]string{
			`# "foo -- bar" -- Pass --debug to the server.`,
		})
		assert.Equal(t, `"foo -- bar"`, key)
		assert.Equal(t, "Pass --debug to the server.", c.Description)
	})

	t.Run("nested quoted legacy key containing delimiter", func(t *testing.T) {
		key, c := helm.ParseComment([]string{
			`# service.annotations."foo -- bar" -- Pass --debug to the server.`,
		})
		assert.Equal(t, `service.annotations."foo -- bar"`, key)
		assert.Equal(t, "Pass --debug to the server.", c.Description)
	})

	t.Run("quoted legacy key with escaped quote and delimiter", func(t *testing.T) {
		key, c := helm.ParseComment([]string{
			`# a."b \" -- c" -- Pass --debug to the server.`,
		})
		assert.Equal(t, `a."b \" -- c"`, key)
		assert.Equal(t, "Pass --debug to the server.", c.Description)
	})
}

func TestParseCommentFlexibleTagSpacing(t *testing.T) {
	buf := captureWarnings(t)
	key, c := helm.ParseComment([]string{
		"# -- Storage class name.",
		"#  @default   --   cluster default",
		"#  @section   --   Persistence",
		"#  @notationType   --   tpl",
		"#  @extra   --   Storage",
		"# Additional details.",
	})
	assert.Equal(t, "", key)
	assert.Equal(t, "Storage class name.", c.Description)
	assert.Equal(t, "cluster default", c.Default)
	assert.Equal(t, "Persistence", c.Section)
	assert.Equal(t, "tpl", c.NotationType)
	assert.Empty(t, buf.String())
}

func TestParseCommentWarningsAndRawBoundaries(t *testing.T) {
	t.Run("repeated prefix warns and keeps last group", func(t *testing.T) {
		buf := captureWarnings(t)
		key, c := helm.ParseComment([]string{
			"# -- First line.",
			"# -- Second line.",
		})
		assert.Equal(t, "", key)
		assert.Equal(t, "Second line.", c.Description)
		assert.Contains(t, buf.String(), "Multiple '# --' lines")
	})

	t.Run("plain comment before single prefix does not warn", func(t *testing.T) {
		buf := captureWarnings(t)
		key, c := helm.ParseComment([]string{
			"# Section header",
			"# -- Actual description.",
		})
		assert.Equal(t, "", key)
		assert.Equal(t, "Actual description.", c.Description)
		assert.Empty(t, buf.String())
	})

	t.Run("malformed value tags warn", func(t *testing.T) {
		buf := captureWarnings(t)
		_, _ = helm.ParseComment([]string{
			"# -- Image tag.",
			"# @default: appVersion",
			"# @section Networking",
			"# @notationType --   ",
		})
		out := buf.String()
		assert.Contains(t, out, "Malformed @default annotation")
		assert.Contains(t, out, "Malformed @section annotation")
		assert.Contains(t, out, "Malformed @notationType annotation")
	})

	t.Run("default without a separator before the value warns", func(t *testing.T) {
		buf := captureWarnings(t)
		_, c := helm.ParseComment([]string{"# -- Image tag.", "# @default --foo"})
		assert.Contains(t, buf.String(), "Malformed @default annotation")
		assert.Equal(t, "", c.Default)
		assert.False(t, c.HasDefault)
		assert.Equal(t, "Image tag. @default --foo", c.Description)
	})

	t.Run("raw block preserves literal # -- and skips malformed tag warnings", func(t *testing.T) {
		buf := captureWarnings(t)
		key, c := helm.ParseComment([]string{
			"# -- Raw example.",
			"# @raw",
			"# -- literal example",
			"# @default: literal text inside raw block",
		})
		assert.Equal(t, "", key)
		assert.Equal(t, "Raw example.\n-- literal example\n@default: literal text inside raw block", c.Description)
		assert.Empty(t, buf.String())
	})

	t.Run("indented legacy raw block preserves literal # --", func(t *testing.T) {
		buf := captureWarnings(t)
		key, c := helm.ParseComment([]string{
			"  # parent.child -- First line.",
			"  ## Only in values.yaml.",
			"  # @raw",
			"  ## literal comment",
			"  # -- literal example",
		})
		assert.Equal(t, "parent.child", key)
		assert.Equal(t, "First line.\n# literal comment\n-- literal example", c.Description)
		assert.Empty(t, buf.String())
	})
}

func TestParseChartInformationExtraSpacingAndWarnings(t *testing.T) {
	buf := captureWarnings(t)
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "Chart.yaml"), []byte("apiVersion: v2\nname: demo\nversion: 0.1.0\n"), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "values.yaml"), []byte(`# -- Extra CLI flags such as --debug.
#  @default   --   []
#  @section   --   Runtime
#  @extra   --   Runtime Notes
# Line inside extra section.
# @schema inside extra section.
# @extra not a header inside body
extraArgs: []

# -- Example with raw body.
# @raw
# -- literal line inside raw
# @extra MissingDashesInRaw
rawExample: ""

# @extra MissingDashes

# -- Tag override.
# @default -- appVersion
tag: ""

parent:
  # @schema -- type: string
  # parent.child -- First line.
  # @raw
  # -- literal example
  child: value
`), 0600))

	viper.Set("values-file", "values.yaml")
	t.Cleanup(viper.Reset)

	info, err := helm.ParseChartInformation(dir, helm.ChartValuesDocumentationParsingConfig{})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{
		"Runtime Notes": "Line inside extra section.\n@schema inside extra section.\n@extra not a header inside body",
	}, info.Extras)
	assert.NotContains(t, info.ChartValuesDescriptions, "@default")
	assert.Equal(t, "First line.\n-- literal example", info.ChartValuesDescriptions["parent.child"].Description)
	assert.Contains(t, buf.String(), "Malformed @extra annotation")
	assert.NotContains(t, buf.String(), "MissingDashesInRaw")
	assert.Equal(t, 1, strings.Count(buf.String(), "Malformed @extra annotation"))
}

func TestParseCommentEmptyDefault(t *testing.T) {
	buf := captureWarnings(t)
	for _, line := range []string{"# @default --", "# @default -- ", "#  @default   --"} {
		_, c := helm.ParseComment([]string{"# -- Some object.", line})
		assert.Equal(t, "Some object.", c.Description, "line %q", line)
		assert.Equal(t, "", c.Default, "line %q", line)
		assert.True(t, c.HasDefault, "line %q", line)
	}

	_, c := helm.ParseComment([]string{"# -- Some object.", "# @default -- previous", "# @default --"})
	assert.Equal(t, "", c.Default)
	assert.True(t, c.HasDefault)
	assert.Empty(t, buf.String())
}

func TestParseCommentStrictSkipChildren(t *testing.T) {
	t.Run("inline description with tag and other metadata", func(t *testing.T) {
		buf := captureWarnings(t)
		key, c := helm.ParseComment([]string{
			"# -- Container liveness probe.",
			"  #  @strict-skip-children  ",
			"# @type -- object",
			"# @default -- {}",
			"# @section -- Probes",
		})
		assert.Equal(t, "", key)
		assert.Equal(t, "Container liveness probe.", c.Description)
		assert.Equal(t, "object", c.ValueType)
		assert.Equal(t, "{}", c.Default)
		assert.Equal(t, "Probes", c.Section)
		assert.True(t, c.StrictSkipChildren)
		assert.Empty(t, buf.String())
	})

	t.Run("legacy named description with tag", func(t *testing.T) {
		buf := captureWarnings(t)
		key, c := helm.ParseComment([]string{
			"# livenessProbe -- Container liveness probe.",
			"# @strict-skip-children",
		})
		assert.Equal(t, "livenessProbe", key)
		assert.Equal(t, "Container liveness probe.", c.Description)
		assert.True(t, c.StrictSkipChildren)
		assert.Empty(t, buf.String())
	})

	t.Run("malformed tag warns and does not enable skipping", func(t *testing.T) {
		buf := captureWarnings(t)
		_, c := helm.ParseComment([]string{
			"# -- Container liveness probe.",
			"# @strict-skip-children -- true",
		})
		assert.False(t, c.StrictSkipChildren)
		assert.Contains(t, buf.String(), "Malformed @strict-skip-children annotation")
	})

	t.Run("raw block parses valid tag and keeps malformed text without warning", func(t *testing.T) {
		buf := captureWarnings(t)
		_, c := helm.ParseComment([]string{
			"# -- Raw example.",
			"# @raw",
			"# @strict-skip-children -- literal text",
			"# @strict-skip-children",
		})
		assert.True(t, c.StrictSkipChildren)
		assert.Equal(t, "Raw example.\n@strict-skip-children -- literal text", c.Description)
		assert.Empty(t, buf.String())
	})

	t.Run("chart parsing ignores standalone tag line and preserves custom key prefix", func(t *testing.T) {
		buf := captureWarnings(t)
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "Chart.yaml"), []byte("apiVersion: v2\nname: demo\nversion: 0.1.0\n"), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "values.yaml"), []byte(`# -- Probe.
# @strict-skip-children -- true
probe: {path: /healthz}
# @strict-skip-children-custom -- Custom key.
"@strict-skip-children-custom": true
`), 0o600))
		viper.Set("values-file", "values.yaml")
		t.Cleanup(viper.Reset)

		info, err := helm.ParseChartInformation(dir, helm.ChartValuesDocumentationParsingConfig{})
		require.NoError(t, err)
		assert.NotContains(t, info.ChartValuesDescriptions, "@strict-skip-children")
		assert.Equal(t, "Custom key.", info.ChartValuesDescriptions["@strict-skip-children-custom"].Description)
		assert.Empty(t, buf.String())
	})
}

func TestParseCommentTypeTag(t *testing.T) {
	t.Run("standalone @type after inline description", func(t *testing.T) {
		buf := captureWarnings(t)
		key, c := helm.ParseComment([]string{
			"# -- Fixed NodePort number.",
			"  #  @type   --   int  ",
			"# @default -- 30080",
			"# @section -- Service",
		})
		assert.Equal(t, "", key)
		assert.Equal(t, "Fixed NodePort number.", c.Description)
		assert.Equal(t, "int", c.ValueType)
		assert.Equal(t, "", c.NotationType)
		assert.Equal(t, "30080", c.Default)
		assert.Equal(t, "Service", c.Section)
		assert.Empty(t, buf.String())
	})

	t.Run("standalone @type in legacy named comment", func(t *testing.T) {
		buf := captureWarnings(t)
		key, c := helm.ParseComment([]string{
			"# service.nodePort -- Fixed NodePort number.",
			"# @type -- int",
		})
		assert.Equal(t, "service.nodePort", key)
		assert.Equal(t, "Fixed NodePort number.", c.Description)
		assert.Equal(t, "int", c.ValueType)
		assert.Empty(t, buf.String())
	})

	t.Run("inline (type) takes precedence over @type", func(t *testing.T) {
		buf := captureWarnings(t)
		_, c := helm.ParseComment([]string{
			"# -- (string) Fixed NodePort number.",
			"# @type -- int",
			"# @notationType -- yaml",
		})
		assert.Equal(t, "Fixed NodePort number.", c.Description)
		assert.Equal(t, "string", c.ValueType)
		assert.Equal(t, "yaml", c.NotationType)
		assert.Empty(t, buf.String())
	})

	t.Run("later @type overwrites earlier @type when no inline type", func(t *testing.T) {
		buf := captureWarnings(t)
		_, c := helm.ParseComment([]string{
			"# -- Custom field.",
			"# @type -- string",
			"# @type -- list/csv",
		})
		assert.Equal(t, "Custom field.", c.Description)
		assert.Equal(t, "list/csv", c.ValueType)
		assert.Empty(t, buf.String())
	})

	t.Run("malformed @type warns and does not set ValueType", func(t *testing.T) {
		for _, line := range []string{"# @type --", "# @type --   ", "# @type int", "# @type"} {
			buf := captureWarnings(t)
			_, c := helm.ParseComment([]string{
				"# -- Fixed NodePort number.",
				line,
			})
			assert.Equal(t, "", c.ValueType, "line %q", line)
			assert.Contains(t, buf.String(), "Malformed @type annotation", "line %q", line)
		}
	})

	t.Run("raw block parses valid @type and ignores malformed @type warning", func(t *testing.T) {
		buf := captureWarnings(t)
		_, c := helm.ParseComment([]string{
			"# -- Raw example.",
			"# @raw",
			"# @type int",
			"# @type -- string/custom",
		})
		assert.Equal(t, "string/custom", c.ValueType)
		assert.Equal(t, "Raw example.\n@type int", c.Description)
		assert.Empty(t, buf.String())
	})

	t.Run("chart parsing does not treat @type as legacy key", func(t *testing.T) {
		buf := captureWarnings(t)
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "Chart.yaml"), []byte("apiVersion: v2\nname: demo\nversion: 0.1.0\n"), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "values.yaml"), []byte(`service:
  # -- Fixed NodePort number.
  # @type -- int
  nodePort: null

  # -- Malformed type tag test.
  # @type --
  otherPort: null

  # service.legacyPort -- Legacy port description.
  # @type -- int
  legacyPort: null
`), 0o600))
		viper.Set("values-file", "values.yaml")
		t.Cleanup(viper.Reset)

		info, err := helm.ParseChartInformation(dir, helm.ChartValuesDocumentationParsingConfig{})
		require.NoError(t, err)
		assert.NotContains(t, info.ChartValuesDescriptions, "@type")
		assert.Equal(t, "int", info.ChartValuesDescriptions["service.legacyPort"].ValueType)
		assert.Equal(t, "Legacy port description.", info.ChartValuesDescriptions["service.legacyPort"].Description)
		assert.Empty(t, buf.String())
	})
}
