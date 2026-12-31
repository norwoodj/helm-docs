package helm

import (
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Named annotations belong to an original path and node occurrence, not every
// use of a shared YAML node.
type legacySkipTarget struct {
	node *yaml.Node
	path string
}

type legacyCommentLocation struct {
	start int
	end   int
}

type legacyStrictSkipBindings struct {
	root        *yaml.Node
	targets     map[legacySkipTarget]string
	listIndices map[*yaml.Node]int
}

func legacyBindingObjectPath(prefix, key string) string {
	// Brackets distinguish sequence positions from literal mapping keys.
	if key == "" || strings.ContainsAny(key, ". []\"\\\t\n\r") {
		key = strconv.Quote(key)
	}
	if prefix == "" {
		return key
	}
	return prefix + "." + key
}

// Record original list indices and the lines of ignored entries. An alias
// reference does not own the source comments of its target.
func recordLegacyOrigins(node *yaml.Node, ignored bool, lines []string, indices map[*yaml.Node]int, ignoredLines map[int]bool) {
	ignored = ignored || isIgnored(node)
	if ignored && node.Line > 0 && node.Line <= len(lines) {
		line := node.Line - 1
		ignoredLines[line] = true
		// A block sequence item can start on a bare dash above its value.
		for line > 0 && strings.TrimSpace(lines[line-1]) == "-" {
			line--
			ignoredLines[line] = true
		}
	}
	switch node.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(node.Content); i += 2 {
			key, value := node.Content[i], node.Content[i+1]
			hidden := ignored || isIgnoredEntry(key, value)
			recordLegacyOrigins(key, hidden, lines, indices, ignoredLines)
			recordLegacyOrigins(value, hidden, lines, indices, ignoredLines)
		}
	default:
		for i, child := range node.Content {
			if node.Kind == yaml.SequenceNode {
				indices[child] = i
			}
			recordLegacyOrigins(child, ignored, lines, indices, ignoredLines)
		}
	}
}

// Bind the effective parsed comments while original list indices still exist.
// Strict validation can then look up the original path of a surviving item.
func bindLegacyStrictSkips(root *yaml.Node, comments map[string]ChartValueDescription, locations map[string]legacyCommentLocation, contents []byte, includeIgnored bool) legacyStrictSkipBindings {
	prefixes := make(map[string]bool)
	for key, desc := range comments {
		if !shouldSkipChildren(desc, false) {
			continue
		}
		prefixes[key] = true
		prefixes[""] = true
		for i, ch := range key {
			if ch == '.' || ch == '[' {
				prefixes[key[:i]] = true
			}
		}
	}
	if len(prefixes) == 0 || len(root.Content) == 0 {
		return legacyStrictSkipBindings{}
	}
	bindings := legacyStrictSkipBindings{
		root:        root,
		targets:     make(map[legacySkipTarget]string),
		listIndices: make(map[*yaml.Node]int),
	}
	ignoredLines := make(map[int]bool)
	recordLegacyOrigins(root, false, strings.Split(string(contents), "\n"), bindings.listIndices, ignoredLines)
	bind := func(node *yaml.Node, original, alternate string) {
		key := original
		if _, ok := comments[alternate]; alternate != original && ok {
			if _, found := comments[original]; !found || locations[alternate].start > locations[original].start {
				key = alternate
			}
		}
		desc, ok := comments[key]
		if !ok || !shouldSkipChildren(desc, false) {
			return
		}
		// A detached full-path comment ends at a blank line. An attached
		// comment whose owning entry is ignored must not exempt another node.
		if !includeIgnored && ignoredLines[locations[key].end] {
			return
		}
		bindings.targets[legacySkipTarget{node: node, path: original}] = key
	}
	active := make(map[*yaml.Node]bool)
	var walk func(*yaml.Node, string, string)
	walk = func(node *yaml.Node, original, alternate string) {
		if node == nil || active[node] || (!prefixes[original] && !prefixes[alternate]) {
			return
		}
		active[node] = true
		defer delete(active, node)
		switch node.Kind {
		case yaml.AliasNode:
			walk(node.Alias, original, alternate)
		case yaml.MappingNode:
			for _, entry := range MappingEntries(node) {
				if !includeIgnored && entry.hidden {
					continue
				}
				path := legacyBindingObjectPath(original, entry.Key.Value)
				altPath := legacyBindingObjectPath(alternate, entry.Key.Value)
				bind(entry.Key, path, altPath)
				walk(entry.Value, path, altPath)
			}
		case yaml.SequenceNode:
			for i, child := range node.Content {
				path := FormatNextListKeyPrefix(original, i)
				altPath := formatNextStrictListPath(alternate, i)
				bind(child, path, altPath)
				walk(child, path, altPath)
			}
		}
	}
	walk(root.Content[0], "", "")
	return bindings
}

// Preserve original bindings for descriptions parsed before ignore filtering.
func legacyBindingsForDocumentation(root *yaml.Node, comments map[string]ChartValueDescription) legacyStrictSkipBindings {
	for _, desc := range comments {
		if binding := desc.legacyStrictSkips; binding != nil && binding.root == root {
			return *binding
		}
	}
	return bindLegacyStrictSkips(root, comments, nil, nil, true)
}

func (c *documentationChecker) hasBoundLegacySkip(node *yaml.Node, path string) bool {
	key, ok := c.legacySkips.targets[legacySkipTarget{node: node, path: path}]
	return ok && shouldSkipChildren(c.comments[key], false)
}
