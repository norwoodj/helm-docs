package helm

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// isUnambiguousStrictKey reports whether a mapping key can be addressed
// unambiguously in unquoted dot-joined strict paths (e.g. "gateway.probe"
// or "groups.[0].[1].config"). Empty keys and keys containing '.', '[', or ']'
// can collide with nested paths or list indices.
func isUnambiguousStrictKey(key string) bool {
	return key != "" && !strings.ContainsAny(key, ".[]")
}

// isUnambiguousRenderKey reports whether a mapping key can be addressed
// unambiguously in Values-table render paths (FormatNextObjectKeyPrefix /
// FormatNextListKeyPrefix) for list-item lookups (e.g. "hosts[0]" or
// `"my.hosts"[0]`). Empty keys are dropped by FormatNextObjectKeyPrefix,
// literal brackets collide with list indices, and literal quotes collide with
// quoted keys.
func isUnambiguousRenderKey(key string) bool {
	return key != "" && !strings.ContainsAny(key, "[]\"\t\r\n")
}

func hasIgnoredNodes(node *yaml.Node) bool {
	if node == nil {
		return false
	}
	if isIgnored(node) {
		return true
	}
	for _, child := range node.Content {
		if hasIgnoredNodes(child) {
			return true
		}
	}
	return false
}

// Source comments belong to physical nodes, even when an alias elsewhere
// keeps the value of an ignored anchor reachable.
func collectActiveLegacyStrictSkips(root *yaml.Node, includeIgnored bool) map[string]bool {
	active := make(map[string]bool)
	read := func(comment string, ignored bool) {
		if comment == "" {
			return
		}
		paragraphs := splitCommentParagraphs(comment)
		endsWithBlankLine := strings.HasSuffix(comment, "\n")
		if ignored && !endsWithBlankLine && len(paragraphs) > 0 {
			paragraphs = paragraphs[:len(paragraphs)-1]
		}
		for _, lines := range paragraphs {
			key, desc := legacyParagraph(lines, includeIgnored)
			if key != "" {
				active[key] = shouldSkipChildren(desc, false)
			}
		}
	}
	var visit func(*yaml.Node, bool)
	visit = func(node *yaml.Node, ignored bool) {
		read(node.HeadComment, ignored)
		if ignored {
			return
		}
		switch node.Kind {
		case yaml.MappingNode:
			for i := 0; i+1 < len(node.Content); i += 2 {
				key, value := node.Content[i], node.Content[i+1]
				keyHidden := !includeIgnored && isIgnored(key)
				valueHidden := !includeIgnored && isIgnored(value)
				visit(key, keyHidden || valueHidden)
				if !keyHidden {
					visit(value, valueHidden)
				}
			}
		case yaml.DocumentNode, yaml.SequenceNode:
			for _, child := range node.Content {
				visit(child, node.Kind == yaml.SequenceNode && !includeIgnored && isIgnored(child))
			}
		}
		read(node.FootComment, false)
	}
	visit(root, false)
	return active
}

func splitCommentParagraphs(comment string) [][]string {
	var paragraphs [][]string
	var lines []string
	for line := range strings.SplitSeq(comment, "\n") {
		if strings.TrimSpace(line) != "" {
			lines = append(lines, line)
		} else if len(lines) > 0 {
			paragraphs = append(paragraphs, lines)
			lines = nil
		}
	}
	if len(lines) > 0 {
		paragraphs = append(paragraphs, lines)
	}
	return paragraphs
}

func legacyParagraph(lines []string, includeIgnored bool) (string, ChartValueDescription) {
	if includeIgnored {
		lines = stripIgnoreAnnotations(lines)
	}
	start := -1
	for i, line := range lines {
		if extraRegex.MatchString(line) || rawDescriptionRegex.MatchString(line) {
			break
		}
		if !includeIgnored && ignoreAnnotationRegex.MatchString(line) {
			return "", ChartValueDescription{}
		}
		if start >= 0 || isValueAnnotation(line) {
			continue
		}
		if key, _, ok := splitValueDescriptionLine(line); ok && key != "" {
			start = i
		}
	}
	if start < 0 {
		return "", ChartValueDescription{}
	}
	return parseComment(lines[start:], false)
}

// Propagate through reverse edges so recursive aliases also see ignored
// descendants found after the back edge.
func computeIgnoredSubtrees(root *yaml.Node) map[*yaml.Node]bool {
	parents := make(map[*yaml.Node][]*yaml.Node)
	ignored := make(map[*yaml.Node]bool)
	var mark func(*yaml.Node)
	mark = func(node *yaml.Node) {
		if ignored[node] {
			return
		}
		ignored[node] = true
		for _, parent := range parents[node] {
			mark(parent)
		}
	}
	var index func(*yaml.Node)
	index = func(node *yaml.Node) {
		if node.Alias != nil {
			parents[node.Alias] = append(parents[node.Alias], node)
		}
		for _, child := range node.Content {
			parents[child] = append(parents[child], node)
			index(child)
		}
	}
	index(root)
	for node := range parents {
		if isIgnored(node) {
			mark(node)
		}
	}
	return ignored
}

func reconcileLegacyStrictSkips(root *yaml.Node, descriptions map[string]ChartValueDescription, includeIgnored bool) {
	active := collectActiveLegacyStrictSkips(root, includeIgnored)
	var plan skipMoves
	if !includeIgnored && hasIgnoredNodes(root) && len(root.Content) > 0 {
		plan = planSkipMoves(root, active)
	}
	// Clear stale bits before applying moves. A destination can itself be
	// another item's source, and ordinary descriptions stay at their keys.
	for key, desc := range descriptions {
		desc.StrictSkipTargetPath = ""
		desc.StrictSkipChildren = active[key] && hasNonEmptyDescription(desc) && !plan.cleared[key] &&
			!isRemovedSequenceKey(key, plan.removedRender, plan.removedStrict)
		descriptions[key] = desc
	}
	for _, dstKey := range slices.Sorted(maps.Keys(plan.moved)) {
		srcKey := plan.moved[dstKey]
		src := descriptions[srcKey]
		if hasNonEmptyDescription(src) {
			src.StrictSkipTargetPath = dstKey
			descriptions[srcKey] = src
		}
	}
}

type skipMoves struct {
	active, walkPrefixes, cleared map[string]bool
	moved                         map[string]string
	removedRender, removedStrict  map[string]bool
	ignoredSubtree, activeStack   map[*yaml.Node]bool
}

func planSkipMoves(root *yaml.Node, active map[string]bool) skipMoves {
	var prefixes map[string]bool
	for key, skip := range active {
		if !skip {
			continue
		}
		if prefixes == nil {
			prefixes = map[string]bool{"": true}
		}
		for i, ch := range key {
			if ch == '.' || ch == '[' {
				prefixes[key[:i]] = true
			}
		}
	}
	if prefixes == nil {
		return skipMoves{}
	}
	plan := skipMoves{
		active:         active,
		walkPrefixes:   prefixes,
		cleared:        make(map[string]bool),
		moved:          make(map[string]string),
		removedRender:  make(map[string]bool),
		removedStrict:  make(map[string]bool),
		ignoredSubtree: computeIgnoredSubtrees(root),
		activeStack:    make(map[*yaml.Node]bool),
	}
	plan.walk(root.Content[0], skipPath{})
	return plan
}

type skipPath struct {
	oldRender, newRender, oldStrict, newStrict string
	renderAmbiguous, strictAmbiguous, shifted  bool
}

func (m *skipMoves) remove(p skipPath) {
	if !p.renderAmbiguous {
		m.removedRender[p.oldRender] = true
	}
	if !p.strictAmbiguous {
		m.removedStrict[p.oldStrict] = true
	}
}

func (m *skipMoves) move(oldKey, newKey string) {
	m.cleared[newKey] = true
	if m.active[oldKey] && oldKey != newKey {
		m.moved[newKey] = oldKey
		m.cleared[oldKey] = true
	}
}

func (m *skipMoves) walk(node *yaml.Node, p skipPath) {
	if node == nil || m.activeStack[node] || (!p.shifted && !m.ignoredSubtree[node]) {
		return
	}
	// Only named descendants can need another move. Expanding an unrelated
	// shared anchor at every shifted path can take exponential time.
	if !m.walkPrefixes[p.oldRender] && !m.walkPrefixes[p.newRender] && !m.walkPrefixes[p.oldStrict] && !m.walkPrefixes[p.newStrict] {
		return
	}
	m.activeStack[node] = true
	defer delete(m.activeStack, node)
	switch node.Kind {
	case yaml.AliasNode:
		m.walk(node.Alias, p)
	case yaml.MappingNode:
		for _, entry := range MappingEntries(node) {
			key := entry.Key.Value
			next := p
			next.renderAmbiguous = p.renderAmbiguous || !isUnambiguousRenderKey(key)
			next.strictAmbiguous = p.strictAmbiguous || !isUnambiguousStrictKey(key)
			next.oldRender = FormatNextObjectKeyPrefix(p.oldRender, key)
			next.newRender = FormatNextObjectKeyPrefix(p.newRender, key)
			next.oldStrict = joinStrictPath(p.oldStrict, key)
			next.newStrict = joinStrictPath(p.newStrict, key)
			if entry.hidden {
				m.remove(next)
				continue
			}
			if p.shifted {
				if !next.strictAmbiguous {
					m.move(next.oldStrict, next.newStrict)
				}
				if !next.renderAmbiguous {
					m.cleared[next.newRender] = true
				}
			}
			m.walk(entry.Value, next)
		}
	case yaml.SequenceNode:
		newIdx := 0
		for oldIdx, child := range node.Content {
			next := p
			next.oldRender = FormatNextListKeyPrefix(p.oldRender, oldIdx)
			next.oldStrict = joinStrictPath(p.oldStrict, fmt.Sprintf("[%d]", oldIdx))
			if isIgnored(child) {
				m.remove(next)
				continue
			}
			next.newRender = FormatNextListKeyPrefix(p.newRender, newIdx)
			next.newStrict = joinStrictPath(p.newStrict, fmt.Sprintf("[%d]", newIdx))
			next.shifted = p.shifted || oldIdx != newIdx
			if next.shifted && !p.renderAmbiguous {
				m.move(next.oldRender, next.newRender)
			}
			m.walk(child, next)
			newIdx++
		}
	}
}

func joinStrictPath(prefix, key string) string {
	if prefix == "" {
		return key
	}
	return prefix + "." + key
}

func isRemovedSequenceKey(key string, render, strict map[string]bool) bool {
	if render == nil {
		return false
	}
	if render[key] || strict[key] {
		return true
	}
	for i, ch := range key {
		if (ch == '.' && strict[key[:i]]) || ((ch == '.' || ch == '[') && render[key[:i]]) {
			return true
		}
	}
	return false
}
