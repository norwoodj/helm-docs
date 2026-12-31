package helm

import (
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
)

func TestStrictSkipChildrenBindingRegressions(t *testing.T) {
	for _, tc := range []struct {
		name, values   string
		includeIgnored bool
		missing        string
	}{
		{"empty_key", "# probe -- Probe settings.\n# @strict-skip-children\nprobe: {path: /live}\n\n# -- Default settings.\n\"\":\n  # -- Other probe.\n  probe: {missing: 1}\n", false, ".probe.missing"},
		{"included_merge", "# service.probe -- Probe settings.\n# @strict-skip-children\n\n# -- Service.\nservice:\n  <<:\n    # @ignore\n    - probe: {path: /health}\n", true, ""},
		{"documented_empty_key", "# probe -- Probe settings.\n# @strict-skip-children\nprobe: {path: /live}\n\n# -- Default settings.\n\"\":\n  # -- Other probe.\n  probe:\n    # -- Documented.\n    missing: 1\n", false, ""},
		{"excluded_merge", "# service.probe -- Probe settings.\n# @strict-skip-children\n\n# -- Service.\nservice:\n  <<:\n    # @ignore\n    - probe: {path: /health}\n", false, ""},
		{"merge_without_ignore", "# service.probe -- Probe settings.\n# @strict-skip-children\n\n# -- Service.\nservice:\n  <<:\n    - probe: {path: /health}\n", false, ""},
		{"included_merge_without_skip", "# service.probe -- Probe settings.\n\n# -- Service.\nservice:\n  <<:\n    # @ignore\n    - probe: {path: /health}\n", true, "service.probe.path"},
		{"excluded_list_item", "# hosts[0] -- Internal host.\n# @strict-skip-children\n\n# -- Hosts.\nhosts:\n  # @ignore\n  - host: internal\n  # -- Public host.\n  - host: public\n", false, "hosts.[0].host"},
		{"included_list_item", "# hosts[0] -- Internal host.\n# @strict-skip-children\n\n# -- Hosts.\nhosts:\n  # @ignore\n  - host: internal\n  # -- Public host.\n  - host: public\n", true, "hosts.[1].host"},
		{"shifted_surviving_item", "# hosts[1] -- Public host.\n# @strict-skip-children\n\n# -- Hosts.\nhosts:\n  # @ignore\n  - host: internal\n  # -- Public host.\n  - host: public\n", false, ""},
		{"overridden_description", "# probe -- Probe.\n# @strict-skip-children\n\n# probe --\nprobe: {path: /ready}\n", false, "probe.path"},
		{"dotted_key", "# -- Gateway.\ngateway:\n  # gateway.probe -- Probe.\n  # @strict-skip-children\n  probe: {path: /ready}\n# -- Independent.\n\"gateway.probe\": {missing: 1}\n", false, "gateway.probe.missing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			viper.Reset()
			t.Cleanup(viper.Reset)
			viper.Set("include-ignored-values", tc.includeIgnored)

			info, err := ParseArchivedChart("demo", map[string][]byte{
				filepath.Join("demo", "Chart.yaml"):  []byte("apiVersion: v2\nname: demo\nversion: 0.1.0\n"),
				filepath.Join("demo", "values.yaml"): []byte(tc.values),
			})
			require.NoError(t, err)

			err = CheckDocumentation(
				info.ChartValues,
				info.ChartValuesDescriptions,
				ChartValuesDocumentationParsingConfig{StrictMode: true},
			)

			if tc.missing == "" {
				require.NoError(t, err)
			} else {
				require.EqualError(t, err,
					"values without documentation: \n"+tc.missing)
			}
		})
	}
}
