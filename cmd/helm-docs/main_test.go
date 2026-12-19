package main

import (
	"fmt"
	"os"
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

func TestResolveVersion(t *testing.T) {
	require.Equal(t, "1.2.3", resolveVersion("1.2.3", "v1.2.4"))
	require.Equal(t, "1.2.4", resolveVersion("", "v1.2.4"))
	require.Empty(t, resolveVersion("", "(devel)"))
	require.Empty(t, resolveVersion("", "v1.2.5-0.20261217000000-abcdef123456"))
	require.Empty(t, resolveVersion("", "v1.2.4+dirty"))
}

func TestVersionFooter(t *testing.T) {
	t.Setenv("HELM_DOCS_SKIP_VERSION_FOOTER", "")
	previousVersion := version
	t.Cleanup(func() { version = previousVersion })

	for _, tc := range []struct {
		name, buildVersion   string
		flags                []string
		skipFooterVersionEnv string
		link                 string
	}{
		{"default", "1.2.3", nil, "", "[helm-docs v1.2.3](https://github.com/norwoodj/helm-docs/releases/v1.2.3)"},
		{"without version", "1.2.3", []string{"--skip-footer-version"}, "", "[helm-docs](https://github.com/norwoodj/helm-docs)"},
		{"hidden", "1.2.3", []string{"--skip-version-footer"}, "", ""},
		{"unversioned build", "", nil, "true", "[helm-docs](https://github.com/norwoodj/helm-docs)"},
		{"hidden takes priority", "1.2.3", []string{"--skip-version-footer", "--skip-footer-version"}, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HELM_DOCS_SKIP_FOOTER_VERSION", tc.skipFooterVersionEnv)
			version = tc.buildVersion
			t.Cleanup(viper.Reset)
			root := t.TempDir()
			require.NoError(t, os.CopyFS(root, os.DirFS(filepath.Join("testdata", "skip-version-footer"))))
			cmd, err := newHelmDocsCommand(helmDocs)
			require.NoError(t, err)
			cmd.SetArgs(append([]string{"--chart-search-root", root}, tc.flags...))
			require.NoError(t, cmd.Execute())

			doc, err := os.ReadFile(filepath.Join(root, "README.md"))
			require.NoError(t, err)
			_, footer, found := strings.Cut(string(doc), "Autogenerated from chart metadata using ")
			require.Equal(t, tc.link != "", found)
			require.Equal(t, tc.link, strings.TrimSpace(footer))
		})
	}
}
