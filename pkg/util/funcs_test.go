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

func TestHtmlEscapeJSON(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "unicode",
			input:    `\u003cdiv\u003eHello \u0026 goodbye\u003c/div\u003e`,
			expected: `&lt;div&gt;Hello &amp; goodbye&lt;/div&gt;`,
		},
		{
			name:     "quotes untouched",
			input:    `{"a": "b"}`,
			expected: `{"a": "b"}`,
		},
		{
			name:     "no escaping needed",
			input:    `hello world`,
			expected: `hello world`,
		},
		{
			name:     "empty string",
			input:    ``,
			expected: ``,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := htmlEscapeJSON(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}
