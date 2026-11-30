# Contributing to helm-docs

## Licensing and DCO

### Apache-2.0 Inbound Licensing (GPL-3.0 Transition)

`helm-docs` is transitioning from **GPL-3.0** to **Apache-2.0**. During the transition period, the repository as a whole continues to be distributed under **GPL-3.0** (see [`LICENSE`](./LICENSE)), while **all new contributions must be explicitly licensed under `Apache-2.0`**.

Under the Free Software Foundation's license compatibility rules, `Apache-2.0` is one-way compatible with `GPL-3.0`. Accepting new contributions under `Apache-2.0` allows them to be legally distributed with the current `GPL-3.0` codebase today while preventing new `GPL-3.0`-only copyright obligations during the migration.

When opening a pull request, complete the **License & DCO** confirmation checkboxes in the [pull request template](./.github/PULL_REQUEST_TEMPLATE/general_template.md) to confirm your `Apache-2.0` grant and copyright authorization.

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

### Homebrew formula

After GoReleaser publishes a tagged release, the release workflow generates
`Formula/helm-docs.rb` from `dist/metadata.json` and `dist/checksums.txt` and
updates it in `norwoodj/homebrew-tap`. The formula lets existing installations
continue to use `brew upgrade` and includes the Linux ARMv6 archive.

To inspect the formula after a snapshot build, run:

```bash
python3 scripts/generate-homebrew-formula dist
```
