# Contributing to helm-docs

## Licensing and DCO

### Apache-2.0 Inbound Licensing (GPL-3.0 Transition)

`helm-docs` is transitioning from **GPL-3.0** to **Apache-2.0**. During the transition period, the repository as a whole continues to be distributed under **GPL-3.0** (see [`LICENSE`](./LICENSE)), while **all new contributions must be explicitly licensed under `Apache-2.0`**.

Under the Free Software Foundation's license compatibility rules, `Apache-2.0` is one-way compatible with `GPL-3.0`. Accepting new contributions under `Apache-2.0` allows them to be legally distributed with the current `GPL-3.0` codebase today while preventing new `GPL-3.0`-only copyright obligations during the migration.

When opening a pull request, complete the **License & DCO** confirmation checkboxes in the [pull request template](./.github/pull_request_template.md) to confirm your `Apache-2.0` grant and copyright authorization.

### Developer Certificate of Origin (DCO)

All commits must be signed off under the [Developer Certificate of Origin (DCO) v1.1](https://developercertificate.org/). Pass `-s` (or `--signoff`) when committing so Git appends a `Signed-off-by` trailer:

```bash
git commit -s -m "feat: describe your change"
```

This adds a trailer in the form:

```text
Signed-off-by: Your Name <your.email@example.com>
```

If CI reports commits without a `Signed-off-by` line, amend your branch and force-push:

```bash
# Amend only the most recent commit
git commit --amend -s --no-edit

# Sign off all commits on your branch relative to master
git rebase --signoff master
```

### File License Headers

- **New standalone files**: You may add an `SPDX-License-Identifier: Apache-2.0` header comment to brand-new files introduced in your pull request.
- **Existing files**: Do **not** add `Apache-2.0` headers when modifying existing `GPL-3.0` files. Uniform `Apache-2.0` headers will be added across the codebase once historical `GPL-3.0` code cleanup is complete.

## Build
To build from source in this repository:

```bash
cd cmd/helm-docs
go build
```

Or you can install from source:

```bash
GO111MODULE=on go get github.com/norwoodj/helm-docs/cmd/helm-docs
```

## Testing

### Ecosystem regression tests

The runner fetches pinned public repositories, generates documentation and verifies that both
`--check` and `--check --diff` succeed with empty stdout and leave the generated tree intact.
Documentation differences are informational. Execution errors, incomplete baselines and failed
checks fail the run.

When a PR that touches `cmd/**`, `pkg/**`, `go.mod`, `go.sum`, `test/ecosystem/**` or
`.github/workflows/ecosystem-e2e.yml` is opened, reopened or updated, CI compares the PR merge
commit with the PR base commit.

By default, nightly upstream runs, RC tag pushes (`v*-rc*`) and `workflow_dispatch` compare
the candidate with the latest stable tag that points to a different commit.
For manual runs, set `baseline_ref` to a specific ref or `none` to disable comparison.

CI publishes only a Step Summary and retains no artifacts. To reproduce a failure, select the
repository with `--repos` and use `--keep-work-dir` to inspect the printed checkout directory.
Local runs skip comparison unless you supply a baseline binary.

```sh
make test-ecosystem
make test-ecosystem ECOSYSTEM_ARGS='--repos jenkinsci-helm-charts --keep-work-dir'
make test-ecosystem ECOSYSTEM_ARGS='--baseline /path/to/helm-docs'
```

Open `ecosystem-e2e-report/summary.md` for stage results and samples. The same directory contains
`results.json`, per-stage logs in `logs/` and full patches in `diffs/`. Reusing `--output-dir`
clears prior runner reports, logs and patches while leaving unrelated files intact. When updating a
commit in `test/ecosystem/corpus.yaml`, verify the discovered count and skipped paths in `expected`.

### Benchmarks

If you are working on a feature that is likely to impact performance, consider running benchmarks
and comparing the results before and after your change.

To run benchmarks, run the command:

```
go test -run=^$ -bench=. ./cmd/helm-docs
```

### Github Actions
You may use [act](https://github.com/nektos/act) to test

locally the workflow.By issuing the following command you can
see if a release will work as expected.
```bash
act -j release
```

### Release files and provenance

Add release notes under `## Unreleased` at the top of `CHANGELOG.md`.
Keep the previous release heading below them so the script can build the
comparison link. From the repository root, run `scripts/release vX.Y.Z`
with a version newer than the last release. The script dates the notes in
UTC and leaves an empty `## Unreleased` section. It sets the version in
`plugin.yaml` to `X.Y.Z` and both container image tags in `.pre-commit-hooks.yaml`
to `vX.Y.Z`. It signs and commits all three files, then creates a local tag.
Review the commit and tag before pushing.

Pushing a release tag starts the release workflow. To publish an existing tag
manually, set `tag` to its name and use it for both the workflow ref and the
`tag` input.

```bash
gh workflow run release.yml --ref "$tag" -f tag="$tag"
```

GitHub records the triggering ref and commit in the build provenance. The
workflow checks both against the requested tag and checkout before publishing.
Manual runs use the workflow version at the tag.

Each release archive, DEB and RPM has a matching `.sbom.json` file in SPDX 2.3
format. Syft lists Go modules in the archive SBOMs and package metadata in the
DEB and RPM SBOMs. For the Go dependencies of a Linux package, use the archive
SBOM for the same version and architecture.

GitHub build provenance covers all files listed in `checksums.txt`, including
the SBOMs, plus `checksums.txt`, its detached GPG signature `checksums.txt.sig`,
and the Helm plugin archive, provenance file, and public key.
Container images and GitHub-generated source archives are outside this scope.
To verify a download, set `file` to its local path and run the following command.

```bash
gh attestation verify "$file" --repo norwoodj/helm-docs
```

To reproduce the CI snapshot with SBOMs, install Syft v1.57.2 and run
`goreleaser release --clean --snapshot --skip=sign`. The local `make dist`
target skips SBOM generation.

### Homebrew formula

Homebrew packaging lives in the official
[`homebrew-core` formula](https://github.com/Homebrew/homebrew-core/blob/HEAD/Formula/h/helm-docs.rb).
Releases do not update a formula in a personal tap; `homebrew-core` bumps the formula
automatically after a release is published. Linux ARMv6 is not covered by the
`homebrew-core` formula, so users on that platform should use the release archives or the
Docker image.
