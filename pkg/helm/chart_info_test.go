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

func (suite *ChartParsingTestSuite) TestSkipChildrenWithoutStrictMode() {
	dir := suite.writeChart("apiVersion: v2\nname: demo\nversion: 0.1.0\n", "service: {port: 80}\n")
	_, err := helm.ParseChartInformation(dir, helm.ChartValuesDocumentationParsingConfig{SkipChildrenOfDocumentedValues: true})
	suite.NoError(err)
}

func (suite *ChartParsingTestSuite) TestStrictSkipChildrenSharedValues() {
	addTag := func(commented string) string {
		first, rest, ok := strings.Cut(commented, "\n")
		if !ok {
			return commented
		}
		return first + "\n# @strict-skip-children\n" + rest
	}
	for _, tc := range []struct {
		name         string
		defaults     string
		api          string
		worker       string
		allowedPaths []string
		missing      string
	}{
		{
			name:         "list alias",
			defaults:     "# -- Defaults\ndefaults: &hosts [{port: 80}]\n",
			api:          "# api[0] -- API port settings\napi: *hosts\n",
			worker:       "worker: *hosts\n",
			allowedPaths: []string{"api", "worker"},
			missing:      "worker.[0].port",
		},
		{
			name:         "merged list",
			defaults:     "# -- Defaults\ndefaults: &base {ports: [{number: 80}]}\n",
			api:          "# api.ports[0] -- Public API port\napi: {<<: *base}\n",
			worker:       "worker: {<<: *base}\n",
			allowedPaths: []string{"api", "worker", "api.ports", "worker.ports"},
			missing:      "worker.ports.[0].number",
		},
		{
			name:         "merged map",
			defaults:     "# -- Defaults\ndefaults: &base {service: {port: 80}}\n",
			api:          "# api.service -- API settings\napi: {<<: *base}\n",
			worker:       "worker: {<<: *base}\n",
			allowedPaths: []string{"api", "worker", "worker.service"},
			missing:      "worker.service.port",
		},
	} {
		for _, mode := range []struct {
			name string
			flag bool
		}{
			{"flag", true},
			{"tag", false},
		} {
			defaults, api := tc.defaults, tc.api
			if !mode.flag {
				defaults, api = addTag(defaults), addTag(api)
			}
			for _, order := range []struct{ name, consumers string }{
				{"api first", api + tc.worker},
				{"worker first", tc.worker + api},
			} {
				suite.Run(tc.name+"/"+mode.name+"/"+order.name, func() {
					dir := suite.writeChart("apiVersion: v2\nname: demo\nversion: 0.1.0\n", defaults+order.consumers)
					_, err := helm.ParseChartInformation(dir, helm.ChartValuesDocumentationParsingConfig{
						StrictMode:                     true,
						SkipChildrenOfDocumentedValues: mode.flag,
						AllowedMissingValuePaths:       tc.allowedPaths,
					})
					suite.EqualError(err, "values without documentation: \n"+tc.missing)
				})
			}
		}
	}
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
			skip:   "groups\ngroups.[0].[0].name\ngroups.[0].[0].config\ngroups.[0].[0].config.id\ngroups.[0].[1].name",
		},
		{
			name: "render paths do not exempt leaf keys",
			values: `
service:
  annotations:
    # service.annotations."external-dns.alpha.kubernetes.io/hostname" -- DNS name
    "external-dns.alpha.kubernetes.io/hostname": example.org
extraVolumes:
  -
    # extraVolumes[0].name -- Volume name
    name: cache
`,
			strict: "service\nservice.annotations\nservice.annotations.external-dns.alpha.kubernetes.io/hostname\nextraVolumes\nextraVolumes.[0].name",
			skip:   "service\nservice.annotations\nservice.annotations.external-dns.alpha.kubernetes.io/hostname\nextraVolumes\nextraVolumes.[0].name",
		},
		{
			name: "quoted legacy map paths",
			values: `
annotations:
  # annotations."with spaces" -- Options
  "with spaces": {key: 1}
  # annotations."a.b" --
  "a.b": {key: 2}
`,
			strict: "annotations\nannotations.with spaces\nannotations.with spaces.key\nannotations.a.b\nannotations.a.b.key",
			skip:   "annotations\nannotations.with spaces\nannotations.with spaces.key\nannotations.a.b\nannotations.a.b.key",
		},
		{
			name: "inline descriptions cover maps with quoted keys",
			values: `
# -- Options
"with spaces": {key: 1}
# -- Settings
"a.b": {key: 2}
`,
			strict: "with spaces.key\na.b.key",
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
			name:   "recursive alias checks each key once",
			values: "config: &config {self: *config, port: 80}\n",
			strict: "config\nconfig.self\nconfig.port",
			skip:   "config\nconfig.self\nconfig.port",
		},
		{
			name:   "alias exposes fields skipped at the anchor",
			values: "# -- Defaults\ndefaults: &base {key: 1}\ncopy: *base\n",
			strict: "defaults.key\ncopy",
			skip:   "copy\ncopy.key",
		},
		{
			name: "merge exposes fields skipped at the anchor",
			values: `
# -- Defaults
defaults: &defaults {port: 80}
api:
  <<: *defaults
`,
			strict: "defaults.port\napi",
			skip:   "api\napi.port",
		},
		{
			name: "documented alias leaves fields for the next consumer",
			values: `
# -- Defaults
defaults: &defaults {port: 80}
# -- API settings
api: *defaults
worker: *defaults
`,
			strict: "defaults.port\nworker",
			skip:   "worker\nworker.port",
		},
		{
			name: "documented merge leaves fields for the next consumer",
			values: `
# -- Defaults
defaults: &defaults {port: 80}
# -- API settings
api:
  <<: *defaults
worker:
  <<: *defaults
`,
			strict: "defaults.port\nworker",
			skip:   "worker\nworker.port",
		},
		{
			name: "only the first alias in a list is documented",
			values: `
# -- Host defaults
defaults: &item {host: example.org, port: 80}
hosts:
  # -- Primary host
  - *item
  - *item
`,
			strict: "defaults.host\ndefaults.port\nhosts",
			skip:   "hosts\nhosts.[1].host\nhosts.[1].port",
		},
		{
			name: "field under an alias requires the strict path",
			values: `
# -- Host defaults
defaults: &item {tls: {enabled: true}}
hosts:
  # hosts[0].tls -- TLS options
  - *item
`,
			strict: "defaults.tls\ndefaults.tls.enabled\nhosts",
			skip:   "hosts\nhosts.[0].tls\nhosts.[0].tls.enabled",
		},
		{
			name: "named list item follows the alias render path",
			values: `
# -- Host defaults
defaults: &item {ports: [{number: 80}]}
hosts:
  # hosts[0].ports[0] -- Public port
  - *item
`,
			strict: "defaults.ports\ndefaults.ports.[0].number\nhosts",
			skip:   "hosts\nhosts.[0].ports",
		},
	} {
		suite.Run(tc.name, func() {
			warnings := captureWarnings(suite.T())
			viper.Set("include-ignored-values", tc.includeIgnored)
			dir := suite.writeChart("apiVersion: v2\nname: strict\nversion: 0.1.0\n", tc.values)
			info, err := helm.ParseChartInformation(dir, helm.ChartValuesDocumentationParsingConfig{})
			suite.Require().NoError(err)
			for _, mode := range []struct {
				skip    bool
				missing string
			}{
				{false, tc.strict},
				{true, tc.skip},
			} {
				err := helm.CheckDocumentation(info.ChartValues, info.ChartValuesDescriptions, helm.ChartValuesDocumentationParsingConfig{
					StrictMode:                     true,
					SkipChildrenOfDocumentedValues: mode.skip,
					AllowedMissingValuePaths:       tc.allowedPaths,
					AllowedMissingValueRegexps:     tc.allowedRegexps,
				})
				if mode.missing == "" {
					suite.NoError(err, "skip=%t", mode.skip)
				} else {
					suite.EqualError(err, "values without documentation: \n"+mode.missing, "skip=%t", mode.skip)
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

func (suite *ChartParsingTestSuite) TestStrictSkipChildrenTag() {
	suite.T().Cleanup(viper.Reset)
	for _, tc := range []struct {
		name           string
		values         string
		includeIgnored bool
		missing        string
	}{
		{
			name: "tagged map skips children while other documented maps stay strict",
			values: `
# -- Gateway settings.
gateway:
  # -- Enable the gateway.
  enabled: true
  undocumentedKey: foo

# -- Container liveness probe.
# @strict-skip-children
livenessProbe:
  httpGet:
    path: /healthz
    port: http
`,
			missing: "gateway.undocumentedKey",
		},
		{
			name: "tagged list skips children while untagged list stays strict",
			values: `
# -- Documented hosts list.
# @strict-skip-children
hosts:
  - host: one
    port: 80
  - host: two

# -- Other list without tag.
otherHosts:
  - host: three
`,
			missing: "otherHosts.[0].host",
		},
		{
			name: "tagged inline list item skips only that item",
			values: `
# -- Host entries.
hosts:
  # -- Primary host.
  # @strict-skip-children
  - host: one
    port: 80
  # -- Secondary host.
  - host: two
`,
			missing: "hosts.[1].host",
		},
		{
			name: "tagged legacy map and list item",
			values: `
# livenessProbe -- Container liveness probe.
# @strict-skip-children
livenessProbe:
  httpGet:
    path: /healthz

# -- Host entries.
hosts:
  # hosts[0] -- Primary host.
  # @strict-skip-children
  - host: one
  - host: two
`,
			missing: "hosts.[1].host",
		},
		{
			name: "tag requires nonempty description",
			values: `
# @strict-skip-children
bare:
  key: 1

# --
# @strict-skip-children
blank:
  key: 2

# -- (object)
# @strict-skip-children
typedOnly:
  key: 3

# legacyBlank --
# @strict-skip-children
legacyBlank:
  key: 4
`,
			missing: "bare\nbare.key\nblank\nblank.key\ntypedOnly\ntypedOnly.key\nlegacyBlank.key",
		},
		{
			name: "dotted key does not inherit legacy tag from nested key",
			values: `
# -- Gateway settings.
gateway:
  # gateway.probe -- Probe settings.
  # @strict-skip-children
  probe: {path: /ready}

# -- Independent settings.
"gateway.probe": {undocumentedKey: foo}
`,
			missing: "gateway.probe.undocumentedKey",
		},
		{
			name: "nested dotted key does not inherit legacy tag from ancestor or sibling",
			values: `
# gateway.probe.http -- HTTP probe settings.
# @strict-skip-children

# -- Gateway settings.
gateway:
  # -- Probe settings.
  probe:
    http: {path: /ready}
  # -- Independent settings.
  "probe.http": {undocumentedKey: foo}
`,
			missing: "gateway.probe.http.undocumentedKey",
		},
		{
			name: "dotted list parent does not inherit legacy tag from nested list",
			values: `
# -- Nested settings.
my:
  # -- Hosts.
  hosts:
    # my.hosts[0] -- Primary host.
    # @strict-skip-children
    - host: one

# -- Dotted hosts.
"my.hosts":
  # -- Public host.
  - host: two
`,
			missing: "my.hosts.[0].host",
		},
		{
			name: "ignored map key does not leak legacy tag to another key",
			values: `
# @ignore
# gateway.probe -- Ignored probe.
# @strict-skip-children
ignoredProbe: {path: /internal}

# -- Gateway settings.
gateway:
  # -- Probe settings.
  probe: {path: /ready}
`,
			missing: "gateway.probe.path",
		},
		{
			name: "ignored list item does not leak legacy tag to shifted item",
			values: `
# -- Hosts.
hosts:
  # @ignore
  # hosts[0] -- Internal host.
  # @strict-skip-children
  - host: internal
  # -- Public host.
  - host: public
`,
			missing: "hosts.[0].host",
		},
		{
			name: "ignored list item with tag before ignore does not leak to shifted item",
			values: `
# -- Hosts.
hosts:
  # hosts[0] -- Internal host.
  # @ignore
  # @strict-skip-children
  - host: internal
  # -- Public host.
  - host: public
`,
			missing: "hosts.[0].host",
		},
		{
			name: "ignored list item honors tag only on itself when include-ignored-values is enabled",
			values: `
# -- Hosts.
hosts:
  # @ignore
  # hosts[0] -- Internal host.
  # @strict-skip-children
  - host: internal
  # -- Public host.
  - host: public
`,
			includeIgnored: true,
			missing:        "hosts.[1].host",
		},
		{
			name: "map key named like list index does not inherit list item tag",
			values: `
# -- Hosts.
hosts:
  # hosts[0] -- Primary host.
  # @strict-skip-children
  - host: one

# -- Independent map.
"hosts[0]": {undocumentedKey: foo}
`,
			missing: "hosts[0].undocumentedKey",
		},
		{
			name: "tagged parent with all other keys documented passes",
			values: `
# -- Gateway settings.
gateway:
  # -- Enable the gateway.
  enabled: true

# -- Container liveness probe.
# @strict-skip-children
livenessProbe:
  httpGet:
    path: /healthz
    port: http
`,
		},
	} {
		suite.Run(tc.name, func() {
			viper.Set("include-ignored-values", tc.includeIgnored)
			dir := suite.writeChart("apiVersion: v2\nname: demo\nversion: 0.1.0\n", tc.values)
			_, err := helm.ParseChartInformation(dir, helm.ChartValuesDocumentationParsingConfig{
				StrictMode: true,
			})
			if tc.missing == "" {
				suite.NoError(err)
			} else {
				suite.EqualError(err, "values without documentation: \n"+tc.missing)
			}
		})
	}
}

func (suite *ChartParsingTestSuite) TestStrictModeAllowSectionOnlyContainers() {
	for _, tc := range []struct {
		name         string
		values       string
		allowSection bool
		skipChildren bool
		missing      string
	}{
		{
			name: "section-only map rejected without opt-in",
			values: `
# @section -- Gateway
gateway:
  # -- Enable the gateway.
  enabled: true
`,
			allowSection: false,
			missing:      "gateway",
		},
		{
			name: "section-only non-empty map passes when all children are documented",
			values: `
# @section -- Gateway
gateway:
  # -- Enable the gateway.
  enabled: true
  # -- Service port.
  port: 8080
`,
			allowSection: true,
		},
		{
			name: "section-only map still checks children strictly",
			values: `
# @section -- Gateway
gateway:
  # -- Enable the gateway.
  enabled: true
  port: 8080
`,
			allowSection: true,
			missing:      "gateway.port",
		},
		{
			name: "section-only map still checks children even with skipChildren enabled",
			values: `
# @section -- Gateway
gateway:
  # -- Enable the gateway.
  enabled: true
  port: 8080
`,
			allowSection: true,
			skipChildren: true,
			missing:      "gateway.port",
		},
		{
			name: "section-only list of maps passes when all child keys are documented",
			values: `
# @section -- Ingress
hosts:
  - # -- Hostname.
    host: example.com
    # -- Port number.
    port: 443
  - # -- Secondary hostname.
    host: www.example.com
`,
			allowSection: true,
		},
		{
			name: "section-only list of maps rejects undocumented child key",
			values: `
# @section -- Ingress
hosts:
  - # -- Hostname.
    host: example.com
    port: 443
`,
			allowSection: true,
			missing:      "hosts.[0].port",
		},
		{
			name: "nested section-only maps pass while untagged intermediate map fails",
			values: `
# @section -- Gateway
gateway:
  # @section -- Gateway TLS
  tls:
    # -- Enable TLS.
    enabled: true
  routing:
    # -- Path prefix.
    prefix: /
`,
			allowSection: true,
			missing:      "gateway.routing",
		},
		{
			name: "aliases and merges resolve container contents including repeated aliases",
			values: `
# @ignore
base: &base
  # -- Service port.
  port: 8080
# @ignore
emptyBase: &emptyBase {}
# @section -- Gateway
gateway: *base
# @section -- Merged
merged:
  <<: *base
# @section -- Repeated
repeated:
  - *base
  - *base
# @section -- EmptyMerge
emptyMerged:
  <<: *emptyBase
`,
			allowSection: true,
			missing:      "emptyMerged",
		},
		{
			name: "shared alias checks undocumented consumer separately from section-only consumer",
			values: `
# @ignore
base: &base
  # -- Service port.
  port: 8080
# @section -- Gateway
gateway: *base
worker: *base
`,
			allowSection: true,
			missing:      "worker",
		},
		{
			name: "map whose only child is ignored behaves like an empty map and fails",
			values: `
# @section -- Gateway
gateway:
  # @ignore
  internal: true
`,
			allowSection: true,
			missing:      "gateway",
		},
		{
			name: "scalar lists, mixed lists, empty containers, scalars, and empty descriptions still fail",
			values: `
# @section -- Network
ports:
  - 80
  - 443
# @section -- Mixed
mixed:
  - 80
  - # -- Hostname.
    host: example.com
# @section -- ListWithEmptyMap
listWithEmptyMap:
  - # -- Hostname.
    host: example.com
  - {}
# @section -- EmptyMap
emptyMap: {}
# @section -- EmptyList
emptyList: []
# @section -- Scalar
scalarVal: true
# --
# @section -- BlankDesc
blankDesc:
  # -- Child.
  child: 1
# @section Malformed
malformedSection:
  # -- Child.
  child: 1
`,
			allowSection: true,
			missing:      "ports\nmixed\nlistWithEmptyMap\nemptyMap\nemptyList\nscalarVal\nblankDesc\nmalformedSection",
		},
	} {
		suite.Run(tc.name, func() {
			dir := suite.writeChart("apiVersion: v2\nname: demo\nversion: 0.1.0\n", tc.values)
			_, err := helm.ParseChartInformation(dir, helm.ChartValuesDocumentationParsingConfig{
				StrictMode:                     true,
				SkipChildrenOfDocumentedValues: tc.skipChildren,
				AllowSectionOnlyContainers:     tc.allowSection,
			})
			if tc.missing == "" {
				suite.NoError(err)
			} else {
				suite.EqualError(err, "values without documentation: \n"+tc.missing)
			}
		})
	}
}
