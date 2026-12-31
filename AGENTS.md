# Repository Guidelines for Coding Agents

## Core Verification Commands

Run the relevant checks before finishing changes:

- `go test -race ./...` — unit and CLI integration tests with the race detector
- `go vet ./...` — Go static analysis
- `make gosec` — security scan (matches CI)
- `golangci-lint run` — Go linter (when installed locally)
- `make generate-example-charts` — regenerate `example-charts/` using the repository's default invocation
- `./scripts/check-example-charts-diff` — verify `example-charts/` has no unexpected diff

Keep `Makefile` (`generate-example-charts`) and `.pre-commit-config.yaml` aligned on the same single default `helm-docs` invocation.

## Testing Requirements for `feat` and `fix` PRs

### Test at the Nearest Stable Behavior Boundary

Every `feat` or `fix` PR must include tests covering positive, negative, and edge cases at the boundary affected by the change:

- **Parsing, value extraction, template rendering, and utility logic**: add or extend unit tests in `pkg/helm/*_test.go`, `pkg/document/*_test.go`, or `pkg/util/*_test.go`.
- **CLI flags, exit codes, chart discovery, ignore rules, and mode interactions**: unit tests alone are not sufficient. Add or extend end-to-end CLI tests in `cmd/helm-docs/*_test.go` running `newHelmDocsCommand(helmDocs)` against temporary directories (`t.TempDir()`), with clean `viper.Reset()` and cleared `HELM_DOCS_*` environment variables.

### When to Add or Update `example-charts/`

`example-charts/` serves as executable user documentation and a visual golden-file regression gate under `./scripts/check-example-charts-diff`.

- **Add or extend an example chart** (prefer extending an existing themed chart; create a new focused chart only when no existing theme fits) when a change introduces or modifies:
  - user-facing input syntax (`values.yaml` annotations/tags, YAML merge semantics, `Chart.yaml` rendered metadata),
  - built-in template capabilities or column renderer hooks, or
  - rendered Markdown/HTML table structure or escaping that is exercised by default `make generate-example-charts`.
  - Always inspect the regenerated `README.md` diff for visual/GFM validity (e.g., no broken table rows, stray headings, or unintended diffs in unrelated charts) and verify `./scripts/check-example-charts-diff` passes.
- **Do not add an example chart** for:
  - non-default CLI flags, exit-code or stderr behavior, or mode-specific flags (test those in `cmd/helm-docs/*_test.go`; if real chart fixtures are helpful, copy charts from `example-charts/` into `t.TempDir()` via `os.CopyFS` and never mutate `example-charts/` in place),
  - pathological, malformed, or oversized inputs (such as >64 KiB lines, invalid YAML, invalid regexes, or security/symlink edge cases), or
  - internal refactors, build/release scripts, or packaging changes.

### Cross-Mode Invariants and Realistic Chart Shapes

When changing chart discovery, skipping, generation, or validation modes (`--check`, `--diff`, `-d`, `-x`, `-i`, `-u`, `-f`, `-g`):

- **Verify generate ↔ `--check` consistency**: charts where default generation exits `0` must also pass `--check` with exit `0` under the same flags, unless a documented, explicitly tested divergence is intended.
- **Cover realistic Helm chart shapes**: do not rely solely on a standard chart or a `type: library` fixture. Test the applicable shapes among:
  - standard charts (`Chart.yaml` + `values.yaml`),
  - `application` or untyped charts without `values.yaml` (such as CRD-only subcharts),
  - `library` charts without `values.yaml`,
  - empty `values.yaml` charts (0-byte and comment/marker-only documents), and
  - umbrella charts with local and vendored dependencies.

## Commits, Licensing, and PR Checks

Follow `CONTRIBUTING.md#licensing-and-dco`:

- **Human confirmation for relicensing (`Apache-2.0` inbound)**: This repository is transitioning from `GPL-3.0` to `Apache-2.0`, and all new contributions require an explicit `Apache-2.0` inbound grant and copyright/employer authorization. Coding agents must **remind the human contributor to review and explicitly confirm** these terms before checking the **License & DCO** checkboxes in `.github/pull_request_template.md` — never grant copyright/relicense consent on a human's behalf without confirmation.
- **DCO sign-off**: Remind the human contributor that every non-merge commit in a PR must include a valid DCO `Signed-off-by: Name <email>` trailer (`git commit -s`) under the contributor's real identity (enforced by CI `License & DCO`). Do not fabricate DCO sign-off or skip the check.
- **SPDX headers**: New standalone Go/YAML/script files may include an `SPDX-License-Identifier: Apache-2.0` header. Do **not** add `Apache-2.0` headers to existing `GPL-3.0` files.
