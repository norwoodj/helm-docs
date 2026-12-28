package helm_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/norwoodj/helm-docs/pkg/helm"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
	"go.yaml.in/yaml/v3"
)

type ChartParsingTestSuite struct {
	suite.Suite
}

func (*ChartParsingTestSuite) SetupTest() {
	viper.Set("values-file", "values.yaml")
}

func TestChartParsingTestSuite(t *testing.T) {
	suite.Run(t, new(ChartParsingTestSuite))
}

func (suite *ChartParsingTestSuite) TestNotFullyDocumentedChartStrictModeOff() {
	chartPath := filepath.Join("test-fixtures", "full-template")
	_, err := helm.ParseChartInformation(chartPath, helm.ChartValuesDocumentationParsingConfig{
		StrictMode: false,
	})
	suite.NoError(err)
}

func (suite *ChartParsingTestSuite) TestNotFullyDocumentedChartStrictModeOn() {
	chartPath := filepath.Join("test-fixtures", "full-template")
	_, err := helm.ParseChartInformation(chartPath, helm.ChartValuesDocumentationParsingConfig{
		StrictMode: true,
	})
	expectedError := `values without documentation: 
controller
controller.name
controller.image
controller.image.repository
controller.image.tag
controller.extraVolumes
controller.extraVolumes.[0].name
controller.extraVolumes.[0].configMap
controller.extraVolumes.[0].configMap.name
controller.publishService
controller.service
controller.service.annotations
controller.service.annotations.external-dns.alpha.kubernetes.io/hostname
controller.service.type`
	suite.EqualError(err, expectedError)
}

func (suite *ChartParsingTestSuite) TestNotFullyDocumentedChartStrictModeOnIgnores() {
	chartPath := filepath.Join("test-fixtures", "full-template")
	_, err := helm.ParseChartInformation(chartPath, helm.ChartValuesDocumentationParsingConfig{
		StrictMode: true,
		AllowedMissingValuePaths: []string{
			"controller",
			"controller.image",
			"controller.name",
			"controller.image.repository",
			"controller.image.tag",
			"controller.extraVolumes",
			"controller.extraVolumes.[0].name",
			"controller.extraVolumes.[0].configMap",
			"controller.extraVolumes.[0].configMap.name",
			"controller.publishService",
			"controller.service",
			"controller.service.annotations",
			"controller.service.annotations.external-dns.alpha.kubernetes.io/hostname",
			"controller.service.type",
		},
	})
	suite.NoError(err)
}

func (suite *ChartParsingTestSuite) TestNotFullyDocumentedChartStrictModeOnIgnoresRegexp() {
	chartPath := filepath.Join("test-fixtures", "full-template")
	_, err := helm.ParseChartInformation(chartPath, helm.ChartValuesDocumentationParsingConfig{
		StrictMode: true,
		AllowedMissingValueRegexps: []*regexp.Regexp{
			regexp.MustCompile("controller.*"),
		},
	})
	suite.NoError(err)
}

func (suite *ChartParsingTestSuite) TestFullyDocumentedChartStrictModeOn() {
	chartPath := filepath.Join("test-fixtures", "fully-documented")
	_, err := helm.ParseChartInformation(chartPath, helm.ChartValuesDocumentationParsingConfig{
		StrictMode: true,
	})
	suite.NoError(err)
}

func (suite *ChartParsingTestSuite) TestStrictModeChecksEachKeyForDocumentation() {
	dir := suite.writeChart("apiVersion: v2\nname: strict\nversion: 0.1.0\n", `
# -- Server settings
server:
  # -- (int) Listening port
  # @default -- 8080
  port: 8080
  # server.host -- Bind address
  host: localhost
  # @extra -- Examples
  # -- This belongs to the extra section
  enabled: true
client:
  # -- Request timeout
  timeout: 10
  # -- (string)
  token: ""
`)
	_, err := helm.ParseChartInformation(dir, helm.ChartValuesDocumentationParsingConfig{StrictMode: true})
	suite.EqualError(err, "values without documentation: \nserver.enabled\nclient\nclient.token")
}

func (suite *ChartParsingTestSuite) TestExtraSectionsWithDescriptionAndDefault() {
	chartPath := filepath.Join("test-fixtures", "extra-sections")
	info, err := helm.ParseChartInformation(chartPath, helm.ChartValuesDocumentationParsingConfig{})
	suite.Require().NoError(err)

	pvc, ok := info.ChartValuesDescriptions["controller.persistentVolumeClaims"]
	suite.Require().True(ok)
	suite.Equal("List of persistent volume claims to create. For very long comments, break them into multiple lines.", pvc.Description)
	suite.Equal("the chart will construct this list internally unless specified", pvc.Default)

	replicas, ok := info.ChartValuesDescriptions["controller.replicas"]
	suite.Require().True(ok)
	suite.Equal("Number of replicas.", replicas.Description)

	suite.Equal(map[string]string{
		"Volume Claim Template": "The volume claim template is used to create a `PersistentVolumeClaim`.\n\n```\n( N_enclaves * 200 ) + ( N_keys * 200 ) = total number of bytes\n```",
		"First Extra":           "First line.",
		"Second Extra":          "Second line.",
	}, info.Extras)
}

func (suite *ChartParsingTestSuite) TestExtraInsideBlockScalarIsNotASection() {
	dir := suite.writeChart("apiVersion: v2\nname: block\nversion: 0.1.0\n", `
# config.script -- Startup script
script: |
  # @extra -- Example
  echo hello
config:
  hook: >
    # @extra -- Folded
    echo folded
# config.enabled -- Turn it on
enabled: true
# @extra -- After
# Kept.
`)
	info, err := helm.ParseChartInformation(dir, helm.ChartValuesDocumentationParsingConfig{})
	suite.Require().NoError(err)

	script, ok := info.ChartValuesDescriptions["config.script"]
	suite.Require().True(ok)
	suite.Equal("Startup script", script.Description)
	enabled, ok := info.ChartValuesDescriptions["config.enabled"]
	suite.Require().True(ok)
	suite.Equal("Turn it on", enabled.Description)
	suite.Equal(map[string]string{"After": "Kept."}, info.Extras)
}

func (suite *ChartParsingTestSuite) TestExtraAfterEmptyBlockScalarStillParses() {
	dir := suite.writeChart("apiVersion: v2\nname: empty-block\nversion: 0.1.0\n", `
global:
  existingSecret: |
  # global.sharedSecretName -- Name of the shared secret
  sharedSecretName: django-shared-secret
# @extra -- Real
# Outside the empty block.
`)
	info, err := helm.ParseChartInformation(dir, helm.ChartValuesDocumentationParsingConfig{})
	suite.Require().NoError(err)

	shared, ok := info.ChartValuesDescriptions["global.sharedSecretName"]
	suite.Require().True(ok)
	suite.Equal("Name of the shared secret", shared.Description)
	suite.Equal(map[string]string{"Real": "Outside the empty block."}, info.Extras)
}

func (suite *ChartParsingTestSuite) TestExplicitBlockScalarIndentLeavesRealComment() {
	dir := suite.writeChart("apiVersion: v2\nname: explicit\nversion: 0.1.0\n", `
script: |2
  # @extra -- Inside
  echo
 # @extra -- Real
 # body
next: 1
`)
	info, err := helm.ParseChartInformation(dir, helm.ChartValuesDocumentationParsingConfig{})
	suite.Require().NoError(err)
	suite.Equal(map[string]string{"Real": "body"}, info.Extras)
}

func (suite *ChartParsingTestSuite) TestDuplicateExtraTitleErrors() {
	dir := suite.writeChart("apiVersion: v2\nname: duplicate\nversion: 0.1.0\n", `
# @extra -- Shared
# first body
enabled: true
# @extra -- Shared
# second body
other: true
`)
	_, err := helm.ParseChartInformation(dir, helm.ChartValuesDocumentationParsingConfig{})
	suite.Require().Error(err)
	suite.Contains(err.Error(), `duplicate @extra title "Shared"`)
	suite.Contains(err.Error(), "values.yaml:5:")
}

func (suite *ChartParsingTestSuite) TestCommentsAfterVeryLongLineAreParsed() {
	dir := suite.writeChart("apiVersion: v2\nname: longline\nversion: 0.1.0\n", `
# a -- first
a: 1
# blob -- Embedded data
# @default -- omitted
blob: `+strings.Repeat("x", 200*1024)+`
# b -- second
b: 2
`)
	info, err := helm.ParseChartInformation(dir, helm.ChartValuesDocumentationParsingConfig{})
	suite.Require().NoError(err)
	suite.Equal("first", info.ChartValuesDescriptions["a"].Description)
	suite.Equal("Embedded data", info.ChartValuesDescriptions["blob"].Description)
	suite.Equal("omitted", info.ChartValuesDescriptions["blob"].Default)
	suite.Equal("second", info.ChartValuesDescriptions["b"].Description)
}

func (suite *ChartParsingTestSuite) writeChart(chartYAML, valuesYAML string) string {
	suite.T().Helper()
	dir := suite.T().TempDir()
	suite.Require().NoError(os.WriteFile(filepath.Join(dir, "Chart.yaml"), []byte(chartYAML), 0o644))
	suite.Require().NoError(os.WriteFile(filepath.Join(dir, "values.yaml"), []byte(valuesYAML), 0o644))
	return dir
}

func TestCheckDocumentationChecksInlineMergedKeys(t *testing.T) {
	const base = "# -- base\nbase: &base\n  # -- port\n  port: 80\n# -- use\nuse:\n"
	for name, test := range map[string]struct {
		values  string
		missing string
	}{
		"alias":                      {base + "  <<: *base\n", ""},
		"alias, checked once":        {"# -- base\nbase: &base\n  port: 80\n# -- use\nuse:\n  <<: *base\n", "base.port"},
		"inline":                     {base + "  <<: {port: 80}\n", "use.port"},
		"inline in a list":           {base + "  <<: [*base, {replicas: 2}]\n", "use.replicas"},
		"alias of an overridden key": {"# -- api\napi:\n  <<: &defaults {port: 80}\n  # -- port\n  port: 81\n# -- worker\nworker:\n  <<: *defaults\n", "worker.port"},
		"inline, then documented":    {base + "  <<: {port: 80}\n  # -- own port\n  port: 81\n", ""},
	} {
		t.Run(name, func(t *testing.T) {
			var values yaml.Node
			assert.NoError(t, yaml.Unmarshal([]byte(test.values), &values))
			err := helm.CheckDocumentation(&values, nil, helm.ChartValuesDocumentationParsingConfig{StrictMode: true})
			if test.missing == "" {
				assert.NoError(t, err)
				return
			}
			assert.EqualError(t, err, "values without documentation: \n"+test.missing)
		})
	}
}

func TestStrictModeChecksMergedKeysOnce(t *testing.T) {
	info, err := helm.ParseArchivedChart("merge", map[string][]byte{
		filepath.Join("merge", "Chart.yaml"): []byte("apiVersion: v2\nname: merge\nversion: 0.1.0\n"),
		filepath.Join("merge", "values.yaml"): []byte(`
# @ignore
ports: &ports {port: 80}
# @ignore
limits: &limits {cpu: 1}
# @ignore
defaults: &defaults
  # -- Server settings
  server: {<<: *ports}
  limits: *limits
# -- API settings
api:
  <<: [*defaults, *ports]
# -- Worker settings
worker:
  <<: *defaults
`),
	})
	assert.NoError(t, err)
	err = helm.CheckDocumentation(info.ChartValues, nil, helm.ChartValuesDocumentationParsingConfig{StrictMode: true})
	assert.EqualError(t, err, "values without documentation: \napi.server.port\napi.limits\napi.limits.cpu")
}
