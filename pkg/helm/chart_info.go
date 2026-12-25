package helm

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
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
	schemaAnnotationRegex    = regexp.MustCompile(`^\s*#\s+@schema(\s|$)`)
	ignoreAnnotationRegex    = regexp.MustCompile(`^\s*#\s*@ignored?(\s|$)`)
	rawDescriptionRegex      = regexp.MustCompile(`^\s*#\s+@raw`)
	commentContinuationRegex = regexp.MustCompile(`^\s*#(\s?)(.*)$`)
	defaultValueRegex        = regexp.MustCompile(`^\s*#\s+@default\s+--(?:\s+(\S.*))?\s*$`)
	exampleValueRegex        = regexp.MustCompile(`^\s*#\s+@example\s+--\s+(\S.*)$`)
	valueTypeRegex           = regexp.MustCompile(`^\((.*?)\)\s*(.*)$`)
	valueNotationTypeRegex   = regexp.MustCompile(`^\s*#\s+@notationType\s+--\s+(\S.*)$`)
	sectionRegex             = regexp.MustCompile(`^\s*#\s+@section\s+--\s+(\S.*)$`)
	extraRegex               = regexp.MustCompile(`^\s*#\s+@extra\s+--\s+(\S.*)$`)
	extraContinuationRegex   = regexp.MustCompile(`^\s*# ?(.*)$`)
	malformedValueTagRegex   = regexp.MustCompile(`^\s*#\s+@(default|example|section|notationType)\b`)
	malformedExtraTagRegex   = regexp.MustCompile(`^\s*#\s+@extra\b`)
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
	Description  string
	Default      string
	Example      string
	Section      string
	ValueType    string
	NotationType string
	HasDefault   bool // set by @default parsing (including empty @default); callers should check HasExplicitDefault()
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

func filterIgnoredValues(rootNode *yaml.Node, includeIgnored bool) {
	newContent := make([]*yaml.Node, 0, len(rootNode.Content))
	for i := 0; i < len(rootNode.Content); i++ {
		node := rootNode.Content[i]
		ignored := strings.Contains(node.HeadComment, "@ignore")
		if ignored && !includeIgnored {
			if rootNode.Kind == yaml.MappingNode {
				i++ // Skip the value paired with the ignored key.
			}
			continue
		}
		if ignored {
			// YAML defaults serialize child comments, and descriptions reuse this comment.
			lines := strings.Split(node.HeadComment, "\n")
			node.HeadComment = strings.Join(stripIgnoreAnnotations(lines), "\n")
		}
		filterIgnoredValues(node, includeIgnored)
		newContent = append(newContent, node)
	}
	rootNode.Content = newContent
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
	filterIgnoredValues(&values, viper.GetBool("include-ignored-values"))
	return values, err
}

// CheckDocumentation reports undocumented keys in a parsed values document
// when strict mode is enabled, excluding paths allowed by config.
func CheckDocumentation(rootNode *yaml.Node, comments map[string]ChartValueDescription, config ChartValuesDocumentationParsingConfig) error {
	if !config.StrictMode || rootNode == nil || len(rootNode.Content) == 0 {
		return nil
	}
	valuesWithoutDocs := collectValuesWithoutDoc(rootNode.Content[0], comments, nil, "", config.SkipChildrenOfDocumentedValues)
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

// Strict diagnostics and exemptions use dot-joined paths (hosts.[0].host).
// Named comments can also use the Values table spelling (hosts[0].host).
func collectValuesWithoutDoc(node *yaml.Node, comments map[string]ChartValueDescription, strictPath []string, renderPath string, skipChildren bool) []string {
	valuesWithoutDocs := make([]string, 0)
	switch node.Kind {
	case yaml.MappingNode:
		for i := 0; i < len(node.Content); i += 2 {
			keyNode, valueNode := node.Content[i], node.Content[i+1]
			childPath := append(strictPath, keyNode.Value)
			pathString := strings.Join(childPath, ".")
			legacyStrict, hasLegacyStrict := comments[pathString]
			// Rendering reports comment warnings, so keep the strict check silent.
			hasNodeDesc := hasNonEmptyDescription(parseNodeComment(keyNode, false))
			var childRenderPath string
			if skipChildren {
				childRenderPath = FormatNextObjectKeyPrefix(renderPath, keyNode.Value)
				legacyRender, hasLegacyRender := comments[childRenderPath]
				if hasNodeDesc || (hasLegacyStrict && hasNonEmptyDescription(legacyStrict)) ||
					(hasLegacyRender && hasNonEmptyDescription(legacyRender)) {
					continue
				}
			}
			// An empty legacy comment still satisfies the key itself.
			if !hasLegacyStrict && !hasNodeDesc {
				valuesWithoutDocs = append(valuesWithoutDocs, pathString)
			}

			childValuesWithoutDoc := collectValuesWithoutDoc(valueNode, comments, childPath, childRenderPath, skipChildren)
			valuesWithoutDocs = append(valuesWithoutDocs, childValuesWithoutDoc...)
		}
	case yaml.SequenceNode:
		for i, valueNode := range node.Content {
			childPath := append(strictPath, fmt.Sprintf("[%d]", i))
			var childRenderPath string
			if skipChildren {
				childRenderPath = FormatNextListKeyPrefix(renderPath, i)
				nodeDesc := parseNodeComment(valueNode, false)
				legacyRender, hasLegacyRender := comments[childRenderPath]
				if hasNonEmptyDescription(nodeDesc) || (hasLegacyRender && hasNonEmptyDescription(legacyRender)) {
					continue
				}
			}
			childValuesWithoutDoc := collectValuesWithoutDoc(valueNode, comments, childPath, childRenderPath, skipChildren)
			valuesWithoutDocs = append(valuesWithoutDocs, childValuesWithoutDoc...)
		}
	}
	return valuesWithoutDocs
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
	scanner := bufio.NewScanner(bytes.NewReader(contents))
	foundValuesComment := false
	includeIgnored := viper.GetBool("include-ignored-values")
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
				inValueComment = false
				inRaw = false
				continue
			}
			if inRaw || defaultValueRegex.MatchString(currentLine) || exampleValueRegex.MatchString(currentLine) ||
				sectionRegex.MatchString(currentLine) || valueNotationTypeRegex.MatchString(currentLine) {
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
			commentLines = append(commentLines, currentLine)
			continue
		}

		// If we haven't continued by this point, we didn't match any of the comment formats we want, so we need to add
		// the in progress value to the map, and reset to looking for a new key
		if includeIgnored {
			commentLines = stripIgnoreAnnotations(commentLines)
		}
		key, description := ParseComment(commentLines)
		if key != "" {
			keyToDescriptions[key] = description
		}

		commentLines = make([]string, 0)
		foundValuesComment = false
		inValueComment = false
		inRaw = false
	}

	if err := addExtra(extras, currentExtra, extraLines, valuesPath, currentExtraLine); err != nil {
		return nil, nil, err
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
