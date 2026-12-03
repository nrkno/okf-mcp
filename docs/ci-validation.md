---
type: Playbook
title: CI Documentation Validation
description: Run profile-driven document and relationship checks locally and in CI, interpret failure exit codes, and adopt the gate without changing existing pipeline behavior.
tags: [ci, validation, profile, graph, relationships, gitlab, github]
timestamp: 2026-12-03T12:12:37Z
---

# CI documentation validation

Use `--validate` when document conformance, the profile and its relationship constraints must all pass before a CI job succeeds. This is a native command in the same binary as the MCP server. It uses the shared parser, validator, profile and graph implementation; it does not launch an MCP subprocess or depend on an agent reading tool results.

`--validate` performs the complete gate. For focused work, select one narrower mode:

| Mode | Checks |
|---|---|
| `--validate` | Complete file inventory, document conformance, strict profile validation and graph checks |
| `--validate-docs` | Every selected document and reserved file; canonical types when a profile is available |
| `--validate-profile` | Strict profile schema, identifiers and rule references; no corpus scan |
| `--validate-graph` | Indexability and declared types needed for a trustworthy graph, then dangling references, endpoint restrictions and cardinality invariants |

The four modes are mutually exclusive. Graph-only validation does not require a title, description or tags; use complete or document-only validation to check those fields.

## One command locally and in CI

Run from the repository root:

```sh
okf-mcp --validate --path docs --profile .okf-profile.yaml --enable-hidden
```

For a repository-owned command, save the following as executable `scripts/validate-docs` and invoke it from that same root:

```sh
#!/bin/sh
set -eu
exec okf-mcp --validate --path docs --profile .okf-profile.yaml --enable-hidden "$@"
```

Both developers and CI then run `./scripts/validate-docs`. Keep scope and profile choices in this command so that local and CI checks use the same policy. Select the repository's actual documentation directory; `docs` is an example, not a required name.

The binary must contain the complete validation interface. Check `okf-mcp --help` for all four modes when adopting it. Pin a reviewed release or full source commit containing this feature; older binaries used `--validate` for indexed-document checks alone and cannot provide this gate.

## Scope and required checks

`--path` selects a directory within the working-directory scan root. It defaults to `.`. Every file with the `.md` extension in that selection is inventoried before parsing. Missing or malformed frontmatter cannot hide a file by preventing it from entering the index. Reserved `index.md` and `log.md` files receive their reserved-file checks and are excluded from graph concepts.

Hidden directories remain excluded by default. Pass `--enable-hidden`, as the command above does, to include hidden descendants. VCS internals `.git`, `.hg` and `.svn` are always excluded. The gate rejects symlinks and non-regular inputs in its selected corpus instead of silently following or omitting them. An empty concept corpus is a violation. Checks evaluate captured input bytes and compare the file inventory, metadata and content before and after evaluation. This detects observed changes during the run; it is not an atomic filesystem transaction and cannot protect changes after validation. Run CI against an immutable checked-out revision and avoid editing the corpus concurrently.

Paths in findings and root-relative Markdown links remain relative to the working directory. For example, when running from the repository root with `--path docs`, `/docs/anchor.md` still resolves from that repository root. Only the selected corpus supplies graph concepts: links to documents outside the selection, or to reserved files, can be reported as dangling. Choose a scope containing all concept endpoints needed by the selected documents.

Complete, profile-only and graph-only validation require a profile. `--profile` selects an explicit file; otherwise these modes require `.okf-profile.yaml` in the working directory. Missing, malformed or unsupported profiles never fall back to the empty profile.

Document-only validation discovers the same profile and uses its canonical type vocabulary when present. If the automatically discovered profile is absent, document checks can complete, but the report explicitly sets `type_vocabulary_checked: false`. An explicitly requested missing profile, or any existing malformed profile, still fails. A successful document-only run with no profile therefore establishes format checks without a closed type-vocabulary check.

The complete `--validate` gate performs these checks:

| Check | Blocking result |
|---|---|
| Strict profile loading | Malformed or duplicate YAML, unsupported fields or version, duplicate canonical identifiers, invalid non-integer or out-of-range cardinality, or references to undeclared types or relationships |
| Complete selected-file inventory | Invalid or omitted concept documents, an empty corpus, or a mismatch between intended concepts and the graph inputs |
| Document conformance | Error or warning findings, including missing metadata and types absent from the profile's canonical `concept_types` |
| Dangling references | Every dangling-reference finding produced by the shared graph analysis |
| Relationship endpoints | Every source-type or target-type restriction violation |
| Cardinality invariants | Every violated minimum or maximum, regardless of the invariant's severity label |
| Input consistency | Unreadable inputs, changed inputs during the run, or inability to complete within the deadline |

Document notifications are informational. Orphan and superseded-dependency findings are reported as nonblocking advisories. The report's `blocking` field determines whether a finding fails the gate; severity alone does not. Endpoint restrictions and cardinality are checked separately: an edge with an invalid endpoint may still count toward a minimum, but its endpoint finding still fails the gate.

## Profile evolution

The profile is the vocabulary and rule source. The command derives its accepted document types from canonical `concept_types[].name`; there is no parallel list in the command or CI job. Type names are exact and case-sensitive. Concept aliases remain metadata and do not rewrite frontmatter or expand endpoint restrictions.

When introducing a type, add its canonical name and any accepted relationship rules to the profile in the same change as the documents. Use unique concept names, relationship names and invariant IDs, and consolidate equivalent relationship definitions. References in endpoint lists and invariant selectors must name declared types or use the supported `*` wildcard. Invariant relationships must name declared forward relationships, including when the direction is incoming.

New types may be declared before any corresponding document exists. The report includes invariant match counts so that a rule matching no concepts can be distinguished from one that checked existing concepts. A zero match count does not establish coverage of an intended document population. The gate does not invent obligations for unused types.

Only the rule forms understood by the binary can be enforced. Unknown fields are rejected in strict mode, so adding an unsupported rule cannot silently produce success. Upgrade the binary deliberately when adopting a newer supported profile format.

## Output and exit status

The default text report goes to stderr. For a machine-readable report, use:

```sh
./scripts/validate-docs --format json > okf-validation.json
```

JSON output uses `schema_version: 1` and goes to stdout. The `mode` is `all`, `documents`, `profile` or `graph`, and `type_vocabulary_checked` states whether document types were checked against the profile. Keep the report outside the selected corpus. The `input_sha256` identifies the captured profile and selected file paths/content used for the checks. A report describes the selected files and rules, findings and whether validation completed; its presence alone is not success. Always preserve the process exit status.

| Exit code | Meaning |
|---|---|
| `0` | All required checks completed and no blocking findings exist |
| `1` | Document, profile or graph violations were found |
| `2` | Validation could not complete: invalid arguments, I/O failure, deadline exceeded, changing inputs or another operational failure |

`--timeout` defaults to `30s` and must be positive. For a large corpus, select an explicit deadline such as `--timeout 2m`. Cancellation, build failure, a missing executable or any other nonzero process status must also fail the CI job. Do not use `|| true`, `continue-on-error` or an allowed-failure rule around this command.

## Migrating an existing validation command

`--validate` now means complete validation. It requires a valid profile and no longer silently limits checks to files that were successfully indexed. Document warnings and graph findings can make a previously successful invocation fail.

For a formatting-only workflow, change the invocation to `--validate-docs`. This is a narrower concern, not a reproduction of the old omissions: it validates all selected files and treats document warnings as blocking. Supply a profile when document types must be constrained, and inspect `type_vocabulary_checked` when a profile is optional.

For a profile edit, run `--validate-profile`. For a relationship-only investigation, run `--validate-graph`; invalid or undeclared document types still fail because they make the graph unreliable. The full local/CI command should normally remain `--validate`.

The included pre-commit hook invokes `--validate`, so the stronger behavior also applies to it. Before enabling the hook, choose the intended documentation scope and supply a profile covering that scope. Repository guidance, source README files and native skill metadata are not automatically exempt from a selected Markdown corpus.

## GitLab CI example

Add a job to the existing `.gitlab-ci.yml`, retaining its other jobs, includes, defaults, workflow rules and stages. Use a stage that already exists; the example uses `test`. If existing workflow rules prevent merge-request pipelines, update those rules deliberately while preserving the other required pipeline types.

This source-build example pins the Go image by its verified multi-platform manifest digest. Before using it, set `OKF_MCP_COMMIT` to a reviewed full commit containing this feature, through version-controlled job variables or the repository's CI configuration. It intentionally has no mutable branch or old-release fallback.

```yaml
documentation:
  stage: test
  image: golang:1.26.11-bookworm@sha256:ea47ee45f1284d60f9cc09cb2c3bb4f508c256b640bd8bb30342ff13d1adcb52
  timeout: 10m
  allow_failure: false
  variables:
    GOTOOLCHAIN: local
  rules:
    - if: '$CI_PIPELINE_SOURCE == "merge_request_event"'
    - if: '$CI_COMMIT_BRANCH == $CI_DEFAULT_BRANCH'
  before_script:
    - |
      set -eu
      printf '%s\n' "${OKF_MCP_COMMIT:-}" | grep -Eq '^[0-9a-f]{40}$'
      OKF_BUILD_DIR=$(mktemp -d)
      trap 'rm -rf "$OKF_BUILD_DIR"' EXIT
      git -C "$OKF_BUILD_DIR" init -q
      git -C "$OKF_BUILD_DIR" remote add origin https://github.com/nrkno/okf-mcp.git
      git -C "$OKF_BUILD_DIR" fetch --depth 1 origin "$OKF_MCP_COMMIT"
      git -C "$OKF_BUILD_DIR" checkout --detach FETCH_HEAD
      test "$(git -C "$OKF_BUILD_DIR" rev-parse HEAD)" = "$OKF_MCP_COMMIT"
      mkdir -p "$CI_PROJECT_DIR/.okf-bin"
      (cd "$OKF_BUILD_DIR" && go build -o "$CI_PROJECT_DIR/.okf-bin/okf-mcp" ./cmd/okf-mcp)
      export PATH="$CI_PROJECT_DIR/.okf-bin:$PATH"
  script:
    - ./scripts/validate-docs
```

The `golang:1.26.11-bookworm` digest was obtained from the official Docker Registry and checked against the manifest bytes on 2026-12-03. It pins the build image, not an OKF-MCP release. The example fetches the actual source repository, verifies its detached commit and builds from that checkout; it does not depend on the older module path resolving to a renamed repository. Review and update both the tool source commit and build image together when their requirements change. `GOTOOLCHAIN=local` prevents a newer tool revision from silently selecting another Go toolchain.

An existing digest-pinned image containing the reviewed `okf-mcp` binary can replace the source-build setup. Keep the same `script` command and remove only the now-unnecessary installation steps. If an image is used, it must satisfy the GitLab runner's shell requirements.

Keep the merge-request rule directly in `.gitlab-ci.yml` when adopting the example: GitLab's merge-request pipeline prerequisites are not satisfied solely by a matching rule hidden in an included configuration. Verify the fully merged configuration with GitLab CI Lint and confirm that the existing jobs still appear in their intended pipelines. See GitLab's [merge-request pipeline guidance](https://docs.gitlab.com/ci/pipelines/merge_request_pipelines/), [job rules](https://docs.gitlab.com/ci/jobs/job_rules/) and [container image configuration](https://docs.gitlab.com/ci/docker/using_docker_images/).

## GitHub Actions example

The same repository command can run on pull requests and default-branch pushes. Adapt the branch name to the repository. Set the repository variable `OKF_MCP_COMMIT` to the reviewed full source commit before using this example.

```yaml
name: Documentation
on:
  pull_request:
  push:
    branches: [main]
permissions:
  contents: read
jobs:
  documentation:
    runs-on: ubuntu-latest
    timeout-minutes: 10
    env:
      GOTOOLCHAIN: local
      OKF_MCP_COMMIT: ${{ vars.OKF_MCP_COMMIT }}
    steps:
      - uses: actions/checkout@9c091bb21b7c1c1d1991bb908d89e4e9dddfe3e0 # v7
        with:
          persist-credentials: false
      - uses: actions/setup-go@924ae3a1cded613372ab5595356fb5720e22ba16 # v6
        with:
          go-version: '1.26.11'
          cache: false
      - name: Install pinned validator
        shell: bash
        run: |
          printf '%s\n' "$OKF_MCP_COMMIT" | grep -Eq '^[0-9a-f]{40}$'
          OKF_BUILD_DIR=$(mktemp -d "$RUNNER_TEMP/okf-source.XXXXXX")
          trap 'rm -rf "$OKF_BUILD_DIR"' EXIT
          git -C "$OKF_BUILD_DIR" init -q
          git -C "$OKF_BUILD_DIR" remote add origin https://github.com/nrkno/okf-mcp.git
          git -C "$OKF_BUILD_DIR" fetch --depth 1 origin "$OKF_MCP_COMMIT"
          git -C "$OKF_BUILD_DIR" checkout --detach FETCH_HEAD
          test "$(git -C "$OKF_BUILD_DIR" rev-parse HEAD)" = "$OKF_MCP_COMMIT"
          mkdir -p "$RUNNER_TEMP/okf-bin"
          (cd "$OKF_BUILD_DIR" && go build -o "$RUNNER_TEMP/okf-bin/okf-mcp" ./cmd/okf-mcp)
          printf '%s\n' "$RUNNER_TEMP/okf-bin" >> "$GITHUB_PATH"
      - name: Validate documentation
        run: ./scripts/validate-docs
```

## Adoption evidence and limits

Before calling a repository's gate operational, run its actual pipeline on a controlled violating change, confirm this job fails, then correct the change and confirm it passes. Inspect the executed tool revision, scope, profile and job rules. The examples above are integration guidance; they do not establish that a particular GitLab or GitHub repository has run the gate.

A failing job and a blocked merge are separate claims. Verify the hosting service's required-check or successful-pipeline settings, protected branches and any bypass permissions before claiming that merging is prevented. Merely adding the job does not establish those settings.

Passing establishes the implemented structural checks over the selected files and loaded profile. It does not prove that a source is accepted, that a link represents valid semantic provenance, that a requirement is satisfied, or that code conforms to documentation. Human review and any domain-specific acceptance checks remain necessary. The shared graph's link-extraction boundaries also remain in effect: for example, external links and paths escaping the scan root are not graph references, and unrecognized headings produce untyped edges. See [Configuring an OKF Profile](/docs/okf-profile.md) and [OKF Profile Format](/docs/okf-profile-format.md).
