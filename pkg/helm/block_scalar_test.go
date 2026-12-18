package helm

import (
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

var commentLine = regexp.MustCompile(`^\s*#`)

func TestBlockScalarLinesMatchYAMLComments(t *testing.T) {
	snippets := []string{
		"script: |\n  # @extra -- Example\n  echo hello\nreplicas: 1\n",
		"parent:\n  script: |\n    # @extra -- Nested\n    echo\n  replicas: 1\n",
		"script: >\n  # @extra -- Folded\n  echo hello\n",
		"extraPodSpec: |\n#  nodeSelector:\n#    a.label: value\nnext: 1\n",
		"global:\n  existingSecret: |\n  # -- comment\n  shared: x\n",
		"script: |2\n  # @extra -- Inside\n # @extra -- Outside\nreal: 1\n",
		"items:\n  - |\n    # @extra -- Item\n    echo\n  # @extra -- After item\n  - next: 1\n",
		"items:\n  - name: |\n      # @extra -- Inside name\n      x\n    # @extra -- Sibling\n    other: 1\n",
		"items:\n  - name: |\n    # @extra -- Same indent as key\n    other: 1\n",
		"parent:\n  script:\n    |\n    # @extra -- Bare pipe\n    text\n",
		"# @extra -- Before\n# body\nscript: |\n  # @extra -- Fake\n  echo\n# @extra -- After\n# kept\n",
		"script: some >\n  # @extra -- Not a block\n",
		"script: \"# @extra -- Quoted\"\n# @extra -- Real quoted\n# body\n",
		"script: | # keep\n  # @extra -- Under indicator comment\n  echo\n",
		"script: |-\n  # @extra -- Chomp\n  echo\nnext: 1\n",
		"script: |+\n  # @extra -- Plus\n  echo\n",
		"script: &a |\n  # @extra -- Anchor\n  x\n",
		"script: !!str |\n  # @extra -- Tag\n  x\n",
		"script: |\n\n  # @extra -- After blank\n  x\nnext: 1\n",
		"note: use | to pipe\n# @extra -- After plain\n# body\n",
		"\"a:b\": |\n  # @extra -- Quoted key\n  v\n",
		"items:\n  -\n    |\n    # @extra -- Seq bare\n",
		"- |2\n  # @extra -- Two\n # @extra -- One\n",
	}

	for _, src := range snippets {
		t.Run(firstLine(src), func(t *testing.T) {
			comments, err := yamlComments(src)
			if err != nil {
				t.Fatalf("unmarshal: %v\nsource:\n%s", err, src)
			}
			var tracker blockScalarTracker
			for _, line := range strings.Split(strings.TrimSuffix(src, "\n"), "\n") {
				if !commentLine.MatchString(line) {
					tracker.feed(line)
					continue
				}
				inside := tracker.feed(line)
				inComment := strings.Contains(comments, strings.TrimSpace(line))
				if inside == inComment {
					t.Errorf("line %q inside=%v inComment=%v\ncomments:\n%s", line, inside, inComment, comments)
				}
			}
		})
	}
}

func yamlComments(src string) (string, error) {
	var node yaml.Node
	if err := yaml.Unmarshal([]byte(src), &node); err != nil {
		return "", err
	}
	var b strings.Builder
	var walk func(*yaml.Node)
	walk = func(n *yaml.Node) {
		if n == nil {
			return
		}
		for _, comment := range []string{n.HeadComment, n.LineComment, n.FootComment} {
			if comment != "" {
				b.WriteString(comment)
				b.WriteByte('\n')
			}
		}
		for _, child := range n.Content {
			walk(child)
		}
	}
	walk(&node)
	return b.String(), nil
}

func firstLine(src string) string {
	line, _, _ := strings.Cut(src, "\n")
	if len(line) > 40 {
		return line[:40]
	}
	return line
}
