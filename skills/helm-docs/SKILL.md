---
name: helm-docs
description: >
  Write and troubleshoot helm-docs annotations in Helm values.yaml files,
  customize README.md.gotmpl templates, and generate or validate chart
  documentation with the helm-docs CLI. Use when a project uses helm-docs or
  the user asks for it, including documenting values, fixing missing or
  malformed Values rows, resolving strict-mode (-x) validation failures, configuring
  dependency docs (-u), or managing .helmdocsignore.
---

# Helm Docs

Generate and maintain Helm chart `README.md` files from `Chart.yaml`, `values.yaml` comments, and Go templates with `helm-docs`.

## Core workflow

1. Check the repository's `Makefile`, `.pre-commit-config.yaml`, or CI config first and reuse its flags (`-c`, `-g`, `-t`, `-f`, `-o`, `-s`, `-r`, `-u`, `-x`).
2. Edit source files (`values.yaml`, `Chart.yaml`, `README.md.gotmpl`, or shared `.gotmpl` files) instead of hand-editing `README.md`, which the next `helm-docs` run overwrites.
3. Preview with `helm-docs -d` (`--dry-run`). Add `-x` for strict validation. Check stderr for `WARN` and confirm every intended chart appears in stdout. Ordinary previews and writes can exit `0` after skipping a chart for a wrong `-g` path, duplicate `@extra` titles, or invalid YAML. Missing or unparseable targets with `--check` or `--chart-version`, strict validation failures, and template or rendering errors exit nonzero.
4. Run the same command without `-d` to write files (`-x` alone overwrites `README.md` for every chart that passes validation).
5. Inspect both `git status` (for newly created untracked READMEs) and `git diff` across `Key`, `Type`, `Default`, and `Description`.
6. In CI, run `helm-docs --check` with the same generation flags and omit `-d`. This read-only check exits `0` when all selected files match, `2` for missing or outdated files, or `1` for errors, which take precedence over differences.

## Writing values.yaml comments

### Description comments and continuations

Place new-style `# --` comments directly above the YAML key with no blank line in between. New-style detection checks for the exact `# --` substring (`#  --` or `#--` is ignored).

Omit `--` on continuation lines (`# ...`). Repeating `# --` logs a warning and discards earlier lines because the parser keeps only the last `# --` group in the key's head comment.

Bad (logs a warning; first line dropped and `Description` becomes `"Set to 2+ for HA."`):

```yaml
# -- Number of controller replicas.
# -- Set to 2+ for HA.
replicas: 2
```

Good (continuation lines join with a single space):

```yaml
# -- Number of controller replicas.
# Set to 2+ for HA.
replicas: 2
```

Inline CLI flags such as `--debug` work on the first description line (`# -- Pass --debug to the server.`). Override the inferred type with `# -- (type) Description`. Always supply an explicit type for `nil` (empty) keys; otherwise `helm-docs` renders type `string` and default `` `nil` ``:

```yaml
# -- (int) Override replica count; left empty when HPA manages scaling.
replicas:
```

For legacy named comments (`# path.to.key -- Description`), place each comment in its own block directly above its YAML entry, and avoid mixing legacy and `# --` comments on the same key. Consecutive `# key -- desc` lines merge into the first key's description, and a legacy comment at EOF with no following non-comment line is ignored. Quote segments containing `.` or spaces (including `--` or escaped quotes `\"` inside quoted segments). Use `[0]` for list items in the Values table (`extraVolumes[0].name`); note that `-x` strict mode instead checks dot-joined paths (`extraVolumes.[0].name`):

```yaml
service:
  annotations:
    # service.annotations."external-dns.alpha.kubernetes.io/hostname" -- External DNS hostname
    external-dns.alpha.kubernetes.io/hostname: app.example.com

extraVolumes:
  # extraVolumes[0].name -- Name of the first extra volume
  - name: cache
```

### Metadata tags (`@default`, `@example`, `@section`, `@extra`)

The `# @default -- <value>`, `# @example -- <text>`, `# @section -- <Name>`, and `# @extra -- <Title>` tags accept flexible whitespace around the tag and `--`, and require a non-empty value after `--`, except for `@default`. Malformed or empty tags (such as `# @default: foo`, `# @section Networking`, or `# @section --`) log a warning and are not recognized (leaking into `Description` inside a value comment or being ignored standalone).

- `# @default -- <value>`: Overrides `Default` (place after the description line). Omit the value (`# @default --`) to leave the default empty; releases up to `v1.17.0-rc1` treat this as malformed. Accepts raw Markdown. Standard Markdown tables render it as written, while the built-in HTML renderer (`chart.valueDefaultColumnRender`) parses backtick-wrapped defaults as JSON and turns non-JSON prose like `` `chart version` `` into `null`; leave prose unquoted.
- `# @example -- <text>` adds a single-line example after a value description. The Example column appears when at least one displayed value has an example.
- `# @section -- <Section Name>`: Groups rows under `### <Section Name>` tables. Once any key uses `@section`, un-sectioned values move under `### Other Values`, which is always rendered after all named sections.
  - With `--inherit-sections`, children and list items inherit the nearest parent section unless they specify their own. Place just `# @section -- <Name>` above a map or list to group its children without adding a parent row.
- `# @extra -- <Title>`: Adds a `### <Title>` Markdown section after the values table (rendered alphabetically by title).
  - Titles must be unique per chart; a duplicate title returns an error and skips the chart.
  - `@extra` is ignored inside YAML `|` or `>` block scalars, and two or more trailing spaces in the body are preserved as Markdown hard line breaks.
  - Place `@extra` after the value's description and all value tags (`@default`, `@example`, `@section`, `@notationType`, `@raw`). Body collection runs until the next non-comment line or another `# @extra -- <Title>` line.
  - A physical blank line ends the extra section and can detach a value's description or leak later comment lines into `Description`; use a bare `#` line for paragraph breaks inside `@extra`.
  - Place standalone `@extra` blocks at the end of `values.yaml` (after the last key). Placing one between keys drops the next key's `# --` description—without a blank line the `# --` line is absorbed into the `@extra` body, and even with a blank line `yaml.v3` attaches the block to the next key's head comment where parsing stops at `@extra`.

Good:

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

Bad (`# @default:` logs a warning and leaks into `Description`; `@section` after `@extra` moves into the extra body):

```yaml
# -- Storage class for PVCs.
# @default: cluster default
# @extra -- Storage
# @section -- Persistence
storageClass: ""
```

### Other tags (`@raw`, `@notationType`, `@ignored`)

- `# @raw`: Place after the first description line (`# --` or `# key --`) to preserve newlines and indentation. Intended for HTML values tables (`chart.valuesSectionHtml`), not standard Markdown tables. Literal `# --` lines and malformed tag text inside `@raw` bodies stay in the description without triggering warnings, while valid `# @default --`, `# @example --`, `# @section --`, and `# @notationType --` lines are still parsed as metadata tags.
- `# @notationType -- <type>`: Recognized only in new-style `# --` comments. Overrides `Type` unless `(type)` is specified. Formats scalar values (`int`, `float`, `bool`) directly and preserves YAML float literals (`1.0`, `.inf`) under `yaml` without leaking inline YAML comments. Pair with a matching HTML or custom renderer for multiline defaults.
- `# @ignored` (or `# @ignore`): Placed directly above a key to exclude it and its subtree from `README.md` and `-x`. Because the parser scans the raw head comment for `@ignore`, avoid writing `@ignore` anywhere in prose above a key you want documented, or the entire key and its subtree will be removed.
  - Use `helm-docs --include-ignored-values -o README.internal.md` to include ignored subtrees in internal docs. With `-x`, strict validation also checks these values.

## Table inclusion and strict mode (`-x`)

- By default, leaf nodes (scalars, `[]`, `{}`) appear in the values table without comments, while non-empty maps and lists appear only when documented.
- Documenting a non-empty map or list adds an `object` or `list` row and stops automatic inclusion of leaf nodes beneath it; any child you still want in the table needs its own description comment.

Strict mode (`-x` / `--documentation-strict-mode`) has important caveats:

- `-x` accepts `# -- Description` directly above a key and legacy named comments (`# path.to.key -- Description`).
- `-x` checks every mapping key, including intermediate parent maps and mapping keys inside list items (using dot-joined paths such as `ports.[0].name`), even when a parent map has a comment.
- `-x` checks only selected charts when `-g` is set. For each chart with undocumented keys, it reports the chart path and keys and skips generation. It finishes valid charts and exits nonzero if any selected chart fails.
- Default exemptions are `-y` (`service.type,image.repository,image.tag`) and `-z` (`.*service\.type,.*image\.repository,.*image\.tag`); pass `-y= -z=` to clear both. `-y` exempts only the matching path itself (not its child keys), and because paths are joined with `.`, `-y a.b` matches both nested `a.b` and a literal top-level key `a.b`.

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

- Call `{{ template "chart.extras" . }}` in custom templates to render `@extra` sections with the built-in layout.
- When a chart template invokes a helper defined in a shared template file (such as `_templates.gotmpl`), pass that shared `-t` file on every manual invocation (including standalone `-x -d` checks) instead of duplicating the helper inline.
- By default, `helm-docs` appends the built-in README to the available `-t` files if any file is missing. For a shared template with optional per-chart overrides, use `--skip-missing-templates -t ./shared.gotmpl -t README.md.gotmpl` to fall back only when all files are missing.
- `--require-template-files` takes precedence over `--skip-missing-templates`. If any file is missing, helm-docs skips that chart, finishes the others, and exits nonzero. With no `-t`, each chart must have `README.md.gotmpl`.
- Set `--template-left-delimiter='[[' --template-right-delimiter=']]'` to write actions such as `[[ .Name ]]` in `-t` files. Built-in templates keep `{{` and `}}`.
- If the resulting template has no body (empty or only `{{ define }}` blocks), helm-docs warns and renders empty output. Ordinary generation can overwrite a README with an empty file and exit `0`.

See the `helm-docs` README for built-in templates, HTML column hooks, and template functions (`include`, `highlight`, `toHTML`, `IsDefaultGenerated`, Sprig).

## CLI usage essentials

Viper-bound configuration flags in the table below map to `HELM_DOCS_<UPPER_SNAKE_CASE>` environment variables (for example `HELM_DOCS_CHART_SEARCH_ROOT=charts`). Prefer repeated CLI flags over environment variables for slice flags (Viper splits string-slice env vars on whitespace rather than commas).

| Flag | Default | Purpose |
|------|---------|---------|
| `-c`, `--chart-search-root` | `.` | Root directory searched recursively for `Chart.yaml` files |
| `-g`, `--chart-to-generate` | `[]` (all charts) | Comma-separated (no spaces) or repeated chart paths to render |
| `--chart-version` | `""` | Override the documented version of exactly one selected chart |
| `-t`, `--template-files` | `README.md.gotmpl` | Go template files applied per chart |
| `--skip-missing-templates` | `false` | Use the built-in README only when all template files are missing |
| `--require-template-files` | `false` | Skip charts missing any template file and exit nonzero after processing the rest |
| `--template-left-delimiter` | `{{` | Opening delimiter for actions in template files |
| `--template-right-delimiter` | `}}` | Closing delimiter for actions in template files |
| `-o`, `--output-file` | `README.md` | Output path relative to each chart directory |
| `-f`, `--values-file` | `values.yaml` | Values file path relative to each chart directory |
| `-d`, `--dry-run` | `false` | Print generated docs to stdout without writing files |
| `--check` | `false` | Compare generated docs with files on disk without writing |
| `-b`, `--badge-style` | `flat-square` | Set chart badge style |
| `-l`, `--log-level` | `info` | Set log level (`panic`, `fatal`, `error`, `warning`, `info`, `debug`, `trace`) |
| `-s`, `--sort-values-order` | `alphanum` | Row order within tables: `alphanum` or `file` |
| `-r`, `--sort-sections-order` | `file` | Section order when `@section` is used: `file` or `alphanum` |
| `--inherit-sections` | `false` | Inherit the nearest parent `@section` unless overridden |
| `--include-ignored-values` | `false` | Include values marked `@ignore` or `@ignored` |
| `--ignore-non-descriptions` | `false` | Omit parent chart values that have no description comment |
| `-u`, `--document-dependency-values` | `false` | Append local dependency values into the parent chart table |
| `-i`, `--ignore-file` | `.helmdocsignore` | Ignore file excluding chart directories or `Chart.yaml` files |
| `--skip-footer-version` | `false` | Omit the version number from `helm-docs.versionFooter` in default and custom templates |
| `--skip-version-footer` | `false` | Omit the `helm-docs` version footer in the default template |
| `-x`, `--documentation-strict-mode` | `false` | Skip charts with undocumented values and exit nonzero |
| `-y`, `--documentation-strict-ignore-absent` | `service.type,image.repository,image.tag` | Exact paths exempt from `-x` |
| `-z`, `--documentation-strict-ignore-absent-regex` | `.*service\.type,.*image\.repository,.*image\.tag` | Regexes exempt from `-x` |

- `--check` compares against `README.md` or the file set by `-o`. It conflicts with `-d`/`--dry-run`. Automatic discovery skips library charts without a default `values.yaml`. Selecting one explicitly with `-g` fails.
- `--chart-version` requires a valid semantic version and exactly one chart (e.g. `-g charts/myapp --chart-version 0.5.3`). It updates the badge and `.Version` without editing `Chart.yaml`.
- Set `--template-left-delimiter` and `--template-right-delimiter` together with distinct, nonblank strings.
- `-g`: Matched verbatim against cleaned `filepath.Join(chartSearchRoot, chartDir)` with no leading `./` or trailing `/` (with `-c charts`, pass `-g charts/myapp`, not `-g myapp` or `-g charts/myapp/`).
- `-t`: Bare filenames with no `/` (such as `README.md.gotmpl` or `.README.md.gotmpl`) resolve relative to each chart directory; dot-prefixed paths with `/` (`./_templates.gotmpl`, `../_templates.gotmpl`) resolve relative to `--chart-search-root` (not each chart directory); other paths are used as-is (absolute or relative to the current working directory).
- `-r file`: Preserves first-seen section order after values are sorted by `-s`. Pass `-s file -r file` together to keep named sections in first-seen order and rows in `values.yaml` order within each section (`Other Values` still appears last, and `global`/dependency values remain grouped separately under `-u`).
- `-u`: Appends rows from declared local `file://` or `charts/` dependencies prefixed by alias or chart name, except for `global` values (which keep their `global.*` path). For OCI and HTTP(S) repositories, helm-docs uses a single local `charts/<name>/` or `charts/<name>-<version>.tgz` matching the declared name and version constraint. It warns and skips unresolved dependencies without downloading charts. Undeclared local charts contribute no dependency rows. Parent overrides can produce duplicate keys alongside dependency defaults. `--ignore-non-descriptions` filters parent rows before dependency rows are appended, so undocumented dependency rows can still appear. Set `-c` to enclose parent and subcharts, and add `-g` for the parent to skip rewriting subchart READMEs.
- `.helmdocsignore` (`-i`): Relative ignore file paths start at the Git repository root (or current directory outside Git). Write rules relative to the ignore file's directory (for example `charts/demo/charts/` or `charts/demo/Chart.yaml`). Uses Helm v4 ignore rules: avoid repeated leading slashes (`//charts/skip` no longer matches; use `/charts/skip` or `charts/skip/`).

## Common pitfalls

| Symptom | Likely cause | Fix |
|---------|--------------|-----|
| Description shows only the last comment line (with stderr warning) | Repeated `# --` on continuation lines | Use `# --` on line 1 only; use `# ...` on continuations |
| Tag text appears in `Description` (with stderr warning) | Malformed `@default`, or malformed or empty `@section` or `@notationType` tag | Use `# @<tag> -- <value>`; only `@default` accepts an empty value |
| A value tag appears inside an extra section | The tag was placed after `@extra` | Place `@extra` after all value tags |
| `### <Title>` missing from README | Malformed `@extra`, or custom template omits `chart.extras` | Check stderr for malformed/duplicate `@extra` and call `{{ template "chart.extras" . }}` |
| Value description lost or trailing `@extra` text leaks into `Description` | Physical blank line inside `@extra`, or standalone `@extra` placed between keys above `# --` | Use bare `#` inside `@extra`; move standalone `@extra` blocks to the end of `values.yaml` |
| Undocumented leaf keys vanished from Values table | Parent map or list was given a description | Document each child leaf you want listed, or remove the parent comment |
| `-x` reports a child key despite a `# --` comment on its parent | Strict mode checks each key independently | Document the child or exempt its path with `-y` or `-z` |
| Preview or generation exits `0` with a chart missing | A warning caused helm-docs to skip the chart | Check stderr, match `-g` to `-c`, and fix YAML or duplicate `@extra` titles |
| README is empty despite exit `0` | Loaded templates have no document body | Give at least one template a body. `--check` compares even empty output with the existing file |
| `--check` exits `2` | Missing or outdated documentation | Regenerate with the same flags minus `--check` |
| `--check` or `-x` exits `1` | Target, validation, or rendering error | Fix reported errors first. `-x` skips charts with undocumented keys and processes valid charts |
