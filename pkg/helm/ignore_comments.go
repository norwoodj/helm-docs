package helm

import (
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"
)

type parsedLegacyComment struct {
	lines      []string
	endLine    int
	isDetached bool
}

// nodePos identifies a physical YAML node across shallow copies made by
// withoutKeys during merge ignore filtering.
type nodePos struct {
	kind yaml.Kind
	line int
	col  int
}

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

func collectPhysicalNodes(node *yaml.Node, out *[]*yaml.Node) {
	if node == nil {
		return
	}
	*out = append(*out, node)
	// Aliases do not own physical source comments; only walk AST children.
	for _, child := range node.Content {
		collectPhysicalNodes(child, out)
	}
}

func collectReachableNodePositions(node *yaml.Node, seen map[*yaml.Node]bool, positions map[nodePos]bool) {
	if node == nil || seen[node] {
		return
	}
	seen[node] = true
	positions[nodePos{kind: node.Kind, line: node.Line, col: node.Column}] = true
	if node.Kind == yaml.AliasNode {
		collectReachableNodePositions(node.Alias, seen, positions)
	}
	for _, child := range node.Content {
		collectReachableNodePositions(child, seen, positions)
	}
}

func attachedHeadCommentLines(headComment string) []string {
	if headComment == "" {
		return nil
	}
	// A blank line separates detached comments from the comment block directly
	// attached to a YAML node.
	if idx := strings.LastIndex(headComment, "\n\n"); idx >= 0 {
		headComment = headComment[idx+2:]
	}
	raw := strings.Split(headComment, "\n")
	lines := make([]string, 0, len(raw))
	for _, line := range raw {
		lines = append(lines, strings.TrimSpace(line))
	}
	return lines
}

func trimCommentLines(lines []string) []string {
	trimmed := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed = append(trimmed, strings.TrimSpace(line))
	}
	return trimmed
}

func containsLineSequence(haystack, needle []string) bool {
	if len(needle) == 0 || len(needle) > len(haystack) {
		return false
	}
	for i := 0; i <= len(haystack)-len(needle); i++ {
		matched := true
		for j := range needle {
			if haystack[i+j] != needle[j] {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}

// isOwnedByRemovedNode reports whether an attached legacy comment belongs to a
// YAML node that was removed by ignore filtering (for example, a child comment
// inside an ignored parent map or sequence item).
func isOwnedByRemovedNode(c parsedLegacyComment, rawNodes []*yaml.Node, surviving map[nodePos]bool) bool {
	if c.isDetached || len(c.lines) == 0 {
		return false
	}
	needle := trimCommentLines(c.lines)
	targetLine := c.endLine + 1
	for _, n := range rawNodes {
		if n.Line < targetLine {
			continue
		}
		if n.HeadComment != "" && containsLineSequence(attachedHeadCommentLines(n.HeadComment), needle) {
			return !surviving[nodePos{kind: n.Kind, line: n.Line, col: n.Column}]
		}
		// An attached comment cannot skip past a scalar or alias node at or
		// after targetLine to attach to an unrelated later node.
		if n.Kind == yaml.ScalarNode || n.Kind == yaml.AliasNode {
			return false
		}
	}
	return false
}

type sequenceDescriptionRemapper struct {
	exactRemaps           map[string]string
	removedRenderPrefixes []string
	removedStrictPrefixes []string
	active                map[*yaml.Node]bool
}

func collectSequenceDescriptionRemap(root *yaml.Node) *sequenceDescriptionRemapper {
	if root == nil || len(root.Content) == 0 {
		return nil
	}
	r := &sequenceDescriptionRemapper{
		exactRemaps: make(map[string]string),
		active:      make(map[*yaml.Node]bool),
	}
	r.walk(root.Content[0], "", "", nil, nil, false, false, false)
	if len(r.exactRemaps) == 0 && len(r.removedRenderPrefixes) == 0 && len(r.removedStrictPrefixes) == 0 {
		return nil
	}
	return r
}

func (r *sequenceDescriptionRemapper) walk(
	node *yaml.Node,
	oldRender, newRender string,
	oldStrict, newStrict []string,
	renderAmbiguous, strictAmbiguous bool,
	shifted bool,
) {
	if node == nil || r.active[node] {
		return
	}
	r.active[node] = true
	defer delete(r.active, node)

	switch node.Kind {
	case yaml.AliasNode:
		r.walk(node.Alias, oldRender, newRender, oldStrict, newStrict, renderAmbiguous, strictAmbiguous, shifted)
	case yaml.MappingNode:
		for _, entry := range MappingEntries(node) {
			if entry.hidden {
				continue
			}
			key := entry.Key.Value
			nextRenderAmbiguous := renderAmbiguous || !isUnambiguousRenderKey(key)
			nextStrictAmbiguous := strictAmbiguous || !isUnambiguousStrictKey(key)
			nextOldRender := FormatNextObjectKeyPrefix(oldRender, key)
			nextNewRender := FormatNextObjectKeyPrefix(newRender, key)
			nextOldStrict := childPath(oldStrict, key)
			nextNewStrict := childPath(newStrict, key)
			if shifted {
				if !nextRenderAmbiguous && nextOldRender != nextNewRender {
					r.exactRemaps[nextOldRender] = nextNewRender
				}
				if !nextStrictAmbiguous {
					oldS := strings.Join(nextOldStrict, ".")
					newS := strings.Join(nextNewStrict, ".")
					if oldS != newS {
						r.exactRemaps[oldS] = newS
					}
				}
			}
			r.walk(entry.Value, nextOldRender, nextNewRender, nextOldStrict, nextNewStrict, nextRenderAmbiguous, nextStrictAmbiguous, shifted)
		}
	case yaml.SequenceNode:
		newIdx := 0
		for oldIdx, child := range node.Content {
			nextOldRender := FormatNextListKeyPrefix(oldRender, oldIdx)
			nextOldStrict := childPath(oldStrict, fmt.Sprintf("[%d]", oldIdx))
			if isIgnored(child) {
				if !renderAmbiguous {
					r.removedRenderPrefixes = append(r.removedRenderPrefixes, nextOldRender)
				}
				if !strictAmbiguous {
					r.removedStrictPrefixes = append(r.removedStrictPrefixes, strings.Join(nextOldStrict, "."))
				}
				continue
			}
			nextNewRender := FormatNextListKeyPrefix(newRender, newIdx)
			nextNewStrict := childPath(newStrict, fmt.Sprintf("[%d]", newIdx))
			itemShifted := shifted || oldIdx != newIdx
			if itemShifted && !renderAmbiguous && nextOldRender != nextNewRender {
				r.exactRemaps[nextOldRender] = nextNewRender
			}
			r.walk(child, nextOldRender, nextNewRender, nextOldStrict, nextNewStrict, renderAmbiguous, strictAmbiguous, itemShifted)
			newIdx++
		}
	}
}

func (r *sequenceDescriptionRemapper) apply(descriptions map[string]ChartValueDescription) map[string]ChartValueDescription {
	if r == nil || len(descriptions) == 0 {
		return descriptions
	}
	remapped := make(map[string]ChartValueDescription, len(descriptions))
	for key, desc := range descriptions {
		if newKey, ok := r.exactRemaps[key]; ok {
			remapped[newKey] = desc
			continue
		}
		if isRemovedSequenceKey(key, r.removedRenderPrefixes, r.removedStrictPrefixes) {
			continue
		}
		remapped[key] = desc
	}
	return remapped
}

func isRemovedSequenceKey(key string, renderPrefixes, strictPrefixes []string) bool {
	for _, prefix := range renderPrefixes {
		if key == prefix || strings.HasPrefix(key, prefix+".") || strings.HasPrefix(key, prefix+"[") {
			return true
		}
	}
	for _, prefix := range strictPrefixes {
		if key == prefix || strings.HasPrefix(key, prefix+".") {
			return true
		}
	}
	return false
}
