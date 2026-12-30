package document

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
)

const (
	diffContext     = 3
	maxEditDistance = 2048
)

func formatDiffPath(chartSearchRoot, outputPath string) (string, error) {
	rel, err := filepath.Rel(chartSearchRoot, outputPath)
	if err != nil {
		return "", fmt.Errorf("cannot make diff path \"%s\" relative to chart search root \"%s\": %w", outputPath, chartSearchRoot, err)
	}
	if !filepath.IsLocal(rel) {
		return "", fmt.Errorf("cannot diff output \"%s\" outside chart search root \"%s\"", outputPath, chartSearchRoot)
	}
	return filepath.ToSlash(rel), nil
}

// Git reads quoted paths as bytes and accepts octal escapes for control bytes.
func quoteDiffPath(path string) string {
	if !strings.ContainsFunc(path, func(c rune) bool {
		return c < ' ' || c == 0x7f || c == '"' || c == '\\'
	}) {
		return path
	}
	var quoted strings.Builder
	quoted.WriteByte('"')
	for i := 0; i < len(path); i++ {
		c := path[i]
		switch {
		case c == '"' || c == '\\':
			quoted.WriteByte('\\')
			quoted.WriteByte(c)
		case c == '\t':
			quoted.WriteString("\\t")
		case c == '\n':
			quoted.WriteString("\\n")
		case c < ' ' || c == 0x7f:
			fmt.Fprintf(&quoted, "\\%03o", c)
		default:
			quoted.WriteByte(c)
		}
	}
	quoted.WriteByte('"')
	return quoted.String()
}

// unifiedDiff is called only for missing files or differing contents.
func unifiedDiff(displayPath string, existing []byte, existingMissing bool, generated []byte) []byte {
	var out bytes.Buffer
	oldPath := quoteDiffPath("a/" + displayPath)
	newPath := quoteDiffPath("b/" + displayPath)
	fmt.Fprintf(&out, "diff --git %s %s\n", oldPath, newPath)
	if existingMissing {
		out.WriteString("new file mode 100644\n")
		if len(generated) == 0 {
			return out.Bytes()
		}
		oldPath = "/dev/null"
	}
	fmt.Fprintf(&out, "--- %s\n+++ %s\n", oldPath, newPath)

	oldLines, newLines := diffLines(existing), diffLines(generated)
	changes := lineChanges(oldLines, newLines)
	for len(changes) > 0 {
		end := 1
		for end < len(changes) && changes[end].oldStart-changes[end-1].oldEnd <= 2*diffContext {
			end++
		}
		writeHunk(&out, oldLines, newLines, changes[:end])
		changes = changes[end:]
	}
	return out.Bytes()
}

func diffLines(data []byte) [][]byte {
	lines := bytes.SplitAfter(data, []byte{'\n'})
	if len(lines[len(lines)-1]) == 0 {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// Each change replaces a half-open range of old lines with a range of new lines.
type lineChange struct {
	oldStart, oldEnd int
	newStart, newEnd int
}

func lineChanges(oldLines, newLines [][]byte) []lineChange {
	prefix := 0
	oldEnd, newEnd := len(oldLines), len(newLines)
	for prefix < oldEnd && prefix < newEnd && bytes.Equal(oldLines[prefix], newLines[prefix]) {
		prefix++
	}
	for oldEnd > prefix && newEnd > prefix && bytes.Equal(oldLines[oldEnd-1], newLines[newEnd-1]) {
		oldEnd--
		newEnd--
	}

	edits := myersEdits(oldLines[prefix:oldEnd], newLines[prefix:newEnd])
	if edits == nil {
		return []lineChange{{prefix, oldEnd, prefix, newEnd}}
	}

	// Replay the path, grouping consecutive edits into one replacement.
	var changes []lineChange
	x, y := prefix, prefix
	for _, insert := range edits {
		for x < oldEnd && y < newEnd && bytes.Equal(oldLines[x], newLines[y]) {
			x++
			y++
		}
		if len(changes) == 0 || changes[len(changes)-1].oldEnd != x {
			changes = append(changes, lineChange{oldStart: x, newStart: y})
		}
		if insert {
			y++
		} else {
			x++
		}
		last := &changes[len(changes)-1]
		last.oldEnd, last.newEnd = x, y
	}
	return changes
}

// myersEdits returns the shortest sequence of insertions (true) and deletions
// after trimming common lines. A nil result means to replace the entire range.
func myersEdits(oldLines, newLines [][]byte) []bool {
	n, m := len(oldLines), len(newLines)
	if n == 0 || m == 0 || n-m > maxEditDistance || m-n > maxEditDistance {
		return nil
	}
	limit := min(n+m, maxEditDistance)
	// At distance d, the number of deletions indexes diagonal k = 2*deletes-d.
	// Visit in reverse so both predecessors still hold the previous distance's
	// furthest x. Storing only the choices bounds the trace to about 2 MiB.
	furthest := make([]int, limit+1)
	inserted := make([][]bool, limit+1)
	for d := 1; d <= limit; d++ {
		inserted[d] = make([]bool, d+1)
		for deletes := d; deletes >= 0; deletes-- {
			insert := deletes == 0 || (deletes < d && furthest[deletes-1] < furthest[deletes])
			inserted[d][deletes] = insert
			x := furthest[deletes]
			if !insert {
				x = furthest[deletes-1] + 1
			}
			y := x - (2*deletes - d)
			for x < n && y < m && bytes.Equal(oldLines[x], newLines[y]) {
				x++
				y++
			}
			furthest[deletes] = x
			if x == n && y == m {
				edits := make([]bool, d)
				for step := d; step > 0; step-- {
					edits[step-1] = inserted[step][deletes]
					if !edits[step-1] {
						deletes--
					}
				}
				return edits
			}
		}
	}
	return nil
}

func writeHunk(out *bytes.Buffer, oldLines, newLines [][]byte, changes []lineChange) {
	first, last := changes[0], changes[len(changes)-1]
	before := min(diffContext, first.oldStart)
	after := min(diffContext, len(oldLines)-last.oldEnd)
	oldStart, newStart := first.oldStart-before, first.newStart-before
	oldCount, newCount := last.oldEnd+after-oldStart, last.newEnd+after-newStart
	fmt.Fprintf(out, "@@ -%d,%d +%d,%d @@\n", oldStart+min(1, oldCount), oldCount, newStart+min(1, newCount), newCount)

	cursor := oldStart
	for _, change := range changes {
		writeDiffLines(out, ' ', oldLines[cursor:change.oldStart])
		writeDiffLines(out, '-', oldLines[change.oldStart:change.oldEnd])
		writeDiffLines(out, '+', newLines[change.newStart:change.newEnd])
		cursor = change.oldEnd
	}
	writeDiffLines(out, ' ', oldLines[cursor:cursor+after])
}

func writeDiffLines(out *bytes.Buffer, prefix byte, lines [][]byte) {
	for _, line := range lines {
		out.WriteByte(prefix)
		out.Write(line)
		if line[len(line)-1] != '\n' {
			out.WriteString("\n\\ No newline at end of file\n")
		}
	}
}
