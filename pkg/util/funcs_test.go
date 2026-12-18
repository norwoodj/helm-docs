package util

import (
	"strings"
	"testing"
	"text/template"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func render(tpl string) (string, error) {
	t, err := template.New("test").Funcs(FuncMap()).Parse(tpl)
	if err != nil {
		return "", err
	}
	var out strings.Builder
	err = t.Execute(&out, nil)
	return out.String(), err
}

func TestYAMLRoundTripPreservesLiteralMergeKey(t *testing.T) {
	out, err := render(`{{ index (dict "<<" "literal" | toYaml | fromYaml) "<<" }}`)
	require.NoError(t, err)
	assert.Equal(t, "literal", out)
}

func TestHighlight(t *testing.T) {
	f := func(tpl, expected string) {
		t.Helper()
		out, err := render(tpl)
		require.NoError(t, err)
		assert.Contains(t, out, expected)
		assert.NotContains(t, out, "<html")
		assert.NotContains(t, out, "<style")
	}
	f(`{{ "replicas: 2" | highlight "yaml" "html" "github" }}`, `<span style="`)
	f(`{{ highlight "yaml" "html" "" "replicas: 2" }}`, "replicas")
	f(`{{ "replicas: 2" | highlight "yaml" "html-styleless" "" }}`, `<pre class="chroma">`)
	f(`{{ "a: <b>" | highlight "yaml" "html" "github" }}`, "&lt;b&gt;")
	f(`{{ "replicas: 2" | highlight "unknown" "html" "github" }}`, "replicas: 2")
	f(`{{ "replicas: 2" | highlight "yaml" "noop" "" }}`, "replicas: 2")
}

func TestHighlight_Errors(t *testing.T) {
	f := func(tpl, expected string) {
		t.Helper()
		_, err := render(tpl)
		assert.ErrorContains(t, err, expected)
	}
	f(`{{ "replicas: 2" | highlight "yaml" "htlm" "github" }}`, `unknown highlight formatter "htlm"`)
	f(`{{ "replicas: 2" | highlight "yaml" "" "github" }}`, `unknown highlight formatter ""`)
	f(`{{ "replicas: 2" | highlight "yaml" "html" "gihtub" }}`, `unknown highlight style "gihtub"`)
}
