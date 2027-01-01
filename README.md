# helm-docs

[![Latest release](https://img.shields.io/github/v/release/norwoodj/helm-docs?logo=github)](https://github.com/norwoodj/helm-docs/releases/latest)
[![Homebrew formula version](https://img.shields.io/homebrew/v/helm-docs?label=Homebrew&logo=homebrew)](https://formulae.brew.sh/formula/helm-docs)
[![Build and tests](https://img.shields.io/github/actions/workflow/status/norwoodj/helm-docs/build.yml?branch=master&event=push&logo=githubactions&logoColor=white)](https://github.com/norwoodj/helm-docs/actions/workflows/build.yml?query=branch%3Amaster+event%3Apush)
[![Ecosystem E2E](https://img.shields.io/github/actions/workflow/status/norwoodj/helm-docs/ecosystem-e2e.yml?branch=master&label=ecosystem%20e2e&logo=githubactions&logoColor=white)](https://github.com/norwoodj/helm-docs/actions/workflows/ecosystem-e2e.yml?query=branch%3Amaster)
[![Go version for upstream master](https://img.shields.io/github/go-mod/go-version/norwoodj/helm-docs/master?label=Go%20%28master%29&logo=go&logoColor=white)](https://github.com/norwoodj/helm-docs/blob/master/go.mod)

helm-docs generates a Markdown README for each Helm chart. The README includes chart metadata and a table of values,
types, defaults, and descriptions. Add comments to `values.yaml` to describe each value or override the displayed default.

This README covers `master`. Features marked **Unreleased** are newer than `v1.16.1`.
[Build the CLI from source](#from-source) to try new flags. See the [changelog](./CHANGELOG.md) for release details.

## Contents

| Guide | Topics |
| --- | --- |
| [Quick start](#quick-start) | Generate your first README · [Example charts](./example-charts) · [Skill for coding agents](./skills/helm-docs/SKILL.md) |
| [Installation](#installation) | [Package managers](#package-managers) · [Helm 4 plugin](#helm-4-plugin) · [From source](#from-source) · [Verify downloads](#debian-packages-and-release-verification) |
| [Usage](#usage) | [Select charts](#running-the-binary-directly) · [Chart version](#chart-version) · [Docker](#using-docker) · [Ignore directories](#ignoring-chart-directories) · [Dependencies](#dependency-values) |
| [`values.yaml` metadata](#valuesyaml-metadata) | [Descriptions](#descriptions) · [Table rows](#which-values-appear-in-the-table) · [Defaults](#default-values) · [Examples](#example-values) · [Ignore values](#ignoring-values) · [Sections](#sections) · [Extra sections](#extra-sections) |
| [Markdown rendering](#markdown-rendering) | [Template files](#template-files) · [Functions](#template-functions) · [Delimiters](#custom-template-delimiters) · [Columns](#reorder-markdown-columns-and-show-allowed-values) · [HTML tables](#advanced-table-rendering) |
| [Automation](#automation) | [Check for changes](#check-for-changes) · [Strict linting](#strict-linting) · [Pre-commit](#pre-commit-hook) · [GitHub Actions](#check-chart-readmes-in-github-actions) |
| [Template reference](#template-reference) | [Default template](#default-template) · [Built-in templates](#built-in-templates) · [Value fields](#value-fields) |

## Quick start

[Install helm-docs](#installation), then open a chart directory containing `Chart.yaml` and `values.yaml`.
Add a comment starting with `# --` directly above a key in `values.yaml`.

```yaml
service:
  # -- Port exposed by the service
  port: 8080
```

Preview the README in your terminal. The `-g .` option selects only the current chart.

```bash
helm-docs --dry-run -g .
```

The **Values** table shows the full key path, the inferred type, the default, and your comment.

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| service.port | int | `8080` | Port exposed by the service |

By default, helm-docs overwrites `README.md` in every chart it can read, including nested charts.
Move any hand-written sections to [`README.md.gotmpl`](#markdown-rendering) before you generate the files.
To write the current chart's README, omit `--dry-run`.

```bash
helm-docs -g .
```

## Installation

### Package managers

| Package manager | Command |
| --- | --- |
| [Homebrew](https://brew.sh/) | `brew install helm-docs` |
| [Scoop](https://scoop.sh) | `scoop install helm-docs` |
| [mise](https://mise.jdx.dev) | `mise use -g helm-docs@latest` |

To migrate from `norwoodj/tap`, replace the old formula with the one in `homebrew-core`.

```bash
brew uninstall helm-docs
brew untap norwoodj/tap
brew install helm-docs
```

The `homebrew-core` formula does not provide a Linux ARMv6 bottle. On that platform, install from the
[GitHub release archives](https://github.com/norwoodj/helm-docs/releases/latest) (`.tar.gz`, `.deb`, `.rpm`)
or the Docker image (`linux/arm/v6`).

### Helm 4 plugin

**Unreleased** · To install the Helm 4 plugin, choose a release with a signed `chart-docs-<version>.tgz` plugin archive.
Set `VERSION` to the release number without the leading `v`. Verify the public key's build provenance before installation.

```bash
gh release download "v${VERSION}" -R norwoodj/helm-docs -p chart-docs.asc --clobber
gh attestation verify chart-docs.asc --repo norwoodj/helm-docs
helm plugin install "https://github.com/norwoodj/helm-docs/releases/download/v${VERSION}/chart-docs-${VERSION}.tgz" --keyring chart-docs.asc
helm chart-docs --chart-search-root charts
```

The install hook checks the downloaded archive's SHA-256 digest against the manifest in the signed plugin archive.
If the digest matches, the hook extracts the binary.
To upgrade, run `helm plugin uninstall chart-docs` and install the new archive. Only Git installations support `helm plugin update chart-docs`.

### From source

With Go 1.27 or later, use `go install` to install the latest tagged release.

```bash
go install github.com/norwoodj/helm-docs/cmd/helm-docs@latest
```

For unreleased features, check out `master` and build the binary from the repository root.

```bash
go build ./cmd/helm-docs
```

Run `./helm-docs` from the repository root to use the local build.

### Debian packages and release verification

Download the `.deb` package for your architecture from [GitHub Releases](https://github.com/norwoodj/helm-docs/releases).
The project has no official APT repository. The example below uses Debian amd64.
The same verification steps apply to the `.tar.gz` and `.rpm` files listed in `checksums.txt`.

```bash
file=helm-docs_1.16.1_Linux_x86_64.deb
gh release download v1.16.1 -R norwoodj/helm-docs -p "$file" -p checksums.txt -p checksums.txt.sig
```

`checksums.txt.sig` is a detached OpenPGP signature over the SHA-256 manifest `checksums.txt`.
To verify the signature, fetch the `v1.16.1` public key from John Norwood's GitHub account.

```bash
gh api users/norwoodj/gpg_keys --jq '.[] | select(.key_id == "7A86FD2D954253E2") | .raw_key' |
  gpg --dearmor > release.gpg
gpg --show-keys --fingerprint release.gpg
```

The repository's `.github/signature.asc` contains an older key. Check that the only primary key in `release.gpg` matches the
[release key fingerprint](https://github.com/norwoodj/helm-docs/commit/40f1dcf583f48aeed079a39fcd84570e251c01c3)
`57D1 20E2 6D60 F11E 5BFB 0B90 7A86 FD2D 9542 53E2`. If you trust that key, verify the manifest with `gpgv`.

```bash
gpgv --keyring ./release.gpg checksums.txt.sig checksums.txt
```

You can also verify the manifest through GitHub's build attestation for the release tag.

```bash
gh attestation verify checksums.txt -R norwoodj/helm-docs --source-ref refs/tags/v1.16.1 \
  --signer-workflow norwoodj/helm-docs/.github/workflows/release.yml
```

After either check succeeds, compare the package with the verified manifest.
The command installs the package only if both the filename and SHA-256 digest match.

```bash
sha256sum "$file" | grep -Fx -f - checksums.txt &&
  sudo apt install "./$file"
```

## Usage

### Running the binary directly

Run `helm-docs` to generate READMEs for charts in the current directory and its subdirectories.
Automatic discovery skips charts that lack the default `values.yaml` file, such as library charts or CRD-only subcharts.

helm-docs reads chart metadata from `Chart.yaml` and infers types and defaults from `values.yaml`.
For dependencies, it reads `Chart.yaml` for v2 charts and `requirements.yaml` for v1 charts.

| Flag | Purpose |
| --- | --- |
| `-c`, `--chart-search-root` | Search for charts under a specific directory. |
| `-g`, `--chart-to-generate` | Generate documentation for the listed chart paths only. Separate paths with commas. |
| `-f`, `--values-file` | Read a different values file in each chart. |
| `-o`, `--output-file` | Write to a different filename in each chart. |
| `-d`, `--dry-run` | Print the Markdown to stdout without writing files. |

Include the search root in each `-g` path. For example, to generate only `charts/myapp/README.md`, run the following command.

```bash
helm-docs -c charts -g charts/myapp
```

For relative paths, omit the leading `./` and trailing slash. For an absolute search root, use absolute chart paths.

Run `helm-docs --help` for the full list of flags. To set a configuration flag through the environment,
use its uppercase name with the `HELM_DOCS_` prefix and replace hyphens with underscores.
For example, `HELM_DOCS_CHART_SEARCH_ROOT=charts` sets `--chart-search-root` to `charts`.

### Chart version

**Unreleased** · If CI overrides the chart version with `helm package --version`, pass the same version to `helm-docs --chart-version`.
This updates the version badge and `.Version` in custom templates without editing `Chart.yaml`.
Specify a valid semantic version. Automatic discovery skips charts without the default `values.yaml`. If discovery still finds multiple charts, use `-g` to select one.

```bash
helm-docs -g charts/myapp --chart-version 0.5.3
```

### Using Docker

Mount your chart directory at `/helm-docs` using either the Docker Hub or the GitHub Container Registry image.

```bash
docker run --rm --volume "$(pwd):/helm-docs" -u $(id -u) jnorwood/helm-docs:latest
```

```bash
docker run --rm --volume "$(pwd):/helm-docs" -u $(id -u) ghcr.io/norwoodj/helm-docs:latest
```

### Ignoring chart directories

List paths in `.helmdocsignore` using `.gitignore`-style syntax. Add a directory to skip its entire subtree,
or add a chart's `Chart.yaml` path to skip that chart.

By default, helm-docs reads `.helmdocsignore` from the Git repository root, or from the current directory outside Git.
Relative `-i` (`--ignore-file`) paths start from that root. Absolute paths also work.

**Unreleased** · helm-docs resolves rules relative to the directory containing the ignore file.
An ignore file in a subdirectory applies only to that subtree. For example, with `helm-docs -c app -i app/.helmdocsignore`, the rule
`charts/app-portal` skips `app/charts/app-portal`.

<a id="generating-doc-with-dependency-values"></a>

### Dependency values

Use `-u` (`--document-dependency-values`) to include dependency values in the parent chart's **Values** table.
Keys use the dependency alias or chart name as a prefix, except for `global` values.

By default, helm-docs resolves local `file://` and `charts/` dependencies from discovered chart directories.

**Unreleased** · For OCI, HTTP, and HTTPS repositories, helm-docs also looks for a local copy of the dependency.
The chart must be a `charts/<name>/` directory or a `charts/<name>-<version>.tgz` archive directly under the declaring chart.
Exactly one local chart must match the declared name and version constraint. The default constraint is `*`.
If helm-docs cannot resolve a dependency, it logs a warning and skips the dependency without downloading it.
Archives use their packaged `values.yaml`. Use `-f` to select the values file for charts on disk.

To include dependency values in just the parent README, choose a search root that contains all the charts.
Select the parent with `-g` and enable `-u`.

```bash
helm-docs -c charts -g charts/myapp -u
```

See [example-charts/umbrella/Chart.yaml](./example-charts/umbrella/Chart.yaml) and [README.md](./example-charts/umbrella/README.md) for local vendored OCI and HTTP(S) dependencies and the Requirements `Condition` column.

## `values.yaml` metadata

### Descriptions

Place `# --` directly above the key you want to document.
Continue the description on following lines with `#`.
helm-docs joins continuation lines with a space and reads the default from `values.yaml`.

```yaml
controller:
  publishService:
    # -- Expose the ingress controller publicly
    enabled: false

  # -- Number of ingress controller replicas.
  # Use at least two for high availability.
  replicas: 2
```

Full-path comments work anywhere in the file. The example below produces the same descriptions.

```yaml
controller:
  publishService:
    # controller.publishService.enabled -- Expose the ingress controller publicly
    enabled: false

  # controller.replicas -- Number of ingress controller replicas.
  # Use at least two for high availability.
  replicas: 2
```

Add `# @raw` after `# --` to preserve newlines and Markdown formatting instead of joining continuation lines with spaces.

**Unreleased** · helm-docs skips standalone `# @schema` lines in both comment styles and continues the
description on the next line. Inline mentions of `@schema` and `# @schema` lines inside `@raw` or `@extra` blocks stay literal.

**Unreleased** · Outside `# @raw` blocks, helm-docs skips continuation lines starting with `##` (ignoring leading whitespace) and continues the description on subsequent `#` lines.
Use `##` for internal notes that belong only in `values.yaml`.
To output a literal `##` (such as a Markdown heading), write `# ## Heading`.
Use `# @raw` for literal multi-line content. Inside `@raw` blocks, helm-docs keeps `##` lines and strips one leading `#` and optional space per line, so `## text` renders as `# text`.

```yaml
# -- Notification context for alerts.
## Internal note kept in values.yaml only.
# Applies to all alert channels.
# ## Examples
notification: {}
```

See [example-charts/nginx-ingress-but-auto-comments/values.yaml](./example-charts/nginx-ingress-but-auto-comments/values.yaml) and [example-charts/value-annotations/values.yaml](./example-charts/value-annotations/values.yaml).

<a id="spaces-and-dots-in-keys"></a>

#### Spaces, dots, and pipes in keys

In full-path comments, quote each key segment that contains a space or a dot.

```yaml
service:
  annotations:
    # service.annotations."external-dns.alpha.kubernetes.io/hostname" -- Public hostname for the service
    external-dns.alpha.kubernetes.io/hostname: app.example.com

configMap:
  # configMap."display name" -- Name shown in the dashboard
  display name: Payments
```

**Unreleased** · Built-in Markdown tables escape `|` in keys, types, defaults, descriptions, and examples so pipe characters do not split table cells. See [example-charts/special-characters/values.yaml](./example-charts/special-characters/values.yaml).

### Which values appear in the table

By default, helm-docs lists leaf nodes (scalars, empty lists, and empty maps) even without description comments.
Pass `--ignore-non-descriptions` to omit parent chart values that have no description.

Adding a description to a non-empty list or map gives that key a row and stops automatic listing of its children.
Only explicitly documented children then get their own rows.

Here, `livenessProbe` and `path` each have a row. The `port` value appears only in the default for `livenessProbe`.

```yaml
controller:
  # -- Liveness probe for the ingress controller
  livenessProbe:
    httpGet:
      # -- Health check endpoint
      path: /healthz
      port: http
```

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| controller.livenessProbe | object | `{"httpGet":{"path":"/healthz","port":"http"}}` | Liveness probe for the ingress controller |
| controller.livenessProbe.httpGet.path | string | `"/healthz"` | Health check endpoint |

Remove the comment above `livenessProbe` to list both `path` and `port`.

```yaml
controller:
  livenessProbe:
    httpGet:
      # -- Health check endpoint
      path: /healthz
      port: http
```

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| controller.livenessProbe.httpGet.path | string | `"/healthz"` | Health check endpoint |
| controller.livenessProbe.httpGet.port | string | `"http"` | |

**Unreleased** · helm-docs resolves YAML merge keys (`<<`) using Helm precedence: local keys override merged keys, and earlier anchors win in a merge list. See [example-charts/yaml-merge-keys/values.yaml](./example-charts/yaml-merge-keys/values.yaml).

**Unreleased** · Charts with an empty `values.yaml` document (including comments or an explicit `...` end marker) generate a README without a Values section. See [example-charts/empty-values-comments/values.yaml](./example-charts/empty-values-comments/values.yaml).

### Nil values

By default, YAML null and empty values render as `` `nil` `` in Markdown tables with type `string`.

**Unreleased** · Pass `--null-default null` (or set `HELM_DOCS_NULL_DEFAULT=null`) to display generated YAML null and empty defaults as `` `null` `` instead of `` `nil` `` in Markdown tables. Explicit `@default` overrides stay unchanged.

To specify an explicit type in either comment style, put `(type)` at the start of the description.

```yaml
controller:
  # -- (int) Number of ingress controller replicas
  replicas:

  # controller.image -- (string) Container image to deploy
  image:
```

**Unreleased** · You can also declare an explicit type on any value with a standalone `# @type -- <type>` tag after `# --` or a full-path comment. It sets the **Type** column in Markdown and HTML tables without changing default formatting or putting a `(type)` prefix in the description comment.

```yaml
service:
  # -- Fixed NodePort number.
  # @type -- int
  nodePort: null
```

When multiple type annotations appear on the same key, `# -- (type)` takes precedence over `# @type --`, which takes precedence over `# @notationType --`. See [example-charts/value-annotations/values.yaml](./example-charts/value-annotations/values.yaml).

<a id="default-valuescolumn"></a>

### Default values

If a chart calculates a default at install time, describe the result with `# @default -- <value>`.
Place the tag after the description to override the default shown in the table.

```yaml
service:
  # -- Annotations to add to the service
  # @default -- The chart adds internal annotations automatically.
  annotations: {}
```

**Unreleased** · Use `# @default --` with no value to leave the default empty, such as on a documented object whose fields have their own rows.

```yaml
# -- Resource requests and limits
# @default --
resources:
  # -- Resource limits
  limits: {}
```

**Unreleased** · Pass `--omit-parent-defaults` (or set `HELM_DOCS_OMIT_PARENT_DEFAULTS=true`)
to omit generated defaults on documented maps and lists when each direct child has its own visible row.
Explicit `@default` overrides and `@notationType` values stay unchanged.

See [example-charts/custom-template/values.yaml](./example-charts/custom-template/values.yaml) and [example-charts/value-annotations/values.yaml](./example-charts/value-annotations/values.yaml).

### Example values

**Unreleased** · Add `# @example -- <text>` after a value description to show a sample value or accepted options.
Keep each example on one line. Markdown and HTML tables leave the **Example** cell empty for values without an example.
Unsectioned tables show the **Example** column when the chart-level `.HasExampleColumn` is `true`.
Sectioned tables check `.HasExampleColumn` per section, including **Other Values**, and show the column only in sections that have at least one example.

```yaml
logging:
  # -- Labels to attach to each log entry
  # @example -- `{"team": "payments"}`
  labels: {}
  # -- Log output format
  # @example -- json | text
  format: json
```

See [example-charts/value-annotations/values.yaml](./example-charts/value-annotations/values.yaml).

### Ignoring values

To hide a key and its children, put `# @ignore` or `# @ignored` directly above the key.

```yaml
# @ignored
service:
  port: 8080
```

**Unreleased** · Pass `--include-ignored-values` (or set `HELM_DOCS_INCLUDE_IGNORED_VALUES=true`)
to include ignored values. Use `-o` to write a separate internal README.

```bash
helm-docs
helm-docs --include-ignored-values -o README.internal.md
```

Strict mode checks included values as usual when `--include-ignored-values` is set.

### Sections

Add `# @section -- <name>` after a description to group values in a table under `### <name>`.

```yaml
# -- Ingress class name
# @section -- Networking
ingressClass: nginx
```

**Unreleased** · With `--inherit-sections`, children and list items inherit the nearest parent section unless they specify their own `@section`.
To group children without adding a parent row, place `# @section -- Networking` alone above the map or list.
Under strict mode (`-x --inherit-sections`), section-only non-empty maps and lists of non-empty maps satisfy strict mode without emitting a parent row, while every child key is still checked.

Once any value declares a section, unsectioned values appear under `### Other Values` after all named sections.

By default, `-s alphanum` (`--sort-values-order`) sorts values alphanumerically.
The default `-r file` (`--sort-sections-order`) orders sections by their first appearance in the sorted values.
Pass `-s file -r file` to keep file order for both, or pass `-r alphanum` to sort section names alphabetically.
With `-u`, global and dependency values stay in separate groups.

See [example-charts/sections/values.yaml](./example-charts/sections/values.yaml).

### Extra sections

Use `# @extra -- <title>` to add a `### <title>` Markdown section after the values table.
The section collects comment lines up to the next `@extra` or the first non-comment line.
Put `@extra` last because it ends the value description.
You can link to the heading from the value description.

```yaml
# -- Storage class to use. See [Storage](#storage) for details.
# @default -- the cluster default
# @extra -- Storage
# Set `storageClass` to the name of a StorageClass in your cluster.
storageClass: ""
```

helm-docs recognizes `@extra` only in YAML comments. Inside a `|` or `>` block scalar, `@extra` stays literal.
Duplicate section titles cause an error for that chart.
Two or more trailing spaces in the body are kept as Markdown hard line breaks.

See [example-charts/extra-sections/README.md](./example-charts/extra-sections/README.md).

## Markdown rendering

To customize a chart's README, add a `README.md.gotmpl` file next to `Chart.yaml`.
Use [Go templates](https://pkg.go.dev/text/template) to combine hand-written Markdown with
[built-in templates](#built-in-templates).
The template below renders only the chart heading and the values table.

```gotemplate
{{ template "chart.header" . }}

{{ template "chart.valuesSectionMd" . }}
```

### Template files

Repeat `-t` (`--template-files`) to load files in order.
The [pre-commit configuration](./.pre-commit-config.yaml) in this repository combines a [shared template](./example-charts/_templates.gotmpl)
with each chart's `README.md.gotmpl`.

```bash
helm-docs -c example-charts -t ./_templates.gotmpl -t README.md.gotmpl -u
```

| Path passed to `-t` | Where helm-docs looks |
| --- | --- |
| A bare filename such as `README.md.gotmpl` (default) | Each chart directory |
| A path starting with `./` or `../` | Relative to the chart search root (`-c`) |
| Other paths, such as `templates/base.gotmpl` or `/opt/base.gotmpl` | Relative to the working directory, or at the absolute path |

#### Missing templates

By default, if any requested file is missing, helm-docs appends the [default template](#default-template) after the available templates.

**Unreleased** · Two flags control how helm-docs handles missing files.

| Flag | If a file is missing |
| --- | --- |
| `--skip-missing-templates` | Render the available files. Use the default template only if all files are missing. |
| `--require-template-files` | Skip the affected chart, process the other charts, and exit nonzero. This flag takes precedence. |

Without `-t`, `--require-template-files` requires `README.md.gotmpl` in each chart.

To share a README across charts, put `{{ block "readme" . }}Shared README{{ end }}` in `shared.gotmpl` at the search root.
For each chart that needs an override, put `{{ define "readme" }}Custom README{{ end }}` in its `README.md.gotmpl` (overriding a `block` in an earlier `-t` file is **Unreleased**).
Run the command from the search root.

```bash
helm-docs --skip-missing-templates -t ./shared.gotmpl -t README.md.gotmpl
```

See [example-charts/custom-template-features/README.md.gotmpl](./example-charts/custom-template-features/README.md.gotmpl) for a chart that combines `block` overrides, `.Annotations`, `include`, `.MultilineDefault`, and `toHTML`.

### Chart annotations

**Unreleased** · Custom templates can read the `annotations` map in `Chart.yaml` as `.Annotations`.
Use `{{ index .Annotations "chart.kubee/status" }}` for keys containing dots or slashes.
If the key or the map is missing, `index` returns an empty string.
See [example-charts/custom-template-features/README.md.gotmpl](./example-charts/custom-template-features/README.md.gotmpl).

### Template functions

Templates have access to [Sprig functions](https://github.com/Masterminds/sprig), `toYaml`, `fromYaml`, `toHTML`, `highlight`,
and `include`.
Use `escapeMarkdownTableCell` (**Unreleased**) to escape pipes in custom Markdown table cells.

`include` renders a named template as a string. Assign the result to a variable or pipe it to a function such as `semver`.

```gotemplate
{{ $version := include "chart.version" . | semver -}}
Major version: {{ $version.Major }}
```

`include` can render built-in templates and named templates loaded via `--template-files`, including compatible definitions
from a chart's `templates/_helpers.tpl`.
Because `templates/_helpers.tpl` is not a bare filename, helm-docs resolves it relative to the working directory.
When the path starts with `./`, helm-docs resolves it relative to `-c`.
Pass a chart-specific path such as `-t charts/myapp/templates/_helpers.tpl`, or run the command from that chart directory.

### Custom template delimiters

**Unreleased** · To keep Helm expressions such as `{{ .Values.image }}` literal, use `[[` and `]]` for helm-docs actions.

```bash
helm-docs --template-left-delimiter='[[' --template-right-delimiter=']]'
```

In this `README.md.gotmpl`, helm-docs renders the heading and preserves the Helm expression.

```markdown
[[ template "chart.header" . ]]
The image comes from `{{ .Values.image }}`.
```

Set both flags together using distinct, non-blank strings. The delimiters apply to every file loaded via `--template-files`.
Built-in templates and the default README template always use `{{` and `}}`.

### Multi-line defaults in Markdown tables

**Unreleased** · For Markdown renderers that allow inline HTML, override `chart.valueDefaultColumnRenderMd` with `.MultilineDefault`.
The method uses `<pre>` and `<br/>` to display non-empty objects, lists, and multi-line `@notationType` values in one cell.

```gotemplate
{{ define "chart.valueDefaultColumnRenderMd" }}{{ .MultilineDefault }}{{ end }}
{{ template "chart.valuesSectionMd" . }}
```

See [example-charts/custom-template-features/README.md.gotmpl](./example-charts/custom-template-features/README.md.gotmpl).

### Reorder Markdown columns and show allowed values

**Unreleased** · This `README.md.gotmpl` puts **Description** before **Default** and combines all sections into one table.
Use `# @example -- json | text` after a description to populate the **Allowed Values** column.
In the combined table, the column appears only if at least one displayed value has an `@example`.

```gotemplate
{{ define "chart.valuesTableMd" -}}
| Key | Type | Description | Default |{{ if .HasExampleColumn }} Allowed Values |{{ end }}
|-----|------|-------------|---------|{{ if .HasExampleColumn }}----------------|{{ end }}
{{- range .Values }}
| {{ include "chart.valueKeyColumnRenderMd" . | escapeMarkdownTableCell }} |
{{- " " }}{{ include "chart.valueTypeColumnRenderMd" . | escapeMarkdownTableCell }} |
{{- " " }}{{ include "chart.valueDescriptionColumnRenderMd" . | escapeMarkdownTableCell }} |
{{- " " }}{{ include "chart.valueDefaultColumnRenderMd" . | escapeMarkdownTableCell }} |
{{- if $.HasExampleColumn }} {{ template "chart.valueExampleColumnRenderMd" . }} |{{ end }}
{{- end }}
{{- end -}}
{{ template "chart.valuesSectionMd" . }}
```

### Advanced table rendering

Use `chart.valuesSectionHtml` for links, collapsible `<details>` descriptions, or multi-line code blocks in table cells.
Override `chart.valuesTableHtml` to change the table layout.
Redefine a single column's [built-in template](#built-in-templates) with the [value fields](#value-fields).

#### Render Markdown in HTML cells

Use `toHTML` to render Markdown descriptions inside HTML table cells.

```gotemplate
{{ define "chart.valueDescriptionColumnRenderHtml" -}}
{{ default .AutoDescription .Description | toHTML }}
{{- end }}

{{ template "chart.valuesSectionHtml" . }}
```

#### Highlight default values

`highlight` takes a lexer, a formatter, a style, and the text to highlight. The template below uses YAML as the default lexer.

```gotemplate
{{ define "chart.valueDefaultColumnRenderHtml" -}}
{{- $default := default .AutoDefault .Default -}}
{{- if .IsDefaultGenerated -}}
  {{- $default = trimAll "`" $default -}}
{{- end -}}
{{ $default | highlight (default "yaml" .NotationType) "html" "github" }}
{{- end }}

{{ template "chart.valuesSectionHtml" . }}
```

The template strips the backticks that helm-docs adds to generated defaults.
It preserves `@default` overrides and raw values marked with `@notationType`.

The `html` formatter emits an HTML fragment with inline styles.
The `html-styleless` formatter emits CSS classes without a stylesheet.
Other formatters, lexers, and styles from [Chroma](https://github.com/alecthomas/chroma) also work.
Unknown formatters and styles return an error.
An unknown lexer falls back to content detection.
An empty style uses the default style.
See [example-charts/highlighted-values/README.md](./example-charts/highlighted-values/README.md).

## Automation

### Check for changes

**Unreleased** · Run `helm-docs --check` to compare generated documentation with `README.md` or the file set by `-o`.
The command lists missing or outdated files without writing to disk. For `v1.16.1`, use the [GitHub Actions workflow](#check-chart-readmes-in-github-actions).

Run `helm-docs --check --diff` to print a unified diff for each missing or outdated file to stdout, sorted by output path.
Paths in the diff are relative to the chart search root (`-c`). Diagnostics, including the list of affected files, go to stderr.
You can save the patch with `helm-docs --check --diff -c charts > docs.patch`.

`--diff` requires `--check`. Both check modes use the same exit codes.
If a chart fails, helm-docs still prints diffs for successfully compared files and exits with `1`.
If a write to stdout returns an error, helm-docs stops writing diffs and exits with `1`.

| Exit code | Result |
| --- | --- |
| `0` | All selected files match. |
| `2` | At least one file is missing or outdated. |
| `1` | An error occurred, such as a missing `-g` target or a validation failure. Errors take precedence over differences. |

Automatic discovery skips charts without the default `values.yaml`. Selecting such a chart with `-g` or specifying a missing file with `-f` returns an error. Values file paths that resolve to the default `values.yaml`, such as `-f ./values.yaml`, count as the default. Do not combine `--check` with `--dry-run`.

As with [normal generation](#running-the-binary-directly), include the search root in the `-g` path.

```bash
helm-docs --check -c charts -g charts/myapp
```

### Strict linting

Enable strict mode with `-x` (`--documentation-strict-mode`) to check descriptions for each YAML mapping key,
including parent keys and keys in list items.

In `v1.16.1`, strict mode recognizes only full-path comments such as `# path.to.key -- Description`.
Missing descriptions cause warnings and the command still exits `0`.

**Unreleased** · Strict mode also accepts `# -- Description` directly above a key.
If any selected chart has undocumented keys, helm-docs skips that chart, writes READMEs for valid charts, and exits nonzero.

Use `-g` to limit validation to specific charts. Add `-d` to preview errors without writing files,
as in this check of [example-charts/helm-3](./example-charts/helm-3).

```bash
helm-docs -x -d -c example-charts/helm-3
```

Use `-z` (`--documentation-strict-ignore-absent-regex`) to exempt paths that match a regular expression.
Use `-y` (`--documentation-strict-ignore-absent`) for exact paths. Repeat either flag for multiple exclusions.

```bash
helm-docs -x -d -c example-charts/helm-3 -z '^controller\.(image|service)(\.|$)'
helm-docs -x -d -c example-charts/helm-3 -y controller.name -y controller.service
```

By default, `-y` exempts `service.type`, `image.repository`, and `image.tag`.
The default patterns for `-z` are `.*service\.type`, `.*image\.repository`, and `.*image\.tag`.

An exact `-y` match exempts only that key. Its children still need descriptions.
Strict mode uses dots as path separators, so `-y a.b` matches both a nested key and a top-level key named `a.b`.

**Unreleased** · With `helm-docs -x --inherit-sections`, a section-only `# @section -- <Name>` comment (without `# --`) on a non-empty map or a list of non-empty maps satisfies strict mode for that container without emitting a parent row, while every child key is still checked.
Scalar lists, nested lists, empty `{}` or `[]`, and scalar values still require descriptions.

**Unreleased** · Use `helm-docs -x --strict-skip-children` to let a description on a map, list, or list item cover all keys beneath it across the chart.
For example, this description covers the database subchart's overrides, including `database.storage.size`.

```yaml
# -- Overrides for the database subchart
database:
  storage:
    size: 10Gi
```

The description must contain text. Empty comments, type declarations alone, and `-y` or `-z` exemptions on the parent
still leave its children subject to checks.
To give a child its own row in the Values table, add a `# -- Description` comment directly above the child key.

**Unreleased** · To skip strict checks beneath a single documented map, list, or list item without enabling `--strict-skip-children` chart-wide, add `# @strict-skip-children` to its comment block.

```yaml
# -- Container liveness probe.
# @strict-skip-children
livenessProbe:
  httpGet:
    path: /healthz
    port: http
```

The annotated parent still needs a non-empty description, and other documented parents in the chart keep full strict checks under `-x`.
See [example-charts/value-annotations/values.yaml](./example-charts/value-annotations/values.yaml).

For legacy named comments in strict mode, use `hosts[0]` for list items and dot-separated paths such as `hosts.[0].tls` for map keys. Use inline `# --` comments for paths through empty keys or keys containing dots or brackets.

### Pre-commit hook

To regenerate chart READMEs on commit, [install pre-commit](https://pre-commit.com/#install).
Add the hook to `.pre-commit-config.yaml` in your repository root.

```yaml
repos:
  - repo: https://github.com/norwoodj/helm-docs
    rev: v1.16.1
    hooks:
      - id: helm-docs
        args: ["--chart-search-root=charts"]
```

Choose a hook ID based on how you run helm-docs. Omit `--chart-search-root=charts` to search the entire repository.

| Hook ID | What runs |
| --- | --- |
| <a id="helm-docs--uses-helm-docs-binary-located-in-your-path"></a>`helm-docs` | The `helm-docs` binary on your `PATH` |
| <a id="helm-docs-built-uses-helm-docs-built-from-code-in-git"></a>`helm-docs-built` | A binary built from source at `rev` using Go |
| <a id="helm-docs-container-uses-the-container-image-from-docker-hub"></a>`helm-docs-container` | The `jnorwood/helm-docs` image from Docker Hub |
| <a id="helm-docs-container-github-uses-the-container-image-of-helm-docs-from-ghcr"></a>`helm-docs-container-github` | The `ghcr.io/norwoodj/helm-docs` image from GHCR |

From the repository root, install the hook and its dependencies.

```bash
pre-commit install
pre-commit install-hooks
```

At `rev: v1.16.1`, all four hooks run when `Chart.yaml`, `requirements.yaml`, `values.yaml`, or `README.md.gotmpl` changes.
Both container hooks use `:latest`. To pin the image, set `entry` under the hook ID to
`jnorwood/helm-docs:v1.16.1` or `ghcr.io/norwoodj/helm-docs:v1.16.1`.

**Unreleased** · Hooks also run when `values-<env>.yaml` changes. Releases after `v1.16.1` pin each container image to the release tag in `rev`.

The file that triggers the hook and the file helm-docs reads can differ. By default, helm-docs reads `values.yaml`.
To document `values-prod.yaml`, append `"-f", "values-prod.yaml"` to `args`.
With `rev: v1.16.1`, also update the hook's `files` pattern to match `values-prod.yaml`.

### Check chart READMEs in GitHub Actions

Save this workflow as `.github/workflows/helm-docs.yml` to regenerate documentation under `charts/` on each pull request.
The diff catches missing and outdated READMEs. Because `v1.16.1` can skip a chart with a warning and exit `0`,
the workflow also fails on warnings.

```yaml
name: Check chart READMEs
on: pull_request
permissions:
  contents: read
jobs:
  helm-docs:
    runs-on: ubuntu-24.04
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
        with:
          persist-credentials: false
      - name: Check READMEs
        working-directory: charts
        shell: bash
        run: |
          docker run --quiet --rm -u "$(id -u):$(id -g)" -v "$PWD:/helm-docs" \
            ghcr.io/norwoodj/helm-docs:v1.16.1 --log-level warn 2>&1 | tee "$RUNNER_TEMP/helm-docs.log"
          find . -type f -name README.md -exec git add --intent-to-add --force -- {} +
          git diff --exit-code -- ':(glob)**/README.md'
          test ! -s "$RUNNER_TEMP/helm-docs.log"
```

## Template reference

### Default template

helm-docs uses the [default template](./pkg/document/template.go) when a chart has no custom template.

```gotemplate
{{ template "chart.header" . }}
{{ template "chart.deprecationWarning" . }}

{{ template "chart.badgesSection" . }}

{{ template "chart.description" . }}

{{ template "chart.homepageLine" . }}

{{ template "chart.maintainersSection" . }}

{{ template "chart.sourcesSection" . }}

{{ template "chart.requirementsSection" . }}

{{ template "chart.valuesSectionMd" . }}

{{ template "chart.extras" . }}

{{- if not .SkipVersionFooter }}
{{ template "helm-docs.versionFooter" . }}
{{- end }}
```

### Built-in templates

#### Chart metadata

| Template | Output |
| --- | --- |
| `chart.header` | Chart name as the main heading |
| `chart.name` | Chart name |
| `chart.deprecationWarning` | Warning when `deprecated` is `true` |
| `chart.description` | Chart description, if set |
| `chart.version`, `chart.versionBadge` | Chart version as text or a badge |
| `chart.type`, `chart.typeBadge` | Chart type as text or a badge |
| `chart.appVersion`, `chart.appVersionBadge` | Application version as text or a badge |
| `chart.badgesSection` | Version, type, and application version badges |
| `chart.homepage`, `chart.homepageLine` | Home URL or a labeled link, if set |

#### README sections

| Template | Output |
| --- | --- |
| `chart.maintainersSection` | `chart.maintainersHeader` and `chart.maintainersTable` when maintainers are listed |
| `chart.sourcesSection` | `chart.sourcesHeader` and `chart.sourcesList` when sources are listed |
| `chart.kubeVersion`, `chart.kubeVersionLine` | Kubernetes version constraint as text or a labeled line |
| `chart.requirementsSection` | `chart.requirementsHeader` with `chart.kubeVersionLine`, `chart.requirementsTable`, or both, when present |
| `chart.valuesSectionMd` | `chart.valuesHeader` and `chart.valuesTableMd` when the chart has values |
| `chart.valuesSectionHtml` | `chart.valuesHeader` and `chart.valuesTableHtml` |
| `chart.extras` | [Extra sections](#extra-sections) ordered by title |
| `helm-docs.version` | Version of helm-docs |
| `helm-docs.versionFooter` | Attribution link. Use `--skip-version-footer` to omit the footer in the default template, or `--skip-footer-version` (**Unreleased**) to omit only the version number. |

**Unreleased** · `.HasConditionColumn` is `true` at the template root when any dependency declares a
`condition`. Inside `range .Dependencies`, `.Condition` holds each dependency's raw condition.

#### Values table cells

Override a template in the column matching your output format. Each template receives a [value row](#value-fields).

| Cell | Markdown | HTML |
| --- | --- | --- |
| Key | `chart.valueKeyColumnRenderMd` | `chart.valueKeyColumnRenderHtml` |
| Type | `chart.valueTypeColumnRenderMd` | `chart.valueTypeColumnRenderHtml` |
| Default | `chart.valueDefaultColumnRenderMd` | `chart.valueDefaultColumnRenderHtml` |
| Description | `chart.valueDescriptionColumnRenderMd` | `chart.valueDescriptionColumnRenderHtml` |
| Example (**Unreleased**) | `chart.valueExampleColumnRenderMd` | `chart.valueExampleColumnRenderHtml` |

The Markdown example cell escapes pipes. The HTML example cell renders escaped text inside `<pre>`.

For a custom HTML cell, see how the [notation type example](./example-charts/custom-value-notation-type/README.md)
uses `# @notationType -- email` to turn an address into a `mailto:` link.

The names `chart.valuesTable`, `chart.valuesSection`, and `chart.valueDefaultColumnRender` are deprecated.
Use `chart.valuesTableMd`, `chart.valuesSectionMd`, and `chart.valueDefaultColumnRenderHtml` instead.

### Value fields

Inside `{{ range .Values }}`, the [table templates](./pkg/document/template.go) receive one [`valueRow`](./pkg/document/model.go) at a time.

| Field | Meaning |
| --- | --- |
| `.Key` | Full path of the value in `values.yaml`. |
| `.Type` | Inferred YAML type, or the type specified by `# -- (mytype)` or `# @type -- mytype` (**Unreleased**). |
| `.NotationType` | Rendering hint from `# @notationType -- yaml` (in `# --` comments). |
| `.Default`, `.AutoDefault` | Displayed default, including any `@default` override. Use `{{ default .AutoDefault .Default }}` to handle both comment styles. |
| `.Example` | Sample or accepted values from `@example` (**Unreleased**). |
| `.Description`, `.AutoDescription` | Text from a full-path comment or a `# --` comment directly above the key. Use `{{ default .AutoDescription .Description }}` for both. |
| `.Section` | Section name from `@section`. With `--inherit-sections` (**Unreleased**), the section can come from a parent. |
| `.LineNumber` | Line number where the key appears in `values.yaml`. |
| `.IsDefaultGenerated` | `true` for an auto-generated Markdown code span. `false` for `@default` or a raw value with `@notationType`. |
| `.MultilineDefault` | Method that formats a [multi-line default](#multi-line-defaults-in-markdown-tables) in one Markdown cell using inline HTML (**Unreleased**). |
