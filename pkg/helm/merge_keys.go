package helm

import "go.yaml.in/yaml/v3"

const mergeTag = "!!merge"

// MappingEntry is a key of a map and its value after merge keys ("<<") are applied.
type MappingEntry struct {
	Key     *yaml.Node
	Value   *yaml.Node
	Aliased bool // merged from an alias, so defined elsewhere in the file

	hidden bool // ignored in this map or in the map that it is merged from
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
			key := node.Content[i]
			entries = append(entries, MappingEntry{Key: key, Value: node.Content[i+1], hidden: isIgnored(key)})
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
	ignored := make(map[string]bool)
	for i := 0; i+1 < len(node.Content); i += 2 {
		key, value := node.Content[i], node.Content[i+1]
		if key.Tag != mergeTag {
			set(MappingEntry{Key: key, Value: value, hidden: isIgnored(key)})
			ignored[key.Value] = ignored[key.Value] || isIgnored(key)
			continue
		}
		for _, entry := range mergeSourceEntries(value) {
			entry.hidden = entry.hidden || isIgnored(key)
			set(entry)
		}
	}
	for i, entry := range entries {
		// An ignored key stays ignored when a merge below it replaces its value.
		entries[i].hidden = entry.hidden || ignored[entry.Key.Value]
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

// removeIgnoredValues removes ignored values. In a map with merge keys, it removes an ignored key from every place that
// the map takes it from. Removing only the ignored key itself would bring back a value that it overrides.
func removeIgnoredValues(root *yaml.Node) {
	// Resolve every map before changing one: a map depends on the ignored keys of the maps that it merges.
	contents := make(map[*yaml.Node][]*yaml.Node)
	collectVisibleContents(root, contents)
	filterIgnoredValues(root, false)
	for node, content := range contents {
		node.Content = content
	}
}

func collectVisibleContents(node *yaml.Node, contents map[*yaml.Node][]*yaml.Node) {
	if node.Kind == yaml.MappingNode && hasMergeKey(node) {
		hidden := make(map[string]bool)
		for _, entry := range MappingEntries(node) {
			if entry.hidden {
				hidden[entry.Key.Value] = true
			}
		}
		if len(hidden) > 0 {
			contents[node] = withoutKeys(node, hidden).Content
		}
	}
	for _, child := range node.Content {
		collectVisibleContents(child, contents)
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
