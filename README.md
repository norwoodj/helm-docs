helm-docs
=========

[![Latest release](https://img.shields.io/github/v/release/norwoodj/helm-docs?logo=github)](https://github.com/norwoodj/helm-docs/releases/latest)
[![Homebrew formula version](https://img.shields.io/homebrew/v/helm-docs?label=Homebrew&logo=homebrew)](https://formulae.brew.sh/formula/helm-docs)
[![Build and tests](https://img.shields.io/github/actions/workflow/status/norwoodj/helm-docs/build.yml?branch=master&event=push&logo=githubactions&logoColor=white)](https://github.com/norwoodj/helm-docs/actions/workflows/build.yml?query=branch%3Amaster+event%3Apush)
[![Go version for upstream master](https://img.shields.io/github/go-mod/go-version/norwoodj/helm-docs/master?label=Go%20%28master%29&logo=go&logoColor=white)](https://github.com/norwoodj/helm-docs/blob/master/go.mod)

helm-docs generates a Markdown README for each Helm chart. It includes chart metadata and a table of values,
their defaults, and descriptions from comments in `values.yaml`.

[Installation](#installation) · [Usage](#usage) · [Templates](#markdown-rendering) · [Documenting values](#valuesyaml-metadata) · [Examples](./example-charts)

The markdown generation is entirely [gotemplate](https://golang.org/pkg/text/template) driven. The tool parses metadata
from charts and generates a number of sub-templates that can be referenced in a template file (by default `README.md.gotmpl`).
If no template file is provided, the tool has a default internal template that will generate a reasonably formatted README.

The most useful aspect of this tool is the auto-detection of field descriptions from comments:
```yaml
config:
  databasesToCreate:
    # -- default database for storage of database metadata
    - postgres

    # -- database for the [hashbash](https://github.com/norwoodj/hashbash-backend-go) project
    - hashbash

  usersToCreate:
    # -- admin user
    - {name: root, admin: true}

    # -- user with access to the database with the same name
    - {name: hashbash, readwriteDatabases: [hashbash]}

statefulset:
  image:
    # -- Image to use for deploying, must support an entrypoint which creates users/databases from appropriate config files
    repository: jnorwood/postgresql
    tag: "11"

  # -- Additional volumes to be mounted into the database container
  extraVolumes:
    - name: data
      emptyDir: {}
```

Resulting in a resulting README section like so:

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| config.databasesToCreate[0] | string | `"postgresql"` | default database for storage of database metadata |
| config.databasesToCreate[1] | string | `"hashbash"` | database for the [hashbash](https://github.com/norwoodj/hashbash-backend-go) project |
| config.usersToCreate[0] | object | `{"admin":true,"name":"root"}` | admin user |
| config.usersToCreate[1] | object | `{"name":"hashbash","readwriteDatabases":["hashbash"]}` | user with access to the database with the same name |
| statefulset.extraVolumes | list | `[{"emptyDir":{},"name":"data"}]` | Additional volumes to be mounted into the database container |
| statefulset.image.repository | string | `"jnorwood/postgresql:11"` | Image to use for deploying, must support an entrypoint which creates users/databases from appropriate config files |
| statefulset.image.tag | string | `"18.0831"` |  |

You'll notice that some complex fields (lists and objects) are documented while others aren't, and that some simple fields
like `statefulset.image.tag` are documented even without a description comment. The rules for what is and isn't documented in
the final table will be described in detail later in this document.

## Installation
helm-docs can be installed using [Homebrew](https://brew.sh/):

```bash
brew install helm-docs
```

or [scoop](https://scoop.sh):

```bash
scoop install helm-docs
```

or [mise](https://mise.jdx.dev):

```bash
mise use -g helm-docs@latest
```

This will download and install the [latest release](https://github.com/norwoodj/helm-docs/releases/latest)
of the tool.

If you previously installed helm-docs from the `norwoodj/tap` tap, switch to the official formula:

```bash
brew uninstall helm-docs
brew untap norwoodj/tap
brew install helm-docs
```

The `homebrew-core` formula does not provide a Linux ARMv6 bottle. On that platform, install
from the [GitHub release archives](https://github.com/norwoodj/helm-docs/releases/latest)
(`.tar.gz`, `.deb`, `.rpm`) or the Docker image (`linux/arm/v6`).

For Helm 4, choose a release that includes `chart-docs-<version>.tgz`. Set `VERSION` to its
version without the leading `v`. Verify the public key's build provenance before installation.

```bash
gh release download "v${VERSION}" -R norwoodj/helm-docs -p chart-docs.asc --clobber
gh attestation verify chart-docs.asc --repo norwoodj/helm-docs
helm plugin install "https://github.com/norwoodj/helm-docs/releases/download/v${VERSION}/chart-docs-${VERSION}.tgz" --keyring chart-docs.asc
helm chart-docs --chart-search-root charts
```

The install hook downloads the matching binary and checks its SHA-256 digest against the manifest
in the signed plugin archive. To upgrade, run `helm plugin uninstall chart-docs` and install the
new archive. Only Git installations support `helm plugin update chart-docs`.

To build from source in this repository:

```bash
cd cmd/helm-docs
go build
```

Or install from source:

```bash
go install github.com/norwoodj/helm-docs/cmd/helm-docs@latest
```

### Debian packages and release verification

Download the `.deb` for your architecture from [GitHub Releases](https://github.com/norwoodj/helm-docs/releases).
The project lists no official APT repository. The example below uses Debian amd64.
The same verification steps work for the `.tar.gz` and `.rpm` files listed in `checksums.txt`.

```bash
file=helm-docs_1.16.1_Linux_x86_64.deb
gh release download v1.16.1 -R norwoodj/helm-docs -p "$file" -p checksums.txt -p checksums.txt.sig
```

`checksums.txt.sig` is a detached OpenPGP signature over the SHA-256 manifest `checksums.txt`. To verify it,
get the v1.16.1 public key from John Norwood's GitHub account.

```bash
gh api users/norwoodj/gpg_keys --jq '.[] | select(.key_id == "7A86FD2D954253E2") | .raw_key' |
  gpg --dearmor > release.gpg
gpg --show-keys --fingerprint release.gpg
```

The repository's `.github/signature.asc` contains an older key. Check that the only primary key
in `release.gpg` matches the
[release key fingerprint](https://github.com/norwoodj/helm-docs/commit/40f1dcf583f48aeed079a39fcd84570e251c01c3)
`57D1 20E2 6D60 F11E 5BFB 0B90 7A86 FD2D 9542 53E2`. Run `gpgv` only if you trust that key.

```bash
gpgv --keyring ./release.gpg checksums.txt.sig checksums.txt
```

Alternatively, verify the manifest's GitHub build attestation for the release tag.

```bash
gh attestation verify checksums.txt -R norwoodj/helm-docs --source-ref refs/tags/v1.16.1 \
  --signer-workflow norwoodj/helm-docs/.github/workflows/release.yml
```

After either check succeeds, install the Debian package only if its SHA-256 digest and filename match the manifest.

```bash
sha256sum "$file" | grep -Fx -f - checksums.txt &&
  sudo apt install "./$file"
```

## Usage

### Pre-commit hook

If you want to automatically generate `README.md` files with a pre-commit hook, make sure you
[install the pre-commit binary](https://pre-commit.com/#install), and add a [.pre-commit-config.yaml file](./.pre-commit-config.yaml)
to your project. Then run:

```bash
pre-commit install
pre-commit install-hooks
```

Each `helm-docs` hook runs when you commit changes to `requirements.yaml`, `values.yaml`, `values-<env>.yaml`, `Chart.yaml`, or `README.md.gotmpl`.
By default, `helm-docs` reads `values.yaml` even when another file triggers the hook.
To document `values-prod.yaml` in each chart, set `args: ["-f", "values-prod.yaml"]` on the hook.

There are several variants of `pre-commit` hooks to choose from depending on your use case.

#### `helm-docs`  Uses `helm-docs` binary located in your `PATH`

```yaml
---
repos:
  - repo: https://github.com/norwoodj/helm-docs
    rev:  ""
    hooks:
      - id: helm-docs
        args:
          # Make the tool search for charts only under the `charts` directory
          - --chart-search-root=charts

```


#### `helm-docs-built` Uses `helm-docs` built from code in git

```yaml
---
repos:
  - repo: https://github.com/norwoodj/helm-docs
    rev:  ""
    hooks:
      - id: helm-docs-built
        args:
          # Make the tool search for charts only under the `charts` directory
          - --chart-search-root=charts

```


#### `helm-docs-container` Uses the container image from Docker Hub

For both container hooks, replace `vX.Y.Z` with a release tag after `v1.16.1`.
Each release pins the image to the same tag you specify in `rev`, including the leading `v`.

```yaml
---
repos:
  - repo: https://github.com/norwoodj/helm-docs
    rev: vX.Y.Z
    hooks:
      - id: helm-docs-container
        args:
          # Make the tool search for charts only under the `charts` directory
          - --chart-search-root=charts

```

#### `helm-docs-container-github` Uses the container image of `helm-docs` from GHCR

```yaml
---
repos:
  - repo: https://github.com/norwoodj/helm-docs
    rev: vX.Y.Z
    hooks:
      - id: helm-docs-container-github
        args:
          # Make the tool search for charts only under the `charts` directory
          - --chart-search-root=charts

```

For older hook definitions that use `latest`, override `entry` under the hook ID
with `jnorwood/helm-docs:v1.16.1` or `ghcr.io/norwoodj/helm-docs:v1.16.1` to pin that image version.

### Running the binary directly

To run and generate documentation into READMEs for all helm charts within or recursively contained by a directory:

```bash
helm-docs
# OR
helm-docs --dry-run # prints generated documentation to stdout rather than modifying READMEs
```

The tool searches recursively through subdirectories of the current directory for `Chart.yaml` files and generates documentation
for every chart that it finds.

Use `helm-docs --check` to compare the selected charts' generated documentation with `README.md` (or the file
specified by `-o`) without writing files. It lists missing or outdated paths and exits `2` if any differ, or `0`
if all match. Errors take precedence and return `1`, including missing `-g` targets and failed validation.
Automatic discovery skips library charts that lack `values.yaml`. Selecting such a chart with `-g` or
specifying a missing custom values file with `-f` is an error. Use `--check` and `--dry-run` separately.

Use the same chart paths for `-g` as for normal generation. Include the search root in each path, for example
`helm-docs --check -c charts -g charts/myapp`. With an absolute search root, use absolute chart paths.

If CI sets the chart version with `helm package --version`, pass the same version to `helm-docs --chart-version`.
This updates the version badge and `.Version` in custom templates without editing `Chart.yaml`.
The flag requires exactly one selected chart. Use `-g` to select one when the search finds several.

```bash
helm-docs -g charts/myapp --chart-version 0.5.3
```

### Using docker

You can mount a directory with charts under `/helm-docs` within the container.
The `helm-docs` container image is published to Docker Hub and GHCR.

Then run:

```bash
docker run --rm --volume "$(pwd):/helm-docs" -u $(id -u) jnorwood/helm-docs:latest
```

or:

```bash
docker run --rm --volume "$(pwd):/helm-docs" -u $(id -u) ghcr.io/norwoodj/helm-docs:latest
```

### Check chart READMEs in GitHub Actions

Save this workflow as `.github/workflows/helm-docs.yml` to regenerate documentation under `charts/`
on each pull request. The diff shows both missing and outdated READMEs. This example also fails
on warnings because v1.16.1 can skip a chart with a warning and exit successfully.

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

## Ignoring Chart Directories
helm-docs supports a `.helmdocsignore` file, exactly like a `.gitignore` file in which one can specify directories to ignore
when searching for charts. Directories specified need not be charts themselves, so parent directories containing potentially
many charts can be ignored and none of the charts underneath them will be processed. You may also directly reference the
Chart.yaml file for a chart to skip processing for it.

By default, helm-docs reads `.helmdocsignore` from the Git repository root or the current directory outside Git.
Relative `-i` (`--ignore-file`) paths start there, and absolute paths work too.
Rules are relative to the ignore file's directory. An ignore file in a subdirectory applies only to that subtree.
For example, with `helm-docs -c app -i app/.helmdocsignore`, the rule `charts/app-portal` skips `app/charts/app-portal`.

## Generating Doc with Dependency values
Use `-u` (`--document-dependency-values`) to include dependency values in the parent chart's Values table.
Keys use the dependency alias or chart name as a prefix, except for global values.

For OCI, HTTP, and HTTPS repositories, helm-docs looks for `charts/<name>/` or `charts/<name>-<version>.tgz`
directly under the declaring chart. Exactly one local chart must match the declared name and version constraint
(default `*`). helm-docs warns and skips unresolved dependencies without downloading charts.
Archives use their packaged `values.yaml`. `-f` selects the values file for charts on disk.

If you want to include dependency values, but don't want to generate doc for each dependency:
* set `chart-search-root` parameter to directory that contains umbrella chart and all dependency charts.
* list all charts you want to generate doc using `chart-to-generate` flag
* set `document-dependency-values` flag to true

## Markdown Rendering
There are two important parameters to be aware of when running helm-docs. `--chart-search-root` specifies the directory
under which the tool will recursively search for charts to render documentation for. `--template-files` specifies the list
of gotemplate files that should be used in rendering the resulting markdown file for each chart found. By default
`--chart-search-root=.` and `--template-files=README.md.gotmpl`.

If a template file is specified as a filename only as with the default above, the file is interpreted as being _relative to each chart directory found_.
If however a template file is specified as a relative path, e.g. the first of `--template-files=./_templates.gotmpl --template-files=README.md.gotmpl`
then the file is interpreted as being relative to the `chart-search-root`.

This repo is a good example of this in action. If you take a look at the [.pre-commit-config.yaml file](./.pre-commit-config.yaml)
here, you'll see our search root is set to [example-charts](./example-charts) and the list of templates used for each chart
is the [_templates.gotmpl file in that directory](./example-charts/_templates.gotmpl) and the README.md.gotmpl file in
each chart directory.

By default, helm-docs appends the built-in template to the files it finds if any template is missing.

To share a README across charts and allow optional overrides, run
`helm-docs --skip-missing-templates -t ./shared.gotmpl -t README.md.gotmpl`.
For example, put `{{ block "readme" . }}Shared README{{ end }}` in `shared.gotmpl` and
`{{ define "readme" }}Custom README{{ end }}` in a chart's `README.md.gotmpl`.
Charts without a local file render only the shared README. If all requested files are missing for a chart,
helm-docs uses the built-in template.

Use `--require-template-files` to require every `-t` file, or `README.md.gotmpl` when `-t` is omitted.
This takes precedence over `--skip-missing-templates`.
If a file is missing, helm-docs skips writing that chart's README, finishes the other charts, and exits nonzero.

Custom templates can read the `annotations` map from `Chart.yaml` as `.Annotations`.
Use `{{ index .Annotations "chart.kubee/status" }}` for keys containing dots or slashes.
If the key or the entire map is missing, `index` returns an empty string.

In addition to extra defined templates you specify in these template files, there are quite a few built-in templates that
can be used as well:

| Name | Description |
|------|-------------|
| chart.header                         | The main heading of the generated markdown file |
| chart.name                           | The _name_ field from the chart's `Chart.yaml` file |
| chart.deprecationWarning             | A deprecation warning which is displayed when the _deprecated_ field from the chart's `Chart.yaml` file is `true` |
| chart.description                    | A description line containing the _description_ field from the chart's `Chart.yaml` file, or "" if that field is not set |
| chart.version                        | The _version_ field from the chart's `Chart.yaml` file |
| chart.versionBadge                   | A badge stating the current version of the chart |
| chart.type                           | The _type_ field from the chart's `Chart.yaml` file |
| chart.typeBadge                      | A badge stating the current type of the chart |
| chart.appVersion                     | The _appVersion_ field from the chart's `Chart.yaml` file |
| chart.appVersionBadge                | A badge stating the current appVersion of the chart |
| chart.extras                         | All extra sections (ordered by title) |
| chart.homepage                       | The _home_ link from the chart's `Chart.yaml` file, or "" if that field is not set |
| chart.homepageLine                   | A text line stating the current homepage of the chart |
| chart.maintainersHeader              | The heading for the chart maintainers section |
| chart.maintainersTable               | A table of the chart's maintainers |
| chart.maintainersSection             | A section headed by the maintainersHeader from above containing the maintainersTable from above or "" if there are no maintainers |
| chart.sourcesHeader                  | The heading for the chart sources section |
| chart.sourcesList                    | A list of the chart's sources |
| chart.sourcesSection                 | A section headed by the sourcesHeader from above containing the sourcesList from above or "" if there are no sources |
| chart.kubeVersion                    | The _kubeVersion_ field from the chart's `Chart.yaml` file |
| chart.kubeVersionLine                | A text line stating the required Kubernetes version for the chart |~~~~
| chart.requirementsHeader             | The heading for the chart requirements section |
| chart.requirementsTable              | A table of the chart's dependencies. At the template root, `.HasConditionColumn` is true if at least one dependency declares a `condition`. Inside `range .Dependencies`, `.Condition` holds the current dependency's raw condition string. |
| chart.requirementsSection            | A section headed by the requirementsHeader from above containing the kubeVersionLine and/or the requirementsTable from above or "" if there are no requirements |
| chart.valuesHeader                   | The heading for the chart values section |
| chart.valuesTableMd                  | A table of the chart's values parsed from the `values.yaml` file (see below) |
| chart.valuesTable                    | Deprecated. Maps to `chart.valuesTableMd` |
| chart.valuesSectionMd                | A section headed by the valuesHeader from above containing the valuesTable from above or "" if there are no values |
| chart.valuesSection                  | Deprecated. Maps to `chart.valuesSectionMd` |
| chart.valueKeyColumnRenderMd         | This is a hook template if you want to redefine how helm-docs render the key values. |
| chart.valueTypeColumnRenderMd        | This is a hook template if you want to redefine how helm-docs render the type values. |
| chart.valueDefaultColumnRenderMd     | This is a hook template if you want to redefine how helm-docs render the default values in `chart.valuesSection` mode. |
| chart.valueExampleColumnRenderMd     | Renders the Example cell in Markdown tables and escapes pipe characters. |
| chart.valueExampleColumnRenderHtml   | Renders the Example cell as escaped text inside `<pre>` in HTML tables. |
| chart.valueDescriptionColumnRenderMd | This is a hook template if you want to redefine how helm-docs render the description values. |
| chart.valuesTableHtml                | Like `chart.valuesTableMd` but it is rendered as (X)HTML tags to allow further rendering customization, instead of markdown tables format. |
| chart.valuesSectionHtml              | Like `chart.valuesSectionMd` but uses `chart.valuesTableHtml` |
| chart.valueDefaultColumnRenderHtml   | This is a hook template if you want to redefine how helm-docs render the default values in `chart.valuesTableHtml` mode. This is especially useful when combined with (X)HTML tags, so that you can nicely format multiline default values, like YAML/JSON object tree snippet with codeblock syntax highlighter, which is not possible or difficult when using the markdown table format. It can be redefined in your template file. |
| chart.valueDefaultColumnRender       | Deprecated. Maps to `chart.valueDefaultColumnRenderHtml` |
| helm-docs.versionFooter              | Use `--skip-footer-version` to link to the project without a version number. `--skip-version-footer` hides the entire default footer and takes precedence. |

The default internal template mentioned above uses many of these and looks like this:
```
{{ template "chart.header" . }}
{{ template "chart.deprecationWarning" . }}

{{ template "chart.badgesSection" . }}

{{ template "chart.description" . }}

{{ template "chart.homepageLine" . }}

{{ template "chart.maintainersSection" . }}

{{ template "chart.sourcesSection" . }}

{{ template "chart.requirementsSection" . }}

{{ template "chart.valuesSection" . }}

{{ template "chart.extras" . }}

{{ template "helm-docs.versionFooter" . }}

```

The tool also includes the [sprig templating library](https://github.com/Masterminds/sprig), so those functions can be used
in the templates you supply.

The `include` function renders a named template to a string, so its output can be assigned to a variable or passed to other
functions:

```
{{ $version := include "chart.version" . | semver -}}
Major version: {{ $version.Major }}
```

`include` can render built-in `helm-docs` templates and named templates loaded via `--template-files`, including compatible
definitions from your chart's `templates/_helpers.tpl` when you explicitly list that file.

Markdown isn't rendered inside HTML table cells. Use the `toHTML` function to convert it to HTML, for example in value descriptions:

```
{{ define "chart.valueDescriptionColumnRenderHtml" -}}
{{ default .AutoDescription .Description | toHTML }}
{{- end }}

{{ template "chart.valuesSectionHtml" . }}
```

### Custom template delimiters

Run `helm-docs --template-left-delimiter='[[' --template-right-delimiter=']]'` to use `[[` and `]]` for
helm-docs actions. In this `README.md.gotmpl`, helm-docs renders the chart heading and prints the Helm
expression literally.

```markdown
[[ template "chart.header" . ]]
The image comes from `{{ .Values.image }}`.
```

Set both delimiters together and use distinct, non-blank strings. The pair applies to every file loaded with
`--template-files`. Built-in templates and the default README template always use `{{` and `}}`.

### Multi-line defaults in Markdown tables

For renderers that allow inline HTML, add this override to your template to format non-empty
objects, lists, and multi-line values with `<pre>` and `<br/>` inside a single table cell.

```gotemplate
{{ define "chart.valueDefaultColumnRenderMd" }}{{ .MultilineDefault }}{{ end }}
```

### Reorder Markdown columns and show allowed values

With a build after `v1.16.1`, this `README.md.gotmpl` puts **Description** before **Default**
and combines all sections into one table. In this example, use `@example` for allowed values
(e.g. `# @example -- json | text` after a description). The last column appears when at least
one displayed value has an `@example`.

```gotemplate
{{ define "chart.valuesTableMd" -}}
| Key | Type | Description | Default |{{ if .HasExampleColumn }} Allowed Values |{{ end }}
|-----|------|-------------|---------|{{ if .HasExampleColumn }}----------------|{{ end }}
{{- range .Values }}
| {{ include "chart.valueKeyColumnRenderMd" . | escapeMarkdownTableCell -}}
| {{ include "chart.valueTypeColumnRenderMd" . | escapeMarkdownTableCell -}}
| {{ include "chart.valueDescriptionColumnRenderMd" . | escapeMarkdownTableCell -}}
| {{ include "chart.valueDefaultColumnRenderMd" . | escapeMarkdownTableCell -}}
|{{ if $.HasExampleColumn }} {{ template "chart.valueExampleColumnRenderMd" . }} |{{ end }}
{{- end }}
{{- end -}}
{{ template "chart.valuesSectionMd" . }}
```

### values.yaml metadata
This tool can parse descriptions and defaults of values from `values.yaml` files. The defaults are pulled directly from
the yaml in the file.

It was formerly the case that descriptions had to be specified with the full path of the yaml field. This is no longer
the case, although it is still supported. Where before you would document a values.yaml like so:

```yaml
controller:
  publishService:
    # controller.publishService.enabled -- Whether to expose the ingress controller to the public world
    enabled: false

  # controller.replicas -- Number of nginx-ingress pods to load balance between.
  # Do not set this below 2.
  replicas: 2
```

You may now equivalently write:
```yaml
controller:
  publishService:
    # -- Whether to expose the ingress controller to the public world
    enabled: false

  # -- Number of nginx-ingress pods to load balance between.
  # Do not set this below 2.
  replicas: 2
```

New-style comments are much the same as the old-style comments, except that while old comments for a field could appear
anywhere in the file, new-style comments must appear **on the line(s) immediately preceding the field being documented.**

I invite you to check out the [example-charts](./example-charts) to see how this is done in practice. The `but-auto-comments`
examples in particular document the new comment format.

Note that comments can continue on the next line. In that case leave out the double dash, and the lines will simply be
appended with a space in-between, as in the `controller.replicas` field in the example above

In both comment styles, helm-docs skips standalone `# @schema` annotation lines and continues the description on
the next line. Inline mentions of `@schema` and `# @schema` lines inside `@raw` or `@extra` blocks stay literal.

The following rules are used to determine which values will be added to the values table in the README:

* By default, only _leaf nodes_, that is, fields of type `int`, `string`, `float`, `bool`, empty lists, and empty maps
  are added as rows in the values table. These fields will be added even if they do not have a description comment
* Lists and maps which contain elements will not be added as rows in the values table _unless_ they have a description
  comment which refers to them
* Adding a description comment for a non-empty list or map in this way makes it so that leaf nodes underneath the
  described field will _not_ be automatically added to the values table. In order to document both a non-empty list/map
  _and_ a leaf node within that field, description comments must be added for both

e.g. In this case, both `controller.livenessProbe` and `controller.livenessProbe.httpGet.path` will be added as rows in
the values table, but `controller.livenessProbe.httpGet.port` will not
```yaml
controller:
  # -- Configure the healthcheck for the ingress controller
  livenessProbe:
    httpGet:
      # -- This is the liveness check endpoint
      path: /healthz
      port: http
```

Results in:

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| controller.livenessProbe | object | `{"httpGet":{"path":"/healthz","port":8080}}` | Configure the healthcheck for the ingress controller |
| controller.livenessProbe.httpGet.path | string | `"/healthz"` | This is the liveness check endpoint |

If we remove the comment for `controller.livenessProbe` however, both leaf nodes `controller.livenessProbe.httpGet.path`
and `controller.livenessProbe.httpGet.port` will be added to the table, with or without description comments:

```yaml
controller:
  livenessProbe:
    httpGet:
      # -- This is the liveness check endpoint
      path: /healthz
      port: http
```

Results in:

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| controller.livenessProbe.httpGet.path | string | `"/healthz"` | This is the liveness check endpoint |
| controller.livenessProbe.httpGet.port | string | `"http"` | |


### nil values
If you would like to define a key for a value, but leave the default empty, you can still specify a description for it
as well as a type. This is possible with both the old and the new comment format:
```yaml
controller:
  # -- (int) Number of nginx-ingress pods to load balance between
  replicas:

  # controller.image -- (string) Number of nginx-ingress pods to load balance between
  image:
```
This could be useful when wanting to enforce user-defined values for the chart, where there are no sensible defaults.

### Default values/column
In cases where you do not want to include the default value from `values.yaml`, or where the real default is calculated
inside the chart, you can change the contents of the column like so:

```yaml
service:
  # -- Add annotations to the service, this is going to be a long comment across multiple lines
  # but that's fine, these will be concatenated and the @default will be rendered as the default for this field
  # @default -- the chart will add some internal annotations automatically
  annotations: []
```

The order is important. The first comment line(s) must be the one specifying the key or using the auto-detection feature and
the description for the field. The `@default` comment must follow.

Add `# @example -- <text>` after a value description to show a sample value or accepted options.
Use one line per example. When at least one displayed value has an example, `.HasExampleColumn`
is true and both Markdown and HTML tables include an **Example** column. Values without examples
have an empty cell.

```yaml
foo:
  # -- This is bar
  # @example -- `{"some": "thing", "very": "complex"}`
  bar: {}
  # -- This is baz
  # @example -- Accepted values: `john`, `doe`
  baz: ""
```

See [here](./example-charts/custom-template/values.yaml) for an example.

### Ignoring values

Mark a value with `@ignore` or `@ignored` to hide it and its children by default.

```yaml
# @ignored
service:
  port: 8080
```

Use `-o` to write the internal document alongside the public README.

```sh
helm-docs
helm-docs --include-ignored-values -o README.internal.md
```

`HELM_DOCS_INCLUDE_IGNORED_VALUES=true` also enables the flag. Strict mode checks included values as usual.

### Spaces and Dots in keys
In the old-style comment, if a key name contains any "." or " " characters, that section of the path must be quoted in
description comments e.g.

```yaml
service:
  annotations:
    # service.annotations."external-dns.alpha.kubernetes.io/hostname" -- Hostname to be assigned to the ELB for the service
    external-dns.alpha.kubernetes.io/hostname: stupidchess.jmn23.com

configMap:
  # configMap."not real config param" -- A completely fake config parameter for a useful example
  not real config param: value
```

### Sections
You can group values into separate tables under `### <Section Name>` headings using the `@section -- <Section Name>` tag after the description line:

```yaml
# -- Ingress class name
# @section -- Networking
ingressClass: nginx
```

Pass `--inherit-sections` to group descendants, including list items, under the nearest parent section.
A child's own `@section` overrides it for that subtree. With this flag, you can put `# @section -- Networking`
alone above a map or list to group its children without adding a parent row.

Once at least one value declares a section, any remaining un-sectioned values are grouped under `### Other Values`, which is always rendered after all named sections.

Section order is controlled by `-r` / `--sort-sections-order` (`file` by default, or `alphanum`). Because `-r file` preserves first-seen section order after values are sorted by `-s` / `--sort-values-order` (`alphanum` by default), pass `-s file -r file` together to keep named sections in first-seen order and rows in `values.yaml` order within each section (`Other Values` still appears last, and `global`/dependency values remain grouped separately when `-u` is used).

See [here](./example-charts/sections/values.yaml) for an example.

### Extra sections
You can define extra documentation (rendered after the values) that can contain any markdown. This can be done
using the `@extra -- <title>` tag. All comment lines after this tag, up to the next non-comment line or the next
`@extra` tag, are rendered under a heading with the given title. Markdown supports anchors for each title
(lowercase with hyphens), so you can link to the extra documentation from the value descriptions. This is often
useful to provide more details and/or examples for a given value.

`@extra` is only recognized on YAML comments. The same text inside a `|` or `>`
block scalar is part of that value and does not start a section. Each title must be unique;
a repeated title stops documentation for that chart with an error. Trailing spaces in the
section body are kept, so a line that ends in two spaces stays a Markdown hard line break.

An `@extra` tag can follow the description of a value (and its `@default`, `@section`, ... tags). It ends the
description of that value, so put it after all other tags:

```yaml
# -- Storage class to use. See [Storage](#storage) for details.
# @default -- the cluster default
# @extra -- Storage
# Any markdown, including code blocks and lists.
storageClass: ""
```

See [here](./example-charts/extra-sections/README.md) for an example.

### Advanced table rendering
Some helm chart `values.yaml` uses complicated structure for the key/value
pairs. For example, it may uses a multiline string of Go template text instead
of plain strings. Some values might also refer to a certain YAML/JSON object
structure, like internal k8s value type, or an enum. For these use case,
a standard markdown table format might be inadequate and you want to use HTML
tags to render the table.

Some example use case on why you need advanced table rendering:

 - Hyperlinking the value type to an anchor or HTML link somewhere for reference
 - Collapsible value description using `<summary>` tags to save space
 - Multiline default values as codeblocks, instead of one line JSON structure for readability
 - Custom rendering, for colors, actions, bookmarking, cross-reference, etc
 - Cascading the markdown file generated by helm-docs to be post-processed by Jamstack into a static HTML docs site.

In order to accomodate this, `helm-docs` provides an extensible and flexible way to customize rendering.

1. Use the HTML value renderer instead of the default markdown format

You can use `chart.valuesSectionHtml` to render the values table as HTML tags,
instead of using `chart.valuesSection`. Using HTML tables provides more
flexibility because it can be processed by markdown viewer as a nested blocks,
instead of one row per line. This allows you to customize how each columns in a
row are rendered.

2. Overriding built-in templates

You can always overrides or redefine built-in templates in your own `_templates.gotmpl` 
file. The built-in templates can be thought of as a template hook.
For example, if you need to change the HTML table, for example to add a new
column, or define maximum width/height, you can override `chart.valuesTableHtml`. Your overrides will then be called by `chart.valuesSectionHtml`.

You can add your own rendering logic for each column. For example, we have `chart.valueDefaultColumnRender` that is used to render "default value" column for each rows. If you want to override how helm-docs render the
"type" column, just define your own rendering template and call it from
`chart.valuesTableHtml` for each of the rows.

Default values can be highlighted with the `highlight` function, which accepts lexer, formatter, style and source:

```
{{ define "chart.valueDefaultColumnRenderHtml" -}}
{{- $default := default .AutoDefault .Default -}}
{{- if .IsDefaultGenerated -}}
  {{- $default = trimAll "`" $default -}}
{{- end -}}
{{ $default | highlight (default "yaml" .NotationType) "html" "github" }}
{{- end }}
```

Backticks are removed only from generated defaults, which `helm-docs` renders as Markdown code spans. Values of `@default` annotations
and values annotated with `@notationType` are kept as is.

The `html` formatter renders an HTML fragment with inline styles, and `html-styleless` renders it with CSS classes and without a
stylesheet. Formatters, lexers and styles supported by [chroma](https://github.com/alecthomas/chroma) can be used too. Unknown formatters
and styles are reported as errors, an unknown lexer is detected from the source. An empty style means the default one. See
[highlighted-values](./example-charts/highlighted-values/README.md) for an example.

3. Using the metadata of each rows of values

Custom styling and rendering can be done as flexible as you want, but you
still need a metadata that describes each rows of values. You can access
this information from the templates.

When you override `chart.valuesTableHtml`, as you can see in the original
definition in `func getValuesTableTemplates()` [pkg/document/template.go](pkg/document/template.go), we iterates each row of values.
For each "Value", it is modeled as a struct defined in `valueRow` struct
in [pkg/document/model.go](pkg/document/model.go). You can then use the
fields in your template.

Some fields here are directly referenced from `values.yaml`:
- `Key`: the full name of the key referenced in `values.yaml`
- `Type`: the type of the value of the key in `values.yaml`. Can be automatically inferred from YAML structure, or annotated using `# -- (mytype)` where `mytype` can be any string that you refer as the type of the value.
- `NotationType`: the notation of the type used to render the default value. If `Type` refers to the data type of the value, then `NotationType` refers to **how** this value should be written/rendered by helm-docs. Generally helm-docs only remembers the notation type, but it was the writer's responsibility to make a template tag to render a specific notation type. Annotate the key with `# @notationType -- (mynotation)` where `mynotation` is an identifier to tell the renderer how to write the value.
- `Default`: this is the default value of the key, found from `values.yaml`. It is either inferred from the YAML structure or defined using `# @default -- my default value` annotation, in case you need to show other example values.
- `Example`: optional example or accepted values text, defined using `# @example -- <text>`. The "Example" column is only rendered when at least one value has this annotation.
- `Description`: this is the description of the key/value, taken from the comments found in the `values.yaml` for the referred key.
- `LineNumber`: this is the line number associated with where the key is declared. You can use this to construct an anchor to the actual `values.yaml` file.
- `IsDefaultGenerated`: this is `true` if `Default` was generated from the value as a Markdown code span, and `false` if it was set using `@default` or is a raw value of a key with `@notationType`.

Note that helm-docs only provides these information, but the default behaviour is to always render it in plain Markdown file to be viewed locally.

4. Use markdown files generated by helm-docs as intermediary files to be processed further

Public helm charts sometimes needs to be published as static content
instead of just stored in a repository. This is needed for helm users to
be able to view or browse the chart options and dependencies.

It is often more than enough to just browse the chart values options on
git hosting that is able to render markdown files as a nice HTML page, like GitHub or GitLab.
However, for a certain use case, you may want to use your own
documentation generator to host or publish the output of helm-docs.

If you use some kind of Jamstack like Gatsby or Hugo, you can use the
output of helm-docs as an input for these doc generator. A typical use
case is to override helm-docs built-in template so that it renders a
markdown or markdownX files to be processed by Gatsby or Hugo into
a static Web/Javascript page.

For a more concrete examples on how to do these custom rendering, see [example here](./example-charts/custom-value-notation-type/README.md)


## Strict linting

Strict mode checks each YAML mapping key independently, including parent keys and keys inside list items.
Document each key with `# -- Description` directly above it or a legacy `# path.to.key -- Description` comment.
`helm-docs -x` skips charts with undocumented keys, writes READMEs for valid charts, and exits nonzero if any selected chart fails.
Use `-g` to limit validation and generation to specific charts. Add `-d` (`--dry-run`) for a read-only check.

By default, this option is turned off:

```shell
./helm-docs -c  example-charts/helm-3
INFO[2023-06-29T07:54:29-07:00] Found Chart directories [.]
INFO[2023-06-29T07:54:29-07:00] Generating README Documentation for chart example-charts/helm-3
```

but you can use the `-x` flag to turn it on:

```shell
helm-docs -x -c  example-charts/helm-3
INFO[2023-06-29T07:55:12-07:00] Found Chart directories [.]
Error: chart example-charts/helm-3: values without documentation:
controller
controller.name
controller.image
controller.extraVolumes.[0].name
controller.extraVolumes.[0].configMap
controller.extraVolumes.[0].configMap.name
controller.livenessProbe.httpGet
controller.livenessProbe.httpGet.port
controller.publishService
controller.service
controller.service.annotations
controller.service.annotations.external-dns.alpha.kubernetes.io/hostname
```

The CLI also supports excluding fields by regexp using the `-z` argument

```shell
helm-docs -x -z="controller.*" -c  example-charts/helm-3
INFO[2023-06-29T08:18:55-07:00] Found Chart directories [.]
INFO[2023-06-29T08:18:55-07:00] Generating README Documentation for chart example-charts/helm-3
```

Multiple regexp can be passed, as in the following example:

```shell
helm-docs -x -z="controller.image.*" -z="controller.service.*"  -z="controller.extraVolumes.*"  -c  example-charts/helm-3
INFO[2023-06-29T08:21:04-07:00] Found Chart directories [.]
Error: chart example-charts/helm-3: values without documentation:
controller
controller.name
controller.livenessProbe.httpGet
controller.livenessProbe.httpGet.port
controller.publishService
```

It is also possible to ignore specific errors using the `-y` argument. Note that `-y` exempts only the matching path itself (not its child keys), and because strict-mode paths are joined with `.`, `-y a.b` matches both nested `a.b` and a top-level key literally named `a.b`.

```shell
helm-docs -x -y="controller.name" -y="controller.service"  -c  example-charts/helm-3
INFO[2023-06-29T08:23:40-07:00] Found Chart directories [.]
Error: chart example-charts/helm-3: values without documentation:
controller
controller.image
controller.extraVolumes.[0].name
controller.extraVolumes.[0].configMap
controller.extraVolumes.[0].configMap.name
controller.livenessProbe.httpGet
controller.livenessProbe.httpGet.port
controller.publishService
controller.service.annotations
controller.service.annotations.external-dns.alpha.kubernetes.io/hostname

```
