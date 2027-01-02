## Unreleased

### Fixes

- Treat every `-f` / `--values-file` spelling that resolves to a chart's default `values.yaml`, such as `-f ./values.yaml`, like `-f values.yaml` when `--check` and `--chart-version` skip charts without that file ([#491](https://github.com/norwoodj/helm-docs/issues/491), [#492](https://github.com/norwoodj/helm-docs/pull/492), @dominiksmolinski3).

## 1.17.0-rc3 (2026-12-31)

Release: [`v1.17.0-rc3`](https://github.com/norwoodj/helm-docs/releases/tag/v1.17.0-rc3) | [Full diff](https://github.com/norwoodj/helm-docs/compare/v1.17.0-rc2...v1.17.0-rc3)

### Upgrade notes

- Sectioned charts that use `@example` and were previously generated with `v1.17.0-rc1` or `v1.17.0-rc2` now omit the empty `Example` column from sections without examples, including `Other Values` ([#466](https://github.com/norwoodj/helm-docs/issues/466), [#469](https://github.com/norwoodj/helm-docs/pull/469)).

### Features

- Add `# @strict-skip-children` to skip strict checks beneath an individual documented map, list, or list item without enabling `--strict-skip-children` chart-wide ([#467](https://github.com/norwoodj/helm-docs/issues/467), [#472](https://github.com/norwoodj/helm-docs/pull/472), @salerocky).
- Add a standalone `# @type -- <type>` metadata tag to set the displayed `Type` column without changing default-value formatting or putting a `(type)` prefix in the description comment ([#468](https://github.com/norwoodj/helm-docs/issues/468), [#473](https://github.com/norwoodj/helm-docs/pull/473), @salerocky).
- Allow section-only `# @section -- <Name>` containers on non-empty maps and lists of non-empty maps under strict mode when `--inherit-sections` is enabled ([#464](https://github.com/norwoodj/helm-docs/issues/464), [#474](https://github.com/norwoodj/helm-docs/pull/474), @salerocky).
- Add `--omit-parent-defaults` to omit generated defaults on documented maps and lists when each direct child has its own visible row ([#463](https://github.com/norwoodj/helm-docs/issues/463), [#470](https://github.com/norwoodj/helm-docs/pull/470), @salerocky).
- Add `--null-default` (`nil` or `null`, default `nil`) to choose how generated YAML null and empty defaults render in Markdown tables ([#465](https://github.com/norwoodj/helm-docs/issues/465), [#476](https://github.com/norwoodj/helm-docs/pull/476), @leninworld).

### Fixes

- Show the `Example` column only in values sections that contain an example in Markdown and HTML tables, including `Other Values` ([#466](https://github.com/norwoodj/helm-docs/issues/466), [#469](https://github.com/norwoodj/helm-docs/pull/469), @leninworld).
- Skip charts without the default `values.yaml` during automatic discovery in `--check` and `--chart-version`, matching normal generation. Explicitly selecting such a chart with `-g` or specifying a missing file with `-f` still returns an error ([#460](https://github.com/norwoodj/helm-docs/issues/460#issuecomment-8246773891), [#437](https://github.com/norwoodj/helm-docs/pull/437), [#483](https://github.com/norwoodj/helm-docs/pull/483), @spencercjh).

### Docs

- Document that `##` continuation lines are skipped outside `@raw` blocks in `README.md` and `skills/helm-docs/SKILL.md`, and add `1.17.0-rc1` upgrade notes to `CHANGELOG.md` ([#148](https://github.com/norwoodj/helm-docs/issues/148), [#427](https://github.com/norwoodj/helm-docs/pull/427), [#460](https://github.com/norwoodj/helm-docs/issues/460#issuecomment-8246773891), [#484](https://github.com/norwoodj/helm-docs/pull/484), @spencercjh).
- Add [`AGENTS.md`](AGENTS.md) with testing, example-chart, licensing, and DCO guidelines for coding agents ([#481](https://github.com/norwoodj/helm-docs/pull/481), @spencercjh).

### Release and maintenance

- Add example charts (`value-annotations`, `yaml-merge-keys`, `custom-template-features`, `empty-values-comments`), extend `umbrella` and `special-characters`, and add CLI integration tests against copied example charts ([#479](https://github.com/norwoodj/helm-docs/pull/479), @spencercjh).
- Disable Go VCS stamping (`-buildvcs=false`) when generating and checking example charts so tagged builds do not introduce version-footer diffs ([#461](https://github.com/norwoodj/helm-docs/pull/461), @spencercjh).
- Automate issue and PR triage labeling, stale-item checks, and `needs-license-dco` synchronization in GitHub Actions ([#477](https://github.com/norwoodj/helm-docs/pull/477), [#478](https://github.com/norwoodj/helm-docs/pull/478), [#482](https://github.com/norwoodj/helm-docs/pull/482), @spencercjh).

## 1.17.0-rc2 (2026-12-30)

Release: [`v1.17.0-rc2`](https://github.com/norwoodj/helm-docs/releases/tag/v1.17.0-rc2) | [Full diff](https://github.com/norwoodj/helm-docs/compare/v1.17.0-rc1...v1.17.0-rc2)

### Features

- Allow `# @default --` with no value to leave the default column empty.
- Add `--strict-skip-children` to skip strict checks beneath documented maps, lists, and list items ([#453](https://github.com/norwoodj/helm-docs/pull/453)).
- Add `--check --diff` to print unified diffs for missing or outdated documentation ([#454](https://github.com/norwoodj/helm-docs/pull/454)).

### Fixes

- Preserve value descriptions and `@extra` sections when `values.yaml` contains a line of 64 KiB or more ([#458](https://github.com/norwoodj/helm-docs/pull/458)).
- Apply Helm's YAML merge (`<<`) precedence to the Values table and JSON defaults. Strict mode skips `<<` and checks each merged key once, at its definition or first visible use ([#459](https://github.com/norwoodj/helm-docs/pull/459)).
- Recognize semantic version prerelease tags from Go build info in `--version` and README footers, and keep `--version`/`-v` available on development builds ([#452](https://github.com/norwoodj/helm-docs/pull/452)).

## 1.17.0-rc1 (2026-12-20)

Release: [`v1.17.0-rc1`](https://github.com/norwoodj/helm-docs/releases/tag/v1.17.0-rc1) | [Full diff](https://github.com/norwoodj/helm-docs/compare/v1.16.1...v1.17.0-rc1)

### Upgrade notes

- Outside `@raw` blocks, continuation lines starting with `##` in value descriptions are ignored again. Regenerating charts that relied on `v1.10`–`v1.16.1` drops those lines. To keep them, change normal continuations to `# `, write `# ## Heading` for a literal `##`, or use `# @raw` for multi-line blocks (where helm-docs strips one leading `#` and optional space per line, so `## text` renders as `# text`) ([#148](https://github.com/norwoodj/helm-docs/issues/148), [#427](https://github.com/norwoodj/helm-docs/pull/427), [#460](https://github.com/norwoodj/helm-docs/issues/460#issuecomment-8246773891)).
- Markdown values tables now escape `|` in keys, types, defaults, and descriptions ([#171](https://github.com/norwoodj/helm-docs/issues/171), [#118](https://github.com/norwoodj/helm-docs/issues/118)), and the Requirements table adds a `Condition` column when any dependency sets `condition` ([#174](https://github.com/norwoodj/helm-docs/issues/174)).
- Strict mode (`-x`) now recognizes inline `# --` descriptions directly above keys ([#228](https://github.com/norwoodj/helm-docs/issues/228)) and exits nonzero when selected charts have undocumented keys ([#169](https://github.com/norwoodj/helm-docs/issues/169)). Documentation generation failures now also exit nonzero ([#349](https://github.com/norwoodj/helm-docs/issues/349)).
- `--ignore-file` now resolves rules relative to the directory containing the selected ignore file. An ignore file in a subdirectory applies only to that subtree ([#206](https://github.com/norwoodj/helm-docs/issues/206)).

### Features

- Add `--include-ignored-values` to document values marked with `@ignore` or `@ignored` ([#345](https://github.com/norwoodj/helm-docs/issues/345)).
- Add `--chart-version` to override the version shown in documentation for a single selected chart ([#335](https://github.com/norwoodj/helm-docs/issues/335)).
- Expose `Chart.yaml` annotations as `.Annotations` in custom templates ([#287](https://github.com/norwoodj/helm-docs/issues/287)).
- Add `--check` to report missing or outdated documentation without writing files. It exits `0` when all selected files match, `2` for differences, and `1` for errors ([#143](https://github.com/norwoodj/helm-docs/issues/143)).
- Add `--require-template-files` to skip charts with missing templates and exit nonzero after processing the other charts ([#226](https://github.com/norwoodj/helm-docs/issues/226)).
- Add `--skip-missing-templates` to support shared README templates with optional per-chart overrides ([#78](https://github.com/norwoodj/helm-docs/issues/78)).
- Add `--inherit-sections` to group values under the nearest parent `@section`, including parents with only a section tag ([#264](https://github.com/norwoodj/helm-docs/issues/264)).
- Include locally vendored OCI and HTTP(S) dependencies in `--document-dependency-values` when a single chart directory or archive matches the declared name and version constraint ([#163](https://github.com/norwoodj/helm-docs/issues/163)).
- Expose `.Condition` on entries in `.Dependencies` and show a Condition column in Requirements when any dependency declares one ([#174](https://github.com/norwoodj/helm-docs/issues/174)).
- Add `.MultilineDefault` to optionally render multiline `@notationType` defaults and auto-generated non-empty JSON objects or arrays across multiple lines in a single Markdown table cell when overriding `chart.valueDefaultColumnRenderMd`. This requires a Markdown renderer that supports inline HTML ([#310](https://github.com/norwoodj/helm-docs/pull/310), @adutra).
- Add `--template-left-delimiter` and `--template-right-delimiter` to keep Helm expressions literal in documentation templates ([#216](https://github.com/norwoodj/helm-docs/issues/216)).
- Add a single-line `# @example -- <text>` annotation after a value description in `values.yaml`. Markdown and HTML values tables show the `Example` column only when at least one displayed row has an example ([#298](https://github.com/norwoodj/helm-docs/issues/298), [#313](https://github.com/norwoodj/helm-docs/pull/313), @lewismc).
- Add a Helm 4 plugin for running `helm chart-docs`. Releases after `v1.16.1` publish a signed plugin archive, and installation verifies the downloaded binary archive's SHA-256 checksum ([#377](https://github.com/norwoodj/helm-docs/issues/377), [#393](https://github.com/norwoodj/helm-docs/pull/393), @AndrewChubatiuk).
- Add `--skip-footer-version` to keep the project link in the footer without the version number, even when a build has no injected version. `--skip-version-footer` hides the entire default footer and takes precedence ([#252](https://github.com/norwoodj/helm-docs/issues/252), [#395](https://github.com/norwoodj/helm-docs/pull/395), @viftode4).

### Fixes

- Exit with a nonzero status when `-x` finds undocumented keys in selected charts and still generate documentation for valid charts ([#169](https://github.com/norwoodj/helm-docs/issues/169)).
- Skip standalone `# @schema` annotations in both legacy and new-style value descriptions while preserving them in `@raw` and `@extra` blocks ([#365](https://github.com/norwoodj/helm-docs/issues/365)).
- Match ignore rules relative to the directory containing the file selected with `--ignore-file` ([#206](https://github.com/norwoodj/helm-docs/issues/206)).
- Recognize `# --` descriptions directly above YAML keys in strict mode ([#228](https://github.com/norwoodj/helm-docs/issues/228)).
- Generate a README without a Values section when `values.yaml` contains an empty YAML document, including one with comments or an explicit `...` end marker ([#152](https://github.com/norwoodj/helm-docs/issues/152)).
- Ignore `##` lines in value descriptions again, except inside `@raw` blocks ([#148](https://github.com/norwoodj/helm-docs/issues/148)).
- Exit with a nonzero status if documentation generation fails for any chart, and preserve existing README files when template rendering fails ([#349](https://github.com/norwoodj/helm-docs/issues/349)).
- Allow a later `-t` file to override a `block` in an earlier file with `define` ([#277](https://github.com/norwoodj/helm-docs/issues/277)).
- Prevent pipes in keys, types, defaults, and descriptions from splitting Markdown values table cells ([#171](https://github.com/norwoodj/helm-docs/issues/171), [#118](https://github.com/norwoodj/helm-docs/issues/118)).
- Show the release version in `--version` and the generated README footer when installing helm-docs with `go install` at a release tag.
- Discover charts when the search root or a parent path is a symlink while honoring `.helmdocsignore`, and allow `.Files` (including `.Files.Get`) to read files when the chart directory is a symlink. Nested symlinked directories are not followed ([#286](https://github.com/norwoodj/helm-docs/issues/286), [#394](https://github.com/norwoodj/helm-docs/pull/394), @viftode4).
- Trigger all pre-commit hooks when `values-<env>.yaml` changes ([#149](https://github.com/norwoodj/helm-docs/issues/149)).
- Pin the Docker Hub and GHCR pre-commit images to the release tag selected by `rev` ([#222](https://github.com/norwoodj/helm-docs/issues/222)).

### Release and maintenance

- Deprecate `norwoodj/homebrew-tap` in favor of the official `homebrew-core` formula: install with `brew install helm-docs`, document the migration for existing tap users, and remove the tap formula generator and its build and release workflow steps ([#389](https://github.com/norwoodj/helm-docs/issues/389), [#419](https://github.com/norwoodj/helm-docs/pull/419), @Spinach5).
- Support semantic version pre-release tags such as `v1.17.0-rc1` in the release script and workflow, mark pre-release GitHub Releases automatically, and publish the `latest` container tag only for stable releases ([#449](https://github.com/norwoodj/helm-docs/pull/449), @spencercjh).

## 1.16.1 (2026-12-17)

Release: [`v1.16.1`](https://github.com/norwoodj/helm-docs/releases/tag/v1.16.1) | [Full diff](https://github.com/norwoodj/helm-docs/compare/v1.16.0...v1.16.1)

### Upgrade notes

- Check regenerated Markdown if `values.yaml` has extra whitespace around `@default`, `@section`, or `@extra` (now parsed as tags), empty `@default`/`@section`/`@extra`/`@notationType` tags (no longer matched as tags), `@notationType` on scalar values (`int`, `float`, `bool`), `--` on the first line of a value description, or literal `# --` lines inside `@raw` blocks ([#417](https://github.com/norwoodj/helm-docs/pull/417)).
- helm-docs now logs warnings to stderr without changing the exit status for repeated `# --` lines in a comment block, malformed `@default`, `@section`, `@notationType`, and `@extra` tags, and loaded `--template-files` with no document body (which now render empty output instead of literal `\n`) ([#417](https://github.com/norwoodj/helm-docs/pull/417)).

### Fixes

- Use quote-aware splitting for value description lines so inline flags such as `--debug` stay intact on the first description line while double-quoted legacy key paths containing `--` and escaped quotes still parse as keys ([#417](https://github.com/norwoodj/helm-docs/pull/417), @spencercjh).
- Accept flexible whitespace (`\s+`) in `@default`, `@section`, and `@extra` tags to match `@notationType`, require non-empty values for all four tags, skip `@default`/`@section`/`@notationType` tags and `@raw` bodies during legacy key scanning, and stop `# --` prefix pre-scanning at `# @raw` so literal `# --` lines stay intact in raw descriptions ([#417](https://github.com/norwoodj/helm-docs/pull/417), @spencercjh).
- Log warnings for repeated `# --` lines in a comment block and for malformed `@default`, `@section`, `@notationType`, and `@extra` annotations outside `@raw` and `@extra` bodies ([#417](https://github.com/norwoodj/helm-docs/pull/417), @spencercjh).
- Format scalar defaults (`int`, `float`, `bool`) under `@notationType` directly instead of rendering Go `%!s(...)` strings, and preserve YAML float literals such as `1.0` and `.inf` under `@notationType -- yaml` without leaking attached YAML comments ([#417](https://github.com/norwoodj/helm-docs/pull/417), @spencercjh).
- Remove five stray literal `\n` suffixes after `{{ end }}` in built-in templates (`chart.version`, `chart.type`, `chart.appVersion`, `chart.homepage`, `chart.kubeVersion`) and warn when loaded `--template-files` have no document body (empty or only named definitions), which now render empty output instead of literal `\n` ([#417](https://github.com/norwoodj/helm-docs/pull/417), @spencercjh).

### Docs

- Document `@section` grouping and `-s file -r file` ordering in `README.md`, and clarify that `-x` writes README files when validation passes (use `-d` for a read-only check) and that `-y` exempts only the exact path (not child keys), matching both nested paths and top-level keys containing dots ([#417](https://github.com/norwoodj/helm-docs/pull/417), @spencercjh).
- Add the `helm-docs` Agent Skill at [`skills/helm-docs/SKILL.md`](skills/helm-docs/SKILL.md) to guide AI coding agents on `values.yaml` annotations, `README.md.gotmpl` templates, strict-mode caveats, and CLI usage ([#390](https://github.com/norwoodj/helm-docs/issues/390), [#418](https://github.com/norwoodj/helm-docs/pull/418), @spencercjh).

## 1.16.0 (2026-12-16)

Release: [`v1.16.0`](https://github.com/norwoodj/helm-docs/releases/tag/v1.16.0) | [Full diff](https://github.com/norwoodj/helm-docs/compare/v1.15.1...v1.16.0)

### Upgrade notes

- Before upgrading helm-docs, replace repeated leading slashes in `.helmdocsignore` or the file specified by `--ignore-file` with a single slash. For example, change `//charts/skip` to `/charts/skip`. helm-docs now uses Helm v4's ignore rules, so `//charts/skip` no longer excludes that chart. If no other rule excludes the chart, helm-docs overwrites its `README.md` by default and exits with status `0` ([#412](https://github.com/norwoodj/helm-docs/pull/412)).
- **Breaking change for Go callers.** If your Go code reads or writes `helm.ChartDocumentationInfo.ChartValues` or `document.DependencyValues.ChartValues` using `*yaml.Node`, switch your import from `gopkg.in/yaml.v3` to `go.yaml.in/yaml/v3`. The two packages define distinct Go types ([#411](https://github.com/norwoodj/helm-docs/pull/411)).
- When using `toYaml` in custom templates or `@notationType -- yaml` in `values.yaml`, check regenerated Markdown. Multiline strings that start with a newline now keep that leading blank line. `toYaml` now quotes literal `<<` keys and values so they survive a `fromYaml` round trip ([#411](https://github.com/norwoodj/helm-docs/pull/411)).
- For custom templates that call `toHTML`, check regenerated output. Updating `github.com/gomarkdown/markdown` can change how `toHTML` renders links with quotes in the URL, blockquotes after lists, fenced code inside blockquotes, and Markdown inside `<div>` and `<details>` blocks ([#405](https://github.com/norwoodj/helm-docs/pull/405)).
- `helm-docs --help` and usage messages now show optional values for boolean flags, such as `--dry-run[=true|false]`. Update scripts or tests that parse help text or invalid boolean flag errors. You can still pass `--dry-run` or `-d` on its own, or set `--dry-run=false`. For invalid values such as `--dry-run=bad`, helm-docs now reports `must be true or false` and still exits with status `1` ([#413](https://github.com/norwoodj/helm-docs/pull/413)).
- Building helm-docs from source now requires Go 1.27.0 or later. `go.mod` sets `toolchain go1.27.5`, and CI and release builds use Go 1.27.5 ([#404](https://github.com/norwoodj/helm-docs/pull/404)).

### Features

- Add extra Markdown sections in `values.yaml` comments with `# @extra -- <title>`. The default template renders them after the values table, sorted by title, and custom templates can include `{{ template "chart.extras" . }}`. Use a unique title for each section in a chart, because duplicate titles return an error. See the [extra-sections example chart](example-charts/extra-sections) ([#299](https://github.com/norwoodj/helm-docs/pull/299), @ramondeklein).

### Fixes and security

- Preserve Markdown hard line breaks made with two or more trailing spaces ([#299](https://github.com/norwoodj/helm-docs/pull/299), @ramondeklein).
- Update `github.com/gomarkdown/markdown` to fix an `IsSafeURL` panic on short URLs ([GO-2026-6803](https://pkg.go.dev/vuln/GO-2026-6803), [#405](https://github.com/norwoodj/helm-docs/pull/405), @spencercjh).

### Release and maintenance

- Publish an SPDX 2.3 `.sbom.json` file for each release archive, DEB, and RPM. Archive SBOMs list Go modules, and DEB and RPM SBOMs describe package metadata. GitHub build provenance covers all files in `checksums.txt`, including the SBOMs, plus `checksums.txt` and `checksums.txt.sig`. Container images are not covered. Verify downloads with `gh attestation verify` using the steps in [Release files and provenance](CONTRIBUTING.md#release-files-and-provenance) ([#414](https://github.com/norwoodj/helm-docs/pull/414), @spencercjh).
- Update the container base image to `alpine:3.25` ([#399](https://github.com/norwoodj/helm-docs/pull/399)), update `github.com/alecthomas/chroma/v3` to `v3.1.1` ([#410](https://github.com/norwoodj/helm-docs/pull/410)), and refresh indirect Go dependencies ([#406](https://github.com/norwoodj/helm-docs/pull/406), @spencercjh).
- Restrict GitHub Actions permissions and pin `gosec` to `v2.30.0` ([#407](https://github.com/norwoodj/helm-docs/pull/407), @spencercjh). Resolve Go lint findings, log warnings if closing a values or output file fails, and run module, race, `govulncheck`, `golangci-lint`, and workflow checks on pull requests ([#409](https://github.com/norwoodj/helm-docs/pull/409), @spencercjh).
- Update `docker/setup-buildx-action` ([#398](https://github.com/norwoodj/helm-docs/pull/398)) and `crazy-max/ghaction-import-gpg` ([#402](https://github.com/norwoodj/helm-docs/pull/402)). Add a three-day Dependabot cooldown, group GitHub Actions and `golang.org/x/*` updates, and make `scripts/release` stop on errors ([#408](https://github.com/norwoodj/helm-docs/pull/408), @spencercjh).

## 1.15.1 (2026-12-01)

Release: [`v1.15.1`](https://github.com/norwoodj/helm-docs/releases/tag/v1.15.1) (`233a2ce`) | [Full diff](https://github.com/norwoodj/helm-docs/compare/v1.15.0...v1.15.1)

### Upgrade notes

- Regenerating chart documentation can remove extra trailing blank lines at EOF ([#368](https://github.com/norwoodj/helm-docs/pull/368)) and change Markdown code-span delimiters for generated default values that contain backticks ([#386](https://github.com/norwoodj/helm-docs/pull/386)).
- At release time, the `norwoodj/homebrew-tap` formula remained on `v1.14.2` (tracked in [#357](https://github.com/norwoodj/helm-docs/issues/357) and [#372](https://github.com/norwoodj/helm-docs/issues/372)).

### Features

- Add the `include` template function to render a named template to a string so its output can be stored in a variable or passed to other functions, supporting both built-in templates and templates loaded through `--template-files` ([#338](https://github.com/norwoodj/helm-docs/pull/338), @AndrewChubatiuk).
- Add the `highlight` template function (backed by Chroma, including `html` and `html-styleless` formatters) and the `IsDefaultGenerated` value-row field, which is `true` for auto-generated Markdown code-span defaults and `false` for `@default` annotations or raw `@notationType` values ([#339](https://github.com/norwoodj/helm-docs/pull/339), @AndrewChubatiuk).
- Add the `toHTML` template function to convert Markdown to HTML inside HTML table cells such as `chart.valueDescriptionColumnRenderHtml` ([#340](https://github.com/norwoodj/helm-docs/pull/340), @AndrewChubatiuk).
- Publish container images to `ghcr.io/norwoodj/helm-docs` alongside Docker Hub (`jnorwood/helm-docs`), and add the `helm-docs-container-github` pre-commit hook ([#336](https://github.com/norwoodj/helm-docs/pull/336), @DovnarAlexander).

### Fixes

- End non-empty generated documents with a single trailing newline while preserving empty output and CRLF line endings (fixes [#135](https://github.com/norwoodj/helm-docs/issues/135); [#368](https://github.com/norwoodj/helm-docs/pull/368), @Faizan00parvez).
- Wrap generated default values that contain backticks in a Markdown code-span delimiter one backtick longer than the longest backtick run in the value so inner backticks do not close the span early ([#386](https://github.com/norwoodj/helm-docs/pull/386), @Chandra-Prakash-TS).

### Release and maintenance

- Use the built-in `GITHUB_TOKEN` for GitHub Releases, add `workflow_dispatch` to publish an existing tag, and skip the Homebrew formula update with a warning when tap write access is unavailable ([#387](https://github.com/norwoodj/helm-docs/pull/387), @spencercjh).
- Switch GoReleaser to GitHub-native release notes with `.github/release.yml` categories ([#388](https://github.com/norwoodj/helm-docs/pull/388), @spencercjh).

## 1.15.0 (2026-12-01)

Release: [`v1.15.0`](https://github.com/norwoodj/helm-docs/releases/tag/v1.15.0) (`c270fa8`) | [Full diff](https://github.com/norwoodj/helm-docs/compare/v1.14.2...v1.15.0)

### Upgrade notes

- Charts that render the default Maintainers table change the column header from `| Url |` to `| URL |` on regeneration ([#296](https://github.com/norwoodj/helm-docs/pull/296)).
- Three template names remain available as deprecated aliases and should be replaced in custom templates: `chart.valuesTable` (use `chart.valuesTableMd`), `chart.valuesSection` (use `chart.valuesSectionMd`), and `chart.valueDefaultColumnRender` (use `chart.valueDefaultColumnRenderHtml`) ([#260](https://github.com/norwoodj/helm-docs/pull/260)).
- Building from source now requires Go 1.26 (`go 1.26.0` in `go.mod`, up from Go 1.22 in `v1.14.2`).
- 32-bit Windows ARM release archives (`Windows_arm6` and `Windows_arm7`) are no longer published because Go 1.25+ removed the `windows/arm` port; `Windows_x86_64` and `Windows_arm64` archives remain available.
- Strict mode support for new-style value comments ([#308](https://github.com/norwoodj/helm-docs/pull/308), @jnt0r) was reverted before release (`b9f76ef`) and is not included in `v1.15.0`.
- At release time, the `norwoodj/homebrew-tap` formula remained on `v1.14.2` (tracked in [#357](https://github.com/norwoodj/helm-docs/issues/357) and [#372](https://github.com/norwoodj/helm-docs/issues/372)).

### Features

- Add per-column value table renderer hook templates for Markdown (`chart.valueKeyColumnRenderMd`, `chart.valueTypeColumnRenderMd`, `chart.valueDefaultColumnRenderMd`, `chart.valueDescriptionColumnRenderMd`) and HTML (`chart.valueKeyColumnRenderHtml`, `chart.valueTypeColumnRenderHtml`, `chart.valueDefaultColumnRenderHtml`, `chart.valueDescriptionColumnRenderHtml`), along with `chart.valuesTableMd` and `chart.valuesSectionMd` ([#260](https://github.com/norwoodj/helm-docs/pull/260), @aslafy-z).
- Add `--sort-sections-order` / `-r` to sort `@section` groups in `file` order (default) or `alphanum` order ([#309](https://github.com/norwoodj/helm-docs/pull/309), @adutra).

### Fixes

- Change the default Maintainers table header from `Url` to `URL` to satisfy natural-language linters such as `textlint` ([#296](https://github.com/norwoodj/helm-docs/pull/296), @neilime).
- Report the configured `--output-file` path instead of hardcoded `README.md` when opening the output file fails ([#279](https://github.com/norwoodj/helm-docs/pull/279), @cardoe).

### Docs, dependencies, and maintenance

- Document `mise` as an installation method in `README.md` ([#302](https://github.com/norwoodj/helm-docs/pull/302), @jylenhof).
- Update the container base image to `alpine:3.24` ([#356](https://github.com/norwoodj/helm-docs/pull/356)), upgrade `helm.sh/helm/v3` to `v3.22.1` ([#384](https://github.com/norwoodj/helm-docs/pull/384)), and upgrade `github.com/spf13/viper` to `v1.21.0`, removing the indirect `github.com/hashicorp/hcl` dependency ([#376](https://github.com/norwoodj/helm-docs/pull/376), @spencercjh).
- Require `Apache-2.0` inbound licensing and DCO sign-off for new contributions during the planned license transition ([#374](https://github.com/norwoodj/helm-docs/pull/374), @spencercjh); the repository as a whole remains licensed under `GPL-3.0`.
- Modernize the GoReleaser v2 release pipeline and Homebrew formula generation ([#375](https://github.com/norwoodj/helm-docs/pull/375), @spencercjh).
- Pin GitHub Actions to commit digests ([#253](https://github.com/norwoodj/helm-docs/pull/253), @stevehipwell), add `gosec` scanning ([#304](https://github.com/norwoodj/helm-docs/pull/304), @ebuildy), add an example-chart diff check in CI ([#311](https://github.com/norwoodj/helm-docs/pull/311), @norwoodj), and apply Dependabot updates across Go modules and GitHub Actions.

1.14.2
- 2024-07-08 Release v1.14.2
- 2024-07-08 fix: Adds check for tag format to release script, also makes release script error on improper tags
- 2024-07-08 Merge pull request #251 from norwoodj/dependabot/go_modules/helm.sh/helm/v3-3.15.2
- 2024-07-08 chore(deps): bump helm.sh/helm/v3 from 3.15.1 to 3.15.2

1.14.1
- 2024-07-08 Release 1.14.1
- 2024-07-08 Merge pull request #248 from WePlan-Software/master
- 2024-07-08 Update go.mod via 'go mod tidy'
- 2024-07-06 chore: generates documentation using new v1.14.0

1.14.0
- 2024-07-06 Release 1.14.0
- 2024-07-06 Merge pull request #237 from norwoodj/dependabot/github_actions/docker/setup-qemu-action-3
- 2024-07-06 chore(deps): bump docker/setup-qemu-action from 2 to 3
- 2024-07-06 Merge pull request #236 from norwoodj/dependabot/github_actions/crazy-max/ghaction-import-gpg-6
- 2024-07-06 chore(deps): bump crazy-max/ghaction-import-gpg from 5 to 6
- 2024-07-06 Merge pull request #238 from norwoodj/dependabot/docker/alpine-3.20
- 2024-07-06 chore(deps): bump alpine from 3.19 to 3.20
- 2024-07-06 Merge pull request #239 from norwoodj/dependabot/github_actions/docker/setup-buildx-action-3
- 2024-07-06 chore(deps): bump docker/setup-buildx-action from 2 to 3
- 2024-07-06 Merge pull request #246 from norwoodj/jnorwood/fix-goreleaser
- 2024-07-06 fix: Fixes goreleaser action by using new flag
- 2024-07-06 Merge pull request #240 from norwoodj/dependabot/github_actions/goreleaser/goreleaser-action-6
- 2024-07-06 chore(deps): bump goreleaser/goreleaser-action from 4 to 6
- 2024-07-06 Merge pull request #220 from gbprz/skip-helm-version-footer
- 2024-02-27 add a flag to remove the version footer
- 2024-07-06 Merge pull request #230 from ebuildy/feat_yaml_functions
- 2024-05-11 revert go.mod
- 2024-05-11 add toYaml example
- 2024-05-11 add example
- 2024-07-06 Merge pull request #176 from jasondamour/master
- 2023-03-29 feat: add toYaml and fromYaml to functions map
- 2024-07-06 Merge pull request #243 from norwoodj/dependabot/go_modules/github.com/spf13/cobra-1.8.1
- 2024-07-06 chore(deps): bump github.com/spf13/cobra from 1.7.0 to 1.8.1
- 2024-07-06 Merge pull request #244 from norwoodj/dependabot/go_modules/github.com/stretchr/testify-1.9.0
- 2024-07-06 chore(deps): bump github.com/stretchr/testify from 1.8.3 to 1.9.0
- 2024-07-06 Merge pull request #232 from lucacome/helm3
- 2024-05-30 Use helm v3
- 2024-07-06 Merge pull request #233 from lucacome/dependabot
- 2024-05-30 Add dependabot
- 2024-05-12 Merge pull request #224 from ebuildy/fix_go_mod_version
- 2024-03-28 chore: set go version to 1.22.0
- 2024-03-02 chore: renders example chart documentation using v1.13.1

1.13.1
- 2024-03-02 Release v1.13.1
- 2024-03-02 chore: updates golang.org/x/crypto to fix vulnerability
- 2024-03-02 Merge pull request #219 from mpluhar/master
- 2024-02-26 Update documentation for default template
- 2024-02-24 chore: updates chart docs with v1.13.0

1.13.0
- 2024-02-24 Release v1.13.0
- 2024-02-24 chore: adds git-cliff configuration, generates historical changelog and adds a release script
- 2024-02-24 fix: Solves #217 where helm-docs would segfault due in charts with certain comment format
- 2024-02-24 Merge pull request #212 from chenrui333/update-license-to-use-spdx-id
- 2024-02-01 license: update to use spdx id
- 2024-02-24 Merge pull request #209 from UnsolvedCypher/master
- 2024-01-03 fix: Correct the name of the GitHub repository in the README
- 2024-02-24 Merge pull request #211 from Footur/update-alpine
- 2024-01-10 Update Alpine to v3.19
- 2024-02-24 Merge pull request #213 from chenrui333/go-1.22
- 2024-02-07 feat: update to use go1.22
- 2023-12-21 chore: updates generated chart documentation for version v1.12.0

1.12.0
- 2023-12-21 Merge pull request #194 from Haepaxlog/sections
- 2023-11-29 conform to MD022
- 2023-11-08 Change example section chart to new templates
- 2023-11-08 Add some comments about parsing of key comments
- 2023-11-08 Sectioned values are default if provied
- 2023-11-08 Factor out sorting value rows and add dedicated default section
- 2023-09-06 Put the creation and sorting of sectioned Value Rows in its own functions
- 2023-09-05 Add Tests for section feature
- 2023-09-05 Give an example of how to use sections
- 2023-09-05 Add possibility to generate subsectioned Values Tables
- 2023-11-02 Merge pull request #159 from terrycain/files_asmap
- 2022-07-18 Adds AsMap to iterate over .Files.Glob
- 2023-11-02 Merge pull request #167 from RetGal/patch-1
- 2022-11-30 Fix filename
- 2023-11-02 Merge pull request #172 from gianklug/patch-1
- 2023-02-23 fix(README): change the way helm-docs is installed
- 2023-11-02 Merge pull request #184 from sblundy/notation-on-null-values
- 2023-07-12 Copy NotationType in Nil Values
- 2023-10-21 Merge pull request #191 from Labelbox/add-docker-to-pre-commit-hooks
- 2023-10-16 Update README.md with pre-commit usage examples
- 2023-10-16 Update .pre-commit-hooks.yaml
- 2023-08-17 Pin container version to tagged release v1.11.0
- 2023-08-15 Add containerized pre-commit hook

1.11.3
- 2023-10-10 Merge pull request #201 from Nepo26/200-bug-binary-artifacts-renamed-in-v1112
- 2023-10-10 hotfix: changing back artifacts name
- 2023-09-26 Merge pull request #199 from norwoodj/feat/improving-community-standards
- 2023-09-23 fix: correct contributing link referent in pr template
- 2023-09-23 fix: changed to always get the latest version on the helm docs pre commit
- 2023-09-20 Merge pull request #198 from brettmorien/master
- 2023-09-15 Bump all available dependencies to latest.

1.11.2
- 2023-09-10 Revert "fix: String additional empty line from generated README.md"
- 2023-09-10 chore: update github actions to be able to reproduce using act
- 2023-09-10 chore: adding todo to refactor main test
- 2023-09-10 fix: removing goreleaser project env var to be able to test locally
- 2023-09-10 fix: remove var env dependency by moving tests
- 2023-07-25 chore: change readme to trigger ci

1.11.1
- 2023-07-25 chore: change readme to trigger ci
- 2023-07-25 Merge pull request #181 from edmondop/issue-169
- 2023-07-25 Update pkg/helm/chart_info.go
- 2023-07-25 fix: change error to err to not conflict with builtin interface
- 2023-07-25 fix: update goreleaser and way to get env
- 2023-07-25 fix: update actions
- 2023-06-29 Fixed GoReleaser
- 2023-06-29 Fixing build
- 2023-06-29 Fixed deprecation
- 2023-06-29 Fixing GoReleaser deprecated action
- 2023-06-29 Introducing options from the CLI and unit test to confirm strict linting of documentation comments
- 2023-07-01 Merge pull request #178 from jlec/fix-177
- 2023-04-03 fix: String additional empty line from generated README.md
- 2022-06-29 chore: updates example chart READMEs for v1.11.0

1.11.0
- 2022-06-29 fix: fixes file operations to work when not running from the chart root and fixes several tests
- 2022-06-29 Merge pull request #141 from j-buczak/ignoring_values
- 2022-05-11 Improve code according to mjpitz suggestions
- 2022-05-10 Add option for ignoring values
- 2022-06-29 Merge pull request #139 from terrycain/107-files
- 2022-05-11 Added file lazy loading
- 2022-04-26 Added Helm .Files
- 2022-06-29 Merge pull request #142 from j-buczak/rename_section_to_raw
- 2022-05-11 Rename @section to @raw
- 2022-06-29 Merge pull request #145 from j-buczak/charts_to_generate_flag
- 2022-05-12 Add an option to list charts to generate
- 2022-06-29 Merge pull request #146 from j-buczak/fix_file_sorter
- 2022-05-12 fix broken file sorting
- 2022-06-29 Merge pull request #151 from armosec/master
- 2022-05-23 adding ignore-non-descriptions flag
- 2022-05-10 chore: generate READMEs for example charts with new version

1.10.0
- 2022-05-10 Merge pull request #140 from norwoodj/fix/nil-value-types
- 2022-05-10 fix: types on nil values
- 2022-05-10 Merge pull request #87 from lucernae/notation-type
- 2021-02-02 Add support for custom notation type
- 2022-04-25 Generated example charts with new version

1.9.1
- 2022-04-25 Revert "Add angle brackets around urls in requirementsTable"
- 2022-04-25 Generated example charts with new version

1.9.0
- 2022-04-25 Merge pull request #112 from armsnyder/umbrella-values
- 2022-03-22 Fix issue where an empty global object in a child chart would be listed in the root docs
- 2021-10-27 Warn about remote dependencies without erroring; Parse local file:// repositories
- 2021-10-14 Fix documented globals prefixed with the sub-chart alias
- 2021-10-12 Tolerate dependency charts without values.yaml
- 2021-10-04 New flag --document-dependency-values
- 2022-04-25 Merge pull request #136 from norwoodj/pr-124
- 2022-04-25 Updates alpine docker image to fix issue #124
- 2022-04-25 Merge pull request #134 from vladimir-babichev/no-bare-urls-in-requirements-table
- 2022-04-06 Add angle brackets around urls in requirementsTable
- 2022-04-03 Runs newest helm-docs to update docs for example charts

1.8.1
- 2022-04-03 Don't print angle brackets for URL/email if not present

1.8.0
- 2022-04-03 Merge pull request #102 from dfarrell07/no_raw_url
- 2021-06-25 Avoid raw URLs in maintainer tables
- 2022-04-03 Updgrades sprig to v3
- 2022-04-03 Merge pull request #121 from dirien/badge-style
- 2022-04-03 Merge branch 'master' into badge-style
- 2022-04-03 Merge pull request #130 from maybolt/values-file-option-argument
- 2022-03-21 Add option for a values file named other than `values.yaml`.
- 2022-04-03 Merge pull request #132 from norwoodj/jnorwood/fix/131
- 2022-04-01 Updgrades golang/x/sys to fix #131

1.7.0
- 2022-01-19 ci: fix environment variable reference
- 2022-01-19 ci: add job for importing GPG private key (#122)
- 2022-01-19 fix: updates signing key so release builds can work again
- 2022-01-18 Merge pull request #99 from bmcustodio/bmcustodio-fix-comments
- 2021-06-08 Ignore comment nodes not containing '# --'.
- 2021-05-20 Consider only the last group of comments starting with '# --'.
- 2022-01-16 feat: make the badge style from shields.io configurable
- 2021-12-10 remove deprecated goreleaser use_buildx option
- 2021-11-29 Merge pull request #113 from armsnyder/benchmark
- 2021-10-05 Add a benchmark
- 2021-10-20 Merge pull request #114 from jrottenberg/pre-commit.com-559
- 2021-10-10 No jump required
- 2021-10-10 wip
- 2021-09-06 Merge pull request #104 from kd7lxl/fix-empty
- 2021-07-30 fix type definition when description is empty
- 2021-05-18 fix: makes description appear even if unrelated comment appears before description comment fixes #92
- 2021-05-18 Merge pull request #95 from sc250024/chore-GoReleaserM1
- 2021-04-26 ci(github): updating for docker multi-arch builds
- 2021-04-26 ci(goreleaser): updating for docker multi-arch builds
- 2021-04-26 ci(github): updating actions for apple silicon builds
- 2021-04-26 ci(goreleaser): updating linux package naming for consistency
- 2021-04-26 Merge pull request #93 from goostleek/patch-1
- 2021-04-04 Extend README Installation section with scoop alternative for Windows
- 2021-02-10 Merge pull request #79 from sagikazarmark/fix-77
- 2021-01-13 Do not stop loading templates when a file cannot be found
- 2021-01-13 Add breaking test for default template loading
- 2021-01-13 Add test for template loading
- 2021-02-10 Merge pull request #85 from jsoref/spelling
- 2021-02-01 spelling: search
- 2021-02-01 spelling: equivalently
- 2021-02-10 Merge pull request #83 from stretched/typo-fix
- 2021-01-19 Fix typo: serach -> search
- 2021-01-14 Merge pull request #80 from sagikazarmark/fix-typo
- 2021-01-13 Fix typo in readme
- 2021-01-14 Merge pull request #81 from alexrashed/bugfix/default-for-nil
- 2021-01-14 fix: fixes @default for variables without value
- 2021-01-12 chore: runs newest helm-docs version against example charts

1.6.0
- 2022-01-19 Tagged at commit `9815973` (the same commit as `v1.7.0`), with its own [GitHub Release](https://github.com/norwoodj/helm-docs/releases/tag/v1.6.0). See `1.7.0` above for the changes included in both releases.

1.5.0
- 2021-01-12 fix: fixes small formatting issue
- 2021-01-12 fix: fixes broken comment parsing on values files with dos line endings
- 2021-01-12 Merge pull request #69 from horacimacias/master
- 2020-10-30 Parse requirement's alias and display "alias(name)" if 'alias' was defined
- 2021-01-12 Merge pull request #75 from sagikazarmark/add-badges-section
- 2021-01-07 Update full-template example
- 2021-01-07 Update the default template to use badgesSection
- 2021-01-07 Add badgesSection template
- 2021-01-12 Merge pull request #76 from sagikazarmark/fix-set-env
- 2021-01-07 Upgrade go version
- 2021-01-07 Update setup-go action

1.4.0
- 2020-10-20 Merge pull request #66 from sc250024/issue-51
- 2020-10-10 fix(goreleaser): adding more os and arch types
- 2020-10-10 chore(goreleaser): fixing brew github deprecation
- 2020-10-06 chore: updates charts with new helm-docs version
- 2020-10-06 Merge pull request #65 from norwoodj/rb/use-file-order

1.3.0
- 2020-10-06 fix: fixes tests by calling correct method
- 2020-10-06 fix: small issue in sorting by file location
- 2020-10-02  change flag
- 2020-10-01 feat: add support for sorting based on presence in file
- 2020-10-06 fix: link to hashbash
- 2020-10-06 Merge pull request #64 from norwoodj/jnorwood/comprehensive-example
- 2020-10-06 feat: adds a new chart with good examples, cleans up README a bit more, and shhhh... fixes a bug
- 2020-10-04 chore: updates readmes with latest version of helm-docs

1.2.1
- 2020-10-04 fix: makes it so charts with empty values files still get helm-docs-version footers
- 2020-10-04 chore: updates readmes with latest version of helm-docs

1.2.0
- 2020-10-04 chore: updates pre-commit hook version
- 2020-10-04 Merge pull request #63 from norwoodj/add-helm-docs-version-line
- 2020-10-04 feat: updates default chart to add a footer to markdown files with the helm-docs version, if set
- 2020-10-03 Merge pull request #62 from norwoodj/fix-diry
- 2020-10-03 feat: updates to add chart search path flag and to search for template files differently based on how they're presented fixes #47
- 2020-10-03 Merge pull request #54 from DirtyCajunRice/master
- 2020-09-13 allow multiple templates
- 2020-10-03 Merge pull request #61 from norwoodj/fix-dash-versions
- 2020-10-03 fix: escapes dashes in version badges so complicated versions work fixes #56

1.1.0
- 2020-10-03 Merge pull request #60 from norwoodj/new-style-comment-parity
- 2020-10-03 feat: Largely expands all features for old comments to new comments, old-style comments effectively deprecated

1.0.0
- 2020-10-02 Merge pull request #59 from norwoodj/auto-find-comments
- 2020-10-02 feat!: Adds the capability to provide comments without the path to the documented field fixes #58

0.15.0
- 2020-08-07 Merge pull request #50 from sc250024/fix-GithubRelease
- 2020-08-07 fix: GitHub token for Homebrew tap

0.14.0
- 2020-08-06 feat: updates signature public key for action
- 2020-08-06 Merge pull request #41 from ccremer/actions
- 2020-05-04 Add FPM/DEB packaging method, sign checksums
- 2020-05-04 Add Github Actions CI/CD workflows
- 2020-08-06 Merge pull request #46 from matheusfm/feature/name-template
- 2020-06-19 add 'chart.name' template description in 'Available Templates' section
- 2020-06-17 add chart name template to examples
- 2020-06-17 add template to the chart name
- 2020-08-06 Merge pull request #49 from sc250024/fix-PreCommitHookReadmeTemplate
- 2020-07-30 fix: Updating hook config for README.md.gotmpl
- 2020-08-06 Merge pull request #43 from acim/install-from-source
- 2020-05-29 add doc how to install from source
- 2020-05-22 Merge pull request #42 from Artus-LHIND/master
- 2020-05-15 Merge pull request #4 from Artus-LHIND/develop
- 2020-05-15 chore: update default template in README.md
- 2020-05-15 Merge pull request #3 from Artus-LHIND/develop
- 2020-05-15 fix: no double whitespace using the badges
- 2020-05-15 feat: add two regex for markdown linting
- 2020-05-14 Merge pull request #2 from Artus-LHIND/develop
- 2020-05-14 refactor: badges at default template
- 2020-05-14 Merge pull request #1 from Artus-LHIND/develop
- 2020-05-14 feat: add full-template example
- 2020-05-13 feat: fixed and updated READMEs
- 2020-05-13 feat: check for line templates, update README.md
- 2020-05-13 feat: deprecation, badges, styling, more options
- 2020-05-22 Merge pull request #40 from ccremer/patch-1
- 2020-05-04 Improve Docker usage documentation

0.13.0
- 2020-04-29 Merge pull request #38 from nvtkaszpir/dockerfile-workdir
- 2020-04-14 Add WORKDIR to Dockerfile to allow mounting charts, expand docs

0.12.0
- 2020-04-08 fix: fixes docker image name
- 2020-04-08 Merge pull request #36 from eddycharly/master
- 2020-04-03 attempt to add docker to goreleaser

0.11.1
- 2020-03-31 Merge pull request #34 from norwoodj/update-custom-default-rendering
- 2020-03-31 fix: Doesn't backtick-quote custom default values, back to the way originally implemented

0.11.0
- 2020-03-30 Merge pull request #33 from norwoodj/issue-28-output
- 2020-03-30 feat: adds a --output-file cli option for specifying the file to which documentation is written (fixes #28)
- 2020-03-30 Merge pull request #32 from norwoodj/issue-24-special
- 2020-03-29 fix: renders <, >, and & characters from default values correctly (fixes #24)
- 2020-03-30 Merge pull request #31 from norwoodj/improve-custom-default-rendering
- 2020-03-29 chore: slightly changes format of @default values as they're rendered in the mardown output

0.10.0
- 2020-03-29 Merge pull request #29 from eddycharly/master
- 2020-03-25 add comments continuation and default value

0.9.0
- 2020-01-02 Merge pull request #23 from skaro13/feature/helm-3-compatibility
- 2019-12-30 Updated Build Var Name
- 2019-12-30 Added Type field & dependencies compatibilty for Helm 3 v2 API

0.8.0
- 2019-08-13 Merge pull request #19 from norwoodj/minor-fixes
- 2019-08-10 fix: cleans up some code and minor fix to ignore case

0.7.0
- 2019-08-10 Merge pull request #18 from norwoodj/improve-ignoring
- 2019-08-09 feat: improves ignore feature, accepting an ignore file at the root of the repository as well as in the directory
- 2019-08-09 Merge pull request #17 from norwoodj/git-hook-changes
- 2019-08-09 feat: changes files for git hook slightly
- 2019-08-09 Merge pull request #16 from norwoodj/fix-chart-links
- 2019-08-09 feat: updates links to source in chart files
- 2019-08-09 Feature => Pre-commit hook (#14)

0.6.0
- 2019-08-07 Merge pull request #15 from norwoodj/add-ignore-file
- 2019-08-07 feat: adds support for an ignore file to exclude charts from processing
- 2019-08-05 Merge pull request #11 from norwoodj/add-goreport
- 2019-08-05 feat: adds goreport to the readme

0.5.0
- 2019-07-29 Merge pull request #10 from norwoodj/document-lists-and-objects
- 2019-07-28 feat: updates values table generation allowing for non-empty lists/maps to be documented

0.4.0
- 2019-07-18 feat: updates documentation with homebrew installation instructions

0.3.0
- 2019-07-18 Merge pull request #7 from norwoodj/homebrew-6
- 2019-07-18 feat: adds goreleaser configuration to deploy a homebrew tap

0.2.0
- 2019-07-17 Merge pull request #5 from norwoodj/issue-3
- 2019-07-17 feat: refactor to use gotemplates to render documentation, adds new example charts
- 2019-07-10 chore: removes unnecessary log message

0.1.1
- 2019-07-10 fix: updates name of version var to get a version in the CLI flag

0.1.0
- 2019-07-10 feat: adds goreleaser to create proper releases, creates packages, adds cobra/viper

19.0614
- 2019-06-14 Merge pull request #2 from RemingtonReackhof/fix-nil-values
- 2019-06-14 fix: change rendering of <nil> in markdown to render correctly
- 2019-06-14 Merge pull request #1 from RemingtonReackhof/fix-nil-values
- 2019-06-14 chore: update readme to include simple instructions on nil values
- 2019-06-14 fix: generate docs for nil values and include types for them
- 2019-06-14 style: run go fmt

19.0110
- 2019-01-10 Updates to follow better go project conventions
- 2018-09-15 Updates to allow for helm-docs to recursively search for charts within the project and generate docs for all of them
- 2018-09-01 Adds an example chart and some documentation. Also fixes a few small issues
- 2018-09-01 Adds most of a README, fixes a small issue with list parsing
- 2018-09-01 Adds code for the initial version, and a Makefile for building it
- 2018-09-01 Initial commit


