package document

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFormatDiffPath(t *testing.T) {
	path, err := formatDiffPath("./charts", "./charts/app/docs.md")
	require.NoError(t, err)
	require.Equal(t, "app/docs.md", path)
	path, err = formatDiffPath(".", "./README.md")
	require.NoError(t, err)
	require.Equal(t, "README.md", path)
	_, err = formatDiffPath("charts", "charts/../other/docs.md")
	require.ErrorContains(t, err, "outside chart search root")
	_, err = formatDiffPath(t.TempDir(), "README.md")
	require.ErrorContains(t, err, "README.md")
}

func TestUnifiedDiff(t *testing.T) {
	const gitHeader = "diff --git a/docs.md b/docs.md\n"
	const header = gitHeader + "--- a/docs.md\n+++ b/docs.md\n"
	const newFile = gitHeader + "new file mode 100644\n"
	const missing = newFile + "--- /dev/null\n+++ b/docs.md\n"
	const marker = "\\ No newline at end of file\n"
	const single = "@@ -1,1 +1,1 @@\n"
	long := strings.Repeat("a", 70*1024)
	for _, tc := range []struct {
		name, old, generated string
		missing              bool
		want                 string
	}{
		{"missing empty", "", "", true, newFile},
		{"missing", "", "one\ntwo\n", true, missing + "@@ -0,0 +1,2 @@\n+one\n+two\n"},
		{"existing empty", "", "one\n", false, header + "@@ -0,0 +1,1 @@\n+one\n"},
		{"delete all", "one\n", "", false, header + "@@ -1,1 +0,0 @@\n-one\n"},
		{"insert", "a\nc\n", "a\nb\nc\n", false, header + "@@ -1,2 +1,3 @@\n a\n+b\n c\n"},
		{"delete", "a\nb\nc\n", "a\nc\n", false, header + "@@ -1,3 +1,2 @@\n a\n-b\n c\n"},
		{"unicode", "旧\n", "新🌱\n", false, header + single + "-旧\n+新🌱\n"},
		{"old unterminated", "old", "new\n", false, header + single + "-old\n" + marker + "+new\n"},
		{"new unterminated", "old\n", "new", false, header + single + "-old\n+new\n" + marker},
		{"both unterminated", "old", "new", false, header + single + "-old\n" + marker + "+new\n" + marker},
		{"context unterminated", "a\nz", "b\nz", false, header + "@@ -1,2 +1,2 @@\n-a\n+b\n z\n" + marker},
		{"final newline only", "a", "a\n", false, header + single + "-a\n" + marker + "+a\n"},
		{"CRLF", "a\r\n", "a\n", false, header + single + "-a\r\n+a\n"},
		{"long line", long + "\n", "b\n", false, header + single + "-" + long + "\n+b\n"},
		{"repeated lines", "a\nx\nx\nb\n", "x\nx\nc\n", false, header + "@@ -1,4 +1,3 @@\n-a\n x\n x\n-b\n+c\n"},
		{"adjacent contexts", "a\n1\n2\n3\n4\n5\n6\nb\n", "c\n1\n2\n3\n4\n5\n6\nd\n", false,
			header + "@@ -1,8 +1,8 @@\n-a\n+c\n 1\n 2\n 3\n 4\n 5\n 6\n-b\n+d\n"},
		{"split contexts with offset", "1\n2\n3\n4\n5\n6\n7\nb\n", "a\n1\n2\n3\n4\n5\n6\n7\n", false,
			header + "@@ -1,3 +1,4 @@\n+a\n 1\n 2\n 3\n@@ -5,4 +6,3 @@\n 5\n 6\n 7\n-b\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := unifiedDiff("docs.md", []byte(tc.old), tc.missing, []byte(tc.generated))
			require.Equal(t, tc.want, string(got))
		})
	}
}

func TestUnifiedDiffGitApply(t *testing.T) {
	root := t.TempDir()
	var patch bytes.Buffer
	files := map[string]string{}
	add := func(path string, existing []byte, generated string) {
		t.Helper()
		if existing != nil {
			require.NoError(t, os.WriteFile(filepath.Join(root, path), existing, 0o644))
		}
		patch.Write(unifiedDiff(path, existing, existing == nil, []byte(generated)))
		files[path] = generated
	}
	add("new empty.md", nil, "")
	add("truncate.md", []byte("old\n"), "")
	add("new docs.md", nil, "new\n")
	add("existing docs.md", []byte("old"), "changed\n")
	if runtime.GOOS != "windows" {
		add("new\tfile.md", nil, "created\n")
		add("empty\nfile.md", nil, "")
		add("quoted \"name\" \\ tab\tline\n.md", []byte("old\n"), "updated\n")
	}
	for _, args := range [][]string{{"apply", "--check"}, {"apply"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		cmd.Stdin = bytes.NewReader(patch.Bytes())
		output, err := cmd.CombinedOutput()
		require.NoError(t, err, "%s: %s", cmd, output)
	}
	for path, want := range files {
		got, err := os.ReadFile(filepath.Join(root, path))
		require.NoError(t, err, "path %q", path)
		require.Equal(t, want, string(got), "path %q", path)
	}
}

func TestUnifiedDiffLargeReplacement(t *testing.T) {
	const prefix = "start\n1\n2\n3\n"
	const suffix = "4\n5\n6\nend\n"
	old := prefix + strings.Repeat("old\n", 5000) + suffix
	generated := prefix + strings.Repeat("new\n", 5000) + suffix
	want := "diff --git a/docs.md b/docs.md\n--- a/docs.md\n+++ b/docs.md\n@@ -2,5006 +2,5006 @@\n 1\n 2\n 3\n" +
		strings.Repeat("-old\n", 5000) + strings.Repeat("+new\n", 5000) + " 4\n 5\n 6\n"
	require.Equal(t, want, string(unifiedDiff("docs.md", []byte(old), false, []byte(generated))))
}
