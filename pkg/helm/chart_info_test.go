package helm_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/norwoodj/helm-docs/pkg/helm"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/suite"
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

func (suite *ChartParsingTestSuite) TestStrictSkipChildren() {
	const controller = "controller: {port: 80}"
	const ignored = `
# @ignore
private: {port: 80}
# @ignored
# -- Internal settings
internal: {name: test}
`
	suite.T().Cleanup(viper.Reset)
	for _, tc := range []struct {
		name           string
		values         string
		includeIgnored bool
		wantWarning    bool
		allowedPaths   []string
		allowedRegexps []*regexp.Regexp
		strict         string
		skip           string
	}{
		{
			name: "umbrella chart and explicit children",
			values: `
# -- Overrides for the database subchart
database:
  # -- Enable the database
  enabled: true
  # -- Connection settings
  connection:
    tls: {secret: cert}
  replicas: 2
`,
			strict: "database.connection.tls\ndatabase.connection.tls.secret\ndatabase.replicas",
		},
		{
			name: "malformed tag on a documented child warns once",
			values: `
# -- Database overrides
database:
  # database.port -- Database port
  # @default invalid
  port: 5432
`,
			wantWarning: true,
		},
		{
			name: "intermediate maps and siblings",
			values: `
controller:
  # -- Network settings
  service: {port: 80}
  # -- Image options
  image: {tag: latest}
worker:
  # -- Limits
  limits: {cpu: 1}
  name: job
`,
			strict: "controller\ncontroller.service.port\ncontroller.image.tag\nworker\nworker.limits.cpu\nworker.name",
			skip:   "controller\nworker\nworker.name",
		},
		{
			name: "empty containers and metadata without descriptions",
			values: `
emptyMap: {}
emptyList: []
# -- (object)
typed: {key: 1}
# @section -- Network
network: {port: 80}
# --
blank: {key: 1}
`,
			strict: "emptyMap\nemptyList\ntyped\ntyped.key\nnetwork\nnetwork.port\nblank\nblank.key",
			skip:   "emptyMap\nemptyList\ntyped\ntyped.key\nnetwork\nnetwork.port\nblank\nblank.key",
		},
		{
			name: "only nonempty legacy descriptions cover children",
			values: `
# parent --
parent: {key: 1}
# typed -- (object)
typed: {key: 2}
# other -- Other settings
other: {key: 3}
`,
			strict: "parent.key\ntyped.key\nother.key",
			skip:   "parent.key\ntyped.key",
		},
		{
			name:   "documented list",
			values: "# -- Host overrides\nhosts:\n  - host: one\n  - host: two\n",
			strict: "hosts.[0].host\nhosts.[1].host",
		},
		{
			name: "documented item",
			values: `
hosts:
  # -- Primary host
  - host: one
  - host: two
`,
			strict: "hosts\nhosts.[0].host\nhosts.[1].host",
			skip:   "hosts\nhosts.[1].host",
		},
		{
			name: "legacy item and empty item description",
			values: `
hosts:
  # hosts[0] -- Primary host
  - host: one
  # hosts[1] --
  - host: two
`,
			strict: "hosts\nhosts.[0].host\nhosts.[1].host",
			skip:   "hosts\nhosts.[1].host",
		},
		{
			name: "description belongs to first field",
			values: `
hosts:
  -
    # -- DNS name
    host: one
    port: 80
`,
			strict: "hosts\nhosts.[0].port",
			skip:   "hosts\nhosts.[0].port",
		},
		{
			name: "nested lists and legacy map paths",
			values: `
groups:
  - - name: a
      # groups[0][0].config -- Settings
      config: {id: 1}
    - name: b
      # groups.[0].[1].config -- Settings
      config: {id: 2}
`,
			strict: "groups\ngroups.[0].[0].name\ngroups.[0].[0].config\ngroups.[0].[0].config.id\ngroups.[0].[1].name\ngroups.[0].[1].config.id",
			skip:   "groups\ngroups.[0].[0].name\ngroups.[0].[1].name",
		},
		{
			name: "quoted legacy paths",
			values: `
annotations:
  # annotations."external-dns.alpha.kubernetes.io/hostname" -- DNS name
  "external-dns.alpha.kubernetes.io/hostname": example.org
  # annotations."with spaces" -- Options
  "with spaces": {key: 1}
  # annotations."a.b" --
  "a.b": {key: 2}
`,
			strict: "annotations\nannotations.external-dns.alpha.kubernetes.io/hostname\nannotations.with spaces\nannotations.with spaces.key\nannotations.a.b\nannotations.a.b.key",
			skip:   "annotations\nannotations.a.b\nannotations.a.b.key",
		},
		{
			name:           "exemptions use dot-joined list paths",
			values:         "hosts: [{host: one}, {host: two}, {host: three}]",
			allowedPaths:   []string{"hosts.[0].host", "hosts[2].host"},
			allowedRegexps: []*regexp.Regexp{regexp.MustCompile(`^hosts\.\[1\]\.host$`)},
			strict:         "hosts\nhosts.[2].host",
			skip:           "hosts\nhosts.[2].host",
		},
		{
			name: "exact path exemption", values: controller,
			allowedPaths: []string{"controller"},
			strict:       "controller.port", skip: "controller.port",
		},
		{
			name: "anchored regexp", values: controller,
			allowedRegexps: []*regexp.Regexp{regexp.MustCompile("^controller$")},
			strict:         "controller.port", skip: "controller.port",
		},
		{
			name: "regexp matches descendants", values: controller,
			allowedRegexps: []*regexp.Regexp{regexp.MustCompile("controller")},
		},
		{name: "ignored values", values: ignored},
		{
			name: "include ignored values", values: ignored, includeIgnored: true,
			strict: "private\nprivate.port\ninternal.name", skip: "private\nprivate.port",
		},
		{
			name:   "alias is not expanded",
			values: "# -- Defaults\ndefaults: &base {key: 1}\ncopy: *base\n",
			strict: "defaults.key\ncopy", skip: "copy",
		},
	} {
		suite.Run(tc.name, func() {
			warnings := captureWarnings(suite.T())
			viper.Set("include-ignored-values", tc.includeIgnored)
			dir := suite.writeChart("apiVersion: v2\nname: strict\nversion: 0.1.0\n", tc.values)
			info, err := helm.ParseChartInformation(dir, helm.ChartValuesDocumentationParsingConfig{})
			suite.Require().NoError(err)
			for _, mode := range []struct {
				strict, skip bool
				missing      string
			}{
				{true, false, tc.strict},
				{false, true, ""},
				{true, true, tc.skip},
			} {
				err := helm.CheckDocumentation(info.ChartValues, info.ChartValuesDescriptions, helm.ChartValuesDocumentationParsingConfig{
					StrictMode:                     mode.strict,
					SkipChildrenOfDocumentedValues: mode.skip,
					AllowedMissingValuePaths:       tc.allowedPaths,
					AllowedMissingValueRegexps:     tc.allowedRegexps,
				})
				if mode.missing == "" {
					suite.NoError(err, "strict=%t skip=%t", mode.strict, mode.skip)
				} else {
					suite.EqualError(err, "values without documentation: \n"+mode.missing, "strict=%t skip=%t", mode.strict, mode.skip)
				}
			}
			if tc.wantWarning {
				suite.Equal(1, strings.Count(warnings.String(), "Malformed @default annotation"))
			}
		})
	}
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

func (suite *ChartParsingTestSuite) writeChart(chartYAML, valuesYAML string) string {
	suite.T().Helper()
	dir := suite.T().TempDir()
	suite.Require().NoError(os.WriteFile(filepath.Join(dir, "Chart.yaml"), []byte(chartYAML), 0o644))
	suite.Require().NoError(os.WriteFile(filepath.Join(dir, "values.yaml"), []byte(valuesYAML), 0o644))
	return dir
}
