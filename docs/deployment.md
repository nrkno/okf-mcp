---
type: Playbook
title: Deployment
description: How to build, install, run, test, validate, and release okf-mcp — from local development to production binaries.
tags: [deployment, build, release, go, binary, install, validate, pre-commit]
timestamp: 2026-12-03T13:08:31Z
---

# Deployment

## Prerequisites

- Go 1.26.11 or later (the version in `go.mod`).

## Build from source

```sh
go build ./cmd/okf-mcp
```

This produces an `okf-mcp` binary in the current directory, dynamically linked against the host libc.

## Static binary (recommended for containers)

```sh
CGO_ENABLED=0 go build ./cmd/okf-mcp
```

Disabling CGO produces a fully static binary with no external library dependencies. Recommended for container images and portable distribution.

## Install from a source checkout

From a checkout of `https://github.com/nrkno/okf-mcp`, run:

```sh
go install ./cmd/okf-mcp
```

Installs the binary to `$GOPATH/bin` (or `$HOME/go/bin` if `GOPATH` is not set). Ensure that directory is on your `$PATH`.

## Release binaries

Pre-built binaries are attached to every GitHub release. Platforms and architectures:

| OS | Architectures |
|----|--------------|
| Linux | amd64, arm64 |
| macOS (darwin) | amd64, arm64 |
| Windows | amd64, arm64 |

Archives are named `okf-mcp_<version>_<os>_<arch>.tar.gz` (`.zip` for Windows). A `checksums.txt` file is included in each release for verification.

## Running

`okf-mcp` must be run from the repository root you want to index — the working directory is the scan root.

```sh
cd /path/to/your/repo
okf-mcp
```

On startup it prints to stderr:

```
okf-mcp: serving /path/to/your/repo
```

In practice, the MCP host (opencode, Claude Desktop) starts `okf-mcp` as a subprocess and manages its lifecycle. The working directory is controlled by the host configuration — see [Configuration](/docs/configuration.md) for how to set it correctly.

## Validating documentation

Run the complete profile-driven gate from the repository root:

```sh
okf-mcp --validate --path docs --profile .okf-profile.yaml --enable-hidden
```

The command inventories selected Markdown before parsing and checks document conformance, dangling references and graph advisories. With the explicit profile above, it also requires strict profile validation, canonical types, endpoint restrictions and cardinality invariants. Without an explicit profile, all applicable checks still run if automatic discovery finds none; `--require-profile` makes absence a failure. Document errors/warnings and required graph findings block success. Invalid documents cannot evade validation by disappearing from the index. The command exits without starting the MCP server.

For focused work, choose one of the narrower modes:

```sh
okf-mcp --validate-docs --path docs                # document conformance
okf-mcp --validate-profile --profile domain.yaml   # profile syntax and rules
okf-mcp --validate-graph --path docs               # graph prerequisites and relationships
```

All four modes are mutually exclusive. Complete/docs/graph modes permit an absent automatically discovered profile; profile-only mode and `--require-profile` require one. Any explicit missing path or existing malformed profile fails. Unavailable optional checks are disclosed through `checks_skipped`, `profile_loaded` and `type_vocabulary_checked`. Graph-only mode validates its structural prerequisites without requiring presentation metadata.

### Exit codes and output

| Exit code | Meaning |
|-----------|---------|
| `0` | All applicable and required checks completed without blocking findings |
| `1` | Document, profile or graph violations |
| `2` | Validation could not complete: invalid usage, I/O failure, timeout or changing inputs |

Text goes to stderr; `--format json` writes a versioned report with the selected `mode` to stdout. `--timeout` defaults to `30s` and must be positive. See [CI Documentation Validation](/docs/ci-validation.md) for scope selection, a shared local command, reusable CI integrations, failure handling and the limits of structural validation.

### Reusable CI integrations

Use the repository's composite GitHub Action with `uses: nrkno/okf-mcp@<full-commit>`, after checking out the repository to validate. On GitLab 17.0 or later, include `templates/validate-docs.yml` through an immutable raw GitHub URL and set its `source-ref` input to the same full commit. The GitLab template adds one job and retains the existing pipeline configuration.

Both integrations support Linux and build the validator from its pinned source using `ci/run-validation.sh`. The GitHub action selects Go from that source's `go.mod`; the GitLab job uses a digest-pinned Go image. Neither requires a Go project or an installed validator in the consuming repository. They default to complete validation with `require-profile: 'true'`, preserve blocking exit codes, emit the native JSON report in the job log and clean temporary build files. To permit an intentionally profile-free corpus, set `require-profile: 'false'` and leave `profile` empty. The [integration guide](/docs/ci-validation.md) supplies exact inputs, pinning examples and merge-request prerequisites.

### Migration from the previous `--validate`

`--validate` previously checked indexed-document conformance, permitted warnings and omitted files that could not enter the index. It now requests all applicable document, profile and graph checks and discloses unavailable optional-profile checks. Existing automation may fail on formerly omitted documents, warnings or graph findings. Add `--require-profile` when repository policy requires profile enforcement even if the file is accidentally removed.

Change a formatting-only workflow to `--validate-docs`. This mode validates every selected file and treats document warnings as blocking; it does not preserve the previous omissions. A missing automatically discovered profile permits document checks but leaves type-vocabulary validation explicitly unchecked.

### Pre-commit hook

The included `.githooks/pre-commit` invokes `okf-mcp --validate` and runs every applicable check. Before enabling it, choose the intended documentation scope and add `--require-profile` if profile enforcement is mandatory. The unmodified hook selects the current working-directory tree; scope a repository-specific hook with `--path` when unrelated Markdown files are outside its OKF corpus.

Install the hook with:

```sh
git config core.hooksPath .githooks
```

The hook requires `okf-mcp` to be on `$PATH`. A missing executable prints an installation reminder and blocks the commit. Validation violations and operational failures also block the commit. A repository intentionally using document-only pre-commit checks can select `--validate-docs`; use `--validate --require-profile` in CI when all profile-backed checks must be required.

## Development

Run the test suite:

```sh
go test ./...
```

Run tests with the race detector:

```sh
go test -race ./...
```

Vet the code:

```sh
go vet ./...
```

## Release process

Releases are fully automated:

1. Pull requests use [Conventional Commits](https://www.conventionalcommits.org/) format (`feat:`, `fix:`, `chore:`, etc.).
2. On merge to `main`, [semantic-release](https://semantic-release.gitbook.io/) analyses commits and cuts a new semver version.
3. [GoReleaser](https://goreleaser.com/) builds binaries for all six platform/architecture combinations and attaches them to the GitHub release.

To trigger a release, merge a conventional-commit PR to `main`. No manual tagging is required.
