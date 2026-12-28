package helm

import "go.yaml.in/yaml/v3"

const mergeTag = "!!merge"

// MappingEntry is a key of a map and its value after merge keys ("<<") are applied.
type MappingEntry struct {
	Key   *yaml.Node
	Value *yaml.Node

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

// MappingEntries returns the winning entries in YAML order. As in Helm, a merge
// replaces keys above it and is replaced by keys below it.
func MappingEntries(node *yaml.Node) []MappingEntry {
	entries := make([]MappingEntry, 0, len(node.Content)/2)
	merged := false
	ignored := make(map[string]bool)
	for i := 0; i+1 < len(node.Content); i += 2 {
		key, value := node.Content[i], node.Content[i+1]
		hidden := isIgnoredEntry(key, value)
		if key.Tag != mergeTag {
			entries = append(entries, MappingEntry{Key: key, Value: value, hidden: hidden})
			if hidden {
				ignored[key.Value] = true
			}
			continue
		}
		merged = true
		for _, entry := range mergeSourceEntries(value) {
			entry.hidden = entry.hidden || hidden
			entries = append(entries, entry)
		}
	}
	if !merged {
		return entries
	}

	// An override takes the position of its own occurrence in the map.
	last := make(map[string]int)
	for i, entry := range entries {
		last[entry.Key.Value] = i
	}
	winners := entries[:0]
	for i, entry := range entries {
		if last[entry.Key.Value] != i {
			continue
		}
		// An ignored key stays ignored when a merge below it replaces its value.
		entry.hidden = entry.hidden || ignored[entry.Key.Value]
		winners = append(winners, entry)
	}
	return winners
}

// mergeSourceEntries resolves a merge source in YAML order.
func mergeSourceEntries(source *yaml.Node) []MappingEntry {
	switch source.Kind {
	case yaml.AliasNode:
		return mergeSourceEntries(source.Alias)
	case yaml.SequenceNode:
		var entries []MappingEntry
		// Within a merge sequence the first map containing a key wins.
		seen := make(map[string]bool)
		for _, child := range source.Content {
			if isIgnored(child) {
				continue
			}
			for _, entry := range mergeSourceEntries(child) {
				if !seen[entry.Key.Value] {
					seen[entry.Key.Value] = true
					entries = append(entries, entry)
				}
			}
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
	// Record hidden keys before filtering removes the evidence of an override.
	var merges []ignoredMergeKeys
	collectIgnoredMergeKeys(root, &merges)
	filterIgnoredValues(root, false)
	for _, merge := range merges {
		merge.node.Content = withoutKeys(merge.node, merge.keys).Content
	}
}

type ignoredMergeKeys struct {
	node *yaml.Node
	keys map[string]bool
}

func collectIgnoredMergeKeys(node *yaml.Node, merges *[]ignoredMergeKeys) {
	// Inline sources are children and anchors precede their aliases. Postorder
	// ensures each copy uses the already filtered contents of its sources.
	for _, child := range node.Content {
		collectIgnoredMergeKeys(child, merges)
	}
	if node.Kind != yaml.MappingNode || !hasMergeKey(node) {
		return
	}
	hidden := make(map[string]bool)
	for _, entry := range MappingEntries(node) {
		if entry.hidden {
			hidden[entry.Key.Value] = true
		}
	}
	if len(hidden) > 0 {
		*merges = append(*merges, ignoredMergeKeys{node, hidden})
	}
}

// withoutKeys returns a copy of a map, or of the value of a merge key, without the given keys.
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
				value = withoutKeys(value, keys)
			} else if keys[key.Value] {
				continue
			}
			result.Content = append(result.Content, key, value)
		}
	}
	return &result
}
