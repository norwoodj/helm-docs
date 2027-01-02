---
name: helm-docs
description: >
  Use helm-docs to update or troubleshoot Helm chart README.md files,
  annotate values.yaml, customize README.md.gotmpl, and detect
  documentation drift in CI (--check, --diff). Use for missing Values rows,
  strict validation failures (-x), dependency docs (-u), and .helmdocsignore.
---

# Helm Docs

## Core workflow

1. Find the pinned `helm-docs` version and flags in the `Makefile`, `.pre-commit-config.yaml`, or CI config. Check that version's `helm-docs --help` and reuse the project flags.
2. Edit `Chart.yaml`, the values file (`-f`), or the Go templates (`-t`). Regeneration overwrites the chart README.
3. Preview with `helm-docs -d`, adding `-x` for strict validation. Check stderr for warnings and stdout for every intended chart. Preview and generation can skip charts and still exit `0`.
4. Remove `-d` to write files. With `-x`, helm-docs still writes valid charts when another fails validation.
5. Check `git status` for new READMEs and `git diff` for changes to keys, types, defaults, and descriptions.
6. Where supported, run `helm-docs --check` in CI for a read-only comparison. It conflicts with `-d`. Use `helm-docs --check --diff` to send unified diffs to stdout and diagnostics to stderr. Both modes exit `0` for a match, `2` for missing or outdated files, or `1` on error even if diffs were printed.

## Writing values.yaml comments

### Description comments and continuations

Place `# --` directly above the key with no intervening blank line. The exact spacing matters (`#  --` and `#--` are ignored). Continue with `#` to join lines with a single space. Outside `# @raw` blocks, standalone `# @schema` lines and continuation lines starting with `##` are skipped; use `# ` for visible continuations and `# ##` for a literal `##`. Repeating `# --` warns and keeps only the last description group.

```yaml
# -- Number of controller replicas.
# Set to 2+ for HA.
replicas: 2
```

Inline `--` within a description is literal. Use `(type)` to override inference. Keys with no value otherwise render as `string` with default `` `nil` `` (or `` `null` `` with `--null-default null`).

```yaml
# -- (int) Override replica count. Leave empty when HPA manages scaling.
replicas:
```

For legacy `# path.to.key -- Description` comments, use a separate block directly above each entry. Consecutive named comments merge into the first description. A named comment at EOF is ignored if no non-comment line follows. Avoid mixing comment styles on one key.

Quote path segments containing dots or spaces. Quoted segments can include `--` or escaped quotes (`\"`). The Values table uses `[0]` for the first list item.

```yaml
service:
  annotations:
    # service.annotations."external-dns.alpha.kubernetes.io/hostname" -- External DNS hostname
    external-dns.alpha.kubernetes.io/hostname: app.example.com

extraVolumes:
  # extraVolumes[0].name -- Name of the first extra volume
  - name: cache
```

### Metadata tags (`@default`, `@type`, `@example`, `@section`, `@extra`)

Write metadata as `# @tag -- value`. Whitespace around the tag and `--` is flexible. Malformed tags trigger warnings and can leak into `Description` or be ignored when standalone. Only `@default` accepts an empty value.

- Put `# @default -- <value>` after the description to override `Default`. Use `# @default --` for a blank cell where supported (through `v1.17.0-rc1` this triggers a warning). Markdown renders the override as written. The built-in HTML renderer parses backtick-wrapped defaults as JSON, so leave prose unquoted to avoid `null`.
  - Use `--omit-parent-defaults` to omit generated JSON defaults for documented maps and lists when each direct child has its own visible row. Explicit `@default` overrides and `@notationType` values are preserved.
  - Use `--null-default` or `HELM_DOCS_NULL_DEFAULT` (`nil` or `null`, default `nil`) to display generated YAML null and empty defaults in Markdown. Invalid values error, explicit `@default` overrides are preserved, and built-in HTML tables always render `null`.
- `# @type -- <type>` sets the displayed `Type` column in Markdown and HTML tables without changing default-value formatting or putting a `(type)` prefix in the description comment. Precedence is `# -- (type)` > `# @type --` > `# @notationType --`.
- `# @example -- <text>` adds a single-line example after a value description. The Example column appears when at least one displayed value has an example. Sectioned tables decide this per section, including **Other Values**.
- `# @section -- <Section Name>`: Groups rows under `### <Section Name>` tables. Once any key uses `@section`, un-sectioned values move under `### Other Values`, which is always rendered after all named sections.
  - With `--inherit-sections`, children and list items inherit the nearest parent section unless they specify their own. Place just `# @section -- <Name>` above a map or list to group its children without adding a parent row.
- `# @extra -- <Title>`: Adds a `### <Title>` Markdown section after the values table (rendered alphabetically by title).
  - Use unique titles within each chart. A duplicate causes a chart parse error.
  - `@extra` is ignored inside YAML `|` or `>` block scalars, and two or more trailing spaces in the body are preserved as Markdown hard line breaks.
  - Put `@extra` after the description and all value tags. Its body ends at the next non-comment line or another `# @extra -- <Title>`.
  - Use a bare `#` for paragraph breaks. A blank line ends the section and can detach the description or leak later text into it.
  - Put standalone blocks after the last key. Between keys they can consume the next description, even across a blank line.

A value-specific section and a standalone section can share the same file.

```yaml
# -- Storage class for PVCs. See [Storage](#storage).
# @default -- cluster default storage class
# @section -- Persistence
# @extra -- Storage
# Set this to a regional StorageClass for multi-zone clusters.
#
# Leave empty to inherit the cluster default.
storageClass: ""

# -- Replica count for the API server.
replicas: 1

# @extra -- Upgrading
# Back up custom CRDs before running helm upgrade.
```

### Other tags (`@raw`, `@notationType`, `@ignored`)

- `# @raw`: Place after the first description line (`# --` or `# key --`) to preserve newlines and indentation. Intended for HTML values tables (`chart.valuesSectionHtml`), not standard Markdown tables. Inside `@raw`, `##` lines and `# @schema` stay literal, and helm-docs strips one leading `#` and optional space per line so `## text` renders as `# text`. Literal `# --` lines and malformed tag text also stay in the description without warnings, while valid `# @default --`, `# @type --`, `# @example --`, `# @section --`, `# @notationType --`, and `# @strict-skip-children` lines are still parsed as metadata tags.
- `# @notationType -- <type>`: Recognized only in new-style `# --` comments. Overrides `Type` unless `(type)` or `# @type --` is specified. Formats scalar values (`int`, `float`, `bool`) directly and preserves YAML float literals (`1.0`, `.inf`) under `yaml` without leaking inline YAML comments. Pair with a matching HTML or custom renderer for multiline defaults.
- Place `# @ignore` or `# @ignored` directly above a key to exclude that path and its subtree from generated documentation and strict validation. Values referenced through a visible YAML alias or merge can still appear under another path. Avoid writing `@ignore` in prose above a key you want documented because the parser scans the entire head comment.
  - Use `helm-docs --include-ignored-values -o README.internal.md` to include ignored subtrees in internal docs. With `-x`, strict validation also checks these values.

## Table inclusion and strict mode (`-x`)

- By default, leaf nodes (scalars, `[]`, `{}`) appear in the values table without comments, while non-empty maps and lists appear only when documented.
- Documenting a non-empty map or list adds an `object` or `list` row and stops automatic inclusion of leaf nodes beneath it. Describe each child you want listed.
- YAML merge keys (`<<`) follow Helm precedence (local keys override merged keys; earlier anchors win in a merge list) for both the Values table and JSON defaults.

Strict mode (`-x` / `--documentation-strict-mode`) accepts both `# -- Description` and `# path.to.key -- Description`.

- By default, `-x` checks every mapping key, including intermediate parent maps and mapping keys inside list items, even when a parent map has a comment. Strict mode skips YAML merge keys (`<<`) and checks each merged key once, at its definition or first visible use.
- For mapping keys, strict mode uses dot-joined paths such as `ports.[0].name`, while the Values table uses `ports[0].name`. Prefer a `# -- Description` comment directly above the key when both strict validation and table rendering are required.
- With `-x --strict-skip-children`, a nonempty description on a map, list, or list item covers its descendants. Strict mode uses Values table paths only for list items themselves, as in `# ports[0] -- Public port`. A description on the first field covers only that field and its descendants.
- Add `# @strict-skip-children` to a documented map, list, or list item comment block to apply the same subtree coverage to that value alone under `-x`, while keeping full strict checks on other documented parents. The parent still needs a nonempty description.
- With `-x --inherit-sections`, a section-only `# @section -- <Name>` comment (without `# --`) on a non-empty map or a list of non-empty maps satisfies strict mode for the container without emitting a parent row, while still checking every child key. Scalar lists, nested lists, and empty `{}` / `[]` still require descriptions.
- With `-g`, only selected charts undergo strict validation. For each failure, helm-docs reports the chart path and undocumented keys, skips that chart, and returns a nonzero status after processing the others.
- `-y` exempts exact paths and `-z` exempts regex matches. Clear both default lists with `-y= -z=`. An exact exemption excludes only the matching key. `-y a.b` matches both nested `a.b` and a literal top-level key `a.b`.

## Custom templates and fallbacks

Minimal `README.md.gotmpl` that renders values and `@extra` sections:

```gotmpl
{{ template "chart.header" . }}
{{ template "chart.valuesSectionMd" . }}
{{ template "chart.extras" . }}
{{- if not .SkipVersionFooter }}
{{ template "helm-docs.versionFooter" . }}
{{- end }}
```

- Include shared helper files with `-t` on every invocation that uses them, including `-x -d` previews.
- By default, `helm-docs` appends the built-in README to the available `-t` files if any file is missing. For a shared template with optional per-chart overrides, use `--skip-missing-templates -t ./shared.gotmpl -t README.md.gotmpl` to fall back only when all files are missing; a later `-t` file can override a `block` in an earlier file with `define`.
- `--require-template-files` takes precedence over `--skip-missing-templates`. If any file is missing, helm-docs skips that chart, finishes the others, and exits nonzero. With no `-t`, each chart must have `README.md.gotmpl`.
- Set both delimiters together using distinct, nonblank strings. With `--template-left-delimiter='[[' --template-right-delimiter=']]'`, use `[[ .Name ]]` in `-t` files. Built-in templates keep `{{` and `}}`.
- If the resulting template has no body (empty or only `{{ define }}` blocks), helm-docs warns and renders empty output. Ordinary generation can overwrite a README with an empty file and exit `0`.

See the `helm-docs` README for built-in templates, HTML column hooks, template fields (`.Annotations`, `.HasConditionColumn`/`.Condition`, `.IsDefaultGenerated`, `.MultilineDefault`), and template functions (`include`, `highlight`, `toHTML`, `escapeMarkdownTableCell`, Sprig).

## CLI usage essentials

Run `helm-docs --help` for the installed version's flags and defaults. Configuration flags map to `HELM_DOCS_<UPPER_SNAKE_CASE>` (e.g. `HELM_DOCS_CHART_SEARCH_ROOT=charts`), except for Cobra built-ins like `--help` and `--version`.

- Repeat slice flags on the command line because Viper splits environment values on whitespace, not commas.

### Checking and versioning documentation

- `--check` compares each chart's `README.md` or the file set by `-o`. Automatic discovery skips charts missing the default `values.yaml`; selecting one with `-g` or specifying a missing custom values file with `-f` fails.
- `--diff` requires `--check`. Diff paths are relative to `-c`. It rejects outputs outside that root and refuses to emit a diff for a path shared by multiple selected charts.
- `--chart-version` requires a valid semantic version and exactly one selected chart. Automatic discovery skips charts missing the default `values.yaml`; selecting one with `-g` or specifying a missing custom values file with `-f` fails. It changes the badge and `.Version` in generated docs without editing `Chart.yaml`.
- `--skip-footer-version` keeps the project link and omits the version number. `--skip-version-footer` takes precedence in the default template and hides the entire footer.

### Paths and ordering

- Match `-g` to the cleaned chart path including the search root. With `-c charts`, use `-g charts/myapp`. A leading `./` or trailing `/` prevents a match.
- `-f` and `-o` resolve relative to each chart directory.
- For `-t`, bare names resolve inside each chart. Dot-prefixed paths containing `/` (such as `./shared.gotmpl` or `../shared.gotmpl`) resolve from `-c`. Other paths are absolute or relative to the working directory.
- `-r file` follows first appearance after `-s` sorts rows. Use `-s file -r file` for source order within and across named sections. With `-u`, globals and dependency values stay grouped separately.
- For `.helmdocsignore` (`-i`), relative filenames start at the Git root or the working directory outside Git. Write rules relative to the ignore file. Under Helm v4, `//charts/skip` fails to match. Use `/charts/skip` or `charts/skip/`.

### Dependency values

With `-u`, set `-c` to include parent and subcharts and select the parent with `-g` to avoid rewriting subchart READMEs.

- Only declared dependencies contribute rows. Local dependencies come from `file://` or `charts/`. For OCI or HTTP(S), provide a single local `charts/<name>/` or `charts/<name>-<version>.tgz` matching the declared name and version constraint. Unresolved dependencies produce warnings and are skipped without downloading.
- Rows use the dependency alias or name as a prefix, except for `global.*`. Parent overrides can duplicate dependency defaults.
- `--ignore-non-descriptions` filters parent rows before dependency rows are appended, so undocumented dependency rows can still appear.

## Common pitfalls

| Symptom | What to check |
|---------|---------------|
| Only the last description line appears | Look for repeated `# --` markers on continuations. |
| Tag text appears in `Description` | Check stderr for malformed `@default`, `@type`, `@example`, `@section`, `@notationType`, or `@strict-skip-children` syntax. |
| Value tags appear in an extra section | Check whether `@extra` precedes the tags. |
| Missing `### <Title>` | Check `@extra` warnings and the `chart.extras` call in the template. |
| Lost description or stray `@extra` text | Check blank lines and standalone blocks between keys. |
| Leaf rows disappear | Check whether a parent gained a description. Document the desired leaves or remove the parent comment. |
| `-x` reports a child of a documented parent | Document the child, exempt its path with `-y` or `-z`, add `# @strict-skip-children` to the parent comment, or use `--strict-skip-children` for chart-wide subtree coverage. |
| Chart missing after a successful run | Check `-g` against `-c`, YAML parsing, and duplicate `@extra` titles. |
| Empty README after a successful run | Check for templates containing only definitions. `--check` compares even empty output. |
| `--check` exits `2` | Regenerate with the same flags except `--check` and `--diff`. |
| `--check` or `-x` exits `1` | Fix target, validation, or rendering errors on stderr before reviewing drift. |
