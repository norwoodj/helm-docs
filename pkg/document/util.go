package document

import (
	log "github.com/sirupsen/logrus"
	"go.yaml.in/yaml/v3"
)

const (
	AlphaNumSortOrder = "alphanum"
	FileSortOrder     = "file"
)

// mergedContent returns the keys and values of a map with its merge keys ("<<") resolved: keys of the map itself take
// precedence over merged ones, and earlier merged maps over later ones.
func mergedContent(values *yaml.Node) []*yaml.Node {
	content := make([]*yaml.Node, 0, len(values.Content))
	seen := make(map[string]bool)
	var merges []*yaml.Node
	for i := 0; i < len(values.Content); i += 2 {
		k, v := values.Content[i], values.Content[i+1]
		if k.Tag == mergeTag {
			merges = append(merges, v)
			continue
		}
		seen[k.Value] = true
		content = append(content, k, v)
	}

	for len(merges) > 0 {
		source := merges[0]
		merges = merges[1:]
		if source.Kind == yaml.AliasNode {
			source = source.Alias
		}
		if source.Kind == yaml.SequenceNode {
			merges = append(merges, source.Content...)
			continue
		}
		merged := mergedContent(source)
		for i := 0; i < len(merged); i += 2 {
			if !seen[merged[i].Value] {
				seen[merged[i].Value] = true
				content = append(content, merged[i], merged[i+1])
			}
		}
	}
	return content
}

// The json library can only marshal maps with string keys, and so all of our lists and maps that go into documentation
// must be converted to have only string keys before marshalling
func convertHelmValuesToJsonable(values *yaml.Node) interface{} {
	switch values.Kind {
	case yaml.MappingNode:
		convertedMap := make(map[string]interface{})

		content := mergedContent(values)
		for i := 0; i < len(content); i += 2 {
			k := content[i]
			v := content[i+1]
			convertedMap[k.Value] = convertHelmValuesToJsonable(v)
		}

		return convertedMap
	case yaml.SequenceNode:
		convertedList := make([]interface{}, 0)

		for _, v := range values.Content {
			convertedList = append(convertedList, convertHelmValuesToJsonable(v))
		}

		return convertedList
	case yaml.AliasNode:
		return convertHelmValuesToJsonable(values.Alias)
	case yaml.ScalarNode:
		switch values.Tag {
		case nullTag:
			return nil
		case strTag:
			fallthrough
		case timestampTag:
			return values.Value
		case intTag:
			var decodedValue int
			err := values.Decode(&decodedValue)
			if err != nil {
				log.Errorf("Failed to decode value from yaml node value %s", values.Value)
				return 0
			}
			return decodedValue
		case floatTag:
			var decodedValue float64
			err := values.Decode(&decodedValue)
			if err != nil {
				log.Errorf("Failed to decode value from yaml node value %s", values.Value)
				return 0
			}
			return decodedValue

		case boolTag:
			var decodedValue bool
			err := values.Decode(&decodedValue)
			if err != nil {
				log.Errorf("Failed to decode value from yaml node value %s", values.Value)
				return 0
			}
			return decodedValue
		}
	}

	return nil
}
