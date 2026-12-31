package helm

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	log "github.com/sirupsen/logrus"
	"github.com/spf13/viper"
	"go.yaml.in/yaml/v3"
)

const yamlSpaceOrComments = `([ \t\r\n]|#[^\r\n]*)*`

var (
	emptyValuesDocumentRegex = regexp.MustCompile("^\uFEFF?" + yamlSpaceOrComments +
		"---" + yamlSpaceOrComments +
		"(\\.\\.\\." + yamlSpaceOrComments + ")?$")
	schemaAnnotationRegex            = regexp.MustCompile(`^\s*#\s+@schema(\s|$)`)
	ignoreAnnotationRegex            = regexp.MustCompile(`^\s*#\s*@ignored?(\s|$)`)
	rawDescriptionRegex              = regexp.MustCompile(`^\s*#\s+@raw`)
	strictSkipChildrenRegex          = regexp.MustCompile(`^\s*#\s+@strict-skip-children\s*$`)
	commentContinuationRegex         = regexp.MustCompile(`^\s*#(\s?)(.*)$`)
	defaultValueRegex                = regexp.MustCompile(`^\s*#\s+@default\s+--(?:\s+(\S.*))?\s*$`)
	exampleValueRegex                = regexp.MustCompile(`^\s*#\s+@example\s+--\s+(\S.*)$`)
	valueTypeRegex                   = regexp.MustCompile(`^\((.*?)\)\s*(.*)$`)
	valueTypeTagRegex                = regexp.MustCompile(`^\s*#\s+@type\s+--\s+(\S.*?)\s*$`)
	valueNotationTypeRegex           = regexp.MustCompile(`^\s*#\s+@notationType\s+--\s+(\S.*)$`)
	sectionRegex                     = regexp.MustCompile(`^\s*#\s+@section\s+--\s+(\S.*)$`)
	extraRegex                       = regexp.MustCompile(`^\s*#\s+@extra\s+--\s+(\S.*)$`)
	extraContinuationRegex           = regexp.MustCompile(`^\s*# ?(.*)$`)
	malformedValueTagRegex           = regexp.MustCompile(`^\s*#\s+@(default|example|section|notationType)\b`)
	malformedValueTypeTagRegex       = regexp.MustCompile(`^\s*#\s+@(type)(\s|$)`)
	malformedExtraTagRegex           = regexp.MustCompile(`^\s*#\s+@extra\b`)
	malformedStrictSkipChildrenRegex = regexp.MustCompile(`^\s*#\s+@strict-skip-children(\s|$)`)
)

type ChartMetaMaintainer struct {
	Email string
	Name  string
	Url   string
}

type ChartMeta struct {
	ApiVersion  string `yaml:"apiVersion"`
	AppVersion  string `yaml:"appVersion"`
	KubeVersion string `yaml:"kubeVersion"`
	Name        string
	Deprecated  bool
	Description string
	Version     string
	Home        string
	Type        string
	Sources     []string
	Engine      string
	Maintainers []ChartMetaMaintainer
	Annotations map[string]string
}

type ChartRequirementsItem struct {
	Name       string
	Version    string
	Repository string
	Alias      string
	Condition  string
}

type ChartRequirements struct {
	Dependencies []ChartRequirementsItem
}

type ChartValueDescription struct {
	Description        string
	Default            string
	Example            string
	Section            string
	ValueType          string
	valueTypeFromTag   bool
	NotationType       string
	HasDefault         bool // set by @default parsing (including empty @default); callers should check HasExplicitDefault()
	StrictSkipChildren bool
}

// PreferredValueType resolves explicit types across comment styles.
// Inline types outrank standalone @type tags. The receiver retains
// precedence when both descriptions specify the same annotation kind.
func (c ChartValueDescription) PreferredValueType(fallback ChartValueDescription) string {
	if c.ValueType == "" || (c.valueTypeFromTag && fallback.ValueType != "" && !fallback.valueTypeFromTag) {
		return fallback.ValueType
	}
	return c.ValueType
}

// HasExplicitDefault reports whether an explicit default value was configured,
// either via @default (including an empty `# @default --`) or a non-empty Default.
func (c ChartValueDescription) HasExplicitDefault() bool {
	return c.HasDefault || c.Default != ""
}

type ChartDocumentationInfo struct {
	ChartMeta
	ChartRequirements

	ChartDirectory          string
	ChartValues             *yaml.Node
	ChartValuesDescriptions map[string]ChartValueDescription
	Extras                  map[string]string
}

type ChartValuesDocumentationParsingConfig struct {
	StrictMode                     bool
	AllowedMissingValuePaths       []string
	AllowedMissingValueRegexps     []*regexp.Regexp
	SkipChildrenOfDocumentedValues bool
	AllowSectionOnlyContainers     bool
}

func requirementKey(requirement ChartRequirementsItem) string {
	return fmt.Sprintf("%s/%s", requirement.Repository, requirement.Name)
}

func parseChartRequirements(yamlFileContents []byte) (ChartRequirements, error) {
	chartRequirements := ChartRequirements{}
	if yamlFileContents == nil {
		return ChartRequirements{Dependencies: []ChartRequirementsItem{}}, nil
	}
	err := yaml.Unmarshal(yamlFileContents, &chartRequirements)
	if err != nil {
		return chartRequirements, err
	}

	sort.Slice(chartRequirements.Dependencies[:], func(i, j int) bool {
		return requirementKey(chartRequirements.Dependencies[i]) < requirementKey(chartRequirements.Dependencies[j])
	})

	return chartRequirements, nil
}

func stripIgnoreAnnotations(lines []string) []string {
	kept := lines[:0]
	for i, line := range lines {
		if rawDescriptionRegex.MatchString(line) || extraRegex.MatchString(line) {
			return append(kept, lines[i:]...)
		}
		if !ignoreAnnotationRegex.MatchString(line) {
			kept = append(kept, line)
		}
	}
	return kept
}

func isIgnored(node *yaml.Node) bool {
	return strings.Contains(node.HeadComment, "@ignore")
}

func isIgnoredEntry(key, value *yaml.Node) bool {
	return isIgnored(key) || isIgnored(value)
}

func filterIgnoredValues(node *yaml.Node, includeIgnored bool) {
	// An alias can still show an anchor in a subtree that we remove.
	for _, child := range node.Content {
		filterIgnoredValues(child, includeIgnored)
	}
	if includeIgnored {
		if isIgnored(node) {
			// YAML defaults serialize child comments, and descriptions reuse this comment.
			lines := strings.Split(node.HeadComment, "\n")
			node.HeadComment = strings.Join(stripIgnoreAnnotations(lines), "\n")
		}
		return
	}
	if node.Kind != yaml.MappingNode {
		node.Content = slices.DeleteFunc(node.Content, isIgnored)
		return
	}
	kept := node.Content[:0]
	for i := 0; i+1 < len(node.Content); i += 2 {
		key, value := node.Content[i], node.Content[i+1]
		if !isIgnoredEntry(key, value) {
			kept = append(kept, key, value)
		}
	}
	node.Content = kept
}

func parseChartValues(yamlFileContents []byte) (yaml.Node, error) {
	var values yaml.Node
	err := yaml.Unmarshal(yamlFileContents, &values)
	// A bare "---" and an explicit "!" both decode to an empty null scalar.
	// Match the entire source to exclude explicit values and additional documents.
	if err == nil && len(values.Content) == 1 && values.Content[0].Tag == "!!null" &&
		emptyValuesDocumentRegex.Match(yamlFileContents) {
		return yaml.Node{}, nil
	}
	return values, err
}

// CheckDocumentation reports undocumented keys in a parsed values document
// when strict mode is enabled, excluding paths allowed by config.
func CheckDocumentation(rootNode *yaml.Node, comments map[string]ChartValueDescription, config ChartValuesDocumentationParsingConfig) error {
	if !config.StrictMode || rootNode == nil || len(rootNode.Content) == 0 {
		return nil
	}
	checker := documentationChecker{
		comments:                   comments,
		checked:                    make(map[*yaml.Node]bool),
		completed:                  make(map[*yaml.Node]bool),
		active:                     make(map[*yaml.Node]bool),
		skipChildren:               config.SkipChildrenOfDocumentedValues,
		allowSectionOnlyContainers: config.AllowSectionOnlyContainers,
	}
	checker.checkNode(rootNode.Content[0], nil, "", false, false)
	valuesWithoutDocs := checker.missing
	valuesWithoutDocsAfterIgnore := make([]string, 0)
	for _, valueWithoutDoc := range valuesWithoutDocs {
		ignored := false
		for _, ignorableValuePath := range config.AllowedMissingValuePaths {
			ignored = ignored || valueWithoutDoc == ignorableValuePath
		}
		for _, ignorableValueRegexp := range config.AllowedMissingValueRegexps {
			ignored = ignored || ignorableValueRegexp.MatchString(valueWithoutDoc)
		}
		if !ignored {
			valuesWithoutDocsAfterIgnore = append(valuesWithoutDocsAfterIgnore, valueWithoutDoc)
		}
	}
	if len(valuesWithoutDocsAfterIgnore) > 0 {
		return fmt.Errorf("values without documentation: \n%s", strings.Join(valuesWithoutDocsAfterIgnore, "\n"))
	}
	return nil
}

func hasNonEmptyDescription(desc ChartValueDescription) bool {
	return strings.TrimSpace(desc.Description) != ""
}

func shouldSkipChildren(desc ChartValueDescription, globalSkip bool) bool {
	return hasNonEmptyDescription(desc) && (globalSkip || desc.StrictSkipChildren)
}

// Anchors precede their aliases. Walking winning entries in YAML order checks each
// key at its definition, or at its first visible use if the definition is hidden
// or skipped beneath a documented value.
func isSectionOnlyContainerValue(node *yaml.Node) bool {
	return isSectionOnlyContainerNode(node, nil, true)
}

func isSectionOnlyContainerNode(node *yaml.Node, active map[*yaml.Node]bool, allowSequence bool) bool {
	if node == nil || active[node] {
		return false
	}
	switch node.Kind {
	case yaml.AliasNode:
		if active == nil {
			active = make(map[*yaml.Node]bool)
		}
		active[node] = true
		defer delete(active, node)
		return isSectionOnlyContainerNode(node.Alias, active, allowSequence)
	case yaml.MappingNode:
		return len(MappingEntries(node)) > 0
	case yaml.SequenceNode:
		if !allowSequence || len(node.Content) == 0 {
			return false
		}
		if active == nil {
			active = make(map[*yaml.Node]bool)
		}
		active[node] = true
		defer delete(active, node)
		for _, child := range node.Content {
			if !isSectionOnlyContainerNode(child, active, false) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

type documentationChecker struct {
	comments                   map[string]ChartValueDescription
	checked                    map[*yaml.Node]bool // Mapping keys checked at their first visible use.
	completed                  map[*yaml.Node]bool // Values that need no further traversal at other paths.
	active                     map[*yaml.Node]bool // Nodes on the current recursion stack.
	missing                    []string
	skipChildren               bool
	allowSectionOnlyContainers bool
}

// checkNode returns false when a skipped subtree may need checking through
// another alias or merge. A named description only covers its own path.
func (c *documentationChecker) checkNode(node *yaml.Node, path []string, renderPath string, strictAmbiguous, renderAmbiguous bool) bool {
	if c.completed[node] || c.active[node] {
		return true
	}
	c.active[node] = true
	complete := true
	switch node.Kind {
	case yaml.MappingNode:
		for _, entry := range MappingEntries(node) {
			if !c.checkEntry(entry, path, renderPath, strictAmbiguous, renderAmbiguous) {
				complete = false
			}
		}
	case yaml.AliasNode:
		complete = c.checkNode(node.Alias, path, renderPath, strictAmbiguous, renderAmbiguous)
	case yaml.SequenceNode:
		for i, child := range node.Content {
			if c.skipChildren || strings.Contains(child.HeadComment, "@strict-skip-children") {
				if shouldSkipChildren(parseNodeComment(child, false), c.skipChildren) {
					continue
				}
			}
			childRenderPath := FormatNextListKeyPrefix(renderPath, i)
			if desc, ok := c.comments[childRenderPath]; ok {
				if (c.skipChildren && hasNonEmptyDescription(desc)) ||
					(!renderAmbiguous && shouldSkipChildren(desc, false)) {
					complete = false
					continue
				}
			}
			childStrictPath := childPath(path, fmt.Sprintf("[%d]", i))
			if !c.checkNode(child, childStrictPath, childRenderPath, strictAmbiguous, renderAmbiguous) {
				complete = false
			}
		}
	}
	delete(c.active, node)
	if complete {
		c.completed[node] = true
	}
	return complete
}

func (c *documentationChecker) checkEntry(entry MappingEntry, parentPath []string, parentRenderPath string, parentStrictAmbiguous, parentRenderAmbiguous bool) bool {
	if c.checked[entry.Key] && c.completed[entry.Value] {
		return true
	}
	path := childPath(parentPath, entry.Key.Value)
	pathString := strings.Join(path, ".")
	strictAmbiguous := parentStrictAmbiguous || !isUnambiguousStrictKey(entry.Key.Value)
	renderAmbiguous := parentRenderAmbiguous || !isUnambiguousRenderKey(entry.Key.Value)

	legacyStrict, hasLegacyStrict := c.comments[pathString]
	legacySkip := (c.skipChildren && hasNonEmptyDescription(legacyStrict)) ||
		(!strictAmbiguous && shouldSkipChildren(legacyStrict, false))
	var nodeDesc ChartValueDescription
	hasNodeDesc := false
	if !hasLegacyStrict || !legacySkip {
		// Rendering reports comment warnings, so keep the strict check silent.
		nodeDesc = parseNodeComment(entry.Key, false)
		hasNodeDesc = hasNonEmptyDescription(nodeDesc)
	}
	if !c.checked[entry.Key] {
		c.checked[entry.Key] = true
		hasSectionOnlyContainer := c.allowSectionOnlyContainers && !hasLegacyStrict && !hasNodeDesc &&
			ParseStandaloneSection(entry.Key) != "" && isSectionOnlyContainerValue(entry.Value)
		// An empty legacy comment still satisfies the key itself.
		if !hasLegacyStrict && !hasNodeDesc && !hasSectionOnlyContainer {
			c.missing = append(c.missing, pathString)
		}
	}
	if legacySkip || shouldSkipChildren(nodeDesc, c.skipChildren) {
		return false
	}
	childRenderPath := FormatNextObjectKeyPrefix(parentRenderPath, entry.Key.Value)
	return c.checkNode(entry.Value, path, childRenderPath, strictAmbiguous, renderAmbiguous)
}

func childPath(parent []string, name string) []string {
	return append(slices.Clone(parent), name)
}

func parseChartValuesFileComments(valuesPath string, contents []byte, values *yaml.Node, lintingConfig ChartValuesDocumentationParsingConfig) (map[string]ChartValueDescription, map[string]string, error) {
	// Extra sections are collected in their own buffer, so an @extra block that
	// follows a value description (and its @default, @section, ...) doesn't
	// clobber the comment lines of that value.
	extras := make(map[string]string)
	currentExtra := ""
	currentExtraLine := 0
	extraLines := make([]string, 0)
	keyToDescriptions := make(map[string]ChartValueDescription)
	parsedComments := make([]parsedLegacyComment, 0)
	scanner := bufio.NewScanner(bytes.NewReader(contents))
	// A single-line file without a trailing newline needs one extra byte to detect EOF.
	scanner.Buffer(nil, len(contents)+1)
	foundValuesComment := false
	includeIgnored := viper.GetBool("include-ignored-values")
	commentBlockIgnored := false
	inValueComment := false
	inRaw := false
	commentLines := make([]string, 0)
	currentLineIdx := -1
	var blockScalar blockScalarTracker

	for scanner.Scan() {
		currentLineIdx++
		currentLine := scanner.Text()

		// Lines inside | or > are part of the value. An indented "# @extra" there
		// is script text, not a documentation comment.
		if blockScalar.feed(currentLine) {
			commentBlockIgnored = false
			inValueComment = false
			inRaw = false
			continue
		}

		if match := extraRegex.FindStringSubmatch(currentLine); len(match) == 2 && match[1] != "" {
			if err := addExtra(extras, currentExtra, extraLines, valuesPath, currentExtraLine); err != nil {
				return nil, nil, err
			}
			currentExtra = match[1]
			currentExtraLine = currentLineIdx + 1
			extraLines = make([]string, 0)
			if !foundValuesComment {
				commentBlockIgnored = false
			}
			inValueComment = false
			inRaw = false
			continue
		}

		if currentExtra != "" {
			if match := extraContinuationRegex.FindStringSubmatch(currentLine); len(match) > 1 {
				extraLines = append(extraLines, match[1])
				continue
			}
			// A non-comment line ends the extra section; the line itself is
			// processed below (e.g. the value the preceding description belongs to).
			if err := addExtra(extras, currentExtra, extraLines, valuesPath, currentExtraLine); err != nil {
				return nil, nil, err
			}
			extraLines = make([]string, 0)
			currentExtra = ""
			inValueComment = false
			inRaw = false
		}

		if inValueComment && rawDescriptionRegex.MatchString(currentLine) {
			inRaw = true
		}

		if !inRaw && malformedExtraTagRegex.MatchString(currentLine) {
			log.Warnf("Malformed @extra annotation line %q; expected '# @extra -- <title>'", strings.TrimSpace(currentLine))
		}

		// If we've not yet found a values comment with a key name, try and find one on each line
		if !foundValuesComment {
			if !commentContinuationRegex.MatchString(currentLine) {
				commentBlockIgnored = false
				inValueComment = false
				inRaw = false
				continue
			}
			if !inRaw && ignoreAnnotationRegex.MatchString(currentLine) {
				commentBlockIgnored = true
				continue
			}
			if inRaw || defaultValueRegex.MatchString(currentLine) || exampleValueRegex.MatchString(currentLine) ||
				sectionRegex.MatchString(currentLine) || valueTypeTagRegex.MatchString(currentLine) ||
				valueNotationTypeRegex.MatchString(currentLine) || malformedValueTypeTagRegex.MatchString(currentLine) ||
				malformedStrictSkipChildrenRegex.MatchString(currentLine) {
				continue
			}
			key, _, ok := splitValueDescriptionLine(currentLine)
			if !ok {
				continue
			}
			if key == "" {
				inValueComment = true
				continue
			}
			foundValuesComment = true
			inValueComment = true
			commentLines = append(commentLines, currentLine)
			continue
		}

		// If we've already found a values comment, on the next line try and parse a comment continuation, a custom default value, or a section comment.
		// If we find continuations we can add them to the list and continue to the next line until we find a section comment or default value.
		// If we find a default value, we can add it to the list and continue to the next line. In the case we don't find one, we continue looking for a section comment.
		// When we eventually find a section comment, we add it to the list and conclude matching for the current key. If we don't find one, matching is also concluded.
		//
		// NOTE: This isn't readily enforced yet, because we can match the section comment and custom default value more than once and in another order, although this is just overwriting it.
		// Values comment, possible continuation, default value once or none then section comment once or none should be the preferred order.
		defaultCommentMatch := defaultValueRegex.FindStringSubmatch(currentLine)
		sectionCommentMatch := sectionRegex.FindStringSubmatch(currentLine)
		commentContinuationMatch := commentContinuationRegex.FindStringSubmatch(currentLine)

		if len(defaultCommentMatch) > 1 || len(sectionCommentMatch) > 1 || len(commentContinuationMatch) > 1 {
			if !inRaw && ignoreAnnotationRegex.MatchString(currentLine) {
				commentBlockIgnored = true
			}
			commentLines = append(commentLines, currentLine)
			continue
		}

		// If we haven't continued by this point, we didn't match any of the comment formats we want, so we need to add
		// the in progress value to the map, and reset to looking for a new key
		if includeIgnored || !commentBlockIgnored {
			parsedComments = append(parsedComments, parsedLegacyComment{
				lines:      commentLines,
				endLine:    currentLineIdx,
				isDetached: strings.TrimSpace(currentLine) == "",
			})
		}

		commentLines = make([]string, 0)
		foundValuesComment = false
		commentBlockIgnored = false
		inValueComment = false
		inRaw = false
	}

	if err := scanner.Err(); err != nil {
		return nil, nil, fmt.Errorf("reading %s: %w", valuesPath, err)
	}

	if err := addExtra(extras, currentExtra, extraLines, valuesPath, currentExtraLine); err != nil {
		return nil, nil, err
	}

	if includeIgnored {
		filterIgnoredValues(values, true)
		for _, c := range parsedComments {
			lines := stripIgnoreAnnotations(c.lines)
			key, description := ParseComment(lines)
			if key != "" {
				keyToDescriptions[key] = description
			}
		}
	} else {
		var (
			rawNodes     []*yaml.Node
			survivingPos map[nodePos]bool
			seqRemap     *sequenceDescriptionRemapper
		)
		if hasIgnoredNodes(values) {
			if len(parsedComments) > 0 {
				collectPhysicalNodes(values, &rawNodes)
				seqRemap = collectSequenceDescriptionRemap(values)
			}
			removeIgnoredValues(values)
			if len(parsedComments) > 0 {
				survivingPos = make(map[nodePos]bool)
				collectReachableNodePositions(values, make(map[*yaml.Node]bool), survivingPos)
			}
		}
		for _, c := range parsedComments {
			if survivingPos != nil && isOwnedByRemovedNode(c, rawNodes, survivingPos) {
				continue
			}
			key, description := ParseComment(c.lines)
			if key != "" {
				keyToDescriptions[key] = description
			}
		}
		keyToDescriptions = seqRemap.apply(keyToDescriptions)
	}

	if err := CheckDocumentation(values, keyToDescriptions, lintingConfig); err != nil {
		return nil, nil, err
	}

	return keyToDescriptions, extras, nil
}

func addExtra(extras map[string]string, title string, lines []string, valuesPath string, line int) error {
	if title == "" {
		return nil
	}
	if _, exists := extras[title]; exists {
		return fmt.Errorf("%s:%d: duplicate @extra title %q", valuesPath, line, title)
	}
	extras[title] = strings.Join(lines, "\n")
	return nil
}

func ParseChartInformation(chartDirectory string, documentationParsingConfig ChartValuesDocumentationParsingConfig) (ChartDocumentationInfo, error) {
	return parseChartInformation(chartDirectory, viper.GetString("values-file"), documentationParsingConfig, os.ReadFile)
}

// ParseArchivedChart parses a chart and its values comments from files in a Helm archive.
// File keys include chartDirectory and use the local path separator.
func ParseArchivedChart(chartDirectory string, files map[string][]byte) (ChartDocumentationInfo, error) {
	return parseChartInformation(chartDirectory, "values.yaml", ChartValuesDocumentationParsingConfig{}, func(path string) ([]byte, error) {
		data, ok := files[path]
		if !ok {
			return nil, &os.PathError{Op: "read", Path: path, Err: os.ErrNotExist}
		}
		return data, nil
	})
}

func parseChartInformation(chartDirectory, valuesFile string, config ChartValuesDocumentationParsingConfig, readFile func(string) ([]byte, error)) (ChartDocumentationInfo, error) {
	info := ChartDocumentationInfo{ChartDirectory: chartDirectory}
	chart, err := readFile(filepath.Join(chartDirectory, "Chart.yaml"))
	if err != nil {
		return info, err
	}
	if err := yaml.Unmarshal(chart, &info.ChartMeta); err != nil {
		return info, err
	}

	requirements := chart
	if info.ApiVersion == "v1" {
		requirements, err = readFile(filepath.Join(chartDirectory, "requirements.yaml"))
		if err != nil && !os.IsNotExist(err) {
			return info, err
		}
	}
	info.ChartRequirements, err = parseChartRequirements(requirements)
	if err != nil {
		return info, err
	}

	valuesPath := filepath.Join(chartDirectory, valuesFile)
	contents, err := readFile(valuesPath)
	if err != nil {
		return info, err
	}
	contents = bytes.ReplaceAll(contents, []byte("\r\n"), []byte("\n"))
	values, err := parseChartValues(contents)
	if err != nil {
		return info, err
	}
	info.ChartValues = &values
	info.ChartValuesDescriptions, info.Extras, err = parseChartValuesFileComments(valuesPath, contents, &values, config)
	return info, err
}
