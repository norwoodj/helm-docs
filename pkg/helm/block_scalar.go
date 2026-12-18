package helm

import (
	"regexp"
	"strings"
)

// blockScalarTracker reports which lines belong to the content of a YAML
// literal (|) or folded (>) scalar. Text inside those scalars is data, even
// when a line starts with "#", so it must not be read as a helm-docs comment.
type blockScalarTracker struct {
	active        bool
	parentIndent  int
	contentIndent int // -1 until the first non-empty content line picks it
	keyIndents    []int
}

const (
	blockIndicatorPattern = `[|>](?:[+-][1-9]|[1-9][+-]|[+-]|[1-9])?`
	blockPropsPattern     = `(?:(?:[&*][^\s]+|![^\s]+)\s+)*`
)

var (
	bareIndicatorRe = regexp.MustCompile(`^` + blockIndicatorPattern + `$`)
	blockValueRe    = regexp.MustCompile(`^` + blockPropsPattern + `(` + blockIndicatorPattern + `)$`)
	seqIndicatorRe  = regexp.MustCompile(`^-\s+` + blockPropsPattern + `(` + blockIndicatorPattern + `)$`)
)

type blockHeader struct {
	bare         bool
	parentIndent int
	explicit     int
}

// feed returns true when line is inside a block scalar and is not itself the
// "|" or ">" header.
func (t *blockScalarTracker) feed(line string) bool {
	if t.active && t.inside(line) {
		return true
	}

	if header, ok := parseBlockHeader(line); ok {
		t.active = true
		if header.bare {
			t.parentIndent = t.enclosingIndent(leadingSpaces(stripYAMLLineComment(line)))
		} else {
			t.parentIndent = header.parentIndent
		}
		if header.explicit > 0 {
			t.contentIndent = explicitContentIndent(t.parentIndent, header.explicit)
		} else {
			t.contentIndent = -1
		}
	}
	t.noteKey(line)
	return false
}

// inside reports whether line continues the open block. A line that ends the
// block clears t.active and returns false so the caller can parse it normally.
func (t *blockScalarTracker) inside(line string) bool {
	if strings.TrimSpace(line) == "" {
		return true
	}
	indent := leadingSpaces(line)
	if t.contentIndent < 0 {
		minIndent := t.parentIndent + 1
		if minIndent < 1 {
			minIndent = 1
		}
		if indent < minIndent {
			t.active = false
			return false
		}
		t.contentIndent = indent
		return true
	}
	if indent < t.contentIndent {
		t.active = false
		return false
	}
	return true
}

func (t *blockScalarTracker) enclosingIndent(pipeIndent int) int {
	parent := -1
	for _, indent := range t.keyIndents {
		if indent < pipeIndent && indent > parent {
			parent = indent
		}
	}
	return parent
}

func (t *blockScalarTracker) noteKey(line string) {
	if header, ok := parseBlockHeader(line); ok && header.bare {
		return
	}
	uncommented := stripYAMLLineComment(line)
	if strings.TrimSpace(uncommented) == "" {
		return
	}
	indent := leadingSpaces(uncommented)
	for len(t.keyIndents) > 0 && t.keyIndents[len(t.keyIndents)-1] >= indent {
		t.keyIndents = t.keyIndents[:len(t.keyIndents)-1]
	}
	t.keyIndents = append(t.keyIndents, indent)
}

func explicitContentIndent(parent, explicit int) int {
	// At the root the YAML scanner has no parent indent, so "|2" means column 2.
	if parent < 0 {
		return explicit
	}
	return parent + explicit
}

func parseBlockHeader(line string) (blockHeader, bool) {
	trimmed := strings.TrimRight(stripYAMLLineComment(line), " \t")
	if trimmed == "" {
		return blockHeader{}, false
	}
	indent := leadingSpaces(trimmed)
	body := trimmed[indent:]

	if bareIndicatorRe.MatchString(body) {
		return blockHeader{bare: true, explicit: indicatorExplicit(body)}, true
	}
	if colon := valueColon(trimmed); colon >= 0 {
		rest := strings.TrimLeft(trimmed[colon+1:], " \t")
		if match := blockValueRe.FindStringSubmatch(rest); match != nil {
			return blockHeader{
				parentIndent: keyColumn(trimmed, colon),
				explicit:     indicatorExplicit(match[1]),
			}, true
		}
	}
	if match := seqIndicatorRe.FindStringSubmatch(body); match != nil {
		return blockHeader{parentIndent: indent, explicit: indicatorExplicit(match[1])}, true
	}
	return blockHeader{}, false
}

// keyColumn is the column of the mapping key that owns the scalar. For
// "- name: |" that is the column of "name", not the column of "-".
func keyColumn(trimmed string, colon int) int {
	keyPart := trimmed[:colon]
	indent := leadingSpaces(keyPart)
	body := strings.TrimRight(keyPart[indent:], " \t")
	if body == "-" || strings.HasPrefix(body, "- ") {
		rest := keyPart[indent+1:]
		spaces := len(rest) - len(strings.TrimLeft(rest, " "))
		if strings.TrimLeft(rest, " ") == "" {
			return indent
		}
		return indent + 1 + spaces
	}
	return indent
}

func indicatorExplicit(indicator string) int {
	for _, c := range indicator {
		if c >= '1' && c <= '9' {
			return int(c - '0')
		}
	}
	return 0
}

func leadingSpaces(s string) int {
	n := 0
	for n < len(s) && s[n] == ' ' {
		n++
	}
	return n
}

// stripYAMLLineComment removes an unquoted trailing comment. A "#" starts a
// comment only at the beginning of the line or after whitespace.
func stripYAMLLineComment(line string) string {
	inSingle := false
	inDouble := false
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '\'':
			if inDouble {
				continue
			}
			if inSingle && i+1 < len(line) && line[i+1] == '\'' {
				i++
				continue
			}
			inSingle = !inSingle
		case '"':
			if inSingle {
				continue
			}
			if inDouble && i > 0 && line[i-1] == '\\' {
				continue
			}
			inDouble = !inDouble
		case '#':
			if inSingle || inDouble {
				continue
			}
			if i == 0 || line[i-1] == ' ' || line[i-1] == '\t' {
				return strings.TrimRight(line[:i], " \t")
			}
		}
	}
	return strings.TrimRight(line, " \t")
}

// valueColon returns the index of the key/value separator on a single line.
func valueColon(line string) int {
	inSingle := false
	inDouble := false
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '\'':
			if inDouble {
				continue
			}
			if inSingle && i+1 < len(line) && line[i+1] == '\'' {
				i++
				continue
			}
			inSingle = !inSingle
		case '"':
			if inSingle {
				continue
			}
			if inDouble && i > 0 && line[i-1] == '\\' {
				continue
			}
			inDouble = !inDouble
		case ':':
			if inSingle || inDouble {
				continue
			}
			if i+1 == len(line) || line[i+1] == ' ' || line[i+1] == '\t' {
				return i
			}
		}
	}
	return -1
}
