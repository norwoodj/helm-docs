package helm

import (
	"strings"

	log "github.com/sirupsen/logrus"
	"go.yaml.in/yaml/v3"
)

const (
	PrefixComment = "# --"
)

// splitValueDescriptionLine splits a value description comment line into its optional
// legacy key path and description text. It recognizes `# -- <desc>` directly and, for
// legacy `# <key> -- <desc>` lines, ignores `--` inside double-quoted key segments so
// keys like `"foo -- bar"` and inline flags like `--debug` in descriptions both parse intact.
func splitValueDescriptionLine(line string) (string, string, bool) {
	trimmed := strings.TrimLeft(line, " \t")
	if !strings.HasPrefix(trimmed, "#") || schemaAnnotationRegex.MatchString(trimmed) {
		return "", "", false
	}
	afterHash := trimmed[1:]
	if len(afterHash) == 0 || (afterHash[0] != ' ' && afterHash[0] != '\t') {
		return "", "", false
	}
	rest := strings.TrimLeft(afterHash, " \t")
	if strings.HasPrefix(rest, "--") {
		return "", strings.TrimLeft(rest[2:], " \t"), true
	}

	inQuotes := false
	for i := 0; i < len(rest); i++ {
		if inQuotes && rest[i] == '\\' && i+1 < len(rest) {
			i++
			continue
		}
		if rest[i] == '"' {
			inQuotes = !inQuotes
			continue
		}
		if inQuotes {
			continue
		}
		if rest[i] == ' ' || rest[i] == '\t' {
			j := i
			for j < len(rest) && (rest[j] == ' ' || rest[j] == '\t') {
				j++
			}
			if strings.HasPrefix(rest[j:], "--") {
				return rest[:i], strings.TrimLeft(rest[j+2:], " \t"), true
			}
			i = j - 1
		}
	}
	return "", "", false
}

// ParseNodeComment parses a YAML node's leading # -- comment and logs annotation
// warnings. It returns the zero value for nil nodes and legacy named comments.
func ParseNodeComment(node *yaml.Node) ChartValueDescription {
	return parseNodeComment(node, true)
}

func parseNodeComment(node *yaml.Node, warn bool) ChartValueDescription {
	if node == nil || !strings.Contains(node.HeadComment, PrefixComment) {
		return ChartValueDescription{}
	}
	key, description := parseComment(strings.Split(node.HeadComment, "\n"), warn)
	if key != "" {
		return ChartValueDescription{}
	}
	return description
}

// ParseStandaloneSection returns the section from a node's leading comments
// when it has no description. Named descriptions belong to their own key.
func ParseStandaloneSection(node *yaml.Node) string {
	if node == nil || !strings.Contains(node.HeadComment, "@section") {
		return ""
	}
	var section string
	for line := range strings.SplitSeq(node.HeadComment, "\n") {
		if extraRegex.MatchString(line) {
			break
		}
		if match := sectionRegex.FindStringSubmatch(line); match != nil {
			section = match[1]
		} else if _, _, ok := splitValueDescriptionLine(line); ok {
			return ""
		}
	}
	return section
}

func ParseComment(commentLines []string) (string, ChartValueDescription) {
	return parseComment(commentLines, true)
}

func parseComment(commentLines []string, warn bool) (string, ChartValueDescription) {
	var valueKey string
	var c ChartValueDescription
	docStartIdx := -1

	// An @extra section ends the value documentation. Everything from that
	// line on belongs to the extra section and must not leak into the value.
	for i, v := range commentLines {
		if extraRegex.MatchString(v) {
			commentLines = commentLines[:i]
			break
		}
	}
	if len(commentLines) == 0 {
		return valueKey, c
	}

	// Work around https://github.com/norwoodj/helm-docs/issues/96 by considering only
	// the last "group" of comment lines starting with '# --'. Stop scanning once an
	// active description enters @raw so literal '# --' lines inside raw bodies stay intact.
	lastIndex := 0
	prefixCount := 0
	sawDescription := false
	for i, v := range commentLines {
		if sawDescription && rawDescriptionRegex.MatchString(v) {
			break
		}
		if strings.HasPrefix(strings.TrimLeft(v, " \t"), PrefixComment) {
			lastIndex = i
			prefixCount++
			sawDescription = true
			continue
		}
		if !sawDescription {
			if key, _, ok := splitValueDescriptionLine(v); ok && key != "" {
				sawDescription = true
			}
		}
	}
	if lastIndex > 0 {
		if warn && prefixCount > 1 {
			log.Warnf("Multiple '# --' lines found in the same comment block; discarding earlier description lines before %q", strings.TrimSpace(commentLines[lastIndex]))
		}
		// If there's a non-zero last index, consider that alone.
		return parseComment(commentLines[lastIndex:], warn)
	}

	for i := range commentLines {
		key, desc, ok := splitValueDescriptionLine(commentLines[i])
		if !ok {
			continue
		}

		valueKey = key
		c.Description = desc
		docStartIdx = i
		break
	}
	if docStartIdx < 0 {
		return "", ChartValueDescription{}
	}

	valueTypeMatch := valueTypeRegex.FindStringSubmatch(c.Description)
	hasInlineValueType := false
	if len(valueTypeMatch) > 0 && valueTypeMatch[1] != "" {
		c.ValueType = valueTypeMatch[1]
		c.Description = valueTypeMatch[2]
		hasInlineValueType = true
	}

	var isRaw = false

	for _, line := range commentLines[docStartIdx+1:] {
		if !isRaw && (strings.HasPrefix(strings.TrimLeft(line, " \t"), "##") || schemaAnnotationRegex.MatchString(line)) {
			continue
		}

		rawFlagMatch := rawDescriptionRegex.FindStringSubmatch(line)
		defaultCommentMatch := defaultValueRegex.FindStringSubmatch(line)
		typeCommentMatch := valueTypeTagRegex.FindStringSubmatch(line)
		notationTypeCommentMatch := valueNotationTypeRegex.FindStringSubmatch(line)
		sectionCommentMatch := sectionRegex.FindStringSubmatch(line)

		if !isRaw && len(rawFlagMatch) == 1 {
			isRaw = true
			continue
		}

		if len(defaultCommentMatch) > 1 {
			c.Default = defaultCommentMatch[1]
			c.HasDefault = true
			continue
		}

		if len(typeCommentMatch) > 1 {
			if !hasInlineValueType {
				c.ValueType = typeCommentMatch[1]
				c.valueTypeFromTag = true
			}
			continue
		}

		if len(notationTypeCommentMatch) > 1 {
			c.NotationType = notationTypeCommentMatch[1]
			continue
		}

		if len(sectionCommentMatch) > 1 {
			c.Section = sectionCommentMatch[1]
			continue
		}

		if match := exampleValueRegex.FindStringSubmatch(line); match != nil {
			c.Example = match[1]
			continue
		}

		if strictSkipChildrenRegex.MatchString(line) {
			c.StrictSkipChildren = true
			continue
		}

		if warn && !isRaw {
			tagMatch := malformedValueTagRegex.FindStringSubmatch(line)
			if len(tagMatch) == 0 {
				tagMatch = malformedValueTypeTagRegex.FindStringSubmatch(line)
			}
			if len(tagMatch) > 1 {
				log.Warnf("Malformed @%s annotation line %q; expected '# @%s -- <value>'", tagMatch[1], strings.TrimSpace(line), tagMatch[1])
			} else if malformedStrictSkipChildrenRegex.MatchString(line) {
				log.Warnf("Malformed @strict-skip-children annotation line %q; expected '# @strict-skip-children'", strings.TrimSpace(line))
			}
		}

		commentContinuationMatch := commentContinuationRegex.FindStringSubmatch(line)

		if isRaw {

			if len(commentContinuationMatch) > 1 {
				c.Description += "\n" + commentContinuationMatch[2]
			}
			continue
		} else {
			if len(commentContinuationMatch) > 1 {
				c.Description += " " + commentContinuationMatch[2]
			}
			continue
		}
	}
	return valueKey, c
}
