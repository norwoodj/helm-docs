package helm

import (
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

func TestStrictSkipChildrenPublicValidation(t *testing.T) {
	cases := []struct {
		name, values, missing string
	}{
		{
			"named",
			"# probe -- Probe.\n# @strict-skip-children\nprobe: {path: /ready}\n",
			"",
		},
		{
			"ignored_target",
			"# hosts[0] -- Internal.\n# @strict-skip-children\n\n# -- Hosts.\nhosts:\n  # @ignore\n  - host: internal\n  # -- Public.\n  - host: public\n",
			"hosts.[0].host",
		},
		{
			"shifted_target",
			"# hosts[1] -- Public.\n# @strict-skip-children\n\n# -- Hosts.\nhosts:\n  # @ignore\n  - host: internal\n  # -- Public.\n  - host: public\n",
			"",
		},
		{
			"overridden_empty",
			"# probe -- Probe.\n# @strict-skip-children\n\n# probe --\nprobe: {path: /ready}\n",
			"probe.path",
		},
		{
			"overridden_tag",
			"# probe -- Old.\n# @strict-skip-children\n\n# probe -- New.\nprobe: {path: /ready}\n",
			"probe.path",
		},
		{
			"alias_isolation",
			"# @ignore\nbase: &base {undocumented: true}\n# exempt -- Exempt.\n# @strict-skip-children\nexempt: *base\n# -- Independent.\nconsumer: *base\n",
			"consumer.undocumented",
		},
		{
			"dotted_key",
			"# -- Gateway.\ngateway:\n  # gateway.probe -- Probe.\n  # @strict-skip-children\n  probe: {path: /ready}\n# -- Independent.\n\"gateway.probe\": {undocumentedKey: foo}\n",
			"gateway.probe.undocumentedKey",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			viper.Reset()
			t.Cleanup(viper.Reset)

			info, err := ParseArchivedChart("demo", map[string][]byte{
				filepath.Join("demo", "Chart.yaml"):  []byte("apiVersion: v2\nname: demo\nversion: 0.1.0\n"),
				filepath.Join("demo", "values.yaml"): []byte(tc.values),
			})
			require.NoError(t, err)

			config := ChartValuesDocumentationParsingConfig{
				StrictMode: true,
			}

			err = CheckDocumentation(
				info.ChartValues,
				info.ChartValuesDescriptions,
				config,
			)

			if tc.missing != "" {
				require.ErrorContains(t, err,
					"values without documentation: \n"+tc.missing)
				return
			}

			require.NoError(t, err,
				"public validation must preserve annotation ownership")
		})
	}
}

func TestStrictSkipChildrenPublicCurrentPaths(t *testing.T) {
	var root yaml.Node
	require.NoError(t, yaml.Unmarshal(
		[]byte("probe: {path: /ready}\n"), &root))

	comments := map[string]ChartValueDescription{
		"probe": {
			Description:        "Probe.",
			StrictSkipChildren: true,
		},
	}

	config := ChartValuesDocumentationParsingConfig{
		StrictMode: true,
	}

	require.NoError(t,
		CheckDocumentation(&root, comments, config))

	comments["probe"] = ChartValueDescription{
		Description: "Probe.",
	}

	require.ErrorContains(t,
		CheckDocumentation(&root, comments, config),
		"probe.path")
}
