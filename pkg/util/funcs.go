package util

import (
	"fmt"
	"strings"
	"text/template"

	"github.com/Masterminds/sprig/v3"
	"github.com/alecthomas/chroma/v3"
	"github.com/alecthomas/chroma/v3/formatters"
	"github.com/alecthomas/chroma/v3/formatters/html"
	"github.com/alecthomas/chroma/v3/lexers"
	"github.com/alecthomas/chroma/v3/styles"
	"gopkg.in/yaml.v3"
)

func FuncMap() template.FuncMap {
	f := sprig.TxtFuncMap()
	f["toYaml"] = toYAML
	f["fromYaml"] = fromYAML
	f["highlight"] = highlight
	return f
}

// toYAML takes an interface, marshals it to yaml, and returns a string. It will
// always return a string, even on marshal error (empty string).
//
// This is designed to be called from a template.
func toYAML(v interface{}) string {
	data, err := yaml.Marshal(v)
	if err != nil {
		// Swallow errors inside of a template.
		return ""
	}
	return strings.TrimSuffix(string(data), "\n")
}

// fromYAML converts a YAML document into a map[string]interface{}.
//
// This is not a general-purpose YAML parser, and will not parse all valid
// YAML documents. Additionally, because its intended use is within templates
// it tolerates errors. It will insert the returned error message string into
// m["Error"] in the returned map.
func fromYAML(str string) map[string]interface{} {
	m := map[string]interface{}{}

	if err := yaml.Unmarshal([]byte(str), &m); err != nil {
		m["Error"] = err.Error()
	}
	return m
}

// fragmentFormatters are HTML formatters, which output can be embedded into other documents,
// unlike the html formatter of chroma, which renders a complete document with a stylesheet.
var fragmentFormatters = map[string]chroma.Formatter{
	"html":           html.New(),
	"html-styleless": html.New(html.WithClasses(true)),
}

// highlight highlights source with given lexer, formatter and style.
// The source is the last argument to support pipelines.
func highlight(lexer, formatter, style, source string) (string, error) {
	f, ok := fragmentFormatters[formatter]
	if !ok {
		if f, ok = formatters.Lookup(formatter); !ok {
			return "", fmt.Errorf("unknown highlight formatter %q", formatter)
		}
	}

	st := styles.Fallback
	if style != "" {
		if st, ok = styles.Lookup(style); !ok {
			return "", fmt.Errorf("unknown highlight style %q", style)
		}
	}

	l := lexers.Get(lexer)
	if l == nil {
		l = lexers.Analyse(source)
	}
	if l == nil {
		l = lexers.Fallback
	}
	it, err := chroma.Coalesce(l).Tokenise(source)
	if err != nil {
		return "", err
	}

	var buf strings.Builder
	if err := f.Format(&buf, st, it); err != nil {
		return "", err
	}
	return buf.String(), nil
}
