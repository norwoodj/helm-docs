package document

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"html"
	"strings"

	"github.com/norwoodj/helm-docs/pkg/helm"
	"go.yaml.in/yaml/v3"
)

const (
	boolType   = "bool"
	floatType  = "float"
	intType    = "int"
	listType   = "list"
	objectType = "object"
	stringType = "string"
	yamlType   = "yaml"
	tplType    = "tpl"
)

// Yaml tags that differentiate the type of scalar object in the node
const (
	nullTag      = "!!null"
	boolTag      = "!!bool"
	strTag       = "!!str"
	intTag       = "!!int"
	floatTag     = "!!float"
	timestampTag = "!!timestamp"
)

// Consume pairs of backslashes first so only unescaped pipes get a backslash.
var markdownTableEscaper = strings.NewReplacer(`\\`, `\\`, `\|`, `\|`, "|", `\|`)

func getTypeName(value interface{}) string {
	switch value.(type) {
	case bool:
		return boolType
	case float64:
		return floatType
	case int:
		return intType
	case string:
		return stringType
	case []interface{}:
		return listType
	case map[string]interface{}:
		return objectType
	}

	return ""
}

func (row valueRow) MarkdownExample() string {
	return markdownTableEscaper.Replace(row.Example)
}

func parseNilValueType(key string, description helm.ChartValueDescription, autoDescription helm.ChartValueDescription, column int, lineNumber int) valueRow {
	if len(description.Description) == 0 {
		description.Description = autoDescription.Description
	}

	var t string
	if description.ValueType != "" {
		t = description.ValueType
	} else if autoDescription.ValueType != "" {
		// Use whatever the type recognized by autoDescription parser
		t = autoDescription.ValueType
	} else {
		t = stringType
	}

	// only set description.Default if no fallback (autoDescription.Default) is available
	isDefaultGenerated := !description.HasExplicitDefault() && !autoDescription.HasExplicitDefault()
	if isDefaultGenerated {
		description.Default = "`nil`"
	}

	section := description.Section
	if section == "" && autoDescription.Section != "" {
		section = autoDescription.Section
	}

	return valueRow{
		Key:                key,
		Type:               t,
		NotationType:       autoDescription.NotationType,
		AutoDefault:        autoDescription.Default,
		Default:            description.Default,
		AutoDescription:    autoDescription.Description,
		Description:        description.Description,
		Example:            cmp.Or(description.Example, autoDescription.Example),
		Section:            section,
		Column:             column,
		LineNumber:         lineNumber,
		IsDefaultGenerated: isDefaultGenerated,
	}
}

func jsonMarshalNoEscape(key string, value interface{}) (string, error) {
	outputBuffer := &bytes.Buffer{}
	valueEncoder := json.NewEncoder(outputBuffer)
	valueEncoder.SetEscapeHTML(false)
	err := valueEncoder.Encode(value)

	if err != nil {
		return "", fmt.Errorf("failed to marshal default value for %s to json: %s", key, err)
	}

	return strings.TrimRight(outputBuffer.String(), "\n"), nil
}

// wrapInCodeSpan wraps value in a markdown code span. The delimiter is one backtick longer than the longest run of
// backticks in value, so backticks inside the value don't terminate the code span early. JSON-encoded values never
// start or end with a backtick, so no padding is needed.
func wrapInCodeSpan(value string) string {
	longestRun, currentRun := 0, 0
	for _, r := range value {
		if r == '`' {
			currentRun++
			longestRun = max(longestRun, currentRun)
		} else {
			currentRun = 0
		}
	}

	delimiter := strings.Repeat("`", longestRun+1)
	return delimiter + value + delimiter
}

// MultilineDefault renders a default in one Markdown table cell. Only
// generated code spans contain JSON that is safe to reformat.
func (row valueRow) MultilineDefault() string {
	value := row.Default
	if value == "" {
		value = row.AutoDefault
	}
	notation := row.NotationType
	if row.IsDefaultGenerated {
		raw := strings.Trim(value, "`")
		if strings.HasPrefix(raw, "{") || strings.HasPrefix(raw, "[") {
			var pretty bytes.Buffer
			// Indent preserves integer precision and literal escape sequences.
			if json.Indent(&pretty, []byte(raw), "", "  ") == nil && bytes.ContainsRune(pretty.Bytes(), '\n') {
				value = pretty.String()
				notation = "json"
			}
		}
	}
	if !strings.ContainsAny(value, "\r\n") {
		return markdownTableEscaper.Replace(value)
	}

	value = strings.TrimRight(value, "\r\n")
	value = strings.ReplaceAll(strings.ReplaceAll(value, "\r\n", "\n"), "\r", "\n")
	if notation == tplType {
		value = row.Key + ": |\n  " + strings.ReplaceAll(value, "\n", "\n  ")
	}
	open := "<pre>"
	if notation != "" {
		open = `<pre lang="` + html.EscapeString(notation) + `">`
	}
	cell := open + strings.ReplaceAll(html.EscapeString(value), "\n", "<br/>") + "</pre>"
	return strings.ReplaceAll(cell, "|", "&#124;")
}

func createValueRow(
	key string,
	value interface{},
	description helm.ChartValueDescription,
	autoDescription helm.ChartValueDescription,
	column int,
	lineNumber int,
) (valueRow, error) {
	if value == nil {
		return parseNilValueType(key, description, autoDescription, column, lineNumber), nil
	}

	defaultValue := description.Default
	notationType := autoDescription.NotationType
	defaultType := getTypeName(value)
	if description.ValueType != "" {
		defaultType = description.ValueType
	} else if autoDescription.ValueType != "" {
		defaultType = autoDescription.ValueType
	} else if notationType != "" {
		// If nothing can be inferred then infer from notationType
		defaultType = notationType
	}

	hasDefault := description.HasExplicitDefault() || autoDescription.HasExplicitDefault()
	isDefaultGenerated := !hasDefault && notationType == ""
	if isDefaultGenerated {
		jsonEncodedValue, err := jsonMarshalNoEscape(key, value)
		if err != nil {
			return valueRow{}, fmt.Errorf("failed to marshal default value for %s to json: %s", key, err)
		}

		defaultValue = wrapInCodeSpan(jsonEncodedValue)
	}

	if !hasDefault && notationType != "" {
		// We want to render custom styles for custom NotationType
		// So, output a raw default value for this and let the template handle it
		switch v := value.(type) {
		case []byte:
			defaultValue = string(v)
		case string:
			defaultValue = v
		default:
			defaultValue = fmt.Sprint(v)
		}
	}

	section := description.Section
	if section == "" && autoDescription.Section != "" {
		section = autoDescription.Section
	}

	return valueRow{
		Key:                key,
		Type:               defaultType,
		NotationType:       notationType,
		AutoDefault:        autoDescription.Default,
		Default:            defaultValue,
		AutoDescription:    autoDescription.Description,
		Description:        description.Description,
		Example:            cmp.Or(description.Example, autoDescription.Example),
		Section:            section,
		Column:             column,
		LineNumber:         lineNumber,
		IsDefaultGenerated: isDefaultGenerated,
	}, nil
}

type valueRowOptions struct {
	documentLeafNodes     bool
	inheritSections       bool
	omitParentDefaults    bool
	ignoreNonDescriptions bool
	section               string
}

func isRowVisible(row valueRow, ignoreNonDescriptions bool) bool {
	return !ignoreNonDescriptions || row.Description != "" || row.AutoDescription != ""
}

func createValueRowsFromList(
	prefix string,
	key *yaml.Node,
	values *yaml.Node,
	keysToDescriptions map[string]helm.ChartValueDescription,
	options valueRowOptions,
	autoDescription helm.ChartValueDescription,
) ([]valueRow, bool, error) {
	description, hasDescription := keysToDescriptions[prefix]

	// If we encounter an empty list, it should be documented if no parent object or list had a description or if this
	// list has a description
	if len(values.Content) == 0 {
		if !options.documentLeafNodes && !hasDescription && autoDescription.Description == "" {
			return []valueRow{}, false, nil
		}

		emptyListRow, err := createValueRow(prefix, make([]interface{}, 0), description, autoDescription, key.Column, key.Line)
		if err != nil {
			return nil, false, err
		}

		return []valueRow{emptyListRow}, isRowVisible(emptyListRow, options.ignoreNonDescriptions), nil
	}

	valueRows := make([]valueRow, 0)
	hasParentRow := false

	// We have a nonempty list with a description, document it, and mark that leaf nodes underneath it should not be
	// documented without descriptions
	if hasDescription || (autoDescription.Description != "" && autoDescription.NotationType == "") {
		jsonableObject := convertHelmValuesToJsonable(values)
		listRow, err := createValueRow(prefix, jsonableObject, description, autoDescription, key.Column, key.Line)

		if err != nil {
			return nil, false, err
		}

		valueRows = append(valueRows, listRow)
		hasParentRow = true
		options.documentLeafNodes = false
	} else if hasDescription || (autoDescription.Description != "" && autoDescription.NotationType != "") {
		// If it has NotationType described, then use that
		var notationValue interface{}
		var err error
		var listRow valueRow
		switch autoDescription.NotationType {
		case yamlType:
			notationValue, err = yaml.Marshal(values)
			if err != nil {
				return nil, false, err
			}

			listRow, err = createValueRow(prefix, notationValue, description, autoDescription, key.Column, key.Line)

			if err != nil {
				return nil, false, err
			}
		default:
			// Any other case means we let the template renderer to decide how to
			// format the default value. But the value are stored as raw string
			fallthrough
		case tplType:
			notationValue = values.Value
			listRow, err = createValueRow(prefix, notationValue, description, autoDescription, key.Column, key.Line)

			if err != nil {
				return nil, false, err
			}
		}

		valueRows = append(valueRows, listRow)
		hasParentRow = true
		options.documentLeafNodes = false
	}

	// Generate documentation rows for all list items and their potential sub-fields
	allChildrenCovered := true
	for i, v := range values.Content {
		nextPrefix := helm.FormatNextListKeyPrefix(prefix, i)
		valueRowsForListField, childCovered, err := createValueRowsFromFieldWithCoverage(nextPrefix, v, v, keysToDescriptions, options)

		if err != nil {
			return nil, false, err
		}

		if !childCovered {
			allChildrenCovered = false
		}
		valueRows = append(valueRows, valueRowsForListField...)
	}

	if options.omitParentDefaults && hasParentRow && allChildrenCovered && valueRows[0].IsDefaultGenerated {
		valueRows[0].Default = ""
		valueRows[0].IsDefaultGenerated = false
	}

	return valueRows, hasParentRow && isRowVisible(valueRows[0], options.ignoreNonDescriptions), nil
}

func createValueRowsFromObject(
	nextPrefix string,
	key *yaml.Node,
	values *yaml.Node,
	keysToDescriptions map[string]helm.ChartValueDescription,
	options valueRowOptions,
	autoDescription helm.ChartValueDescription,
) ([]valueRow, bool, error) {
	description, hasDescription := keysToDescriptions[nextPrefix]
	entries := helm.MappingEntries(values)

	// @notationType prints the map as it is written, even if its merge keys add nothing.
	printsNode := len(values.Content) > 0 && !hasDescription && autoDescription.Description != "" && autoDescription.NotationType != ""
	if len(entries) == 0 && !printsNode {
		// if the first level of recursion has no values, then there are no values at all, and so we return zero rows of documentation
		if nextPrefix == "" {
			return []valueRow{}, false, nil
		}

		// Otherwise, we have a leaf empty object node that should be documented if no object up the recursion chain had
		// a description or if this object has a description
		if !options.documentLeafNodes && !hasDescription && autoDescription.Description == "" {
			return []valueRow{}, false, nil
		}

		documentedRow, err := createValueRow(nextPrefix, make(map[string]interface{}), description, autoDescription, key.Column, key.Line)
		if err != nil {
			return nil, false, err
		}
		return []valueRow{documentedRow}, isRowVisible(documentedRow, options.ignoreNonDescriptions), nil
	}

	valueRows := make([]valueRow, 0)
	hasParentRow := false

	// We have a nonempty object with a description, document it, and mark that leaf nodes underneath it should not be
	// documented without descriptions
	if hasDescription || (autoDescription.Description != "" && autoDescription.NotationType == "") {
		jsonableObject := convertHelmValuesToJsonable(values)
		objectRow, err := createValueRow(nextPrefix, jsonableObject, description, autoDescription, key.Column, key.Line)

		if err != nil {
			return nil, false, err
		}

		valueRows = append(valueRows, objectRow)
		hasParentRow = true
		options.documentLeafNodes = false
	} else if hasDescription || (autoDescription.Description != "" && autoDescription.NotationType != "") {

		// If it has NotationType described, then use that
		var notationValue interface{}
		var err error
		var objectRow valueRow
		switch autoDescription.NotationType {
		case yamlType:
			notationValue, err = yaml.Marshal(values)
			if err != nil {
				return nil, false, err
			}

			objectRow, err = createValueRow(nextPrefix, notationValue, description, autoDescription, key.Column, key.Line)

			if err != nil {
				return nil, false, err
			}

		default:
			// Any other case means we let the template renderer to decide how to
			// format the default value. But the value are stored as raw string
			fallthrough
		case tplType:
			notationValue = values.Value
			objectRow, err = createValueRow(nextPrefix, notationValue, description, autoDescription, key.Column, key.Line)

			if err != nil {
				return nil, false, err
			}
		}

		valueRows = append(valueRows, objectRow)
		hasParentRow = true
		options.documentLeafNodes = false
	}

	allChildrenCovered := len(entries) > 0
	for _, entry := range entries {
		childPrefix := helm.FormatNextObjectKeyPrefix(nextPrefix, entry.Key.Value)
		valueRowsForObjectField, childCovered, err := createValueRowsFromFieldWithCoverage(childPrefix, entry.Key, entry.Value, keysToDescriptions, options)

		if err != nil {
			return nil, false, err
		}

		if !childCovered {
			allChildrenCovered = false
		}
		valueRows = append(valueRows, valueRowsForObjectField...)
	}

	if options.omitParentDefaults && hasParentRow && allChildrenCovered && valueRows[0].IsDefaultGenerated {
		valueRows[0].Default = ""
		valueRows[0].IsDefaultGenerated = false
	}

	return valueRows, hasParentRow && isRowVisible(valueRows[0], options.ignoreNonDescriptions), nil
}

func createValueRowsFromField(
	prefix string,
	key *yaml.Node,
	value *yaml.Node,
	keysToDescriptions map[string]helm.ChartValueDescription,
	options valueRowOptions,
) ([]valueRow, error) {
	rows, _, err := createValueRowsFromFieldWithCoverage(prefix, key, value, keysToDescriptions, options)
	return rows, err
}

func createValueRowsFromFieldWithCoverage(
	prefix string,
	key *yaml.Node,
	value *yaml.Node,
	keysToDescriptions map[string]helm.ChartValueDescription,
	options valueRowOptions,
) ([]valueRow, bool, error) {
	if value.Kind == yaml.AliasNode {
		return createValueRowsFromFieldWithCoverage(prefix, key, value.Alias, keysToDescriptions, options)
	}

	autoDescription := helm.ParseNodeComment(key)
	if options.inheritSections {
		if autoDescription.Section == "" {
			autoDescription.Section = helm.ParseStandaloneSection(key)
		}
		options.section = cmp.Or(keysToDescriptions[prefix].Section, autoDescription.Section, options.section)
		autoDescription.Section = options.section
	}

	switch value.Kind {
	case yaml.MappingNode:
		return createValueRowsFromObject(prefix, key, value, keysToDescriptions, options, autoDescription)
	case yaml.SequenceNode:
		return createValueRowsFromList(prefix, key, value, keysToDescriptions, options, autoDescription)
	case yaml.ScalarNode:
		description, hasDescription := keysToDescriptions[prefix]
		if !options.documentLeafNodes && !hasDescription && autoDescription.Description == "" {
			return []valueRow{}, false, nil
		}

		switch value.Tag {
		case nullTag:
			leafValueRow, err := createValueRow(prefix, nil, description, autoDescription, key.Column, key.Line)
			return []valueRow{leafValueRow}, err == nil && isRowVisible(leafValueRow, options.ignoreNonDescriptions), err
		case strTag:
			// extra check to see if the node is a string, but @notationType was declared
			if autoDescription.NotationType != "" {
				var notationValue interface{}
				var err error
				var leafValueRow valueRow
				switch autoDescription.NotationType {
				case yamlType:
					notationValue, err = yaml.Marshal(value)
					if err != nil {
						return nil, false, err
					}

					leafValueRow, err = createValueRow(prefix, notationValue, description, autoDescription, key.Column, key.Line)

					if err != nil {
						return nil, false, err
					}

					return []valueRow{leafValueRow}, isRowVisible(leafValueRow, options.ignoreNonDescriptions), nil
				default:
					// Any other case means we let the template renderer to decide how to
					// format the default value. But the value are stored as raw string
					fallthrough
				case tplType:
					notationValue = value.Value
					leafValueRow, err = createValueRow(prefix, notationValue, description, autoDescription, key.Column, key.Line)

					if err != nil {
						return nil, false, err
					}

					return []valueRow{leafValueRow}, isRowVisible(leafValueRow, options.ignoreNonDescriptions), nil
				}
			}
			fallthrough
		case timestampTag:
			leafValueRow, err := createValueRow(prefix, value.Value, description, autoDescription, key.Column, key.Line)
			return []valueRow{leafValueRow}, err == nil && isRowVisible(leafValueRow, options.ignoreNonDescriptions), err
		case intTag:
			var decodedValue int
			err := value.Decode(&decodedValue)
			if err != nil {
				return []valueRow{}, false, err
			}

			leafValueRow, err := createValueRow(prefix, decodedValue, description, autoDescription, key.Column, key.Line)
			return []valueRow{leafValueRow}, err == nil && isRowVisible(leafValueRow, options.ignoreNonDescriptions), err
		case floatTag:
			if autoDescription.NotationType == yamlType {
				// Copy the node without attached comments so yaml.Marshal preserves the
				// YAML float representation (such as 1.0 or .inf) without leaking comments.
				nodeCopy := *value
				nodeCopy.HeadComment = ""
				nodeCopy.LineComment = ""
				nodeCopy.FootComment = ""
				marshaled, err := yaml.Marshal(&nodeCopy)
				if err != nil {
					return nil, false, err
				}
				leafValueRow, err := createValueRow(prefix, []byte(strings.TrimRight(string(marshaled), "\n")), description, autoDescription, key.Column, key.Line)
				return []valueRow{leafValueRow}, err == nil && isRowVisible(leafValueRow, options.ignoreNonDescriptions), err
			}
			var decodedValue float64
			err := value.Decode(&decodedValue)
			if err != nil {
				return []valueRow{}, false, err
			}
			leafValueRow, err := createValueRow(prefix, decodedValue, description, autoDescription, key.Column, key.Line)
			return []valueRow{leafValueRow}, err == nil && isRowVisible(leafValueRow, options.ignoreNonDescriptions), err

		case boolTag:
			var decodedValue bool
			err := value.Decode(&decodedValue)
			if err != nil {
				return []valueRow{}, false, err
			}
			leafValueRow, err := createValueRow(prefix, decodedValue, description, autoDescription, key.Column, key.Line)
			return []valueRow{leafValueRow}, err == nil && isRowVisible(leafValueRow, options.ignoreNonDescriptions), err
		}
	}

	return []valueRow{}, false, fmt.Errorf("invalid node type %d received", value.Kind)
}
