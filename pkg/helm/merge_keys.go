package helm

import "go.yaml.in/yaml/v3"

const mergeTag = "!!merge"

// MappingEntry is a key of a map and its value after merge keys ("<<") are applied.
type MappingEntry struct {
	Key     *yaml.Node
	Value   *yaml.Node
	Aliased bool // merged from an alias, so defined elsewhere in the file
}

func hasMergeKey(node *yaml.Node) bool {
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Tag == mergeTag {
			return true
		}
	}
	return false
}

// MappingEntries returns the entries of a map with its merge keys applied like Helm does: in file order, so that a
// merge replaces the keys above it and is replaced by the keys below it.
func MappingEntries(node *yaml.Node) []MappingEntry {
	entries := make([]MappingEntry, 0, len(node.Content)/2)
	if !hasMergeKey(node) {
		for i := 0; i+1 < len(node.Content); i += 2 {
			entries = append(entries, MappingEntry{Key: node.Content[i], Value: node.Content[i+1]})
		}
		return entries
	}

	positions := make(map[string]int)
	set := func(entry MappingEntry) {
		if position, ok := positions[entry.Key.Value]; ok {
			entries[position] = entry
			return
		}
		positions[entry.Key.Value] = len(entries)
		entries = append(entries, entry)
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Tag != mergeTag {
			set(MappingEntry{Key: node.Content[i], Value: node.Content[i+1]})
			continue
		}
		for _, entry := range mergeSourceEntries(node.Content[i+1]) {
			set(entry)
		}
	}
	return entries
}

// mergeSourceEntries returns the entries of the value of a merge key, those with the highest precedence last.
func mergeSourceEntries(source *yaml.Node) []MappingEntry {
	switch source.Kind {
	case yaml.AliasNode:
		entries := mergeSourceEntries(source.Alias)
		for i := range entries {
			entries[i].Aliased = true
		}
		return entries
	case yaml.SequenceNode:
		var entries []MappingEntry
		for i := len(source.Content) - 1; i >= 0; i-- { // Earlier maps take precedence over later ones.
			entries = append(entries, mergeSourceEntries(source.Content[i])...)
		}
		return entries
	case yaml.MappingNode:
		return MappingEntries(source)
	}
	return nil
}

// hideIgnoredMergedKeys removes ignored keys from every place that a map with merge keys takes them from. Removing only
// the ignored key itself would bring back a value that it overrides.
func hideIgnoredMergedKeys(root *yaml.Node) {
	// Collect first: a map can only tell that a merged key is ignored while the anchor still has that key.
	hidden := make(map[*yaml.Node]map[string]bool)
	collectHiddenKeys(root, hidden)
	for node, keys := range hidden {
		node.Content = withoutKeys(node, keys).Content
	}
}

func collectHiddenKeys(node *yaml.Node, hidden map[*yaml.Node]map[string]bool) {
	if node.Kind == yaml.MappingNode && hasMergeKey(node) {
		keys := make(map[string]bool)
		for i := 0; i+1 < len(node.Content); i += 2 {
			if key := node.Content[i]; key.Tag != mergeTag && isIgnored(key) {
				keys[key.Value] = true
			}
		}
		for _, entry := range MappingEntries(withoutKeys(node, nil)) {
			if isIgnored(entry.Key) {
				keys[entry.Key.Value] = true
			}
		}
		if len(keys) > 0 {
			hidden[node] = keys
		}
	}
	for _, child := range node.Content {
		collectHiddenKeys(child, hidden)
	}
}

// withoutKeys returns a copy of a map, or of the value of a merge key, without the given keys and ignored merges.
func withoutKeys(node *yaml.Node, keys map[string]bool) *yaml.Node {
	result := *node
	switch node.Kind {
	case yaml.AliasNode:
		result.Alias = withoutKeys(node.Alias, keys)
	case yaml.SequenceNode:
		result.Content = make([]*yaml.Node, 0, len(node.Content))
		for _, child := range node.Content {
			result.Content = append(result.Content, withoutKeys(child, keys))
		}
	case yaml.MappingNode:
		result.Content = make([]*yaml.Node, 0, len(node.Content))
		for i := 0; i+1 < len(node.Content); i += 2 {
			key, value := node.Content[i], node.Content[i+1]
			if key.Tag == mergeTag {
				if isIgnored(key) {
					continue
				}
				value = withoutKeys(value, keys)
			} else if keys[key.Value] {
				continue
			}
			result.Content = append(result.Content, key, value)
		}
	}
	return &result
}
