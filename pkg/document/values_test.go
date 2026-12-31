package document

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/norwoodj/helm-docs/pkg/helm"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

func getSortedValuesTableRows(helmValues *yaml.Node, descriptions map[string]helm.ChartValueDescription) ([]valueRow, error) {
	// Note: This getSortedValuesTableRows function was added as a shim when getSortedValuesTableRows
	// was removed from the package. In the future it may make sense to rewrite the tests.

	document := &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{helmValues}}
	valueRows, err := getUnsortedValueRows(document, descriptions, false)
	if err != nil {
		return nil, err
	}

	sortValueRows(valueRows)

	return valueRows, nil
}

func parseYamlValues(yamlValues string) *yaml.Node {
	var chartValues yaml.Node
	err := yaml.Unmarshal([]byte(strings.TrimSpace(yamlValues)), &chartValues)

	if err != nil {
		panic(err)
	}

	return chartValues.Content[0]
}

func TestStrictSkipChildrenPreservesValuesTable(t *testing.T) {
	warnings := captureDocumentWarnings(t)
	info, err := helm.ParseArchivedChart("demo", map[string][]byte{
		filepath.Join("demo", "Chart.yaml"): []byte("apiVersion: v2\nname: demo\nversion: 0.1.0\n"),
		filepath.Join("demo", "values.yaml"): []byte(`
# -- Database subchart overrides
database:
  replicas: 2
  # -- Enable replication
  # @default invalid
  enabled: true
  # -- Storage settings
  storage:
    size: 1Gi
# -- Ingress hosts
hosts:
  - host: one
    # hosts[0].port -- Public port
    port: 80
  - host: two
`),
	})
	require.NoError(t, err)
	require.NoError(t, helm.CheckDocumentation(info.ChartValues, info.ChartValuesDescriptions, helm.ChartValuesDocumentationParsingConfig{
		StrictMode:                     true,
		SkipChildrenOfDocumentedValues: true,
	}))
	require.Empty(t, warnings.String())

	rows, err := getUnsortedValueRows(info.ChartValues, info.ChartValuesDescriptions, false)
	require.NoError(t, err)
	var keys []string
	for _, row := range rows {
		keys = append(keys, row.Key)
	}
	require.ElementsMatch(t, []string{"database", "database.enabled", "database.storage", "hosts", "hosts[0].port"}, keys)
	require.Equal(t, 1, strings.Count(warnings.String(), "Malformed @default annotation"))
}

func TestEmptyValues(t *testing.T) {
	helmValues := parseYamlValues(`{}`)
	valuesRows, err := getSortedValuesTableRows(helmValues, make(map[string]helm.ChartValueDescription))
	assert.Nil(t, err)
	assert.Len(t, valuesRows, 0)
}

func TestSimpleValues(t *testing.T) {
	helmValues := parseYamlValues(`
echo: 0
foxtrot: true
hello: "world"
oscar: 3.14159
	`)

	valuesRows, err := getSortedValuesTableRows(helmValues, make(map[string]helm.ChartValueDescription))

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 4)

	assert.Equal(t, "echo", valuesRows[0].Key)
	assert.Equal(t, intType, valuesRows[0].Type, intType)
	assert.Equal(t, "`0`", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "", valuesRows[0].Description)
	assert.Equal(t, "", valuesRows[0].AutoDescription)

	assert.Equal(t, "foxtrot", valuesRows[1].Key)
	assert.Equal(t, boolType, valuesRows[1].Type)
	assert.Equal(t, "`true`", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "", valuesRows[1].Description)
	assert.Equal(t, "", valuesRows[1].AutoDescription)

	assert.Equal(t, "hello", valuesRows[2].Key)
	assert.Equal(t, stringType, valuesRows[2].Type)
	assert.Equal(t, "`\"world\"`", valuesRows[2].Default)
	assert.Equal(t, "", valuesRows[2].AutoDefault)
	assert.Equal(t, "", valuesRows[2].Description)
	assert.Equal(t, "", valuesRows[2].AutoDescription)

	assert.Equal(t, "oscar", valuesRows[3].Key)
	assert.Equal(t, floatType, valuesRows[3].Type)
	assert.Equal(t, "`3.14159`", valuesRows[3].Default)
	assert.Equal(t, "", valuesRows[3].AutoDefault)
	assert.Equal(t, "", valuesRows[3].Description)
	assert.Equal(t, "", valuesRows[3].AutoDescription)
}

func TestSimpleValuesWithDescriptions(t *testing.T) {
	helmValues := parseYamlValues(`
echo: 0
foxtrot: true
hello: "world"
oscar: 3.14159
	`)

	descriptions := map[string]helm.ChartValueDescription{
		"echo":    {Description: "echo"},
		"foxtrot": {Description: "foxtrot"},
		"hello":   {Description: "hello"},
		"oscar":   {Description: "oscar"},
	}

	valuesRows, err := getSortedValuesTableRows(helmValues, descriptions)

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 4)

	assert.Equal(t, "echo", valuesRows[0].Key)
	assert.Equal(t, intType, valuesRows[0].Type, intType)
	assert.Equal(t, "`0`", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "echo", valuesRows[0].Description)
	assert.Equal(t, "", valuesRows[0].AutoDescription)

	assert.Equal(t, "foxtrot", valuesRows[1].Key)
	assert.Equal(t, boolType, valuesRows[1].Type)
	assert.Equal(t, "`true`", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "foxtrot", valuesRows[1].Description)
	assert.Equal(t, "", valuesRows[1].AutoDescription)

	assert.Equal(t, "hello", valuesRows[2].Key)
	assert.Equal(t, stringType, valuesRows[2].Type)
	assert.Equal(t, "`\"world\"`", valuesRows[2].Default)
	assert.Equal(t, "", valuesRows[2].AutoDefault)
	assert.Equal(t, "hello", valuesRows[2].Description)
	assert.Equal(t, "", valuesRows[2].AutoDescription)

	assert.Equal(t, "oscar", valuesRows[3].Key)
	assert.Equal(t, floatType, valuesRows[3].Type)
	assert.Equal(t, "`3.14159`", valuesRows[3].Default)
	assert.Equal(t, "", valuesRows[3].AutoDefault)
	assert.Equal(t, "oscar", valuesRows[3].Description)
	assert.Equal(t, "", valuesRows[3].AutoDescription)
}

func TestSimpleValuesWithDescriptionsAndDefaults(t *testing.T) {
	helmValues := parseYamlValues(`
echo: 0
foxtrot: true
hello: "world"
oscar: 3.14159
	`)

	descriptions := map[string]helm.ChartValueDescription{
		"echo":    {Description: "echo", Default: "some"},
		"foxtrot": {Description: "foxtrot", Default: "explicit"},
		"hello":   {Description: "hello", Default: "default"},
		"oscar":   {Description: "oscar", Default: "values"},
	}

	valuesRows, err := getSortedValuesTableRows(helmValues, descriptions)

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 4)

	assert.Equal(t, "echo", valuesRows[0].Key)
	assert.Equal(t, intType, valuesRows[0].Type, intType)
	assert.Equal(t, "some", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "echo", valuesRows[0].Description)
	assert.Equal(t, "", valuesRows[0].AutoDescription)

	assert.Equal(t, "foxtrot", valuesRows[1].Key)
	assert.Equal(t, boolType, valuesRows[1].Type)
	assert.Equal(t, "explicit", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "foxtrot", valuesRows[1].Description)
	assert.Equal(t, "", valuesRows[1].AutoDescription)

	assert.Equal(t, "hello", valuesRows[2].Key)
	assert.Equal(t, stringType, valuesRows[2].Type)
	assert.Equal(t, "default", valuesRows[2].Default)
	assert.Equal(t, "", valuesRows[2].AutoDefault)
	assert.Equal(t, "hello", valuesRows[2].Description)
	assert.Equal(t, "", valuesRows[2].AutoDescription)

	assert.Equal(t, "oscar", valuesRows[3].Key)
	assert.Equal(t, floatType, valuesRows[3].Type)
	assert.Equal(t, "values", valuesRows[3].Default)
	assert.Equal(t, "", valuesRows[3].AutoDefault)
	assert.Equal(t, "oscar", valuesRows[3].Description)
	assert.Equal(t, "", valuesRows[3].AutoDescription)
}

func TestRecursiveValues(t *testing.T) {
	helmValues := parseYamlValues(`
recursive:
  echo: cat
oscar: dog
	`)

	valuesRows, err := getSortedValuesTableRows(helmValues, make(map[string]helm.ChartValueDescription))

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 2)

	assert.Equal(t, "oscar", valuesRows[0].Key)
	assert.Equal(t, stringType, valuesRows[0].Type)
	assert.Equal(t, "`\"dog\"`", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "", valuesRows[0].Description)
	assert.Equal(t, "", valuesRows[0].AutoDescription)

	assert.Equal(t, "recursive.echo", valuesRows[1].Key)
	assert.Equal(t, stringType, valuesRows[1].Type)
	assert.Equal(t, "`\"cat\"`", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "", valuesRows[1].Description)
	assert.Equal(t, "", valuesRows[1].AutoDescription)
}

func TestRecursiveValuesWithDescriptions(t *testing.T) {
	helmValues := parseYamlValues(`
recursive:
  echo: cat
oscar: dog
	`)

	descriptions := map[string]helm.ChartValueDescription{
		"recursive.echo": {Description: "echo"},
		"oscar":          {Description: "oscar"},
	}

	valuesRows, err := getSortedValuesTableRows(helmValues, descriptions)

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 2)

	assert.Equal(t, "oscar", valuesRows[0].Key)
	assert.Equal(t, stringType, valuesRows[0].Type)
	assert.Equal(t, "`\"dog\"`", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "oscar", valuesRows[0].Description)
	assert.Equal(t, "", valuesRows[0].AutoDescription)

	assert.Equal(t, "recursive.echo", valuesRows[1].Key)
	assert.Equal(t, stringType, valuesRows[1].Type)
	assert.Equal(t, "`\"cat\"`", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "echo", valuesRows[1].Description)
	assert.Equal(t, "", valuesRows[1].AutoDescription)
}

func TestRecursiveValuesWithDescriptionsAndDefaults(t *testing.T) {
	helmValues := parseYamlValues(`
recursive:
  echo: cat
oscar: dog
	`)

	descriptions := map[string]helm.ChartValueDescription{
		"recursive.echo": {Description: "echo", Default: "custom"},
		"oscar":          {Description: "oscar", Default: "default"},
	}

	valuesRows, err := getSortedValuesTableRows(helmValues, descriptions)

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 2)

	assert.Equal(t, "oscar", valuesRows[0].Key)
	assert.Equal(t, stringType, valuesRows[0].Type)
	assert.Equal(t, "default", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "oscar", valuesRows[0].Description)
	assert.Equal(t, "", valuesRows[0].AutoDescription)

	assert.Equal(t, "recursive.echo", valuesRows[1].Key)
	assert.Equal(t, stringType, valuesRows[1].Type)
	assert.Equal(t, "custom", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "echo", valuesRows[1].Description)
	assert.Equal(t, "", valuesRows[1].AutoDescription)
}

func TestEmptyObject(t *testing.T) {
	helmValues := parseYamlValues(`
recursive: {}
oscar: dog
	`)

	valuesRows, err := getSortedValuesTableRows(helmValues, make(map[string]helm.ChartValueDescription))

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 2)

	assert.Equal(t, "oscar", valuesRows[0].Key, "oscar")
	assert.Equal(t, stringType, valuesRows[0].Type)
	assert.Equal(t, "`\"dog\"`", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "", valuesRows[0].Description)
	assert.Equal(t, "", valuesRows[0].AutoDescription)

	assert.Equal(t, "recursive", valuesRows[1].Key)
	assert.Equal(t, objectType, valuesRows[1].Type)
	assert.Equal(t, "`{}`", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "", valuesRows[1].Description)
	assert.Equal(t, "", valuesRows[1].AutoDescription)
}

func TestEmptyObjectWithDescription(t *testing.T) {
	helmValues := parseYamlValues(`
recursive: {}
oscar: dog
	`)

	descriptions := map[string]helm.ChartValueDescription{
		"recursive": {Description: "an empty object"},
	}

	valuesRows, err := getSortedValuesTableRows(helmValues, descriptions)

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 2)

	assert.Equal(t, "oscar", valuesRows[0].Key)
	assert.Equal(t, stringType, valuesRows[0].Type)
	assert.Equal(t, "`\"dog\"`", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "", valuesRows[0].Description)
	assert.Equal(t, "", valuesRows[0].AutoDescription)

	assert.Equal(t, "recursive", valuesRows[1].Key)
	assert.Equal(t, objectType, valuesRows[1].Type)
	assert.Equal(t, "`{}`", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "an empty object", valuesRows[1].Description)
	assert.Equal(t, "", valuesRows[1].AutoDescription)
}

func TestEmptyObjectWithDescriptionAndDefaults(t *testing.T) {
	helmValues := parseYamlValues(`
recursive: {}
oscar: dog
	`)

	descriptions := map[string]helm.ChartValueDescription{
		"recursive": {Description: "an empty object", Default: "default"},
	}

	valuesRows, err := getSortedValuesTableRows(helmValues, descriptions)

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 2)

	assert.Equal(t, "oscar", valuesRows[0].Key)
	assert.Equal(t, stringType, valuesRows[0].Type)
	assert.Equal(t, "`\"dog\"`", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "", valuesRows[0].Description)
	assert.Equal(t, "", valuesRows[0].AutoDescription)

	assert.Equal(t, "recursive", valuesRows[1].Key)
	assert.Equal(t, objectType, valuesRows[1].Type)
	assert.Equal(t, "default", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "an empty object", valuesRows[1].Description)
	assert.Equal(t, "", valuesRows[1].AutoDescription)
}
func TestEmptyList(t *testing.T) {
	helmValues := parseYamlValues(`
birds: []
echo: cat
	`)

	valuesRows, err := getSortedValuesTableRows(helmValues, make(map[string]helm.ChartValueDescription))

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 2)

	assert.Equal(t, "birds", valuesRows[0].Key)
	assert.Equal(t, listType, valuesRows[0].Type)
	assert.Equal(t, "`[]`", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "", valuesRows[0].Description)
	assert.Equal(t, "", valuesRows[0].AutoDescription)

	assert.Equal(t, "echo", valuesRows[1].Key)
	assert.Equal(t, stringType, valuesRows[1].Type)
	assert.Equal(t, "`\"cat\"`", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "", valuesRows[1].Description)
	assert.Equal(t, "", valuesRows[1].AutoDescription)
}

func TestEmptyListWithDescriptions(t *testing.T) {
	helmValues := parseYamlValues(`
birds: []
echo: cat
	`)

	descriptions := map[string]helm.ChartValueDescription{
		"birds": {Description: "birds"},
		"echo":  {Description: "echo"},
	}

	valuesRows, err := getSortedValuesTableRows(helmValues, descriptions)

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 2)

	assert.Equal(t, "birds", valuesRows[0].Key)
	assert.Equal(t, listType, valuesRows[0].Type)
	assert.Equal(t, "`[]`", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "birds", valuesRows[0].Description)
	assert.Equal(t, "", valuesRows[0].AutoDescription)

	assert.Equal(t, "echo", valuesRows[1].Key)
	assert.Equal(t, stringType, valuesRows[1].Type)
	assert.Equal(t, "`\"cat\"`", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "echo", valuesRows[1].Description)
	assert.Equal(t, "", valuesRows[1].AutoDescription)
}

func TestEmptyListWithDescriptionsAndDefaults(t *testing.T) {
	helmValues := parseYamlValues(`
birds: []
echo: cat
	`)

	descriptions := map[string]helm.ChartValueDescription{
		"birds": {Description: "birds", Default: "explicit"},
		"echo":  {Description: "echo", Default: "default value"},
	}

	valuesRows, err := getSortedValuesTableRows(helmValues, descriptions)

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 2)

	assert.Equal(t, "birds", valuesRows[0].Key)
	assert.Equal(t, listType, valuesRows[0].Type)
	assert.Equal(t, "explicit", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "birds", valuesRows[0].Description)
	assert.Equal(t, "", valuesRows[0].AutoDescription)

	assert.Equal(t, "echo", valuesRows[1].Key)
	assert.Equal(t, stringType, valuesRows[1].Type)
	assert.Equal(t, "default value", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "echo", valuesRows[1].Description)
	assert.Equal(t, "", valuesRows[1].AutoDescription)
}

func TestListOfStrings(t *testing.T) {
	helmValues := parseYamlValues(`
cats: [echo, foxtrot]
	`)

	valuesRows, err := getSortedValuesTableRows(helmValues, make(map[string]helm.ChartValueDescription))

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 2)

	assert.Equal(t, "cats[0]", valuesRows[0].Key)
	assert.Equal(t, stringType, valuesRows[0].Type)
	assert.Equal(t, "`\"echo\"`", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "", valuesRows[0].Description)
	assert.Equal(t, "", valuesRows[0].AutoDescription)

	assert.Equal(t, "cats[1]", valuesRows[1].Key)
	assert.Equal(t, stringType, valuesRows[1].Type)
	assert.Equal(t, "`\"foxtrot\"`", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "", valuesRows[1].Description)
	assert.Equal(t, "", valuesRows[1].AutoDescription)

}

func TestListOfStringsWithDescriptions(t *testing.T) {
	helmValues := parseYamlValues(`
cats: [echo, foxtrot]
	`)

	descriptions := map[string]helm.ChartValueDescription{
		"cats[0]": {Description: "the black one"},
		"cats[1]": {Description: "the friendly one"},
	}

	valuesRows, err := getSortedValuesTableRows(helmValues, descriptions)

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 2)

	assert.Equal(t, "cats[0]", valuesRows[0].Key)
	assert.Equal(t, stringType, valuesRows[0].Type)
	assert.Equal(t, "`\"echo\"`", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "the black one", valuesRows[0].Description)
	assert.Equal(t, "", valuesRows[0].AutoDescription)

	assert.Equal(t, "cats[1]", valuesRows[1].Key)
	assert.Equal(t, stringType, valuesRows[1].Type)
	assert.Equal(t, "`\"foxtrot\"`", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "the friendly one", valuesRows[1].Description)
	assert.Equal(t, "", valuesRows[1].AutoDescription)

}

func TestListOfStringsWithDescriptionsAndDefaults(t *testing.T) {
	helmValues := parseYamlValues(`
cats: [echo, foxtrot]
	`)

	descriptions := map[string]helm.ChartValueDescription{
		"cats[0]": {Description: "the black one", Default: "explicit"},
		"cats[1]": {Description: "the friendly one", Default: "default value"},
	}

	valuesRows, err := getSortedValuesTableRows(helmValues, descriptions)

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 2)

	assert.Equal(t, "cats[0]", valuesRows[0].Key)
	assert.Equal(t, stringType, valuesRows[0].Type)
	assert.Equal(t, "explicit", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "the black one", valuesRows[0].Description)
	assert.Equal(t, "", valuesRows[0].AutoDescription)

	assert.Equal(t, "cats[1]", valuesRows[1].Key)
	assert.Equal(t, stringType, valuesRows[1].Type)
	assert.Equal(t, "default value", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "the friendly one", valuesRows[1].Description)
	assert.Equal(t, "", valuesRows[1].AutoDescription)

}

func TestListOfObjects(t *testing.T) {
	helmValues := parseYamlValues(`
animals:
  - elements: [echo, foxtrot]
    type: cat
  - elements: [oscar]
    type: dog
	`)

	valuesRows, err := getSortedValuesTableRows(helmValues, make(map[string]helm.ChartValueDescription))

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 5)

	assert.Equal(t, "animals[0].elements[0]", valuesRows[0].Key)
	assert.Equal(t, stringType, valuesRows[0].Type)
	assert.Equal(t, "`\"echo\"`", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "", valuesRows[0].Description)
	assert.Equal(t, "", valuesRows[0].AutoDescription)

	assert.Equal(t, "animals[0].elements[1]", valuesRows[1].Key)
	assert.Equal(t, stringType, valuesRows[1].Type)
	assert.Equal(t, "`\"foxtrot\"`", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "", valuesRows[1].Description)
	assert.Equal(t, "", valuesRows[1].AutoDescription)

	assert.Equal(t, "animals[0].type", valuesRows[2].Key)
	assert.Equal(t, stringType, valuesRows[2].Type)
	assert.Equal(t, "`\"cat\"`", valuesRows[2].Default)
	assert.Equal(t, "", valuesRows[2].AutoDefault)
	assert.Equal(t, "", valuesRows[2].Description)
	assert.Equal(t, "", valuesRows[2].AutoDescription)

	assert.Equal(t, "animals[1].elements[0]", valuesRows[3].Key)
	assert.Equal(t, stringType, valuesRows[3].Type)
	assert.Equal(t, "`\"oscar\"`", valuesRows[3].Default)
	assert.Equal(t, "", valuesRows[3].AutoDefault)
	assert.Equal(t, "", valuesRows[3].Description)
	assert.Equal(t, "", valuesRows[3].AutoDescription)

	assert.Equal(t, "animals[1].type", valuesRows[4].Key)
	assert.Equal(t, stringType, valuesRows[4].Type)
	assert.Equal(t, "`\"dog\"`", valuesRows[4].Default)
	assert.Equal(t, "", valuesRows[4].AutoDefault)
	assert.Equal(t, "", valuesRows[4].Description)
	assert.Equal(t, "", valuesRows[4].AutoDescription)
}

func TestListOfObjectsWithDescriptions(t *testing.T) {
	helmValues := parseYamlValues(`
animals:
  - elements: [echo, foxtrot]
    type: cat
  - elements: [oscar]
    type: dog
	`)

	descriptions := map[string]helm.ChartValueDescription{
		"animals[0].elements[0]": {Description: "the black one"},
		"animals[0].elements[1]": {Description: "the friendly one"},
		"animals[1].elements[0]": {Description: "the sleepy one"},
	}

	valuesRows, err := getSortedValuesTableRows(helmValues, descriptions)

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 5)

	assert.Equal(t, "animals[0].elements[0]", valuesRows[0].Key)
	assert.Equal(t, stringType, valuesRows[0].Type)
	assert.Equal(t, "`\"echo\"`", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "the black one", valuesRows[0].Description)
	assert.Equal(t, "", valuesRows[0].AutoDescription)

	assert.Equal(t, "animals[0].elements[1]", valuesRows[1].Key)
	assert.Equal(t, stringType, valuesRows[1].Type)
	assert.Equal(t, "`\"foxtrot\"`", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "the friendly one", valuesRows[1].Description)
	assert.Equal(t, "", valuesRows[1].AutoDescription)

	assert.Equal(t, "animals[0].type", valuesRows[2].Key)
	assert.Equal(t, stringType, valuesRows[2].Type)
	assert.Equal(t, "`\"cat\"`", valuesRows[2].Default)
	assert.Equal(t, "", valuesRows[2].AutoDefault)
	assert.Equal(t, "", valuesRows[2].Description)
	assert.Equal(t, "", valuesRows[2].AutoDescription)

	assert.Equal(t, "animals[1].elements[0]", valuesRows[3].Key)
	assert.Equal(t, stringType, valuesRows[3].Type)
	assert.Equal(t, "`\"oscar\"`", valuesRows[3].Default)
	assert.Equal(t, "", valuesRows[3].AutoDefault)
	assert.Equal(t, "the sleepy one", valuesRows[3].Description)
	assert.Equal(t, "", valuesRows[3].AutoDescription)

	assert.Equal(t, "animals[1].type", valuesRows[4].Key)
	assert.Equal(t, stringType, valuesRows[4].Type)
	assert.Equal(t, "`\"dog\"`", valuesRows[4].Default)
	assert.Equal(t, "", valuesRows[4].AutoDefault)
	assert.Equal(t, "", valuesRows[4].Description)
	assert.Equal(t, "", valuesRows[4].AutoDescription)
}

func TestListOfObjectsWithDescriptionsAndDefaults(t *testing.T) {
	helmValues := parseYamlValues(`
animals:
  - elements: [echo, foxtrot]
    type: cat
  - elements: [oscar]
    type: dog
	`)

	descriptions := map[string]helm.ChartValueDescription{
		"animals[0].elements[0]": {Description: "the black one", Default: "explicit"},
		"animals[0].elements[1]": {Description: "the friendly one", Default: "default"},
		"animals[1].elements[0]": {Description: "the sleepy one", Default: "value"},
	}

	valuesRows, err := getSortedValuesTableRows(helmValues, descriptions)

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 5)

	assert.Equal(t, "animals[0].elements[0]", valuesRows[0].Key)
	assert.Equal(t, stringType, valuesRows[0].Type)
	assert.Equal(t, "explicit", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "the black one", valuesRows[0].Description)
	assert.Equal(t, "", valuesRows[0].AutoDescription)

	assert.Equal(t, "animals[0].elements[1]", valuesRows[1].Key)
	assert.Equal(t, stringType, valuesRows[1].Type)
	assert.Equal(t, "default", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "the friendly one", valuesRows[1].Description)
	assert.Equal(t, "", valuesRows[1].AutoDescription)

	assert.Equal(t, "animals[0].type", valuesRows[2].Key)
	assert.Equal(t, stringType, valuesRows[2].Type)
	assert.Equal(t, "`\"cat\"`", valuesRows[2].Default)
	assert.Equal(t, "", valuesRows[2].AutoDefault)
	assert.Equal(t, "", valuesRows[2].Description)
	assert.Equal(t, "", valuesRows[2].AutoDescription)

	assert.Equal(t, "animals[1].elements[0]", valuesRows[3].Key)
	assert.Equal(t, stringType, valuesRows[3].Type)
	assert.Equal(t, "value", valuesRows[3].Default)
	assert.Equal(t, "", valuesRows[3].AutoDefault)
	assert.Equal(t, "the sleepy one", valuesRows[3].Description)
	assert.Equal(t, "", valuesRows[3].AutoDescription)

	assert.Equal(t, "animals[1].type", valuesRows[4].Key)
	assert.Equal(t, stringType, valuesRows[4].Type)
	assert.Equal(t, "`\"dog\"`", valuesRows[4].Default)
	assert.Equal(t, "", valuesRows[4].AutoDefault)
	assert.Equal(t, "", valuesRows[4].Description)
	assert.Equal(t, "", valuesRows[4].AutoDescription)
}

func TestDescriptionOnList(t *testing.T) {
	helmValues := parseYamlValues(`
animals:
  - elements: [echo, foxtrot]
    type: cat
  - elements: [oscar]
    type: dog
	`)

	descriptions := map[string]helm.ChartValueDescription{
		"animals": {Description: "all the animals of the house"},
	}

	valuesRows, err := getSortedValuesTableRows(helmValues, descriptions)

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 1)

	assert.Equal(t, "animals", valuesRows[0].Key)
	assert.Equal(t, listType, valuesRows[0].Type)
	assert.Equal(t, "`[{\"elements\":[\"echo\",\"foxtrot\"],\"type\":\"cat\"},{\"elements\":[\"oscar\"],\"type\":\"dog\"}]`", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "all the animals of the house", valuesRows[0].Description)
	assert.Equal(t, "", valuesRows[0].AutoDescription)
}

func TestDescriptionAndDefaultOnList(t *testing.T) {
	helmValues := parseYamlValues(`
animals:
  - elements: [echo, foxtrot]
    type: cat
  - elements: [oscar]
    type: dog
	`)

	descriptions := map[string]helm.ChartValueDescription{
		"animals": {Description: "all the animals of the house", Default: "cat and dog"},
	}

	valuesRows, err := getSortedValuesTableRows(helmValues, descriptions)

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 1)

	assert.Equal(t, "animals", valuesRows[0].Key)
	assert.Equal(t, listType, valuesRows[0].Type)
	assert.Equal(t, "cat and dog", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "all the animals of the house", valuesRows[0].Description)
	assert.Equal(t, "", valuesRows[0].AutoDescription)
}

func TestDescriptionAndDefaultOnObjectUnderList(t *testing.T) {
	helmValues := parseYamlValues(`
animals:
  - elements: [echo, foxtrot]
    type: cat
  - elements: [oscar]
    type: dog
	`)

	descriptions := map[string]helm.ChartValueDescription{
		"animals[0]": {Description: "all the cats of the house", Default: "only cats here"},
	}

	valuesRows, err := getSortedValuesTableRows(helmValues, descriptions)

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 3)

	assert.Equal(t, "animals[0]", valuesRows[0].Key)
	assert.Equal(t, objectType, valuesRows[0].Type)
	assert.Equal(t, "only cats here", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "all the cats of the house", valuesRows[0].Description)
	assert.Equal(t, "", valuesRows[0].AutoDescription)

	assert.Equal(t, "animals[1].elements[0]", valuesRows[1].Key)
	assert.Equal(t, stringType, valuesRows[1].Type)
	assert.Equal(t, "`\"oscar\"`", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "", valuesRows[1].Description)
	assert.Equal(t, "", valuesRows[1].AutoDescription)

	assert.Equal(t, "animals[1].type", valuesRows[2].Key)
	assert.Equal(t, stringType, valuesRows[2].Type)
	assert.Equal(t, "`\"dog\"`", valuesRows[2].Default)
	assert.Equal(t, "", valuesRows[2].AutoDefault)
	assert.Equal(t, "", valuesRows[2].Description)
	assert.Equal(t, "", valuesRows[2].AutoDescription)
}

func TestDescriptionOnObjectUnderObject(t *testing.T) {
	helmValues := parseYamlValues(`
animals:
  byTrait:
    friendly: [foxtrot, oscar]
    mean: [echo]
    sleepy: [oscar]
	`)

	descriptions := map[string]helm.ChartValueDescription{
		"animals.byTrait": {Description: "animals listed by their various characteristics"},
	}

	valuesRows, err := getSortedValuesTableRows(helmValues, descriptions)

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 1)

	assert.Equal(t, "animals.byTrait", valuesRows[0].Key)
	assert.Equal(t, objectType, valuesRows[0].Type)
	assert.Equal(t, "`{\"friendly\":[\"foxtrot\",\"oscar\"],\"mean\":[\"echo\"],\"sleepy\":[\"oscar\"]}`", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "animals listed by their various characteristics", valuesRows[0].Description)
	assert.Equal(t, "", valuesRows[0].AutoDescription)
}

func TestDescriptionAndDefaultOnObjectUnderObject(t *testing.T) {
	helmValues := parseYamlValues(`
animals:
  byTrait:
    friendly: [foxtrot, oscar]
    mean: [echo]
    sleepy: [oscar]
	`)

	descriptions := map[string]helm.ChartValueDescription{
		"animals.byTrait": {Description: "animals listed by their various characteristics", Default: "animals, you know"},
	}

	valuesRows, err := getSortedValuesTableRows(helmValues, descriptions)

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 1)

	assert.Equal(t, "animals.byTrait", valuesRows[0].Key)
	assert.Equal(t, objectType, valuesRows[0].Type)
	assert.Equal(t, "animals, you know", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "animals listed by their various characteristics", valuesRows[0].Description)
	assert.Equal(t, "", valuesRows[0].AutoDescription)
}

func TestDescriptionsDownChain(t *testing.T) {
	helmValues := parseYamlValues(`
animals:
  byTrait:
    friendly: [foxtrot, oscar]
    mean: [echo]
    sleepy: [oscar]
	`)

	descriptions := map[string]helm.ChartValueDescription{
		"animals":                     {Description: "animal stuff"},
		"animals.byTrait":             {Description: "animals listed by their various characteristics"},
		"animals.byTrait.friendly":    {Description: "the friendly animals of the house"},
		"animals.byTrait.friendly[0]": {Description: "best cat ever"},
	}

	valuesRows, err := getSortedValuesTableRows(helmValues, descriptions)

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 4)

	assert.Equal(t, "animals", valuesRows[0].Key)
	assert.Equal(t, objectType, valuesRows[0].Type)
	assert.Equal(t, "`{\"byTrait\":{\"friendly\":[\"foxtrot\",\"oscar\"],\"mean\":[\"echo\"],\"sleepy\":[\"oscar\"]}}`", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "animal stuff", valuesRows[0].Description)
	assert.Equal(t, "", valuesRows[0].AutoDescription)

	assert.Equal(t, "animals.byTrait", valuesRows[1].Key)
	assert.Equal(t, objectType, valuesRows[1].Type)
	assert.Equal(t, "`{\"friendly\":[\"foxtrot\",\"oscar\"],\"mean\":[\"echo\"],\"sleepy\":[\"oscar\"]}`", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "animals listed by their various characteristics", valuesRows[1].Description)
	assert.Equal(t, "", valuesRows[1].AutoDescription)

	assert.Equal(t, "animals.byTrait.friendly", valuesRows[2].Key)
	assert.Equal(t, listType, valuesRows[2].Type)
	assert.Equal(t, "`[\"foxtrot\",\"oscar\"]`", valuesRows[2].Default)
	assert.Equal(t, "", valuesRows[2].AutoDefault)
	assert.Equal(t, "the friendly animals of the house", valuesRows[2].Description)
	assert.Equal(t, "", valuesRows[2].AutoDescription)

	assert.Equal(t, "animals.byTrait.friendly[0]", valuesRows[3].Key)
	assert.Equal(t, stringType, valuesRows[3].Type)
	assert.Equal(t, "`\"foxtrot\"`", valuesRows[3].Default)
	assert.Equal(t, "", valuesRows[3].AutoDefault)
	assert.Equal(t, "best cat ever", valuesRows[3].Description)
	assert.Equal(t, "", valuesRows[3].AutoDescription)
}

func TestDescriptionsAndDefaultsDownChain(t *testing.T) {
	helmValues := parseYamlValues(`
animals:
  byTrait:
    friendly: [foxtrot, oscar]
    mean: [echo]
    sleepy: [oscar]
	`)

	descriptions := map[string]helm.ChartValueDescription{
		"animals":                     {Description: "animal stuff", Default: "some"},
		"animals.byTrait":             {Description: "animals listed by their various characteristics", Default: "explicit"},
		"animals.byTrait.friendly":    {Description: "the friendly animals of the house", Default: "default"},
		"animals.byTrait.friendly[0]": {Description: "best cat ever", Default: "value"},
	}

	valuesRows, err := getSortedValuesTableRows(helmValues, descriptions)

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 4)

	assert.Equal(t, "animals", valuesRows[0].Key)
	assert.Equal(t, objectType, valuesRows[0].Type)
	assert.Equal(t, "some", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "animal stuff", valuesRows[0].Description)
	assert.Equal(t, "", valuesRows[0].AutoDescription)

	assert.Equal(t, "animals.byTrait", valuesRows[1].Key)
	assert.Equal(t, objectType, valuesRows[1].Type)
	assert.Equal(t, "explicit", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "animals listed by their various characteristics", valuesRows[1].Description)
	assert.Equal(t, "", valuesRows[1].AutoDescription)

	assert.Equal(t, "animals.byTrait.friendly", valuesRows[2].Key)
	assert.Equal(t, listType, valuesRows[2].Type)
	assert.Equal(t, "default", valuesRows[2].Default)
	assert.Equal(t, "", valuesRows[2].AutoDefault)
	assert.Equal(t, "the friendly animals of the house", valuesRows[2].Description)
	assert.Equal(t, "", valuesRows[2].AutoDescription)

	assert.Equal(t, "animals.byTrait.friendly[0]", valuesRows[3].Key)
	assert.Equal(t, stringType, valuesRows[3].Type)
	assert.Equal(t, "value", valuesRows[3].Default)
	assert.Equal(t, "", valuesRows[3].AutoDefault)
	assert.Equal(t, "best cat ever", valuesRows[3].Description)
	assert.Equal(t, "", valuesRows[3].AutoDescription)
}

func TestNilValues(t *testing.T) {
	helmValues := parseYamlValues(`
animals:
  birds:
  birdCount:
  nonWeirdCats:
  undescribedCount:
	`)

	descriptions := map[string]helm.ChartValueDescription{
		"animals.birdCount":        {ValueType: intType, Description: "the number of birds we have"},
		"animals.birds":            {ValueType: listType, Description: "the list of birds we have"},
		"animals.nonWeirdCats":     {Description: "the cats that we have that are not weird"},
		"animals.undescribedCount": {ValueType: intType, Description: ""},
	}

	valuesRows, err := getSortedValuesTableRows(helmValues, descriptions)

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 4)

	assert.Equal(t, "animals.birdCount", valuesRows[0].Key)
	assert.Equal(t, intType, valuesRows[0].Type)
	assert.Equal(t, "`nil`", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "the number of birds we have", valuesRows[0].Description)
	assert.Equal(t, "", valuesRows[0].AutoDescription)

	assert.Equal(t, "animals.birds", valuesRows[1].Key)
	assert.Equal(t, listType, valuesRows[1].Type)
	assert.Equal(t, "`nil`", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "the list of birds we have", valuesRows[1].Description)
	assert.Equal(t, "", valuesRows[1].AutoDescription)

	assert.Equal(t, "animals.nonWeirdCats", valuesRows[2].Key)
	assert.Equal(t, stringType, valuesRows[2].Type)
	assert.Equal(t, "`nil`", valuesRows[2].Default)
	assert.Equal(t, "", valuesRows[2].AutoDefault)
	assert.Equal(t, "the cats that we have that are not weird", valuesRows[2].Description)
	assert.Equal(t, "", valuesRows[2].AutoDescription)

	assert.Equal(t, "animals.undescribedCount", valuesRows[3].Key)
	assert.Equal(t, intType, valuesRows[3].Type)
	assert.Equal(t, "`nil`", valuesRows[3].Default)
	assert.Equal(t, "", valuesRows[3].AutoDefault)
	assert.Equal(t, "", valuesRows[3].Description)
	assert.Equal(t, "", valuesRows[3].AutoDescription)
}

func TestRenderNullDefaults(t *testing.T) {
	t.Cleanup(viper.Reset)
	info, err := helm.ParseArchivedChart("demo", map[string][]byte{
		filepath.Join("demo", "Chart.yaml"): []byte("apiVersion: v2\nname: demo\nversion: 0.1.0\n"),
		filepath.Join("demo", "values.yaml"): []byte(`
explicitNull: &unset null
alias: *unset
tilde: ~
items:
  - null

# -- (int) Fixed port.
empty:

# -- Optional port.
# @type -- int
# @notationType -- yaml
annotated: null

# -- New-style override.
# @default -- Use allocated port
custom: null

# legacy -- Legacy override.
# @default -- ` + "`nil`" + `
legacy:

# -- Blank override.
# @default --
blank: null
`),
	})
	require.NoError(t, err)

	for _, tc := range []struct {
		name    string
		enabled bool
		want    string
	}{
		{"disabled", false, "`nil`"},
		{"enabled", true, "`null`"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			viper.Set("render-null-defaults", tc.enabled)
			rows, err := getUnsortedValueRows(info.ChartValues, info.ChartValuesDescriptions, false)
			require.NoError(t, err)
			byKey := make(map[string]valueRow, len(rows))
			for _, row := range rows {
				byKey[row.Key] = row
			}
			for _, key := range []string{"explicitNull", "alias", "tilde", "items[0]", "empty", "annotated"} {
				require.Contains(t, byKey, key)
				assert.Equal(t, tc.want, byKey[key].Default, key)
				assert.Equal(t, tc.want, byKey[key].MultilineDefault(), key)
				assert.True(t, byKey[key].IsDefaultGenerated, key)
			}
			assert.Equal(t, stringType, byKey["explicitNull"].Type)
			assert.Equal(t, intType, byKey["empty"].Type)
			assert.Equal(t, "Fixed port.", byKey["empty"].Description)
			assert.Equal(t, intType, byKey["annotated"].Type)
			assert.Equal(t, yamlType, byKey["annotated"].NotationType)
			assert.Equal(t, "Optional port.", byKey["annotated"].Description)

			for key, want := range map[string]string{"custom": "Use allocated port", "legacy": "`nil`", "blank": ""} {
				require.Contains(t, byKey, key)
				assert.Equal(t, want, byKey[key].MultilineDefault(), key)
				assert.False(t, byKey[key].IsDefaultGenerated, key)
			}
		})
	}
}

func TestNilValuesWithDefaults(t *testing.T) {
	helmValues := parseYamlValues(`
animals:
  birds:
  birdCount:
  nonWeirdCats:
	`)

	descriptions := map[string]helm.ChartValueDescription{
		"animals.birdCount":    {ValueType: intType, Description: "the number of birds we have", Default: "some"},
		"animals.birds":        {ValueType: listType, Description: "the list of birds we have", Default: "explicit"},
		"animals.nonWeirdCats": {Description: "the cats that we have that are not weird", Default: "default"},
	}

	valuesRows, err := getSortedValuesTableRows(helmValues, descriptions)

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 3)

	assert.Equal(t, "animals.birdCount", valuesRows[0].Key)
	assert.Equal(t, intType, valuesRows[0].Type)
	assert.Equal(t, "some", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "the number of birds we have", valuesRows[0].Description)
	assert.Equal(t, "", valuesRows[0].AutoDescription)

	assert.Equal(t, "animals.birds", valuesRows[1].Key)
	assert.Equal(t, listType, valuesRows[1].Type)
	assert.Equal(t, "explicit", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "the list of birds we have", valuesRows[1].Description)
	assert.Equal(t, "", valuesRows[1].AutoDescription)

	assert.Equal(t, "animals.nonWeirdCats", valuesRows[2].Key)
	assert.Equal(t, stringType, valuesRows[2].Type)
	assert.Equal(t, "default", valuesRows[2].Default)
	assert.Equal(t, "", valuesRows[2].AutoDefault)
	assert.Equal(t, "the cats that we have that are not weird", valuesRows[2].Description)
	assert.Equal(t, "", valuesRows[2].AutoDescription)
}

func TestKeysWithSpecialCharacters(t *testing.T) {
	helmValues := parseYamlValues(`
websites:
  stupidchess.jmn23.com: defunct
fullNames:
  John Norwood: me
`)

	valuesRows, err := getSortedValuesTableRows(helmValues, make(map[string]helm.ChartValueDescription))

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 2)

	assert.Equal(t, `fullNames."John Norwood"`, valuesRows[0].Key)
	assert.Equal(t, stringType, valuesRows[0].Type)
	assert.Equal(t, "`\"me\"`", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "", valuesRows[0].Description)
	assert.Equal(t, "", valuesRows[0].AutoDescription)

	assert.Equal(t, `websites."stupidchess.jmn23.com"`, valuesRows[1].Key)
	assert.Equal(t, stringType, valuesRows[1].Type)
	assert.Equal(t, "`\"defunct\"`", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "", valuesRows[1].Description)
	assert.Equal(t, "", valuesRows[1].AutoDescription)
}

func TestDefaultValuesWithBackticks(t *testing.T) {
	helmValues := parseYamlValues(`
alpha: "my_func(` + "`value`" + `)"
bravo: "a` + "``" + `b"
`)

	valuesRows, err := getSortedValuesTableRows(helmValues, make(map[string]helm.ChartValueDescription))

	require.NoError(t, err)
	require.Len(t, valuesRows, 2)

	assert.Equal(t, "alpha", valuesRows[0].Key)
	assert.Equal(t, "``\"my_func(`value`)\"``", valuesRows[0].Default)

	assert.Equal(t, "bravo", valuesRows[1].Key)
	assert.Equal(t, "```\"a``b\"```", valuesRows[1].Default)
}

func TestKeysWithSpecialCharactersWithDescriptions(t *testing.T) {
	helmValues := parseYamlValues(`
websites:
  stupidchess.jmn23.com: defunct
fullNames:
  John Norwood: me
`)

	descriptions := map[string]helm.ChartValueDescription{
		`fullNames."John Norwood"`:         {Description: "who am I"},
		`websites."stupidchess.jmn23.com"`: {Description: "status of the stupidchess website"},
	}

	valuesRows, err := getSortedValuesTableRows(helmValues, descriptions)

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 2)

	assert.Equal(t, `fullNames."John Norwood"`, valuesRows[0].Key)
	assert.Equal(t, stringType, valuesRows[0].Type)
	assert.Equal(t, "`\"me\"`", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "who am I", valuesRows[0].Description)
	assert.Equal(t, "", valuesRows[0].AutoDescription)

	assert.Equal(t, `websites."stupidchess.jmn23.com"`, valuesRows[1].Key)
	assert.Equal(t, stringType, valuesRows[1].Type)
	assert.Equal(t, "`\"defunct\"`", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "status of the stupidchess website", valuesRows[1].Description)
	assert.Equal(t, "", valuesRows[1].AutoDescription)
}

func TestKeysWithSpecialCharactersWithDescriptionsAndDefaults(t *testing.T) {
	helmValues := parseYamlValues(`
websites:
  stupidchess.jmn23.com: defunct
fullNames:
  John Norwood: me
`)

	descriptions := map[string]helm.ChartValueDescription{
		`fullNames."John Norwood"`:         {Description: "who am I", Default: "default"},
		`websites."stupidchess.jmn23.com"`: {Description: "status of the stupidchess website", Default: "value"},
	}

	valuesRows, err := getSortedValuesTableRows(helmValues, descriptions)

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 2)

	assert.Equal(t, `fullNames."John Norwood"`, valuesRows[0].Key)
	assert.Equal(t, stringType, valuesRows[0].Type)
	assert.Equal(t, "default", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "who am I", valuesRows[0].Description)
	assert.Equal(t, "", valuesRows[0].AutoDescription)

	assert.Equal(t, `websites."stupidchess.jmn23.com"`, valuesRows[1].Key)
	assert.Equal(t, stringType, valuesRows[1].Type)
	assert.Equal(t, "value", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "status of the stupidchess website", valuesRows[1].Description)
	assert.Equal(t, "", valuesRows[1].AutoDescription)
}

func TestSimpleAutoDoc(t *testing.T) {
	helmValues := parseYamlValues(`
# -- on a scale of 0 to 9 how mean is echo
echo: 8

# -- is she friendly?
foxtrot: true

# doesn't show up
hello: "world"

# -- his favorite food in number format
oscar: 3.14159
	`)

	valuesRows, err := getSortedValuesTableRows(helmValues, make(map[string]helm.ChartValueDescription))

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 4)

	assert.Equal(t, "echo", valuesRows[0].Key)
	assert.Equal(t, intType, valuesRows[0].Type, intType)
	assert.Equal(t, "`8`", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "", valuesRows[0].Description)
	assert.Equal(t, "on a scale of 0 to 9 how mean is echo", valuesRows[0].AutoDescription)

	assert.Equal(t, "foxtrot", valuesRows[1].Key)
	assert.Equal(t, boolType, valuesRows[1].Type)
	assert.Equal(t, "`true`", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "", valuesRows[1].Description)
	assert.Equal(t, "is she friendly?", valuesRows[1].AutoDescription)

	assert.Equal(t, "hello", valuesRows[2].Key)
	assert.Equal(t, stringType, valuesRows[2].Type)
	assert.Equal(t, "`\"world\"`", valuesRows[2].Default)
	assert.Equal(t, "", valuesRows[2].AutoDefault)
	assert.Equal(t, "", valuesRows[2].Description)
	assert.Equal(t, "", valuesRows[2].AutoDescription)

	assert.Equal(t, "oscar", valuesRows[3].Key)
	assert.Equal(t, floatType, valuesRows[3].Type)
	assert.Equal(t, "`3.14159`", valuesRows[3].Default)
	assert.Equal(t, "", valuesRows[3].AutoDefault)
	assert.Equal(t, "", valuesRows[3].Description)
	assert.Equal(t, "his favorite food in number format", valuesRows[3].AutoDescription)
}

func TestAutoDocNested(t *testing.T) {
	helmValues := parseYamlValues(`
animals:
  cats:
    # -- on a scale of 0 to 9 how mean is echo
    echo: 8

# -- is she friendly?
    foxtrot: true

  dogs:
# -- his favorite food in number format
    oscar: 3.14159
`)

	valuesRows, err := getSortedValuesTableRows(helmValues, make(map[string]helm.ChartValueDescription))

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 3)

	assert.Equal(t, "animals.cats.echo", valuesRows[0].Key)
	assert.Equal(t, intType, valuesRows[0].Type, intType)
	assert.Equal(t, "`8`", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "", valuesRows[0].Description)
	assert.Equal(t, "on a scale of 0 to 9 how mean is echo", valuesRows[0].AutoDescription)

	assert.Equal(t, "animals.cats.foxtrot", valuesRows[1].Key)
	assert.Equal(t, boolType, valuesRows[1].Type)
	assert.Equal(t, "`true`", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "", valuesRows[1].Description)
	assert.Equal(t, "is she friendly?", valuesRows[1].AutoDescription)

	assert.Equal(t, "animals.dogs.oscar", valuesRows[2].Key)
	assert.Equal(t, floatType, valuesRows[2].Type)
	assert.Equal(t, "`3.14159`", valuesRows[2].Default)
	assert.Equal(t, "", valuesRows[2].AutoDefault)
	assert.Equal(t, "", valuesRows[2].Description)
	assert.Equal(t, "his favorite food in number format", valuesRows[2].AutoDescription)
}

func TestAutoDocList(t *testing.T) {
	helmValues := parseYamlValues(`
animals:
  cats:
    # -- best cat, really
    - echo
    # -- trash cat, really
    - foxtrot
`)

	valuesRows, err := getSortedValuesTableRows(helmValues, make(map[string]helm.ChartValueDescription))

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 2)

	assert.Equal(t, "animals.cats[0]", valuesRows[0].Key)
	assert.Equal(t, stringType, valuesRows[0].Type)
	assert.Equal(t, "`\"echo\"`", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "", valuesRows[0].Description)
	assert.Equal(t, "best cat, really", valuesRows[0].AutoDescription)

	assert.Equal(t, "animals.cats[1]", valuesRows[1].Key)
	assert.Equal(t, stringType, valuesRows[1].Type)
	assert.Equal(t, "`\"foxtrot\"`", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "", valuesRows[1].Description)
	assert.Equal(t, "trash cat, really", valuesRows[1].AutoDescription)
}

func TestAutoDocListOfObjects(t *testing.T) {
	helmValues := parseYamlValues(`
animalLocations:
  # -- place with the most cats
  - place: home
    cats:
      - echo
      - foxtrot

  # -- place with the fewest cats
  - place: work
    cats: []
`)

	valuesRows, err := getSortedValuesTableRows(helmValues, make(map[string]helm.ChartValueDescription))

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 2)

	assert.Equal(t, "animalLocations[0]", valuesRows[0].Key)
	assert.Equal(t, objectType, valuesRows[0].Type)
	assert.Equal(t, "`{\"cats\":[\"echo\",\"foxtrot\"],\"place\":\"home\"}`", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "", valuesRows[0].Description)
	assert.Equal(t, "place with the most cats", valuesRows[0].AutoDescription)

	assert.Equal(t, "animalLocations[1]", valuesRows[1].Key)
	assert.Equal(t, objectType, valuesRows[1].Type)
	assert.Equal(t, "`{\"cats\":[],\"place\":\"work\"}`", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "", valuesRows[1].Description)
	assert.Equal(t, "place with the fewest cats", valuesRows[1].AutoDescription)
}

func TestAutoMultilineDescription(t *testing.T) {
	helmValues := parseYamlValues(`
animals:
  # -- The best kind of animal probably, allow me to list their many varied benefits.
  # Cats are very funny, and quite friendly, in almost all cases
  # @default -- The list of cats that _I_ own
  cats:
      - echo
      - foxtrot
`)

	valuesRows, err := getSortedValuesTableRows(helmValues, make(map[string]helm.ChartValueDescription))

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 1)

	assert.Equal(t, "animals.cats", valuesRows[0].Key)
	assert.Equal(t, listType, valuesRows[0].Type)
	assert.Equal(t, "The list of cats that _I_ own", valuesRows[0].AutoDefault)
	assert.Equal(t, "", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].Description)
	assert.Equal(t, "The best kind of animal probably, allow me to list their many varied benefits. Cats are very funny, and quite friendly, in almost all cases", valuesRows[0].AutoDescription)
}

func TestAutoMultilineDescriptionWithoutValue(t *testing.T) {
	helmValues := parseYamlValues(`
animals:
  # -- (list) I mean, dogs are quite nice too...
  # @default -- The list of dogs that _I_ own
  dogs:
`)

	valuesRows, err := getSortedValuesTableRows(helmValues, make(map[string]helm.ChartValueDescription))

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 1)

	assert.Equal(t, "animals.dogs", valuesRows[0].Key)
	assert.Equal(t, listType, valuesRows[0].Type)
	assert.Equal(t, "The list of dogs that _I_ own", valuesRows[0].AutoDefault)
	assert.Equal(t, "", valuesRows[0].Default)
	assert.Equal(t, "I mean, dogs are quite nice too...", valuesRows[0].Description)
}

func TestMulticomment1(t *testing.T) {
	helmValues := parseYamlValues(`
# -- before desc
before: 1

# -- commented desc
#commented:

# -- after desc
after: 3
`)

	valuesRows, err := getSortedValuesTableRows(helmValues, make(map[string]helm.ChartValueDescription))

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 2)

	assert.Equal(t, "before", valuesRows[1].Key)
	assert.Equal(t, intType, valuesRows[1].Type, intType)
	assert.Equal(t, "`1`", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "", valuesRows[1].Description)
	assert.Equal(t, "before desc", valuesRows[1].AutoDescription)

	assert.Equal(t, "after", valuesRows[0].Key)
	assert.Equal(t, intType, valuesRows[0].Type)
	assert.Equal(t, "`3`", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "", valuesRows[0].Description)
	assert.Equal(t, "after desc", valuesRows[0].AutoDescription)
}

func TestMulticomment2(t *testing.T) {
	helmValues := parseYamlValues(`
# -- before desc
before: 1

# -- this should show up
hasInnerComment: {}
    # -- this should not
	# show up
    # innerField: 1

# -- after desc
after: 3
`)

	valuesRows, err := getSortedValuesTableRows(helmValues, make(map[string]helm.ChartValueDescription))

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 3)

	assert.Equal(t, "before", valuesRows[1].Key)
	assert.Equal(t, intType, valuesRows[1].Type, intType)
	assert.Equal(t, "`1`", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "", valuesRows[1].Description)
	assert.Equal(t, "before desc", valuesRows[1].AutoDescription)

	assert.Equal(t, "hasInnerComment", valuesRows[2].Key)
	assert.Equal(t, objectType, valuesRows[2].Type, intType)
	assert.Equal(t, "`{}`", valuesRows[2].Default)
	assert.Equal(t, "", valuesRows[2].AutoDefault)
	assert.Equal(t, "", valuesRows[2].Description)
	assert.Equal(t, "this should show up", valuesRows[2].AutoDescription)

	assert.Equal(t, "after", valuesRows[0].Key)
	assert.Equal(t, intType, valuesRows[0].Type)
	assert.Equal(t, "`3`", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "", valuesRows[0].Description)
	assert.Equal(t, "after desc", valuesRows[0].AutoDescription)
}

func TestIgnoreCommentedFields(t *testing.T) {
	helmValues := parseYamlValues(`
# -- Qux!
qux: 1

# must not appear
# must not appear too

foo:
  # -- Bar!
  bar: true
  # -- Baz!
  baz: false
`)

	valuesRows, err := getSortedValuesTableRows(helmValues, make(map[string]helm.ChartValueDescription))

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 3)

	assert.Equal(t, "qux", valuesRows[2].Key)
	assert.Equal(t, intType, valuesRows[2].Type)
	assert.Equal(t, "`1`", valuesRows[2].Default)
	assert.Equal(t, "", valuesRows[2].AutoDefault)
	assert.Equal(t, "", valuesRows[2].Description)
	assert.Equal(t, "Qux!", valuesRows[2].AutoDescription)

	assert.Equal(t, "foo.baz", valuesRows[1].Key)
	assert.Equal(t, boolType, valuesRows[1].Type)
	assert.Equal(t, "`false`", valuesRows[1].Default)
	assert.Equal(t, "", valuesRows[1].AutoDefault)
	assert.Equal(t, "", valuesRows[1].Description)
	assert.Equal(t, "Baz!", valuesRows[1].AutoDescription)

	assert.Equal(t, "foo.bar", valuesRows[0].Key)
	assert.Equal(t, boolType, valuesRows[0].Type)
	assert.Equal(t, "`true`", valuesRows[0].Default)
	assert.Equal(t, "", valuesRows[0].AutoDefault)
	assert.Equal(t, "", valuesRows[0].Description)
	assert.Equal(t, "Bar!", valuesRows[0].AutoDescription)
}

func TestMultilineRawDescription(t *testing.T) {
	helmValues := parseYamlValues(`
animals:
  # -- (list) I mean, dogs are quite nice too...
  # @raw
  #
  # List of default dogs:
  #  - Umbra
  #  - Penumbra
  #  - Somnus
  #
  # @default -- The list of dogs that _I_ own
  dogs:
`)

	valuesRows, err := getSortedValuesTableRows(helmValues, make(map[string]helm.ChartValueDescription))

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 1)

	assert.Equal(t, "animals.dogs", valuesRows[0].Key)
	assert.Equal(t, listType, valuesRows[0].Type)
	assert.Equal(t, "The list of dogs that _I_ own", valuesRows[0].AutoDefault)
	assert.Equal(t, "", valuesRows[0].Default)
	assert.Equal(t, "I mean, dogs are quite nice too...\n\nList of default dogs:\n - Umbra\n - Penumbra\n - Somnus\n", valuesRows[0].Description)
}

func TestExtractValueNotationType(t *testing.T) {
	helmValues := parseYamlValues(`
animals:
  # -- (list) My animals lists
  # @notationType -- yaml
  cats:
   - mike
   - ralph
  # -- (list) My animal lists, but in tpl string
  # @notationType -- tpl
  catsInTpl: |
   {{- .Values.animals.cats }}

  # -- (object) Declaring object as tpl (to be cascaded with tpl function)
  # @notationType -- tpl
  dinosaur: |
    name: hockney
    dynamicVar: {{ .Values.fromOtherProperty }}

  # -- (object) Declaring object as yaml
  # @notationType -- yaml
  fish:
    name: nomoby

  # -- (list) Declaring object as yaml with null value
  # @notationType -- yaml
  lizards: 
`)

	valuesRows, err := getSortedValuesTableRows(helmValues, make(map[string]helm.ChartValueDescription))

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 5)

	assert.Equal(t, "animals.cats", valuesRows[0].Key)
	assert.Equal(t, listType, valuesRows[0].Type)
	assert.Equal(t, yamlType, valuesRows[0].NotationType)
	assert.Equal(t, "- mike\n- ralph\n", valuesRows[0].Default)
	assert.Equal(t, "My animals lists", valuesRows[0].AutoDescription)

	assert.Equal(t, "animals.catsInTpl", valuesRows[1].Key)
	assert.Equal(t, listType, valuesRows[1].Type)
	assert.Equal(t, tplType, valuesRows[1].NotationType)
	assert.Equal(t, "{{- .Values.animals.cats }}\n", valuesRows[1].Default)
	assert.Equal(t, "My animal lists, but in tpl string", valuesRows[1].AutoDescription)

	assert.Equal(t, "animals.dinosaur", valuesRows[2].Key)
	assert.Equal(t, objectType, valuesRows[2].Type)
	assert.Equal(t, tplType, valuesRows[2].NotationType)
	assert.Equal(t, "name: hockney\ndynamicVar: {{ .Values.fromOtherProperty }}\n", valuesRows[2].Default)
	assert.Equal(t, "Declaring object as tpl (to be cascaded with tpl function)", valuesRows[2].AutoDescription)

	assert.Equal(t, "animals.fish", valuesRows[3].Key)
	assert.Equal(t, objectType, valuesRows[3].Type)
	assert.Equal(t, yamlType, valuesRows[3].NotationType)
	assert.Equal(t, "name: nomoby\n", valuesRows[3].Default)
	assert.Equal(t, "My animals lists", valuesRows[0].AutoDescription)

	assert.Equal(t, "animals.lizards", valuesRows[4].Key)
	assert.Equal(t, listType, valuesRows[4].Type)
	assert.Equal(t, yamlType, valuesRows[4].NotationType)
}

func TestExtractCustomDeclaredType(t *testing.T) {
	helmValues := parseYamlValues(`
animals:
  # -- (list/csv) My animals lists but annotated as csv field
  cats: mike,ralph

owner:
  # -- (string/email) This has to be email address
  # @notationType -- email
  email: "owner@home.org"
  `)

	valuesRows, err := getSortedValuesTableRows(helmValues, make(map[string]helm.ChartValueDescription))

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 2)
	assert.Equal(t, "animals.cats", valuesRows[0].Key)
	// With custom value type, we can convey to the reader that this value is a list, but in a csv format
	assert.Equal(t, "list/csv", valuesRows[0].Type)
	assert.Equal(t, "`\"mike,ralph\"`", valuesRows[0].Default)
	assert.Equal(t, "My animals lists but annotated as csv field", valuesRows[0].AutoDescription)

	assert.Equal(t, "owner.email", valuesRows[1].Key)
	assert.Equal(t, "string/email", valuesRows[1].Type)
	assert.Equal(t, "email", valuesRows[1].NotationType)
	// In case of custom notation type, value in Default must be raw string
	// So that template can handle the formatting.
	// In this case, email might be reformatted as <a href="mailto:owner@home.org">owner@home.org</a>
	assert.Equal(t, "owner@home.org", valuesRows[1].Default)
	assert.Equal(t, "This has to be email address", valuesRows[1].AutoDescription)
}

func TestSection(t *testing.T) {
	helmValues := parseYamlValues(`
animals:
  # -- This describes a lion
  # @section -- Feline Section
  lion:

  # -- This describes a cat
  # @section -- Feline Section
  cat:
`)

	valuesRows, err := getSortedValuesTableRows(helmValues, make(map[string]helm.ChartValueDescription))

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 2)
	assert.Equal(t, "animals.cat", valuesRows[0].Key)
	assert.Equal(t, "This describes a cat", valuesRows[0].AutoDescription)
	assert.Equal(t, "Feline Section", valuesRows[0].Section)
	assert.Equal(t, "animals.lion", valuesRows[1].Key)
	assert.Equal(t, "This describes a lion", valuesRows[1].AutoDescription)
	assert.Equal(t, "Feline Section", valuesRows[1].Section)
}

func TestSectionWithAnnotations(t *testing.T) {
	helmValues := parseYamlValues(`
animals:
  # -- This describes a lion
  # @default -- Rawr
  # @section -- Feline Section
  lion:

  # -- This describes a cat
  # @raw
  # -Rawr
  # @section -- Feline Section
  cat:

  # -- (int) This describes a leopard
  # @section -- Feline Section
  leopard:
`)

	valuesRows, err := getSortedValuesTableRows(helmValues, make(map[string]helm.ChartValueDescription))

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 3)
	assert.Equal(t, "animals.cat", valuesRows[0].Key)
	assert.Equal(t, "This describes a cat\n-Rawr", valuesRows[0].AutoDescription)
	assert.Equal(t, "Feline Section", valuesRows[0].Section)
	assert.Equal(t, "animals.leopard", valuesRows[1].Key)
	assert.Equal(t, "int", valuesRows[1].Type)
	assert.Equal(t, "This describes a leopard", valuesRows[1].AutoDescription)
	assert.Equal(t, "Feline Section", valuesRows[1].Section)
	assert.Equal(t, "animals.lion", valuesRows[2].Key)
	assert.Equal(t, "This describes a lion", valuesRows[2].AutoDescription)
	assert.Equal(t, "Rawr", valuesRows[2].AutoDefault)
	assert.Equal(t, "Feline Section", valuesRows[2].Section)
}

func TestDifferentSections(t *testing.T) {
	helmValues := parseYamlValues(`
animals:
  # -- This describes a lion
  # @default -- Rawr
  # @section -- Feline Section
  lion:

  # -- This describes a cow
  # @raw
  # - Moooe
  # @section -- Cow Section
  cow:

  # -- (int) This describes a leopard
  # @section -- Feline Section
  leopard:

  # -- This describes a cougar
  # @section -- Feline Section
  cougar:
`)
	valuesRows, err := getSortedValuesTableRows(helmValues, make(map[string]helm.ChartValueDescription))

	assert.Nil(t, err)
	assert.Len(t, valuesRows, 4)
	assert.Equal(t, "animals.cougar", valuesRows[0].Key)
	assert.Equal(t, "This describes a cougar", valuesRows[0].AutoDescription)
	assert.Equal(t, "Feline Section", valuesRows[0].Section)
	assert.Equal(t, "animals.cow", valuesRows[1].Key)
	assert.Equal(t, "This describes a cow\n- Moooe", valuesRows[1].AutoDescription)
	assert.Equal(t, "Cow Section", valuesRows[1].Section)
	assert.Equal(t, "animals.leopard", valuesRows[2].Key)
	assert.Equal(t, "int", valuesRows[2].Type)
	assert.Equal(t, "This describes a leopard", valuesRows[2].AutoDescription)
	assert.Equal(t, "Feline Section", valuesRows[3].Section)
	assert.Equal(t, "animals.lion", valuesRows[3].Key)
	assert.Equal(t, "This describes a lion", valuesRows[3].AutoDescription)
	assert.Equal(t, "Rawr", valuesRows[3].AutoDefault)
	assert.Equal(t, "Feline Section", valuesRows[3].Section)
}

func TestSectionsSortedAlphabetically(t *testing.T) {
	viper.Set("sort-values-order", AlphaNumSortOrder)
	viper.Set("sort-sections-order", AlphaNumSortOrder)
	defer viper.Reset()

	helmValues := parseYamlValues(`
animals:
  # -- This describes a lion
  # @section -- Feline Section
  lion:

  # -- This describes an ox
  ox:

  # -- This describes a leopard
  # @section -- Feline Section
  leopard:

  # -- This describes a zebra
  # @section -- Equine Section
  zebra:

  # -- This describes a cougar
  # @section -- Feline Section
  cougar:

  # -- This describes a horse
  # @section -- Equine Section
  horse:

  # -- This describes a cow
  cow:
`)

	document := &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{helmValues}}
	valueRows, err := getUnsortedValueRows(document, make(map[string]helm.ChartValueDescription), false)
	assert.Nil(t, err)

	sectionedValueRows := getSectionedValueRows(valueRows)
	sortSectionedValueRows(sectionedValueRows)

	assert.Len(t, sectionedValueRows.Sections, 2)

	assert.Equal(t, "Equine Section", sectionedValueRows.Sections[0].SectionName)
	assert.Equal(t, "Feline Section", sectionedValueRows.Sections[1].SectionName)

	assert.Len(t, sectionedValueRows.Sections[0].SectionItems, 2)
	assert.Equal(t, "animals.horse", sectionedValueRows.Sections[0].SectionItems[0].Key)
	assert.Equal(t, "animals.zebra", sectionedValueRows.Sections[0].SectionItems[1].Key)

	assert.Len(t, sectionedValueRows.Sections[1].SectionItems, 3)
	assert.Equal(t, "animals.cougar", sectionedValueRows.Sections[1].SectionItems[0].Key)
	assert.Equal(t, "animals.leopard", sectionedValueRows.Sections[1].SectionItems[1].Key)
	assert.Equal(t, "animals.lion", sectionedValueRows.Sections[1].SectionItems[2].Key)

	assert.Len(t, sectionedValueRows.DefaultSection.SectionItems, 2)
	assert.Equal(t, "animals.cow", sectionedValueRows.DefaultSection.SectionItems[0].Key)
	assert.Equal(t, "animals.ox", sectionedValueRows.DefaultSection.SectionItems[1].Key)
}

func TestSectionsSortedByFileOrder(t *testing.T) {
	viper.Set("sort-values-order", FileSortOrder)
	viper.Set("sort-sections-order", FileSortOrder)
	defer viper.Reset()

	helmValues := parseYamlValues(`
animals:
  # -- This describes a lion
  # @section -- Feline Section
  lion:

  # -- This describes an ox
  ox:

  # -- This describes a leopard
  # @section -- Feline Section
  leopard:

  # -- This describes a zebra
  # @section -- Equine Section
  zebra:

  # -- This describes a cougar
  # @section -- Feline Section
  cougar:

  # -- This describes a horse
  # @section -- Equine Section
  horse:

  # -- This describes a cow
  cow:
`)

	document := &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{helmValues}}
	valueRows, err := getUnsortedValueRows(document, make(map[string]helm.ChartValueDescription), false)
	assert.Nil(t, err)

	sectionedValueRows := getSectionedValueRows(valueRows)
	sortSectionedValueRows(sectionedValueRows)

	assert.Len(t, sectionedValueRows.Sections, 2)

	assert.Equal(t, "Feline Section", sectionedValueRows.Sections[0].SectionName)
	assert.Equal(t, "Equine Section", sectionedValueRows.Sections[1].SectionName)

	assert.Len(t, sectionedValueRows.Sections[0].SectionItems, 3)
	assert.Equal(t, "animals.lion", sectionedValueRows.Sections[0].SectionItems[0].Key)
	assert.Equal(t, "animals.leopard", sectionedValueRows.Sections[0].SectionItems[1].Key)
	assert.Equal(t, "animals.cougar", sectionedValueRows.Sections[0].SectionItems[2].Key)

	assert.Len(t, sectionedValueRows.Sections[1].SectionItems, 2)
	assert.Equal(t, "animals.zebra", sectionedValueRows.Sections[1].SectionItems[0].Key)
	assert.Equal(t, "animals.horse", sectionedValueRows.Sections[1].SectionItems[1].Key)

	assert.Len(t, sectionedValueRows.DefaultSection.SectionItems, 2)
	assert.Equal(t, "animals.ox", sectionedValueRows.DefaultSection.SectionItems[0].Key)
	assert.Equal(t, "animals.cow", sectionedValueRows.DefaultSection.SectionItems[1].Key)
}

type mergeKeyRow struct {
	Key             string
	Default         string
	AutoDescription string
}

func mergeKeyRows(t *testing.T, values *yaml.Node) []mergeKeyRow {
	t.Helper()
	valuesRows, err := getSortedValuesTableRows(values, make(map[string]helm.ChartValueDescription))
	assert.NoError(t, err)
	rows := make([]mergeKeyRow, 0, len(valuesRows))
	for _, row := range valuesRows {
		rows = append(rows, mergeKeyRow{row.Key, row.Default, row.AutoDescription})
	}
	return rows
}

func TestMergeKeys(t *testing.T) {
	helmValues := parseYamlValues(`
base: &base
  # -- image tag
  tag: v1
  port: 80
other: &other
  tag: v2
  port: 90
  host: a
use:
  <<: [*base, *other]
  port: 8080
before:
  port: 8080
  <<: *base
# -- merge last
mergeLast:
  port: 8080
  <<: *base
# -- merge first
mergeFirst:
  <<: *base
  port: 8080
empty: &empty {}
mergesEmpty:
  <<: *empty
	`)

	assert.ElementsMatch(t, []mergeKeyRow{
		{"base.tag", "`\"v1\"`", "image tag"},
		{"base.port", "`80`", ""},
		{"other.tag", "`\"v2\"`", ""},
		{"other.port", "`90`", ""},
		{"other.host", "`\"a\"`", ""},
		{"use.tag", "`\"v1\"`", "image tag"},
		{"use.port", "`8080`", ""},
		{"use.host", "`\"a\"`", ""},
		{"before.tag", "`\"v1\"`", "image tag"},
		{"before.port", "`80`", ""},
		{"mergeLast", "`{\"port\":80,\"tag\":\"v1\"}`", "merge last"},
		{"mergeLast.tag", "`\"v1\"`", "image tag"},
		{"mergeFirst", "`{\"port\":8080,\"tag\":\"v1\"}`", "merge first"},
		{"mergeFirst.tag", "`\"v1\"`", "image tag"},
		{"empty", "`{}`", ""},
		{"mergesEmpty", "`{}`", ""},
	}, mergeKeyRows(t, helmValues))
}

func TestIgnoredKeysHideMergedValues(t *testing.T) {
	info, err := helm.ParseArchivedChart("merge", map[string][]byte{
		filepath.Join("merge", "Chart.yaml"): []byte("apiVersion: v2\nname: merge\nversion: 0.1.0\n"),
		filepath.Join("merge", "values.yaml"): []byte(`
base: &base {port: 80, host: a}
hidden: &hidden
  # @ignore
  port: 90
use:
  <<: *base
  # @ignore
  port: 8080
mergeLast:
  # @ignore
  port: 8080
  <<: *base
list:
  <<: [*hidden, *base]
overridden:
  <<: *hidden
  port: 1
# -- Server settings
server:
  <<: {port: 80}
  # @ignore
  port: 8080
region: &region
  # @ignore
  port: 8080
  <<: *base
prod:
  <<: *region
  # @ignore
  host: b
# @ignore
private: &private
  nested:
    # @ignore
    token: 1
    url: x
public: *private
# -- As written
# @notationType -- yaml
raw:
  <<: *base
  # @ignore
  port: 8080
# -- Inline settings
# @notationType -- yaml
inline:
  <<:
    # @ignore
    port: 80
  port: 8080
  # @ignore
  internal: false
svc:
  <<:
    # @ignore
    - *base
    - {port: 90, host: a}
  # @ignore
  internal: false
ignoredSource:
  <<:
    # @ignore
    *base
`),
	})
	require.NoError(t, err)

	assert.ElementsMatch(t, []mergeKeyRow{
		{"base.port", "`80`", ""},
		{"base.host", "`\"a\"`", ""},
		{"hidden", "`{}`", ""},
		{"use.host", "`\"a\"`", ""},
		{"mergeLast.host", "`\"a\"`", ""},
		{"list.host", "`\"a\"`", ""},
		{"overridden.port", "`1`", ""},
		{"server", "`{}`", "Server settings"},
		{"region.host", "`\"a\"`", ""},
		{"prod", "`{}`", ""},
		{"public.nested.url", "`\"x\"`", ""},
		{"raw", "<<: *base\n", "As written"},
		{"inline", "<<: {}\nport: 8080\n", "Inline settings"},
		{"svc.port", "`90`", ""},
		{"svc.host", "`\"a\"`", ""},
		{"ignoredSource", "`{}`", ""},
	}, mergeKeyRows(t, info.ChartValues.Content[0]))
}

func TestNotationTypeKeepsMergeOfEmptyMap(t *testing.T) {
	helmValues := parseYamlValues(`
base: &base {}
# -- Server settings
# @notationType -- yaml
server:
  <<: *base
	`)
	assert.ElementsMatch(t, []mergeKeyRow{
		{"base", "`{}`", ""},
		{"server", "<<: *base\n", "Server settings"},
	}, mergeKeyRows(t, helmValues))
}

func TestOmitParentDefaults(t *testing.T) {
	t.Cleanup(viper.Reset)

	valuesYAML := `
# -- Gateway settings.
gateway:
  # -- Gateway mode.
  mode: managed
  # -- Listener settings.
  tls:
    # -- Enable TLS.
    enabled: false

# -- Custom default parent.
# @default -- See values.yaml
customDefault:
  # -- Child setting.
  child: 1

# -- YAML notation parent.
# @notationType -- yaml
yamlParent:
  # -- Child setting.
  child: 1

# -- Partial parent with undocumented sibling.
partial:
  # -- Documented child.
  documented: true
  undocumented: 2

# -- Parent whose documented child has an undocumented grandchild.
nestedPartial:
  # -- Documented child map.
  inner:
    # -- Enabled flag.
    enabled: true
    hidden: false

# -- Allowed HTTP methods.
methods:
  - GET
  - POST

# -- Empty map.
emptyMap: {}

# -- Empty list.
emptyList: []

# -- Documented list of documented items.
hosts:
  # -- Primary host.
  - host: one
  # -- Secondary host.
  - host: two

# -- Documented list of maps with documented keys.
env:
  -
    # -- Variable name.
    name: FOO
    # -- Variable value.
    value: bar

# -- Documented list of maps with an undocumented key.
partialList:
  -
    # -- Variable name.
    name: FOO
    value: bar
`

	parseRows := func(omit, ignoreNonDesc bool, yamlSrc string) map[string]valueRow {
		t.Helper()
		viper.Set("omit-parent-defaults", omit)
		viper.Set("ignore-non-descriptions", ignoreNonDesc)
		info, err := helm.ParseArchivedChart("demo", map[string][]byte{
			filepath.Join("demo", "Chart.yaml"):  []byte("apiVersion: v2\nname: demo\nversion: 0.1.0\n"),
			filepath.Join("demo", "values.yaml"): []byte(yamlSrc),
		})
		require.NoError(t, err)
		rows, err := getUnsortedValueRows(info.ChartValues, info.ChartValuesDescriptions, ignoreNonDesc)
		require.NoError(t, err)
		if ignoreNonDesc {
			rows = removeRowsWithoutDescription(rows)
		}
		byKey := make(map[string]valueRow, len(rows))
		for _, row := range rows {
			byKey[row.Key] = row
		}
		return byKey
	}

	requireRow := func(rows map[string]valueRow, key string) valueRow {
		t.Helper()
		row, ok := rows[key]
		require.True(t, ok, "expected row %q to exist", key)
		return row
	}

	withoutFlag := parseRows(false, false, valuesYAML)
	require.Equal(t, "`{\"mode\":\"managed\",\"tls\":{\"enabled\":false}}`", requireRow(withoutFlag, "gateway").Default)
	require.True(t, requireRow(withoutFlag, "gateway").IsDefaultGenerated)
	require.Equal(t, "`{\"enabled\":false}`", requireRow(withoutFlag, "gateway.tls").Default)

	withFlag := parseRows(true, false, valuesYAML)

	require.Empty(t, requireRow(withFlag, "gateway").Default)
	require.False(t, requireRow(withFlag, "gateway").IsDefaultGenerated)
	require.Equal(t, "`\"managed\"`", requireRow(withFlag, "gateway.mode").Default)
	require.Empty(t, requireRow(withFlag, "gateway.tls").Default)
	require.False(t, requireRow(withFlag, "gateway.tls").IsDefaultGenerated)
	require.Equal(t, "`false`", requireRow(withFlag, "gateway.tls.enabled").Default)

	require.Equal(t, "See values.yaml", requireRow(withFlag, "customDefault").AutoDefault)
	require.Empty(t, requireRow(withFlag, "customDefault").Default)
	require.False(t, requireRow(withFlag, "customDefault").IsDefaultGenerated)
	require.Contains(t, requireRow(withFlag, "yamlParent").Default, "child: 1")
	require.False(t, requireRow(withFlag, "yamlParent").IsDefaultGenerated)

	require.Equal(t, "`{\"documented\":true,\"undocumented\":2}`", requireRow(withFlag, "partial").Default)
	require.True(t, requireRow(withFlag, "partial").IsDefaultGenerated)

	require.Empty(t, requireRow(withFlag, "nestedPartial").Default)
	require.False(t, requireRow(withFlag, "nestedPartial").IsDefaultGenerated)
	require.Equal(t, "`{\"enabled\":true,\"hidden\":false}`", requireRow(withFlag, "nestedPartial.inner").Default)
	require.True(t, requireRow(withFlag, "nestedPartial.inner").IsDefaultGenerated)

	require.Equal(t, "`[\"GET\",\"POST\"]`", requireRow(withFlag, "methods").Default)
	require.True(t, requireRow(withFlag, "methods").IsDefaultGenerated)
	require.Equal(t, "`{}`", requireRow(withFlag, "emptyMap").Default)
	require.Equal(t, "`[]`", requireRow(withFlag, "emptyList").Default)

	require.Empty(t, requireRow(withFlag, "hosts").Default)
	require.False(t, requireRow(withFlag, "hosts").IsDefaultGenerated)
	require.Equal(t, "`{\"host\":\"one\"}`", requireRow(withFlag, "hosts[0]").Default)

	// Direct child env[0] has no row of its own (only env[0].name and env[0].value),
	// so env must retain its generated default.
	require.Equal(t, "`[{\"name\":\"FOO\",\"value\":\"bar\"}]`", requireRow(withFlag, "env").Default)
	require.True(t, requireRow(withFlag, "env").IsDefaultGenerated)
	require.NotContains(t, withFlag, "env[0]")

	require.Equal(t, "`[{\"name\":\"FOO\",\"value\":\"bar\"}]`", requireRow(withFlag, "partialList").Default)
	require.True(t, requireRow(withFlag, "partialList").IsDefaultGenerated)

	// A child filtered out by --ignore-non-descriptions must not cause the parent default to be omitted.
	filteredYAML := `
# -- Gateway settings.
gateway:
  # gateway.mode -- (string)
  mode: managed
`
	filtered := parseRows(true, true, filteredYAML)
	require.Equal(t, "`{\"mode\":\"managed\"}`", requireRow(filtered, "gateway").Default)
	require.True(t, requireRow(filtered, "gateway").IsDefaultGenerated)
	require.NotContains(t, filtered, "gateway.mode")
}

func TestStandaloneTypeTag(t *testing.T) {
	helmValues := parseYamlValues(`
service:
  # -- Fixed NodePort number.
  # @type -- int
  nodePort: null

  # -- CSV list rendered with default JSON formatting.
  # @type -- list/csv
  tags: alpha,beta

  # -- (string/custom) Inline wins over @type and @notationType.
  # @type -- int
  # @notationType -- yaml
  inlineWins: 80

  # -- @type overrides @notationType while keeping notation formatting.
  # @type -- int
  # @notationType -- yaml
  tagWinsOverNotation: 80

  # -- @notationType fallback when neither inline type nor @type is set.
  # @notationType -- yaml
  notationFallback: 80

  # -- Structured object with @type preserves generated JSON default.
  # @type -- object/config
  config:
    enabled: true
`)

	rows, err := getSortedValuesTableRows(helmValues, make(map[string]helm.ChartValueDescription))
	assert.NoError(t, err)

	byKey := make(map[string]valueRow, len(rows))
	for _, r := range rows {
		byKey[r.Key] = r
	}

	if assert.Contains(t, byKey, "service.nodePort") {
		r := byKey["service.nodePort"]
		assert.Equal(t, "int", r.Type)
		assert.Equal(t, "`nil`", r.Default)
		assert.Equal(t, "", r.NotationType)
		assert.True(t, r.IsDefaultGenerated)
		assert.Equal(t, "Fixed NodePort number.", r.AutoDescription)
	}

	if assert.Contains(t, byKey, "service.tags") {
		r := byKey["service.tags"]
		assert.Equal(t, "list/csv", r.Type)
		assert.Equal(t, "`\"alpha,beta\"`", r.Default)
		assert.Equal(t, "", r.NotationType)
		assert.True(t, r.IsDefaultGenerated)
		assert.Equal(t, "CSV list rendered with default JSON formatting.", r.AutoDescription)
	}

	if assert.Contains(t, byKey, "service.inlineWins") {
		r := byKey["service.inlineWins"]
		assert.Equal(t, "string/custom", r.Type)
		assert.Equal(t, "yaml", r.NotationType)
		assert.Equal(t, "80", r.Default)
		assert.False(t, r.IsDefaultGenerated)
	}

	if assert.Contains(t, byKey, "service.tagWinsOverNotation") {
		r := byKey["service.tagWinsOverNotation"]
		assert.Equal(t, "int", r.Type)
		assert.Equal(t, "yaml", r.NotationType)
		assert.Equal(t, "80", r.Default)
		assert.False(t, r.IsDefaultGenerated)
	}

	if assert.Contains(t, byKey, "service.notationFallback") {
		r := byKey["service.notationFallback"]
		assert.Equal(t, "yaml", r.Type)
		assert.Equal(t, "yaml", r.NotationType)
		assert.Equal(t, "80", r.Default)
		assert.False(t, r.IsDefaultGenerated)
	}

	if assert.Contains(t, byKey, "service.config") {
		r := byKey["service.config"]
		assert.Equal(t, "object/config", r.Type)
		assert.Equal(t, "`{\"enabled\":true}`", r.Default)
		assert.Equal(t, "", r.NotationType)
		assert.True(t, r.IsDefaultGenerated)
	}
}
