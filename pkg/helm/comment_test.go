package helm_test

import (
	"testing"

	"github.com/norwoodj/helm-docs/pkg/helm"
	"github.com/stretchr/testify/assert"
)

func TestParseCommentStopsAtExtra(t *testing.T) {
	key, c := helm.ParseComment([]string{
		"# -- List of persistent volume claims to create.",
		"# For very long comments, break them into multiple lines.",
		"# @default -- the chart will construct this list internally unless specified",
		"# @extra -- Volume Claim Template",
		"# The volume claim template is used to create a `PersistentVolumeClaim`.",
	})
	assert.Equal(t, "", key)
	assert.Equal(t, "List of persistent volume claims to create. For very long comments, break them into multiple lines.", c.Description)
	assert.Equal(t, "the chart will construct this list internally unless specified", c.Default)
}

func TestParseCommentEmpty(t *testing.T) {
	key, c := helm.ParseComment(nil)
	assert.Equal(t, "", key)
	assert.Equal(t, helm.ChartValueDescription{}, c)
}

func TestParseCommentEmptyDefault(t *testing.T) {
	for _, line := range []string{"# @default --", "# @default -- "} {
		_, c := helm.ParseComment([]string{"# -- Some object.", line})
		assert.Equal(t, "Some object.", c.Description, "line %q", line)
		assert.Equal(t, "", c.Default, "line %q", line)
		assert.True(t, c.HasDefault, "line %q", line)
	}
}

func TestParseCommentNoDefault(t *testing.T) {
	_, c := helm.ParseComment([]string{"# -- Some object."})
	assert.False(t, c.HasDefault)
}
