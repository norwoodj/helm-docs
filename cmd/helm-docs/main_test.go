package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"

	"github.com/norwoodj/helm-docs/pkg/document"
)

// BenchmarkHelmDocs benchmarks the entire helm-docs command by running on testdata.
//
// To run benchmarks, run the command:
//
//	go test -run=^$ -bench=. ./cmd/helm-docs
func BenchmarkHelmDocs(b *testing.B) {
	// Copy testdata to a new temporary directory, to keep the working directory clean.
	tmp := b.TempDir()
	if err := os.CopyFS(tmp, os.DirFS(filepath.Join("testdata", "benchmark"))); err != nil {
		b.Fatal(err)
	}

	// Bind commandline flags.
	// NOTE: Flags must be specified even if they use the default value.
	if err := viper.BindFlagValues(testFlagSet{
		"chart-search-root":          tmp,
		"values-file":                "values.yaml",
		"template-files":             "README.md.gotmpl",
		"log-level":                  "warn",
		"ignore-file":                ".helmdocsignore",
		"output-file":                "README.md",
		"sort-values-order":          document.AlphaNumSortOrder,
		"sort-sections-order":        document.AlphaNumSortOrder,
		"document-dependency-values": true,
	}); err != nil {
		b.Fatal(err)
	}

	// Benchmark the main function.
	cmd := &cobra.Command{}
	for n := 0; n < b.N; n++ {
		if err := helmDocs(cmd, nil); err != nil {
			b.Fatal(err)
		}
	}
}

var _ viper.FlagValueSet = &testFlagSet{}

type testFlagSet map[string]interface{}

func (s testFlagSet) VisitAll(fn func(viper.FlagValue)) {
	for k, v := range s {
		flagVal := &testFlagValue{
			name:  k,
			value: fmt.Sprintf("%v", v),
		}
		switch v.(type) {
		case bool:
			flagVal.typ = "bool"
		default:
			flagVal.typ = "string"
		}
		fn(flagVal)
	}
}

var _ viper.FlagValue = &testFlagValue{}

type testFlagValue struct {
	name  string
	value string
	typ   string
}

func (v *testFlagValue) HasChanged() bool {
	return false
}

func (v *testFlagValue) Name() string {
	return v.name
}

func (v *testFlagValue) ValueString() string {
	return v.value
}

func (v *testFlagValue) ValueType() string {
	return v.typ
}

func TestBooleanFlagUsageAndError(t *testing.T) {
	t.Cleanup(viper.Reset)
	cmd, err := newHelmDocsCommand(helmDocs)
	if err != nil {
		t.Fatal(err)
	}

	if usage := cmd.UsageString(); !strings.Contains(usage, "--dry-run[=true|false]") {
		t.Errorf("expected usage to show the optional boolean value for --dry-run, got %s", usage)
	}
	err = cmd.ParseFlags([]string{"--dry-run=bad"})
	if err == nil || !strings.Contains(err.Error(), "must be true or false") {
		t.Errorf("expected --dry-run=bad to report the allowed boolean values, got %v", err)
	}
}

func TestIgnoreFileDirectory(t *testing.T) {
	for _, tc := range []struct {
		name          string
		git, absolute bool
	}{
		{"relative", true, false},
		{"absolute", true, true},
		{"outside Git", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Cleanup(viper.Reset)
			root := t.TempDir()
			if tc.git {
				require.NoError(t, exec.Command("git", "init", "-q", root).Run())
			}
			charts := filepath.Join(root, "app", "charts")
			for _, name := range []string{"app-portal", "other"} {
				require.NoError(t, os.CopyFS(filepath.Join(charts, name), os.DirFS(filepath.Join("testdata", "skip-version-footer"))))
			}
			t.Chdir(root)
			ignoreFile := filepath.Join("app", ".helmdocsignore")
			if tc.absolute {
				ignoreFile = filepath.Join(root, ignoreFile)
			}
			require.NoError(t, os.WriteFile(ignoreFile, []byte("charts/app-portal\n"), 0o600))
			readme := filepath.Join(charts, "app-portal", "README.md")
			require.NoError(t, os.WriteFile(readme, []byte("handwritten"), 0o600))

			cmd, err := newHelmDocsCommand(helmDocs)
			require.NoError(t, err)
			cmd.SetArgs([]string{"-c", "app", "-i", ignoreFile})
			require.NoError(t, cmd.Execute())
			content, err := os.ReadFile(readme)
			require.NoError(t, err)
			require.Equal(t, "handwritten", string(content))
			require.FileExists(t, filepath.Join(charts, "other", "README.md"))
		})
	}
}

func TestInheritSections(t *testing.T) {
	t.Setenv("HELM_DOCS_INHERIT_SECTIONS", "")
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "Chart.yaml"), []byte("apiVersion: v2\nname: demo\nversion: 0.1.0\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "values.yaml"), []byte(`# @section -- Network
service:
  ports:
    - number: 80
    # @section -- Admin
    - number: 9000
  # -- TLS settings
  # @section -- Security
  tls:
    # -- Certificate path
    cert:
    enabled: true
  # service.type -- Service type
  type: ClusterIP
outside: true
`), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "README.md.gotmpl"), []byte(`{{ range .Sections.Sections }}{{ .SectionName }}{{ range .SectionItems }} {{ .Key }}{{ end }}
{{ end }}Other{{ range .Sections.DefaultSection.SectionItems }} {{ .Key }}{{ end }}`), 0o600))

	for _, tc := range []struct {
		name  string
		flags []string
		want  string
	}{
		{"default", nil, `Security service.tls
Other service.ports[0].number service.ports[1].number service.tls.cert service.type outside`},
		{"inherit", []string{"--inherit-sections"}, `Network service.ports[0].number service.type
Admin service.ports[1].number
Security service.tls service.tls.cert
Other outside`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Cleanup(viper.Reset)
			cmd, err := newHelmDocsCommand(helmDocs)
			require.NoError(t, err)
			cmd.SetArgs(append([]string{"--chart-search-root", root, "--sort-values-order", "file", "--sort-sections-order", "file"}, tc.flags...))
			require.NoError(t, cmd.Execute())
			readme, err := os.ReadFile(filepath.Join(root, "README.md"))
			require.NoError(t, err)
			require.Equal(t, tc.want, strings.TrimSpace(string(readme)))
		})
	}
}

func TestGenerationFailures(t *testing.T) {
	t.Cleanup(viper.Reset)
	root := t.TempDir()
	for _, name := range []string{"valid", "parse", "execute", "data", "output"} {
		require.NoError(t, os.CopyFS(filepath.Join(root, name), os.DirFS(filepath.Join("testdata", "skip-version-footer"))))
	}
	require.NoError(t, os.WriteFile(filepath.Join(root, "parse", "README.md.gotmpl"), []byte("{{ if }}"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, "execute", "README.md.gotmpl"), []byte(`partial{{ fail "broken" }}`), 0o644))
	existing := filepath.Join(root, "execute", "README.md")
	require.NoError(t, os.WriteFile(existing, []byte("original"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, "data", "values.yaml"), []byte("- item"), 0o644))
	require.NoError(t, os.Mkdir(filepath.Join(root, "output", "README.md"), 0o755))

	cmd, err := newHelmDocsCommand(helmDocs)
	require.NoError(t, err)
	cmd.SetArgs([]string{"--chart-search-root", root})
	err = cmd.Execute()
	for _, name := range []string{"parse", "execute", "data", "output"} {
		require.ErrorContains(t, err, filepath.Join(root, name))
	}
	readme, err := os.ReadFile(existing)
	require.NoError(t, err)
	require.Equal(t, "original", string(readme))
	readme, err = os.ReadFile(filepath.Join(root, "valid", "README.md"))
	require.NoError(t, err)
	require.NotEmpty(t, readme)
}

func TestStrictModeChartSelection(t *testing.T) {
	t.Setenv("HELM_DOCS_INCLUDE_IGNORED_VALUES", "")
	t.Setenv("HELM_DOCS_INHERIT_SECTIONS", "")
	t.Setenv("HELM_DOCS_STRICT_SKIP_CHILDREN", "")
	t.Setenv("HELM_DOCS_DOCUMENTATION_STRICT_MODE", "")
	root := t.TempDir()
	valid := filepath.Join(root, "valid")
	missing := filepath.Join(root, "missing")
	for _, dir := range []string{valid, missing} {
		require.NoError(t, os.CopyFS(dir, os.DirFS(filepath.Join("testdata", "skip-version-footer"))))
	}
	require.NoError(t, os.WriteFile(filepath.Join(valid, "values.yaml"), []byte("# -- Port\nport: 80\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(missing, "values.yaml"), []byte("port: 80\n"), 0o644))

	run := func(args ...string) error {
		t.Helper()
		viper.Reset()
		cmd, err := newHelmDocsCommand(helmDocs)
		require.NoError(t, err)
		cmd.SetArgs(append([]string{"-c", root}, args...))
		return cmd.Execute()
	}
	t.Cleanup(viper.Reset)

	err := run("-x")
	require.ErrorContains(t, err, missing)
	require.ErrorContains(t, err, "port")
	require.FileExists(t, filepath.Join(valid, "README.md"))
	require.NoFileExists(t, filepath.Join(missing, "README.md"))

	require.NoError(t, run("-x", "-g", valid))
	require.ErrorContains(t, run("-x", "-g", missing, "-d"), "port")

	require.NoError(t, os.WriteFile(filepath.Join(valid, "values.yaml"), []byte(`# -- Network settings
# @section -- Network
service:
  port: 80
  # -- Enable TLS
  tls: true
`), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(valid, "README.md.gotmpl"), []byte(`{{ range .Sections.Sections }}{{ .SectionName }}{{ range .SectionItems }} {{ .Key }}{{ end }}{{ end }}`), 0o644))
	require.ErrorContains(t, run("-x", "-g", valid), "service.port")
	require.NoError(t, run("-x", "--strict-skip-children", "-g", valid, "--inherit-sections"))
	readme, err := os.ReadFile(filepath.Join(valid, "README.md"))
	require.NoError(t, err)
	require.Equal(t, "Network service service.tls", strings.TrimSpace(string(readme)))
	require.NoFileExists(t, filepath.Join(missing, "README.md"))
	require.ErrorContains(t, run("-x", "--strict-skip-children", "-g", missing), "port")
	require.NoError(t, run("--strict-skip-children", "-d"))

	require.NoError(t, run())
	require.FileExists(t, filepath.Join(missing, "README.md"))
	t.Setenv("HELM_DOCS_STRICT_SKIP_CHILDREN", "true")
	require.NoError(t, run("-x", "-g", valid))
	t.Setenv("HELM_DOCS_STRICT_SKIP_CHILDREN", "")

	require.NoError(t, os.WriteFile(filepath.Join(valid, "values.yaml"), []byte(`# @section -- Gateway
gateway:
  # -- Enable the gateway.
  enabled: true
  # -- Service port.
  port: 8080
# @section -- Hosts
hosts:
  - # -- Hostname.
    host: example.com
`), 0o644))
	require.ErrorContains(t, run("-x", "-g", valid), "gateway")
	require.NoError(t, run("-x", "--inherit-sections", "-g", valid))
	readme, err = os.ReadFile(filepath.Join(valid, "README.md"))
	require.NoError(t, err)
	require.Equal(t, "Gateway gateway.enabled gateway.portHosts hosts[0].host", strings.TrimSpace(string(readme)))

	t.Setenv("HELM_DOCS_INHERIT_SECTIONS", "true")
	require.NoError(t, run("-x", "-g", valid))
	t.Setenv("HELM_DOCS_INHERIT_SECTIONS", "")

	require.NoError(t, os.WriteFile(filepath.Join(valid, "values.yaml"), []byte(`# @section -- Gateway
gateway:
  # -- Enable the gateway.
  enabled: true
  port: 8080
# @section -- Ports
ports:
  - 80
  - 443
# @section -- Empty
empty: {}
`), 0o644))
	err = run("-x", "--inherit-sections", "-g", valid)
	require.EqualError(t, err, "chart "+valid+": values without documentation: \ngateway.port\nports\nempty")

	require.NoError(t, os.WriteFile(filepath.Join(valid, "values.yaml"), []byte(`# @section -- Gateway
gateway:
  # -- Enable the gateway.
  enabled: true
  # -- Service port.
  port: 8080
`), 0o644))
	require.NoError(t, os.Remove(filepath.Join(valid, "README.md.gotmpl")))
	require.NoError(t, run("-x", "--inherit-sections", "-g", valid))
	readme, err = os.ReadFile(filepath.Join(valid, "README.md"))
	require.NoError(t, err)
	require.Contains(t, string(readme), "### Gateway")
	require.Contains(t, string(readme), "| gateway.enabled | bool | `true` | Enable the gateway. |")
	require.Contains(t, string(readme), "| gateway.port | int | `8080` | Service port. |")
	require.NotContains(t, string(readme), "| gateway |")

	require.NoError(t, os.WriteFile(filepath.Join(valid, "values.yaml"), []byte(`# @section -- Gateway
gateway:
  # -- Enable the gateway.
  enabled: true
  undocumentedKey: foo
# -- Container liveness probe.
# @type -- object
# @strict-skip-children
livenessProbe:
  httpGet:
    path: /healthz
    port: http
`), 0o644))
	err = run("-x", "--inherit-sections", "-g", valid)
	require.ErrorContains(t, err, "gateway.undocumentedKey")
	require.NotContains(t, err.Error(), "livenessProbe")

	require.NoError(t, os.WriteFile(filepath.Join(valid, "values.yaml"), []byte(`# @section -- Gateway
gateway:
  # -- Enable the gateway.
  enabled: true
# -- Container liveness probe.
# @type -- object
# @strict-skip-children
livenessProbe:
  httpGet:
    path: /healthz
    port: http
`), 0o644))
	require.NoError(t, run("-x", "--inherit-sections", "-g", valid))
	readme, err = os.ReadFile(filepath.Join(valid, "README.md"))
	require.NoError(t, err)
	require.Contains(t, string(readme), "| livenessProbe | object |")
	require.Contains(t, string(readme), "Container liveness probe.")
	require.NotContains(t, string(readme), "@strict-skip-children")

	require.NoError(t, os.WriteFile(filepath.Join(valid, "values.yaml"), []byte(`# -- Service.
service:
  <<:
    # @ignore
    # service.probe -- Internal probe.
    # @strict-skip-children
    - # internal
      probe: {path: /internal}
    - probe: {missing: 1}
`), 0o644))
	require.EqualError(t, run("-x", "-d", "-g", valid), "chart "+valid+": values without documentation: \nservice.probe.missing")

	require.NoError(t, os.WriteFile(filepath.Join(valid, "values.yaml"), []byte(`# service.probe -- Probe settings.
# @strict-skip-children

# -- Service.
service:
  <<:
    # @ignore
    - probe: {path: /health}
`), 0o644))
	require.NoError(t, run("-x", "-d", "--include-ignored-values", "-g", valid))

	require.NoError(t, os.WriteFile(filepath.Join(valid, "values.yaml"), []byte(`# hosts[0] -- Internal host.
# @strict-skip-children

# -- Hosts.
hosts:
  # @ignore
  - host: internal
  # -- Public host.
  - host: public
`), 0o644))
	require.EqualError(t, run("-x", "-d", "-g", valid), "chart "+valid+": values without documentation: \nhosts.[0].host")
	require.NoError(t, run("-g", valid))
	readme, err = os.ReadFile(filepath.Join(valid, "README.md"))
	require.NoError(t, err)
	require.Contains(t, string(readme), "| hosts[0] | object | `{\"host\":\"public\"}` | Internal host. |")

	const shifted = `# hosts[1] -- Primary.
# @strict-skip-children

# -- Hosts.
hosts:
  # @ignore
  - host: internal
  - host: primary
  # -- Secondary.
  - host: secondary
`
	render := func(values string) string {
		t.Helper()
		require.NoError(t, os.WriteFile(filepath.Join(valid, "values.yaml"), []byte(values), 0o644))
		require.NoError(t, run("-g", valid))
		output, err := os.ReadFile(filepath.Join(valid, "README.md"))
		require.NoError(t, err)
		return string(output)
	}
	plain := render(strings.Replace(shifted, "# @strict-skip-children\n", "", 1))
	require.Equal(t, plain, render(shifted))
	require.EqualError(t, run("-x", "-d", "-g", valid), "chart "+valid+": values without documentation: \nhosts.[1].host")
}

func TestChartVersion(t *testing.T) {
	t.Setenv("HELM_DOCS_CHART_VERSION", "")
	root := t.TempDir()
	child := filepath.Join(root, "charts", "child")
	require.NoError(t, os.MkdirAll(child, 0o755))
	const metadata = `apiVersion: v2
name: parent
version: 0.0.0
appVersion: 3.0.0
dependencies:
  - {name: child, version: "1.x"}
`
	chart := filepath.Join(root, "Chart.yaml")
	require.NoError(t, os.WriteFile(chart, []byte(metadata), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(child, "Chart.yaml"), []byte("name: child\nversion: 1.2.3\n"), 0o644))
	for _, dir := range []string{root, child} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "values.yaml"), []byte("{}"), 0o644))
	}
	template := `{{ .Version }} / {{ .AppVersion }} / {{ (index .Dependencies 0).Version }}
{{ template "chart.versionBadge" . }}`
	require.NoError(t, os.WriteFile(filepath.Join(root, "README.md.gotmpl"), []byte(template), 0o644))

	runFrom := func(searchRoot string, args ...string) error {
		t.Helper()
		defer viper.Reset()
		cmd, err := newHelmDocsCommand(helmDocs)
		require.NoError(t, err)
		cmd.SetArgs(append([]string{"-c", searchRoot}, args...))
		return cmd.Execute()
	}
	run := func(args ...string) error {
		t.Helper()
		return runFrom(root, args...)
	}
	require.ErrorContains(t, run("--chart-version", "0.5.3"), "got 2")
	require.ErrorContains(t, run("--chart-version", "0.5.3", "-g", root+",missing"), "chart not found")
	require.ErrorContains(t, run("--chart-version", "0.5.3", "-g", "missing"), "chart not found")
	require.ErrorContains(t, run("--chart-version", "invalid", "-g", root), "--chart-version")
	require.ErrorContains(t, run("--chart-version=", "-g", root), "--chart-version")
	require.NoError(t, os.WriteFile(filepath.Join(child, "values.yaml"), []byte("bad: ["), 0o644))
	require.ErrorContains(t, run("--chart-version", "0.5.3"), "parsing chart")
	readme := filepath.Join(root, "README.md")
	require.NoFileExists(t, readme)
	require.NoFileExists(t, filepath.Join(child, "README.md"))

	require.NoError(t, run("--chart-version", "v0.5.3-rc.1", "-g", root))
	doc, err := os.ReadFile(readme)
	require.NoError(t, err)
	require.Contains(t, string(doc), "v0.5.3-rc.1 / 3.0.0 / 1.x")
	require.Contains(t, string(doc), "![Version: v0.5.3-rc.1]")
	require.NoFileExists(t, filepath.Join(child, "README.md"))
	source, err := os.ReadFile(chart)
	require.NoError(t, err)
	require.Equal(t, metadata, string(source))

	require.NoError(t, os.Remove(filepath.Join(child, "values.yaml")))
	require.NoError(t, run("--chart-version", "0.5.3"))
	doc, err = os.ReadFile(readme)
	require.NoError(t, err)
	require.Contains(t, string(doc), "0.5.3 / 3.0.0 / 1.x")
	require.NoFileExists(t, filepath.Join(child, "README.md"))
	require.ErrorContains(t, runFrom(child, "--chart-version", "0.5.3"), "got 0")
}

var versionCases = []struct {
	name, injected, moduleVersion, footer, cli string
}{
	{"stable", "", "v1.2.4", "1.2.4", "1.2.4"},
	{"release candidate", "", "v1.17.0-rc1", "1.17.0-rc1", "1.17.0-rc1"},
	{"alpha", "", "v1.17.0-alpha.1", "1.17.0-alpha.1", "1.17.0-alpha.1"},
	{"pseudo", "", "v1.2.5-0.20261217000000-abcdef123456", "", "v1.2.5-0.20261217000000-abcdef123456"},
	{"untagged", "", "v0.0.0-20261217000000-abcdef123456", "", "v0.0.0-20261217000000-abcdef123456"},
	{"prerelease pseudo", "", "v1.17.0-rc1.0.20261220000000-abcdef123456", "", "v1.17.0-rc1.0.20261220000000-abcdef123456"},
	{"development", "", "(devel)", "", "(devel)"},
	{"dirty", "", "v1.2.4+dirty", "", "v1.2.4+dirty"},
	{"empty", "", "", "", "devel"},
	{"injected", "1.2.3", "v1.2.4", "1.2.3", "1.2.3"},
	{"injected tag", "v1.17.0-rc1", "v1.2.4", "1.17.0-rc1", "1.17.0-rc1"},
	{"injected pseudo", "v1.2.5-0.20261217000000-abcdef123456", "v1.2.4", "", "v1.2.5-0.20261217000000-abcdef123456"},
	{"custom", "vendor-build", "v1.2.4", "vendor-build", "vendor-build"},
}

func TestResolveVersions(t *testing.T) {
	for _, tc := range versionCases {
		footer, cli := resolveVersions(tc.injected, tc.moduleVersion)
		require.Equal(t, tc.footer, footer, tc.name)
		require.Equal(t, tc.cli, cli, tc.name)
	}
}

func TestVersionFlag(t *testing.T) {
	previousVersion, previousCLI := version, cliVersion
	t.Cleanup(func() {
		version, cliVersion = previousVersion, previousCLI
	})

	checkFlags := func(name, want string) {
		for _, flag := range []string{"--version", "-v"} {
			t.Run(name+"/"+flag, func(t *testing.T) {
				t.Cleanup(viper.Reset)
				cmd, err := newHelmDocsCommand(func(*cobra.Command, []string) error {
					t.Fatal("version flag ran documentation generation")
					return nil
				})
				require.NoError(t, err)
				var stdout strings.Builder
				cmd.SetOut(&stdout)
				cmd.SetArgs([]string{flag})
				require.Zero(t, exitCode(cmd.Execute()))
				require.Equal(t, "helm-docs version "+want, strings.TrimSpace(stdout.String()))
			})
		}
	}

	for _, tc := range versionCases {
		version, cliVersion = resolveVersions(tc.injected, tc.moduleVersion)
		checkFlags(tc.name, tc.cli)
	}

	version, cliVersion = "", ""
	checkFlags("direct command", "devel")
	version = "v1.17.0-rc1"
	checkFlags("direct command with injected tag", "1.17.0-rc1")
}

func runCheckCommand(t *testing.T, root string, want int, out io.Writer, args ...string) string {
	t.Helper()
	defer viper.Reset()
	cmd, err := newHelmDocsCommand(helmDocs)
	require.NoError(t, err)
	var stderr strings.Builder
	cmd.SetOut(out)
	cmd.SetErr(&stderr)
	cmd.SetArgs(append([]string{"-c", root}, args...))
	err = cmd.Execute()
	require.Equal(t, want, exitCode(err), "args %v: %v", args, err)
	return stderr.String()
}

func TestCheck(t *testing.T) {
	t.Setenv("HELM_DOCS_CHECK", "")
	t.Setenv("HELM_DOCS_DIFF", "")
	root := t.TempDir()
	first := filepath.Join(root, "first")
	second := filepath.Join(root, "second")
	for _, chart := range []string{first, second} {
		require.NoError(t, os.CopyFS(chart, os.DirFS(filepath.Join("testdata", "skip-version-footer"))))
		require.NoError(t, os.WriteFile(filepath.Join(chart, "README.md.gotmpl"), []byte("new\n"), 0o644))
	}
	var stdout strings.Builder
	run := func(want int, args ...string) string {
		t.Helper()
		stdout.Reset()
		return runCheckCommand(t, root, want, &stdout, args...)
	}

	standalone := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(standalone, "Chart.yaml"), []byte("apiVersion: v2\nname: a\nversion: 0.1.0\n"), 0o644))
	runCheckCommand(t, standalone, 0, &stdout)
	require.NoFileExists(t, filepath.Join(standalone, "README.md"))
	stdout.Reset()
	runCheckCommand(t, standalone, 0, &stdout, "--check")
	require.Empty(t, stdout.String())
	require.Contains(t, runCheckCommand(t, standalone, 1, &stdout, "--check", "-g", standalone), "values.yaml")
	require.Contains(t, runCheckCommand(t, standalone, 1, &stdout, "--check", "-f", "custom.yaml"), "custom.yaml")

	run(0, "-o", "docs.md")
	library := filepath.Join(root, "library")
	require.NoError(t, os.CopyFS(library, os.DirFS("../../example-charts/umbrella/charts/library")))
	crds := filepath.Join(first, "charts", "crds")
	require.NoError(t, os.MkdirAll(crds, 0o755))
	chart := filepath.Join(crds, "Chart.yaml")
	require.NoError(t, os.WriteFile(chart, []byte("apiVersion: v2\nname: crds\nversion: 0.1.0\n"), 0o644))
	run(0, "--check", "-o", "docs.md")
	require.Empty(t, stdout.String())
	run(0, "--check", "--diff", "-o", "docs.md")
	require.Empty(t, stdout.String())
	require.Contains(t, run(1, "--check", "-g", crds), filepath.Join(crds, "values.yaml"))
	require.Contains(t, run(1, "--check", "-g", library), filepath.Join(library, "values.yaml"))
	require.Contains(t, run(1, "--check", "-f", "custom.yaml"), filepath.Join(library, "custom.yaml"))

	outdated := filepath.Join(first, "README.md")
	missing := filepath.Join(second, "README.md")
	require.NoError(t, os.WriteFile(outdated, []byte("old"), 0o644))
	message := run(2, "--check")
	require.Empty(t, stdout.String())
	require.Contains(t, message, outdated)
	require.Contains(t, message, missing)
	const firstDiff = "diff --git a/first/README.md b/first/README.md\n" +
		"--- a/first/README.md\n+++ b/first/README.md\n@@ -1,1 +1,1 @@\n-old\n\\ No newline at end of file\n+new\n"
	const secondDiff = "diff --git a/second/README.md b/second/README.md\nnew file mode 100644\n" +
		"--- /dev/null\n+++ b/second/README.md\n@@ -0,0 +1,1 @@\n+new\n"
	message = run(2, "--check", "--diff")
	require.Equal(t, firstDiff+secondDiff, stdout.String())
	require.Contains(t, message, outdated)
	require.Contains(t, message, missing)
	content, err := os.ReadFile(outdated)
	require.NoError(t, err)
	require.Equal(t, "old", string(content))
	require.NoFileExists(t, missing)
	require.Contains(t, run(1, "--check", "-d"), "--dry-run")

	checkFailure := func(diagnostic string) {
		t.Helper()
		message := run(1, "--check")
		require.Empty(t, stdout.String())
		require.Contains(t, message, outdated)
		require.Contains(t, message, diagnostic)
		message = run(1, "--check", "--diff")
		require.Equal(t, firstDiff, stdout.String())
		require.Contains(t, message, outdated)
		require.Contains(t, message, diagnostic)
	}
	require.NoError(t, os.Mkdir(missing, 0o755))
	checkFailure(missing)

	require.NoError(t, os.WriteFile(filepath.Join(second, "values.yaml"), []byte("bad: ["), 0o644))
	run(0, "--check", "-o", "docs.md", "-g", first)
	checkFailure("parsing chart " + second)
	require.Contains(t, run(1, "--check", "-g", second), second)
	require.Contains(t, run(1, "--check", "-g", first, "-x"), "values without documentation")
	require.Contains(t, run(1, "--check", "-g", first+",absent"), "absent")

	require.NoError(t, os.WriteFile(chart, []byte("bad: ["), 0o644))
	require.Contains(t, runCheckCommand(t, crds, 1, &stdout, "--check"), "parsing chart "+crds)
}

func TestDefaultValuesFilePath(t *testing.T) {
	newCharts := func(t *testing.T) (root, parent, crds, library string) {
		t.Helper()
		root = t.TempDir()
		parent = filepath.Join(root, "parent")
		crds = filepath.Join(parent, "charts", "crds")
		library = filepath.Join(parent, "charts", "library")
		for _, dir := range []string{parent, crds, library} {
			require.NoError(t, os.MkdirAll(dir, 0o755))
		}
		require.NoError(t, os.WriteFile(filepath.Join(parent, "Chart.yaml"),
			[]byte("apiVersion: v2\nname: parent\nversion: 0.1.0\n"), 0o644))
		require.NoError(t, os.WriteFile(filepath.Join(parent, "values.yaml"),
			[]byte("# -- Seat count.\nseats: 60\n"), 0o644))
		require.NoError(t, os.WriteFile(filepath.Join(crds, "Chart.yaml"),
			[]byte("apiVersion: v2\nname: crds\nversion: 0.1.0\n"), 0o644))
		require.NoError(t, os.WriteFile(filepath.Join(library, "Chart.yaml"),
			[]byte("apiVersion: v2\nname: library\nversion: 0.1.0\ntype: library\n"), 0o644))
		return root, parent, crds, library
	}
	clearEnv := func(t *testing.T) {
		t.Helper()
		t.Cleanup(viper.Reset)
		for _, entry := range os.Environ() {
			name, _, _ := strings.Cut(entry, "=")
			if strings.HasPrefix(name, "HELM_DOCS_") {
				t.Setenv(name, "")
			}
		}
	}

	for _, tc := range []struct {
		name string
		env  string
		args []string
	}{
		{"flag", "", []string{"-f", "./values.yaml"}},
		{"flag normalized path", "", []string{"-f", "./sub/../values.yaml"}},
		{"environment", "./values.yaml", nil},
		{"environment normalized path", "./sub/../values.yaml", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearEnv(t)
			if tc.env != "" {
				t.Setenv("HELM_DOCS_VALUES_FILE", tc.env)
			}
			root, parent, crds, library := newCharts(t)
			readme := filepath.Join(parent, "README.md")
			withArgs := func(prefix ...string) []string {
				return append(append([]string(nil), prefix...), tc.args...)
			}
			requireNoSubchartDocs := func(t *testing.T) {
				t.Helper()
				for _, dir := range []string{crds, library} {
					require.NoFileExists(t, filepath.Join(dir, "README.md"))
				}
			}

			runCheckCommand(t, root, 0, io.Discard, withArgs()...)
			requireNoSubchartDocs(t)
			doc, err := os.ReadFile(readme)
			require.NoError(t, err)
			require.Contains(t, string(doc), "![Version: 0.1.0]")
			require.Contains(t, string(doc), "| seats | int | `60` | Seat count. |")

			var stdout strings.Builder
			runCheckCommand(t, root, 0, &stdout, withArgs("--check")...)
			require.Empty(t, stdout.String())

			require.NoError(t, os.WriteFile(readme, []byte("stale\n"), 0o600))
			stdout.Reset()
			stderr := runCheckCommand(t, root, 2, &stdout, withArgs("--check", "--diff")...)
			require.Contains(t, stdout.String(), "--- a/parent/README.md\n+++ b/parent/README.md\n")
			require.Contains(t, stderr, "missing or outdated documentation: "+readme)
			require.NotContains(t, stderr, "parsing chart")
			for _, dir := range []string{crds, library} {
				require.NotContains(t, stderr, filepath.Join(dir, "values.yaml"))
			}

			runCheckCommand(t, root, 0, io.Discard, withArgs()...)
			doc, err = os.ReadFile(readme)
			require.NoError(t, err)
			require.NotContains(t, string(doc), "stale")

			runCheckCommand(t, root, 0, io.Discard, withArgs("--chart-version", "0.5.3")...)
			requireNoSubchartDocs(t)
			doc, err = os.ReadFile(readme)
			require.NoError(t, err)
			require.Contains(t, string(doc), "![Version: 0.5.3]")

			stdout.Reset()
			stderr = runCheckCommand(t, root, 2, &stdout, withArgs("--check", "--diff")...)
			require.Contains(t, stdout.String(), "--- a/parent/README.md\n+++ b/parent/README.md\n")
			require.Contains(t, stderr, "missing or outdated documentation: "+readme)
			require.NotContains(t, stderr, "parsing chart")

			for _, dir := range []string{crds, library} {
				for _, mode := range [][]string{{"--check"}, {"--chart-version", "0.5.3"}} {
					args := append(append([]string{}, mode...), "-g", dir)
					stderr = runCheckCommand(t, root, 1, io.Discard, withArgs(args...)...)
					require.Contains(t, stderr, filepath.Join(dir, "values.yaml"))
				}
			}
		})
	}

	for _, tc := range []struct {
		name       string
		env        string
		args       []string
		missingRel string
	}{
		{"custom flag", "", []string{"--check", "-f", "./custom.yaml"}, "custom.yaml"},
		{"nested custom flag", "", []string{"--check", "-f", "env/values.yaml"}, filepath.Join("env", "values.yaml")},
		{"custom environment", "./custom.yaml", []string{"--check"}, "custom.yaml"},
		{"chart version custom flag", "", []string{"--chart-version", "0.5.3", "-f", "./custom.yaml"}, "custom.yaml"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearEnv(t)
			if tc.env != "" {
				t.Setenv("HELM_DOCS_VALUES_FILE", tc.env)
			}
			root, parent, _, _ := newCharts(t)
			stderr := runCheckCommand(t, root, 1, io.Discard, tc.args...)
			require.Contains(t, stderr, filepath.Join(parent, tc.missingRel))
			require.NoFileExists(t, filepath.Join(parent, "README.md"))
		})
	}
}

func TestDiffRequiresCheck(t *testing.T) {
	t.Setenv("HELM_DOCS_CHECK", "")
	t.Setenv("HELM_DOCS_DIFF", "")
	root := t.TempDir()
	require.NoError(t, os.CopyFS(root, os.DirFS(filepath.Join("testdata", "skip-version-footer"))))
	path := filepath.Join(root, "README.md")
	require.NoError(t, os.WriteFile(path, []byte("local"), 0o600))
	invalid := func(args ...string) {
		t.Helper()
		var stdout strings.Builder
		require.Contains(t, runCheckCommand(t, root, 1, &stdout, args...), "--diff requires --check")
		require.Empty(t, stdout.String())
		content, err := os.ReadFile(path)
		require.NoError(t, err)
		require.Equal(t, "local", string(content))
	}
	invalid("--diff")
	invalid("--dry-run", "--diff")
	t.Setenv("HELM_DOCS_DIFF", "true")
	invalid()
	t.Setenv("HELM_DOCS_CHECK", "true")
	invalid("--check=false")
	var stdout strings.Builder
	runCheckCommand(t, root, 2, &stdout)
	require.Contains(t, stdout.String(), "--- a/README.md\n+++ b/README.md\n")
	runCheckCommand(t, root, 0, io.Discard, "--check=false", "--diff=false")
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	require.NotEqual(t, "local", string(content))
}

type failingWriter struct {
	writes int
}

func (w *failingWriter) Write([]byte) (int, error) {
	w.writes++
	return 0, io.ErrClosedPipe
}

func TestCheckDiffParallelOutput(t *testing.T) {
	t.Setenv("HELM_DOCS_CHECK", "")
	t.Setenv("HELM_DOCS_DIFF", "")
	root := t.TempDir()
	var want strings.Builder
	var paths []string
	for i := range 12 {
		name := fmt.Sprintf("app-%02d", i)
		dir := filepath.Join(root, name)
		paths = append(paths, filepath.Join(dir, "docs", "values.md"))
		require.NoError(t, os.CopyFS(dir, os.DirFS(filepath.Join("testdata", "skip-version-footer"))))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "README.md.gotmpl"), []byte(name), 0o600))
		fmt.Fprintf(&want, "diff --git a/%[1]s/docs/values.md b/%[1]s/docs/values.md\nnew file mode 100644\n", name)
		fmt.Fprintf(&want, "--- /dev/null\n+++ b/%s/docs/values.md\n@@ -0,0 +1,1 @@\n+%s\n", name, name)
	}
	args := []string{"--check", "--diff", "-o", "docs/values.md"}
	for range 5 {
		var stdout strings.Builder
		runCheckCommand(t, root, 2, &stdout, args...)
		require.Equal(t, want.String(), stdout.String())
	}
	var out failingWriter
	message := runCheckCommand(t, root, 1, &out, args...)
	require.Equal(t, 1, out.writes)
	require.Equal(t, 1, strings.Count(message, io.ErrClosedPipe.Error()))
	for _, path := range paths {
		require.Contains(t, message, "missing or outdated documentation: "+path)
	}
}

func TestCheckDiffOutsideRoot(t *testing.T) {
	t.Setenv("HELM_DOCS_CHECK", "")
	t.Setenv("HELM_DOCS_DIFF", "")
	parent := t.TempDir()
	root := filepath.Join(parent, "chart")
	require.NoError(t, os.CopyFS(root, os.DirFS(filepath.Join("testdata", "skip-version-footer"))))
	require.NoError(t, os.WriteFile(filepath.Join(root, "README.md.gotmpl"), []byte("new\n"), 0o600))
	path := filepath.Join(parent, "README.md")
	var stdout strings.Builder
	for _, tc := range []struct {
		content string
		code    int
	}{{"old\n", 2}, {"new\n", 0}} {
		require.NoError(t, os.WriteFile(path, []byte(tc.content), 0o600))
		runCheckCommand(t, root, tc.code, &stdout, "--check", "-o", "../README.md")
		message := runCheckCommand(t, root, 1, &stdout, "--check", "--diff", "-o", "../README.md")
		require.Contains(t, message, "outside chart search root")
		require.Contains(t, message, path)
		require.Empty(t, stdout.String())
	}
}

func TestCheckDiffConflictingOutputs(t *testing.T) {
	t.Setenv("HELM_DOCS_CHECK", "")
	t.Setenv("HELM_DOCS_DIFF", "")
	root := t.TempDir()
	for _, name := range []string{"one", "two", "other/three"} {
		dir := filepath.Join(root, name)
		require.NoError(t, os.CopyFS(dir, os.DirFS(filepath.Join("testdata", "skip-version-footer"))))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "README.md.gotmpl"), []byte(name), 0o600))
	}
	path := filepath.Join(root, "README.md")
	for _, content := range []string{"old\n", "one\n"} {
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
		var stdout strings.Builder
		runCheckCommand(t, root, 2, &stdout, "--check", "-o", "../README.md")
		require.Empty(t, stdout.String())
		message := runCheckCommand(t, root, 1, &stdout, "--check", "--diff", "-o", "../README.md")
		require.Equal(t, 1, strings.Count(message, "conflicting output path "+path))
		require.Contains(t, message, filepath.Join(root, "one")+", "+filepath.Join(root, "two"))
		require.Equal(t, "diff --git a/other/README.md b/other/README.md\nnew file mode 100644\n"+
			"--- /dev/null\n+++ b/other/README.md\n@@ -0,0 +1,1 @@\n+other/three\n", stdout.String())
	}
}

func TestVersionFooter(t *testing.T) {
	t.Setenv("HELM_DOCS_SKIP_VERSION_FOOTER", "")
	previousVersion, previousCLI := version, cliVersion
	t.Cleanup(func() { version, cliVersion = previousVersion, previousCLI })

	const (
		stableLink  = "[helm-docs v1.2.3](https://github.com/norwoodj/helm-docs/releases/v1.2.3)"
		rcLink      = "[helm-docs v1.17.0-rc1](https://github.com/norwoodj/helm-docs/releases/v1.17.0-rc1)"
		projectLink = "[helm-docs](https://github.com/norwoodj/helm-docs)"
	)
	for _, tc := range []struct {
		name, buildVersion, wantVersion string
		flags                           []string
		skipFooterVersionEnv            string
		link, customLink                string
	}{
		{"default", "1.2.3", "1.2.3", nil, "", stableLink, stableLink},
		{"prerelease", "1.17.0-rc1", "1.17.0-rc1", nil, "", rcLink, rcLink},
		{"injected tag", "v1.17.0-rc1", "1.17.0-rc1", nil, "", rcLink, rcLink},
		{"injected pseudo", "v1.2.5-0.20261217000000-abcdef123456", "", nil, "", "", ""},
		{"no release", "", "", []string{"--skip-version-footer=false", "--skip-footer-version=false"}, "", "", ""},
		{"without version", "1.2.3", "1.2.3", []string{"--skip-footer-version"}, "", projectLink, projectLink},
		{"hidden", "1.2.3", "1.2.3", []string{"--skip-version-footer"}, "", "", stableLink},
		{"unversioned build", "", "", nil, "true", projectLink, projectLink},
		{"hidden takes priority", "1.2.3", "1.2.3", []string{"--skip-version-footer", "--skip-footer-version"}, "", "", projectLink},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HELM_DOCS_SKIP_FOOTER_VERSION", tc.skipFooterVersionEnv)
			version, cliVersion = resolveVersions(tc.buildVersion, "")
			t.Cleanup(viper.Reset)
			root := t.TempDir()
			require.NoError(t, os.CopyFS(root, os.DirFS(filepath.Join("testdata", "skip-version-footer"))))
			cmd, err := newHelmDocsCommand(helmDocs)
			require.NoError(t, err)
			cmd.SetArgs(append([]string{"--chart-search-root", root}, tc.flags...))
			require.NoError(t, cmd.Execute())

			doc, err := os.ReadFile(filepath.Join(root, "README.md"))
			require.NoError(t, err)
			require.NotContains(t, string(doc), "helm-docs vv")
			_, footer, found := strings.Cut(string(doc), "Autogenerated from chart metadata using ")
			require.Equal(t, tc.link != "", found)
			require.Equal(t, tc.link, strings.TrimSpace(footer))

			custom := `version=[{{ template "helm-docs.version" . }}]{{ template "helm-docs.versionFooter" . }}`
			require.NoError(t, os.WriteFile(filepath.Join(root, "README.md.gotmpl"), []byte(custom), 0o600))
			require.NoError(t, cmd.Execute())
			doc, err = os.ReadFile(filepath.Join(root, "README.md"))
			require.NoError(t, err)
			require.NotContains(t, string(doc), "helm-docs vv")
			require.Contains(t, string(doc), "version=["+tc.wantVersion+"]")
			_, footer, found = strings.Cut(string(doc), "Autogenerated from chart metadata using ")
			require.Equal(t, tc.customLink != "", found)
			require.Equal(t, tc.customLink, strings.TrimSpace(footer))
		})
	}
}

func TestRequireTemplateFiles(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "first")
	second := filepath.Join(root, "second")
	for _, dir := range []string{first, second} {
		require.NoError(t, os.CopyFS(dir, os.DirFS(filepath.Join("testdata", "skip-version-footer"))))
	}
	existing := filepath.Join(second, "README.md")
	require.NoError(t, os.WriteFile(existing, []byte("original"), 0o644))

	run := func(args ...string) error {
		t.Helper()
		viper.Reset()
		cmd, err := newHelmDocsCommand(helmDocs)
		require.NoError(t, err)
		cmd.SetArgs(append([]string{"-c", root}, args...))
		return cmd.Execute()
	}
	t.Cleanup(viper.Reset)

	require.ErrorContains(t, run("--require-template-files"), filepath.Join(second, "README.md.gotmpl"))
	args := []string{"--require-template-files", "-t", "./shared.gotmpl", "-t", "local.gotmpl"}
	shared := filepath.Join(root, "shared.gotmpl")
	require.ErrorContains(t, run(args...), shared)
	require.NoFileExists(t, filepath.Join(first, "README.md"))

	require.NoError(t, os.WriteFile(shared, []byte("shared "), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(first, "local.gotmpl"), []byte("local"), 0o644))
	require.ErrorContains(t, run(args...), filepath.Join(second, "local.gotmpl"))
	require.ErrorContains(t, run(append(args, "--skip-missing-templates")...), filepath.Join(second, "local.gotmpl"))
	doc, err := os.ReadFile(existing)
	require.NoError(t, err)
	require.Equal(t, "original", string(doc))
	doc, err = os.ReadFile(filepath.Join(first, "README.md"))
	require.NoError(t, err)
	require.Equal(t, "shared local\n", string(doc))

	require.NoError(t, run("-t", "./shared.gotmpl", "-t", "local.gotmpl"))
	doc, err = os.ReadFile(existing)
	require.NoError(t, err)
	require.Contains(t, string(doc), "shared # skip-version-footer")

	require.NoError(t, os.WriteFile(shared, []byte(`{{ block "readme" . }}shared{{ end }}`), 0o644))
	override := filepath.Join(first, "README.md.gotmpl")
	require.NoError(t, os.WriteFile(override, []byte(`{{ define "readme" }}custom{{ end }}`), 0o644))
	require.NoError(t, run("--skip-missing-templates", "-t", "./shared.gotmpl", "-t", "README.md.gotmpl"))
	doc, err = os.ReadFile(filepath.Join(first, "README.md"))
	require.NoError(t, err)
	require.Equal(t, "custom\n", string(doc))
	doc, err = os.ReadFile(existing)
	require.NoError(t, err)
	require.Equal(t, "shared\n", string(doc))

	require.NoError(t, run("--skip-missing-templates", "-t", "missing.gotmpl"))
	doc, err = os.ReadFile(existing)
	require.NoError(t, err)
	require.Contains(t, string(doc), "# skip-version-footer")
}

func TestTemplateDelimiters(t *testing.T) {
	t.Cleanup(viper.Reset)
	root := t.TempDir()
	require.NoError(t, os.CopyFS(root, os.DirFS(filepath.Join("testdata", "skip-version-footer"))))
	const shared = `[[ $name := include "chart.name" . ]]{{ .Values.image }}` + "\n\n"
	const local = `[[- print "\n" $name ]]
[[ define "chart.header" ]]# Custom [[ template "chart.version" . ]][[ end ]]`
	require.NoError(t, os.WriteFile(filepath.Join(root, "shared.gotmpl"), []byte(shared), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "local.gotmpl"), []byte(local), 0o600))

	cmd, err := newHelmDocsCommand(helmDocs)
	require.NoError(t, err)
	cmd.SetArgs([]string{"-c", root, "--template-left-delimiter", "[[", "--template-right-delimiter", "]]",
		"-t", "./shared.gotmpl", "-t", "missing.gotmpl", "-t", "local.gotmpl"})
	require.NoError(t, cmd.Execute())
	doc, err := os.ReadFile(filepath.Join(root, "README.md"))
	require.NoError(t, err)
	require.Contains(t, string(doc), "{{ .Values.image }}\nskip-version-footer\n# Custom 0.1.0")
	require.Contains(t, string(doc), "unit test for skipping the version footer")
}

func TestInvalidTemplateDelimiters(t *testing.T) {
	t.Cleanup(viper.Reset)
	root := t.TempDir()
	for _, flags := range [][]string{
		{"--template-left-delimiter=[["},
		{"--template-left-delimiter=[[", "--template-right-delimiter= "},
		{"--template-left-delimiter=%%", "--template-right-delimiter=%%"},
	} {
		viper.Reset()
		cmd, err := newHelmDocsCommand(helmDocs)
		require.NoError(t, err)
		cmd.SetArgs(append([]string{"-c", root}, flags...))
		require.ErrorContains(t, cmd.Execute(), "--template-left-delimiter and --template-right-delimiter")
	}
}

func TestOmitParentDefaultsDependencyValues(t *testing.T) {
	t.Setenv("HELM_DOCS_OMIT_PARENT_DEFAULTS", "")
	t.Setenv("HELM_DOCS_IGNORE_NON_DESCRIPTIONS", "")
	t.Setenv("HELM_DOCS_DOCUMENT_DEPENDENCY_VALUES", "")
	t.Cleanup(viper.Reset)

	root := t.TempDir()
	depDir := filepath.Join(root, "charts", "cache")
	require.NoError(t, os.MkdirAll(depDir, 0o755))

	require.NoError(t, os.WriteFile(
		filepath.Join(root, "Chart.yaml"), []byte(`apiVersion: v2
name: demo
version: 0.1.0
dependencies:
  - name: cache
    version: 0.1.0
    repository: file://./charts/cache
`), 0o600))

	require.NoError(t, os.WriteFile(
		filepath.Join(root, "values.yaml"),
		[]byte("# -- Application enabled.\nenabled: true\n"), 0o600))

	require.NoError(t, os.WriteFile(
		filepath.Join(depDir, "Chart.yaml"),
		[]byte("apiVersion: v2\nname: cache\nversion: 0.1.0\n"), 0o600))

	require.NoError(t, os.WriteFile(
		filepath.Join(depDir, "values.yaml"), []byte(`# -- Gateway settings.
gateway:
  # gateway.mode -- (string)
  mode: managed
`), 0o600))

	const template = `{{ range .Values }}{{ .Key }}={{ .Default }}{{ "\n" }}{{ end }}`

	for _, dir := range []string{root, depDir} {
		require.NoError(t, os.WriteFile(
			filepath.Join(dir, "README.md.gotmpl"),
			[]byte(template), 0o600))
	}

	run := func(t *testing.T, dir string, args ...string) map[string]string {
		t.Helper()
		viper.Reset()
		t.Cleanup(viper.Reset)

		cmd, err := newHelmDocsCommand(helmDocs)
		require.NoError(t, err)
		cmd.SetArgs(append([]string{"-c", root, "-g", dir}, args...))
		require.NoError(t, cmd.Execute())

		content, err := os.ReadFile(filepath.Join(dir, "README.md"))
		require.NoError(t, err)

		rows := make(map[string]string)
		for _, line := range strings.Split(strings.TrimSpace(string(content)), "\n") {
			key, value, found := strings.Cut(line, "=")
			require.True(t, found, "invalid rendered row: %q", line)
			require.NotContains(t, rows, key, "duplicate rendered row")
			rows[key] = value
		}
		return rows
	}

	const original = "`{\"mode\":\"managed\"}`"
	const leaf = "`\"managed\"`"

	t.Run("filtered", func(t *testing.T) {
		rows := run(t, root, "-u", "-x",
			"--ignore-non-descriptions", "--omit-parent-defaults")

		require.Contains(t, rows, "cache.gateway")
		require.Contains(t, rows, "cache.gateway.mode")
		require.Equal(t, leaf, rows["cache.gateway.mode"])
		require.Equal(t, "", rows["cache.gateway"], "dependency parent default")
	})

	t.Run("unfiltered", func(t *testing.T) {
		rows := run(t, root, "-u", "-x", "--omit-parent-defaults")

		require.Contains(t, rows, "cache.gateway")
		require.Contains(t, rows, "cache.gateway.mode")
		require.Empty(t, rows["cache.gateway"])
		require.Equal(t, leaf, rows["cache.gateway.mode"])
	})

	t.Run("omission disabled", func(t *testing.T) {
		rows := run(t, root, "-u", "-x",
			"--ignore-non-descriptions", "--omit-parent-defaults=false")

		require.Contains(t, rows, "cache.gateway")
		require.Contains(t, rows, "cache.gateway.mode")
		require.Equal(t, original, rows["cache.gateway"])
		require.Equal(t, leaf, rows["cache.gateway.mode"])
	})

	t.Run("dependencies disabled", func(t *testing.T) {
		rows := run(t, root, "-x",
			"--document-dependency-values=false", "--omit-parent-defaults")

		require.NotContains(t, rows, "cache.gateway")
		require.NotContains(t, rows, "cache.gateway.mode")
	})

	t.Run("standalone chart filtered", func(t *testing.T) {
		rows := run(t, depDir,
			"--ignore-non-descriptions", "--omit-parent-defaults")

		require.Contains(t, rows, "gateway")
		require.Equal(t, original, rows["gateway"])
		require.NotContains(t, rows, "gateway.mode")
	})
}

func TestNullDefault(t *testing.T) {
	root := t.TempDir()
	depDir := filepath.Join(root, "charts", "cache")
	require.NoError(t, os.MkdirAll(depDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "Chart.yaml"), []byte(`apiVersion: v2
name: demo
version: 0.1.0
dependencies:
  - name: cache
    version: 0.1.0
    repository: file://./charts/cache
`), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "values.yaml"), []byte(`# -- (int) Fixed port.
nodePort:
`), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(depDir, "Chart.yaml"), []byte("apiVersion: v2\nname: cache\nversion: 0.1.0\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(depDir, "values.yaml"), []byte("# -- Optional address.\naddress: null\n"), 0o600))

	readme := filepath.Join(root, "README.md")
	for _, tc := range []struct {
		name string
		env  string
		args []string
		want string
	}{
		{name: "default", want: "nil"},
		{name: "flag", args: []string{"--null-default=null"}, want: "null"},
		{name: "environment", env: "null", want: "null"},
		{name: "flag overrides environment", env: "null", args: []string{"--null-default=nil"}, want: "nil"},
		{name: "invalid flag", args: []string{"--null-default=unknown"}},
		{name: "invalid environment", env: "unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HELM_DOCS_NULL_DEFAULT", tc.env)
			viper.Reset()
			t.Cleanup(viper.Reset)
			if err := os.Remove(readme); !os.IsNotExist(err) {
				require.NoError(t, err)
			}
			cmd, err := newHelmDocsCommand(helmDocs)
			require.NoError(t, err)
			cmd.SetArgs(append([]string{"-c", root, "-g", root, "-u"}, tc.args...))
			err = cmd.Execute()
			if tc.want == "" {
				require.EqualError(t, err, `invalid --null-default value "unknown": expected nil or null`)
				return
			}
			require.NoError(t, err)
			doc, err := os.ReadFile(readme)
			require.NoError(t, err)
			out := string(doc)
			require.Contains(t, out, "| nodePort | int | `"+tc.want+"` | Fixed port. |")
			require.Contains(t, out, "| cache.address | string | `"+tc.want+"` | Optional address. |")
		})
	}
}

func TestOmitParentDefaults(t *testing.T) {
	t.Setenv("HELM_DOCS_OMIT_PARENT_DEFAULTS", "")
	t.Cleanup(viper.Reset)
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "Chart.yaml"), []byte("apiVersion: v2\nname: demo\nversion: 0.1.0\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "values.yaml"), []byte(`
# -- Gateway settings.
gateway:
  # -- Gateway mode.
  mode: managed
  # -- Listener settings.
  tls:
    # -- Enable TLS.
    enabled: false

# -- Partial settings.
partial:
  # -- Documented key.
  documented: true
  undocumented: 2

# -- Custom default parent.
# @default -- See values.yaml
customDefault:
  # -- Child setting.
  child: 1
`), 0o600))

	run := func(args ...string) string {
		t.Helper()
		viper.Reset()
		cmd, err := newHelmDocsCommand(helmDocs)
		require.NoError(t, err)
		cmd.SetArgs(append([]string{"-c", root}, args...))
		require.NoError(t, cmd.Execute())
		doc, err := os.ReadFile(filepath.Join(root, "README.md"))
		require.NoError(t, err)
		return string(doc)
	}

	defaultDoc := run()
	require.Contains(t, defaultDoc, "| gateway | object | `{\"mode\":\"managed\",\"tls\":{\"enabled\":false}}` | Gateway settings. |")
	require.Contains(t, defaultDoc, "| gateway.tls | object | `{\"enabled\":false}` | Listener settings. |")

	omittedDoc := run("--omit-parent-defaults")
	require.Contains(t, omittedDoc, "| gateway | object |  | Gateway settings. |")
	require.Contains(t, omittedDoc, "| gateway.mode | string | `\"managed\"` | Gateway mode. |")
	require.Contains(t, omittedDoc, "| gateway.tls | object |  | Listener settings. |")
	require.Contains(t, omittedDoc, "| gateway.tls.enabled | bool | `false` | Enable TLS. |")
	require.Contains(t, omittedDoc, "| partial | object | `{\"documented\":true,\"undocumented\":2}` | Partial settings. |")
	require.Contains(t, omittedDoc, "| customDefault | object | See values.yaml | Custom default parent. |")

	t.Setenv("HELM_DOCS_OMIT_PARENT_DEFAULTS", "true")
	envDoc := run()
	require.Contains(t, envDoc, "| gateway | object |  | Gateway settings. |")
	t.Setenv("HELM_DOCS_OMIT_PARENT_DEFAULTS", "")

	require.NoError(t, os.WriteFile(filepath.Join(root, "values.yaml"), []byte(`# -- Gateway settings.
gateway:
  # gateway.mode -- (string)
  mode: managed

# -- Hosts.
hosts:
  -
    # -- Host name.
    name: one
`), 0o600))
	filteredDoc := run("--ignore-non-descriptions", "--omit-parent-defaults")
	require.Contains(t, filteredDoc, "| gateway | object | `{\"mode\":\"managed\"}` | Gateway settings. |")
	require.NotContains(t, filteredDoc, "| gateway.mode |")
	require.Contains(t, filteredDoc, "| hosts | list | `[{\"name\":\"one\"}]` | Hosts. |")
	require.Contains(t, filteredDoc, "| hosts[0].name | string | `\"one\"` | Host name. |")
}

func runReviewRegressionFixture(t *testing.T, values string, args ...string) (string, error) {
	t.Helper()
	viper.Reset()
	t.Cleanup(viper.Reset)
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "Chart.yaml"), []byte("apiVersion: v2\nname: demo\nversion: 0.1.0\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "values.yaml"), []byte(values), 0o600))
	cmd, err := newHelmDocsCommand(helmDocs)
	require.NoError(t, err)
	cmd.SetArgs(append([]string{"-c", root}, args...))
	if err := cmd.Execute(); err != nil {
		return "", err
	}
	doc, err := os.ReadFile(filepath.Join(root, "README.md"))
	require.NoError(t, err)
	return string(doc), nil
}

func TestStandaloneTypePreservesLegacyPaths(t *testing.T) {
	doc, err := runReviewRegressionFixture(t, `# @type-custom -- Custom configuration.
"@type-custom": true
# @section-custom -- Custom section key.
"@section-custom": true
# -- Fixed port.
# @type -- int
port: null
`, "-x")
	require.NoError(t, err, "legacy keys must remain documented")
	require.Contains(t, doc, "Custom configuration.")
	require.Contains(t, doc, "Custom section key.")
	require.Contains(t, doc, "| port | int | `nil` | Fixed port. |")
}

func TestSectionOnlyDirectListOfMaps(t *testing.T) {
	for _, tc := range []struct{ name, values, missing string }{
		{"nested_list", "# @section -- Hosts\nhosts:\n  -\n    -\n      # -- Hostname.\n      name: example.com\n", "hosts"},
		{"aliased_nested_list", "# @ignore\nbase: &base\n  -\n    # -- Hostname.\n    name: example.com\n# @section -- Hosts\nhosts:\n  - *base\n", "hosts"},
		{"direct_list", "# @section -- Hosts\nhosts:\n  -\n    # -- Hostname.\n    name: example.com\n", ""},
		{"alias_of_list", "# @ignore\nbase: &base\n  -\n    # -- Hostname.\n    name: example.com\n# @section -- Hosts\nhosts: *base\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := runReviewRegressionFixture(t, tc.values, "-x", "--inherit-sections")
			if tc.missing != "" {
				require.ErrorContains(t, err, "values without documentation: \n"+tc.missing)
				return
			}
			require.NoError(t, err)
			require.Contains(t, doc, "| hosts[0].name |")
			require.NotContains(t, doc, "| hosts |")
		})
	}
}
