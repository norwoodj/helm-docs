// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/require"
)

func writeFile(t *testing.T, filename, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filename, []byte(content), 0o600))
}

func readFile(t *testing.T, filename string) string {
	t.Helper()
	data, err := os.ReadFile(filename)
	require.NoError(t, err)
	return string(data)
}

func TestManifest(t *testing.T) {
	manifest := filepath.Join(t.TempDir(), "corpus.yaml")
	sha := strings.Repeat("a", 40)
	header := "version: 1\nrepositories:\n"
	entry := "- name: fixture\n  repo: owner/charts\n  commit: " + sha + "\n"
	valid := header + entry
	invalid := []string{
		header + "  []", strings.Replace(valid, "version: 1", "version: 2", 1), valid + entry, valid + "---\nversion: 1",
		valid + "  unexpected: 1", valid + "  expected: {unexpected: 1}", valid + "  url: -x", valid + "  url: '  '", valid + "  url:",
		valid + "  expected: {discovered: -1}", valid + "  expected: {skipped: [a, ./a]}",
		strings.Replace(valid, "owner/charts", "a/b/c", 1), strings.Replace(valid, "owner/charts", "", 1),
	}
	for _, name := range []string{".", "..", "../bad", "a/b", "a b", "-option", ""} {
		invalid = append(invalid, strings.Replace(valid, "fixture", name, 1))
	}
	for _, commit := range []string{"abcdef0", strings.Repeat("z", 40), strings.ToUpper(sha)} {
		invalid = append(invalid, strings.Replace(valid, sha, commit, 1))
	}
	for _, skip := range []string{"../a", "a/../b", "/tmp/file", `a\..\b`, `C:\file`} {
		invalid = append(invalid, valid+"  expected: {skipped: ['"+skip+"']}")
	}
	for _, arg := range []string{"--", "chart", "--help", "-h", "--version", "-v", "--check", "--diff", "-d", "-du", "--dry-run=false", "-l", "--log-level=debug", "--unknown", "-u=1", "-c", "-c, --diff"} {
		invalid = append(invalid, valid+"  args: ["+arg+"]")
	}
	for _, input := range invalid {
		writeFile(t, manifest, input)
		_, err := loadCorpus(manifest)
		require.Error(t, err, "unexpectedly accepted %q", input)
	}
	writeFile(t, manifest, valid+"  args: [-u, -x=false, --skip-version-footer=true, -c, charts, --output-file=README.md]\n  expected: {skipped: ['./charts\\crds', a]}")
	corpus, err := loadCorpus(manifest)
	require.NoError(t, err)
	for _, filter := range [][]string{{}, {""}, {"missing"}, {"fixture", "missing"}} {
		_, err := corpus.Filter(filter)
		require.Error(t, err)
	}
	entries, err := corpus.Filter([]string{"fixture"})
	require.NoError(t, err)
	require.Equal(t, "https://github.com/owner/charts.git", entries[0].cloneURL())
	require.Equal(t, []string{"a", "charts/crds"}, entries[0].Expected.Skipped)
}

// The default branch is empty. Only the pinned commit on the charts branch has the fixtures.
func localCorpus(t *testing.T, names ...string) Config {
	t.Helper()
	dir := t.TempDir()
	bare := filepath.Join(dir, "charts.git")
	git := func(input string, args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = dir
		cmd.Stdin = strings.NewReader(input)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		require.NoError(t, err, stderr.String())
		return strings.TrimSpace(string(out))
	}
	git("", "init", "--bare", "--quiet", "--initial-branch=main", bare)
	git("", "-C", bare, "config", "uploadpack.allowAnySHA1InWant", "true")
	var stream strings.Builder
	for _, branch := range []string{"main", "charts"} {
		fmt.Fprintf(&stream, "commit refs/heads/%s\ncommitter Fixture <fixture@example.org> 1000000000 +0000\ndata 4\ntest\n", branch)
		if branch == "main" {
			stream.WriteString("\n")
		}
	}
	chart := "apiVersion: v2\nname: sample\nversion: 1.0.0\n"
	for path, data := range map[string]string{
		"charts/app/Chart.yaml": chart, "charts/app/values.yaml": "enabled: true\n",
		"charts/app/charts/crds/Chart.yaml": strings.Replace(chart, "sample", "crds", 1),
		"ignored/Chart.yaml":                chart, "ignored/values.yaml": "ignored: true\n", ".helmdocsignore": "ignored\n",
		"AGENTS.md": "sample\n", "CLAUDE.md": "AGENTS.md",
	} {
		mode := "100644"
		if path == "CLAUDE.md" {
			mode = "120000"
		}
		fmt.Fprintf(&stream, "M %s inline %s\ndata %d\n%s\n", mode, path, len(data), data)
	}
	git(stream.String()+"\n", "-C", bare, "fast-import", "--quiet")
	commit := git("", "-C", bare, "rev-parse", "charts")
	var manifest strings.Builder
	manifest.WriteString("version: 1\nrepositories:\n")
	for _, name := range names {
		fmt.Fprintf(&manifest, "- name: %s\n  repo: fixture\n  url: %q\n  commit: %s\n", name, bare, commit)
	}
	cfg := Config{ManifestPath: filepath.Join(dir, "manifest.yaml"), OutputDir: filepath.Join(dir, "report"), WorkDir: filepath.Join(dir, "work"), RepoTimeout: time.Minute, MaxSampleLines: 120, MaxListedFiles: 20, MaxSummaryBytes: 262144}
	writeFile(t, cfg.ManifestPath, manifest.String())
	return cfg
}

func wrapper(t *testing.T, script string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "helm-docs")
	writeFile(t, bin, "#!/bin/sh\nset -eu\n"+script+"\n")
	require.NoError(t, os.Chmod(bin, 0o750))
	return bin
}

const success = `echo 'Found Chart directories [charts/app]' >&2
echo 'Generating README Documentation for chart charts/app' >&2
`

func runFixture(t *testing.T, cfg Config) Result {
	t.Helper()
	report, err := run(t.Context(), cfg)
	require.NoError(t, err)
	require.Len(t, report.Repositories, 1)
	result := report.Repositories[0]
	require.Equal(t, result.Passed, report.Passed)
	return result
}

func TestRealHelmDocs(t *testing.T) {
	cfg := localCorpus(t, "fixture")
	writeFile(t, cfg.ManifestPath, readFile(t, cfg.ManifestPath)+"  expected: {discovered: 2, skipped: [charts/app/charts/crds]}\n")
	dir := filepath.Dir(cfg.ManifestPath)
	build := exec.CommandContext(t.Context(), "go", "build", "-buildvcs=false", "-o", filepath.Join(dir, "helm-docs"), "../../cmd/helm-docs")
	build.Env = append(os.Environ(), "GOPROXY=off", "GOSUMDB=off")
	output, err := build.CombinedOutput()
	require.NoError(t, err, string(output))
	t.Chdir(dir)
	t.Setenv("HELM_DOCS_CHART_SEARCH_ROOT", "nonexistent")
	t.Setenv("HELM_DOCS_OUTPUT_FILE", "wrong.md")
	t.Setenv("HELM_DOCS_LOG_LEVEL", "error")
	require.Zero(t, runCLI([]string{"--manifest", "manifest.yaml", "--candidate", "./helm-docs", "--baseline", "helm-docs", "--keep-work-dir", "--work-dir", "work", "--output-dir", "report", "--repos", "fixture"}))
	var report Report
	require.NoError(t, json.Unmarshal([]byte(readFile(t, "report/results.json")), &report))
	result := report.Repositories[0]
	require.True(t, report.Passed)
	require.Equal(t, 1, result.ModifiedFromUpstream)
	for _, s := range []Stage{result.Candidate, result.Check, result.CheckDiff, result.Baseline} {
		require.Equal(t, "passed", s.Status)
		require.Equal(t, 2, s.Diagnostics.Discovered)
		require.Equal(t, 1, s.Diagnostics.Attempted)
		require.Equal(t, []string{"charts/app/charts/crds"}, s.Diagnostics.Skipped)
	}
	dirs, err := filepath.Glob("work/ecosystem-e2e-*/fixture")
	require.NoError(t, err)
	require.Len(t, dirs, 1)
	candidate := filepath.Join(dirs[0], "candidate")
	link, err := os.Readlink(filepath.Join(candidate, "CLAUDE.md"))
	require.NoError(t, err)
	require.Equal(t, "AGENTS.md", link)
	require.FileExists(t, filepath.Join(candidate, "charts/app/README.md"))
	require.NoFileExists(t, filepath.Join(candidate, "ignored/README.md"))
	require.NoFileExists(t, filepath.Join(dirs[0], "source/charts/app/README.md"))
	require.DirExists(t, filepath.Join(candidate, ".git"))
	require.Empty(t, readFile(t, "report/diffs/fixture.patch"))
}

func TestCandidateFailures(t *testing.T) {
	cfg := localCorpus(t, "fixture")
	for _, tc := range []struct {
		label, script string
		check, diff   int
		wantSummary   string
	}{
		{"check", `if [ "$#" = 1 ]; then exit 1; fi`, 1, 0, "final error in stderr"},
		{"diff", `if [ "$#" = 2 ]; then printf '%s\n' '-old' '+new'; exit 2; fi`, 0, 2, "```diff\n-old\n+new\n```"},
		{"both", `exit "$#"`, 1, 2, "Generation and `--check` disagree"},
		{"stdout", `if [ "$#" = 2 ]; then echo unexpected; fi`, 0, 0, "Generation and `--check` disagree"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			cfg.CandidateBin = wrapper(t, success+tc.script)
			result := runFixture(t, cfg)
			require.False(t, result.Passed)
			require.Equal(t, tc.check, *result.Check.ExitCode)
			require.Equal(t, tc.diff, *result.CheckDiff.ExitCode)
			summary := readFile(t, filepath.Join(cfg.OutputDir, "summary.md"))
			require.Contains(t, summary, tc.wantSummary)
			require.Contains(t, summary, "Reproduce locally: `make test-ecosystem ECOSYSTEM_ARGS='--repos fixture --keep-work-dir'`")
			require.NotContains(t, summary, "in the artifact")
		})
	}
	for _, message := range []string{"Found Chart directories []", "missing discovery", "Found Chart directories [x]"} {
		cfg.CandidateBin = wrapper(t, "echo '"+message+"' >&2")
		result := runFixture(t, cfg)
		require.False(t, result.Passed)
		require.Contains(t, result.Candidate.Error, "insufficient coverage")
		require.Contains(t, readFile(t, filepath.Join(cfg.OutputDir, "summary.md")), "Check chart discovery")
		if message == "missing discovery" {
			require.Equal(t, -1, result.Candidate.Diagnostics.Discovered)
		}
	}
	cfg.CandidateBin = wrapper(t, success+`if [ "$#" = 1 ]; then
 echo changed > added
 chmod +x AGENTS.md
 ln -sf missing CLAUDE.md
elif [ "$#" = 2 ]; then
 echo more >> added
fi`)
	cfg.BaselineBin = wrapper(t, success)
	result := runFixture(t, cfg)
	require.False(t, result.Passed)
	require.True(t, result.CheckMutatedTree)
	require.True(t, result.CheckDiffOnMutatedTree)
	require.Equal(t, []string{"AGENTS.md", "CLAUDE.md", "added"}, result.Check.MutatedPaths)
	require.Equal(t, []string{"added"}, result.CheckDiff.MutatedPaths)
	require.Contains(t, readFile(t, filepath.Join(cfg.OutputDir, "summary.md")), "must be read-only. Modified paths: AGENTS.md, CLAUDE.md, added")
	require.Equal(t, "passed", result.Comparison.Status)
	require.Empty(t, result.Changes.paths())
}

func TestBaselineIntegrity(t *testing.T) {
	cfg := localCorpus(t, "fixture")
	cfg.CandidateBin = wrapper(t, success)
	for _, message := range []string{
		"level=error msg=failed",
		"level=warning Error generating gotemplates for chart app: invalid template",
		"level=warning Error generating template data for chart app: invalid data",
		"level=warning Could not open chart README file app/README.md, skipping chart",
		"level=warning Error closing documentation file app/README.md: write failed",
		"level=warning Error generating documentation for chart app: invalid template",
		"level=warning Error generating documentation file for chart app: write failed",
		"level=warning Error evaluating dependency values for chart app, skipping: invalid dependency",
		"level=warning Error parsing information for chart app, skipping: yaml: line 2: did not find expected key",
		"level=warning Error parsing information for chart app, skipping: stat app/other-values.yaml: no such file or directory",
	} {
		cfg.BaselineBin = wrapper(t, success+"echo '"+message+"' >&2")
		result := runFixture(t, cfg)
		require.False(t, result.Passed, message)
		require.True(t, result.BaselineIncomplete)
		require.Zero(t, *result.Baseline.ExitCode)
		require.Equal(t, "failed", result.Comparison.Status)
		require.Contains(t, readFile(t, filepath.Join(cfg.OutputDir, "summary.md")), "--baseline /path/to/helm-docs")
	}
}

func TestBaselineMissingValuesFile(t *testing.T) {
	cfg := localCorpus(t, "fixture")
	cfg.CandidateBin = wrapper(t, success)
	manifest := readFile(t, cfg.ManifestPath)
	for _, tc := range []struct{ args, missing string }{
		{"[]", "charts/crds/values.yaml"},
		{"[-f, custom.yaml]", "charts/crds/custom.yaml"},
		{"[-f=custom.yaml]", "charts/crds/custom.yaml"},
		{"[--values-file, custom.yaml]", "charts/crds/custom.yaml"},
		{"[--values-file=custom.yaml]", "charts/crds/custom.yaml"},
		{"[-f, old.yaml, --values-file=./config/custom.yaml]", `charts\crds\config\custom.yaml`},
		{"[--values-file=old.yaml, -f, 'config\\custom.yaml']", "charts/crds/config/custom.yaml"},
	} {
		writeFile(t, cfg.ManifestPath, manifest+"  args: "+tc.args+"\n")
		cfg.BaselineBin = wrapper(t, success+"printf '%s\\n' 'level=warning Error parsing information for chart charts/crds, skipping: stat "+tc.missing+": no such file or directory' >&2")
		result := runFixture(t, cfg)
		require.True(t, result.Passed, "%s: %s", tc.args, result.Baseline.Error)
		require.False(t, result.BaselineIncomplete)
		require.Equal(t, []string{"charts/crds"}, result.Baseline.Diagnostics.Skipped)
		require.Equal(t, "passed", result.Comparison.Status)
	}
}

func TestPermissionOnlyPatch(t *testing.T) {
	cfg := localCorpus(t, "fixture")
	cfg.BaselineBin = wrapper(t, success+"chmod 0644 AGENTS.md")
	cfg.CandidateBin = wrapper(t, success+"chmod 0640 AGENTS.md")
	result := runFixture(t, cfg)
	require.True(t, result.Passed, result.Comparison.Error)
	require.Equal(t, []string{"AGENTS.md"}, result.Changes.Changed)
	patch := readFile(t, filepath.Join(cfg.OutputDir, "diffs/fixture.patch"))
	require.Contains(t, patch, "--- a/AGENTS.md\n+++ b/AGENTS.md")
	require.Contains(t, patch, "-regular 0644 ")
	require.Contains(t, patch, "+regular 0640 ")
}

func TestPatchAndSummary(t *testing.T) {
	cfg := localCorpus(t, "fixture")
	cfg.CandidateBin = wrapper(t, success+`if [ "$#" = 0 ]; then
 echo added > added.md
 echo new > changed.md
 ln -sf elsewhere CLAUDE.md
 ln -s missing type
 printf '\140\140\140\n' > long.md
 printf '%070000d\n' 1 >> long.md
fi`)
	cfg.BaselineBin = wrapper(t, success+`echo removed > removed.md
echo old > changed.md
echo text > type`)
	report, err := run(t.Context(), cfg)
	require.NoError(t, err)
	require.True(t, report.Passed, report.Repositories[0].Comparison.Error)
	result := report.Repositories[0]
	require.Equal(t, []string{"added.md", "long.md"}, result.Changes.Added)
	require.Equal(t, []string{"removed.md"}, result.Changes.Removed)
	require.Equal(t, []string{"CLAUDE.md", "changed.md", "type"}, result.Changes.Changed)
	require.Equal(t, 5, result.ModifiedFromUpstream)
	patchPath := filepath.Join(cfg.OutputDir, "diffs/fixture.patch")
	patch := readFile(t, patchPath)
	for _, fragment := range []string{"--- /dev/null\n+++ b/added.md", "--- a/removed.md\n+++ /dev/null", "--- a/changed.md\n+++ b/changed.md", "-old\n+new", "-symlink -> \"AGENTS.md\"\n+symlink -> \"elsewhere\"", "+symlink -> \"missing\"", strings.Repeat("0", 69999)} {
		require.Contains(t, patch, fragment)
	}
	require.NotContains(t, patch, "baseline/")
	require.NotContains(t, patch, "candidate/")
	summary := report.RenderMarkdown(cfg)
	require.NotContains(t, summary, "in the artifact")
	require.Contains(t, summary, "````diff")
	require.Contains(t, summary, strings.Repeat("0", 69999))
	report.Repositories[0].Name = "test|line\n2"
	require.Contains(t, report.RenderMarkdown(cfg), "test\\|line<br>2")
	report.Repositories[0].Name = "fixture"
	for _, budget := range []int{1, 40, 500, 1500, 65536} {
		cfg.MaxSummaryBytes = budget
		summary = report.RenderMarkdown(cfg)
		require.LessOrEqual(t, len(summary), budget)
		require.True(t, utf8.ValidString(summary))
		if budget >= 1500 {
			require.Contains(t, summary, "diffs/fixture.patch")
			require.Contains(t, summary, "truncated")
		}
	}
	require.Equal(t, patch, readFile(t, patchPath))
}

func TestContinueAfterFailure(t *testing.T) {
	cfg := localCorpus(t, "first", "second")
	cfg.CandidateBin = wrapper(t, success+`case "$PWD" in
 */first/candidate) if [ "$#" = 1 ]; then printf '%070000d\nError: missing chart values\n' 1 >&2; exit 1; fi ;;
esac`)
	require.Equal(t, 1, runCLI([]string{"--candidate", cfg.CandidateBin, "--manifest", cfg.ManifestPath, "--output-dir", cfg.OutputDir, "--work-dir", cfg.WorkDir}))
	var report Report
	require.NoError(t, json.Unmarshal([]byte(readFile(t, filepath.Join(cfg.OutputDir, "results.json"))), &report))
	require.False(t, report.Passed)
	require.Len(t, report.Repositories, 2)
	require.False(t, report.Repositories[0].Passed)
	require.True(t, report.Repositories[1].Passed)
	require.Contains(t, readFile(t, filepath.Join(cfg.OutputDir, "summary.md")), "Error: missing chart values")
	files, err := os.ReadDir(cfg.WorkDir)
	require.NoError(t, err)
	require.Empty(t, files)
}

func TestCheckoutExitCodes(t *testing.T) {
	cfg := localCorpus(t, "temporary", "healthy", "regression", "local")
	cfg.CandidateBin = wrapper(t, success+`case "$PWD" in */regression/candidate) exit 1 ;; esac`)
	git, err := exec.LookPath("git")
	require.NoError(t, err)
	t.Setenv("REAL_GIT", git)
	stub := wrapper(t, `case "$PWD $*" in
 */temporary*" fetch "*|*/local" init "*) echo 'fatal: connection reset by peer' >&2; exit 128 ;;
esac
exec "$REAL_GIT" "$@"`)
	require.NoError(t, os.Rename(stub, filepath.Join(filepath.Dir(stub), "git")))
	t.Setenv("PATH", filepath.Dir(stub)+string(os.PathListSeparator)+os.Getenv("PATH"))
	args := []string{"--candidate", cfg.CandidateBin, "--manifest", cfg.ManifestPath, "--output-dir", cfg.OutputDir}
	require.Equal(t, 75, runCLI(append(args, "--repos", "temporary,healthy")))
	require.Contains(t, readFile(t, filepath.Join(cfg.OutputDir, "summary.md")), "CI retries exit 75")
	require.Equal(t, 1, runCLI(append(args, "--repos", "local")))
	require.Contains(t, readFile(t, filepath.Join(cfg.OutputDir, "summary.md")), "git init: exit status 128")
	require.Equal(t, 1, runCLI(append(args, "--repos", "temporary,healthy,regression")))
	var report Report
	require.NoError(t, json.Unmarshal([]byte(readFile(t, filepath.Join(cfg.OutputDir, "results.json"))), &report))
	require.True(t, report.Repositories[0].CheckoutTransient)
	require.True(t, report.Repositories[1].Passed)
	require.Equal(t, "failed", report.Repositories[2].Candidate.Status)
}

func TestTimeoutAndRetry(t *testing.T) {
	for _, message := range []string{"not our ref", "bad object", "does not appear to be a git repository", "no such file or directory", "unrecognized failure"} {
		require.False(t, transientFetch(message))
	}
	for _, message := range []string{"fatal: early EOF", "The requested URL returned error: 502", "Connection reset by peer"} {
		require.True(t, transientFetch(message))
	}
	cfg := localCorpus(t, "first", "second")
	cfg.RepoTimeout = 3 * time.Second
	cfg.CandidateBin = wrapper(t, success+`case "$PWD" in */first/candidate) exec sleep 120 ;; esac`)
	report, err := run(t.Context(), cfg)
	require.NoError(t, err)
	require.False(t, report.Passed)
	require.Equal(t, "timed_out", report.Repositories[0].Candidate.Status)
	require.Equal(t, 1, report.exitCode())
	require.Equal(t, "not_run", report.Repositories[0].Check.Status)
	require.True(t, report.Repositories[1].Passed)
	cfg.Repos = []string{"first"}
	writeFile(t, cfg.ManifestPath, strings.ReplaceAll(readFile(t, cfg.ManifestPath), "charts.git", "absent.git"))
	report, err = run(t.Context(), cfg)
	require.NoError(t, err)
	require.Equal(t, 1, report.exitCode())
	result := report.Repositories[0]
	require.Len(t, result.FetchExitCodes, 1)
	require.Equal(t, "failed", result.Checkout.Status)
	require.False(t, result.CheckoutTransient)
	require.Contains(t, readFile(t, filepath.Join(cfg.OutputDir, "summary.md")), "40-character commit SHA")
}

func TestReuseOutputDirCleansStaleArtifacts(t *testing.T) {
	cfg := localCorpus(t, "alpha", "beta")
	cfg.CandidateBin = wrapper(t, success+`if [ "$#" = 0 ]; then echo new > changed.md; fi`)
	cfg.BaselineBin = wrapper(t, success+`echo old > changed.md`)

	// Run 1: alpha with baseline produces logs and diffs/alpha.patch.
	cfg.Repos = []string{"alpha"}
	require.True(t, runFixture(t, cfg).Passed)
	require.FileExists(t, filepath.Join(cfg.OutputDir, "diffs", "alpha.patch"))
	require.FileExists(t, filepath.Join(cfg.OutputDir, "logs", "alpha-baseline.stdout.log"))

	// Seed unrelated user files and subdirectories that must survive reuse.
	userFiles := map[string]string{
		"README.md":                         "user readme\n",
		"logs/notes.txt":                    "notes\n",
		"logs/subdir/alpha-init.stdout.log": "nested log\n",
		"diffs/notes.txt":                   "notes\n",
		"diffs/subdir/alpha.patch":          "nested patch\n",
	}
	for rel, content := range userFiles {
		full := filepath.Join(cfg.OutputDir, rel)
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
		writeFile(t, full, content)
	}

	// Run 2: beta without baseline must clear stale alpha logs and patch, keeping user files.
	cfg.BaselineBin = ""
	cfg.Repos = []string{"beta"}
	require.True(t, runFixture(t, cfg).Passed)
	require.NoFileExists(t, filepath.Join(cfg.OutputDir, "diffs", "alpha.patch"))
	matches, err := filepath.Glob(filepath.Join(cfg.OutputDir, "logs", "alpha-*.log"))
	require.NoError(t, err)
	require.Empty(t, matches)
	require.FileExists(t, filepath.Join(cfg.OutputDir, "logs", "beta-candidate.stdout.log"))
	for rel, want := range userFiles {
		require.Equal(t, want, readFile(t, filepath.Join(cfg.OutputDir, rel)))
	}

	// Invalid invocation must not clear existing reports or logs.
	savedResults := readFile(t, filepath.Join(cfg.OutputDir, "results.json"))
	cfg.Repos = []string{"nonexistent"}
	_, err = run(t.Context(), cfg)
	require.Error(t, err)
	require.Equal(t, savedResults, readFile(t, filepath.Join(cfg.OutputDir, "results.json")))
	require.FileExists(t, filepath.Join(cfg.OutputDir, "logs", "beta-candidate.stdout.log"))
}
