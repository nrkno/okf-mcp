---
type: Playbook
title: CI Documentation Validation
description: Run profile-driven document and relationship checks locally and in CI, interpret failure exit codes, and adopt the gate without changing existing pipeline behavior.
tags: [ci, validation, profile, graph, relationships, gitlab, github]
timestamp: 2026-12-28T00:00:00Z
---

# CI documentation validation

Use `--validate` to run every applicable structural check. If a profile is present, its vocabulary and relationship constraints are included. If automatic discovery finds no profile, document, reserved-file, inventory and profile-independent graph checks still run, with the unavailable checks explicitly reported. Add `--require-profile` when a missing profile must fail a repository gate. This native command uses the same parser, validator, profile and graph implementation as MCP validation.

`--validate` performs the complete gate. For focused work, select one narrower mode:

| Mode | Checks |
|---|---|
| `--validate` | Complete file inventory, document conformance and graph checks; strict profile validation and profile rules when available |
| `--validate-docs` | Every selected document and reserved file; canonical types when a profile is available |
| `--validate-profile` | Strict profile schema, identifiers and rule references; no corpus scan |
| `--validate-graph` | Indexability, dangling references and orphan advisories; declared types, endpoints, invariants and untyped-reference advisories when a profile is available |

The four modes are mutually exclusive. Graph-only validation does not require a title, description or tags; use complete or document-only validation to check those fields.

## Local command and reusable CI integrations

Run from the repository root:

```sh
# Run applicable checks, even before a profile has been authored.
okf-mcp --validate --path docs --enable-hidden

# Require profile-backed checks for an established repository gate.
okf-mcp --validate --path docs --require-profile --enable-hidden
```

For a repository-owned command, save the following as executable `scripts/validate-docs` and invoke it from that same root:

```sh
#!/bin/sh
set -eu
exec okf-mcp --validate --path docs --require-profile --enable-hidden "$@"
```

Developers and custom CI jobs can then run `./scripts/validate-docs`. The reusable GitHub action and GitLab template below invoke the same native checker through the shared `ci/run-validation.sh` adapter. Both default to `require-profile: 'true'`; set it to `'false'` when a profile-free corpus is intentional. Match their `path`, `profile`, mode, hidden-directory and exclusion inputs to the local command. Select the repository's actual documentation directory; `docs` is an example, not a required name.

The binary must contain the complete validation interface. Check `okf-mcp --help` for all four modes when adopting it. Pin a reviewed release or full source commit containing this feature; older binaries used `--validate` for indexed-document checks alone and cannot provide this gate.

## Scope and required checks

Repository-wide validation includes every selected Markdown file by default. Commit a root [`.okfignore`](/docs/configuration.md#okfignore) for intentional non-OKF material, such as root repository guidance or native skill assets. The same file applies without a profile and in the GitHub Action, GitLab template, and git-hook invocations. Malformed, inaccessible or non-regular policy files make corpus validation incomplete (exit 2); malformed retained documents still produce violations (exit 1). The `ignore_policy` check records successful policy loading, including when the optional file is absent. Profile-only validation does not read it. The `ignore_file`, `ignored_files` and `ignored_directories` fields disclose the applied root file and observed pruned paths, separately from `excluded_directories`. No ignored subtree is enumerated or claimed validated. Explicit ignored file/subtree selection fails, and ignoring a declared relationship target cannot satisfy that relationship.

`--path` selects a directory within the working-directory scan root. It defaults to `.`. Every file with the `.md` extension in that selection, after the explicit corpus exclusions below, is inventoried before parsing. Missing or malformed frontmatter cannot hide a file by preventing it from entering the index. Reserved `index.md` and `log.md` files receive their reserved-file checks and are excluded from graph concepts.

Document validation reports malformed `relationships` or `external_refs` as blocking `E2` findings. Complete and graph checks resolve [document relationships](/docs/okf-standard.md#document-relationships) against the selected concepts. Profile cardinality counts typed header declarations and typed Markdown links. Each occurrence counts.

The `external_targets` check requires each declared file to exist as a regular file under the working root, even when `--path docs` selects a narrower document set. A missing file or directory target produces a blocking `missing_external_target`. An inspection failure makes validation incomplete. A successful lookup of declarations alone proves only what the author wrote.

Profile rules apply to concepts. To also require a specific document to cite a test, use a code-aware policy against the same revision. For example, the code-intel verifier accepts a `required_refs` rule selecting the document and the `verified_by` relation. It checks that the selected declaration is present and resolves the declared targets. Ordinary unittest discovery reports what ran in the local Python environment. For evidence tied to a Git revision, run the approved case against committed source using the code-intel unittest qualifier. See the [worked profile and frontmatter example](/docs/okf-profile.md#combine-document-relationships-with-code-and-test-references) and [MCP lookup arguments](/docs/tools.md#external_references).

Hidden directories remain excluded by default. Pass `--enable-hidden`, as the command above does, to include hidden descendants. VCS internals `.git`, `.hg` and `.svn` are always excluded. The scanner also always excludes descendant directories named `node_modules`, including matching symlink entries. Use repeated `--exclude-dir NAME` to exclude additional exact, case-sensitive directory basenames at any depth; no glob or path syntax is accepted. The CI adapters accept a comma-separated `exclude-dirs` input with the same names. These exclusions are applied before symlink inspection and are shared with MCP indexing and rendering. Validation reports observed dependency/custom pruned paths in `excluded_directories` (omitted when none); the observed list is checked again before completion. Explicitly selecting a path inside an excluded directory fails rather than bypassing the policy. These exclusions do not alter checks on the selected profile or explicitly referenced resources, and a declared relationship to an excluded concept is still dangling. The gate rejects Markdown symlinks (including reserved names), symlinked directories and non-regular Markdown inputs. Unrelated non-Markdown symlinks to non-directory or missing targets are ignored. Only target metadata is inspected to identify directory links; the scanner does not traverse them or read linked file contents. If target metadata cannot be obtained for a reason other than a missing target, the scan fails rather than assuming the link is safe to omit. The selected profile and resources explicitly referenced by documentation retain their own symlink checks. A selection containing no Markdown files is a violation. A valid reserved-only bundle can pass docs validation and profile-free all/graph validation; all/graph with a loaded profile requires at least one concept document. Checks evaluate captured input bytes and compare the file inventory, metadata and content before and after evaluation. This detects observed changes during the run; it is not an atomic filesystem transaction and cannot protect changes after validation. Run CI against an immutable checked-out revision and avoid editing the corpus concurrently.

Paths in findings and root-relative Markdown links remain relative to the working directory. For example, when running from the repository root with `--path docs`, `/docs/anchor.md` still resolves from that repository root. Only the selected corpus supplies graph concepts. Link treatment depends on the nearest heading:

| Link | Graph and validation behavior |
|---|---|
| Target is an indexed concept | Creates a typed relationship when the heading matches the profile, otherwise an `untyped` edge; a loaded profile makes an untyped edge a nonblocking warning |
| Declared relationship heading, target is not indexed | Dangling and blocking, even if a resource, reserved file or out-of-scope document exists at that path |
| Other heading, target is an existing local regular file or directory | Ordinary navigation; no graph node/edge and no contribution to cardinality |
| Other heading, local target is missing | Dangling and blocking |

This permits ordinary links to files such as `../action.yml`, `../templates/validate-docs.yml`, reserved `index.md`/`log.md`, directories and guidance outside the selected corpus but inside the repository root. Choose a scope containing all concept endpoints needed by declared relationships. A malformed Markdown file inside the selection still fails document validation; existing-file navigation cannot hide it from the inventory.

With a loaded profile, complete and graph validation report `untyped_references` for each authored concept link whose nearest heading or YAML key is unmapped, or which has no heading or key. The check also applies to a profile that declares only concept types. Derived inverse relationships and ordinary resource navigation do not produce additional warnings. Inspect the reported source, target, heading and body line: correct a mistaken link or heading, or extend the profile mapping when the link expresses an accepted semantic relationship. Ordinary reading links may remain untyped; do not invent relationship semantics just to silence the warning.

File links such as `anchor.md#acceptance` resolve to `anchor.md`; queries and fragments are removed before path lookup, and URL-encoded path characters are decoded. This checks the file, not whether the section identifier exists. External URLs, fragment-only links and paths escaping the root remain outside graph checks. Filenames beginning with `..`, such as `..example.md`, are ordinary filenames, not parent traversal. Resource lookups remain inside the root, reject symlink components and special files, and recheck captured existence/metadata before success. Resource contents are not parsed or claimed as validated documents.

`--profile` selects an explicit file; otherwise validation looks for `.okf-profile.yaml` in the working directory. Only an absent automatically discovered profile is optional. A missing explicit path, an unreadable file or an existing malformed profile still fails. `--validate-profile` and any invocation with `--require-profile` require a valid profile.

With no optional profile, complete validation checks concept frontmatter delimiters and YAML, a nonempty `type`, title, description and tags, the reserved `index.md`/`log.md` format, the selected-file inventory and dangling graph links. It reports orphan advisories. It cannot validate a closed type vocabulary, typed endpoints or cardinality rules, and does not warn about untyped concept links without a profile vocabulary; `profile_loaded: false`, `type_vocabulary_checked: false` and `checks_skipped` disclose that boundary. Document-only mode runs the same format checks without graph analysis. A profile that appears during validation is a changing input and fails the run.

`index.md` must have no frontmatter; `log.md` must have valid frontmatter with `type: Log`. Log cross-link presence and reverse chronological date order are reported as informational notifications (`N2` and `N3`). These checks do not establish that an index lists every intended document or that a log describes every change; those remain authoring/review obligations.

The complete `--validate` gate performs these checks, including profile-dependent checks when a profile is available or required:

| Check | Blocking result |
|---|---|
| Strict profile loading | Malformed or duplicate YAML, unsupported fields or version, duplicate canonical identifiers, invalid non-integer or out-of-range cardinality, or references to undeclared types or relationships |
| Complete selected-file inventory | Invalid or omitted concept documents, no selected Markdown files, no concept documents for profile-backed all/graph checks, or a mismatch between intended concepts and the graph inputs |
| Document conformance | Error or warning findings, including missing metadata and types absent from the profile's canonical `concept_types` |
| Dangling references | Every dangling-reference finding produced by the shared graph analysis |
| Untyped concept references | None; with a loaded profile, each authored untyped concept link produces a nonblocking warning |
| Relationship endpoints | Every source-type or target-type restriction violation |
| Cardinality invariants | Every violated minimum or maximum, regardless of the invariant's severity label |
| Input consistency | Unreadable inputs, changed inputs during the run, or inability to complete within the deadline |

Document notifications are informational. Untyped-reference, orphan and superseded-dependency findings are reported as nonblocking advisories. Dangling findings have warning severity but are blocking, with or without a profile; untyped-reference warnings are nonblocking. The report's `blocking` field determines whether a finding fails the gate; severity alone does not. Endpoint restrictions and cardinality are checked separately: an edge with an invalid endpoint may still count toward a minimum, but its endpoint finding still fails the gate.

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

JSON output uses `schema_version: 1` and goes to stdout. The `mode` is `all`, `documents`, `profile` or `graph`; `profile_required`, `profile_loaded` and `type_vocabulary_checked` state which profile guarantees apply. `checks_completed` lists executed checks; `checks_skipped` contains `{check, reason}` entries for unavailable optional checks. On incomplete evaluation, `checks_not_completed` lists selected checks that neither completed nor were intentionally skipped, including graph checks prevented by an inventory or document failure. `complete: true` means all applicable and required checks ran, so inspect skipped checks before claiming profile-backed enforcement. Keep the report outside the selected corpus. The `input_sha256` identifies the captured profile, optional `.okfignore` bytes, selected file paths/content, and the paths, existence and kinds of resources consulted by graph resolution. Complete and graph validation include declared external targets in that resource set. Their digest can differ from a render or declaration-only capture of the same checkout. The ignore policy and observed ignored-path membership are rechecked before completion; ignored file contents are not captured or hashed. It does not hash resource contents. A report describes the selected files and rules, findings and whether validation completed; its presence alone is not success. Always preserve the process exit status.

Use `file_line` for editor positions, including the frontmatter. YAML concept links identify the `relationship_key`. Markdown findings also identify `file`, `target`, `heading` and, when available, `body_line`. This optional field counts lines from 1 in the Markdown body after the closing frontmatter delimiter, including blank lines; it is separate from the existing document-validation `line` field. Text reports label it as `body line N`. Complete/graph reports record `untyped_references` in `checks_completed` when a profile is loaded and in `checks_skipped` when the optional profile is absent. Document-only and profile-only modes do not select this graph check. A run with only untyped-reference warnings can therefore return exit `0` with a nonzero warning count.

MCP `validate_doc` defaults to the same all-applicable selection. Use `type: doc` for document-only checks (`docs` remains an alias), including calls with `file_path` or `known_types`. All/graph MCP results add a nonblocking `PROFILE_MISSING` warning when an optional profile is absent, pointing to `type: doc` for intentional document-only work. The warning alone permits a passing result; `isError` reflects blocking findings or inability to complete. CLI/CI reports retain `checks_skipped` without this MCP-specific warning. CI mode strings remain `all`, `documents`, `profile` and `graph`.

| Exit code | Meaning |
|---|---|
| `0` | All applicable and required checks completed and no blocking findings exist |
| `1` | Document, profile or graph violations were found |
| `2` | Validation could not complete: invalid arguments, I/O failure, deadline exceeded, changing inputs or another operational failure |

`--timeout` defaults to `30s` and must be positive. For a large corpus, select an explicit deadline such as `--timeout 2m`. Cancellation, build failure, a missing executable or any other nonzero process status must also fail the CI job. Do not use `|| true`, `continue-on-error` or an allowed-failure rule around this command.

Each process admits at most two active validation workers. The deadline includes waiting for capacity. A timed-out worker retains its slot until it returns, so repeated MCP calls cannot accumulate unbounded active checks. Cancellation is cooperative at file, graph-link and phase boundaries; it cannot forcibly interrupt a synchronous filesystem operation or parser invocation. If both workers are blocked, new requests wait until capacity becomes available or their own deadline expires. The limit does not bound an individual corpus's size or all incoming MCP request goroutines.

## Migrating an existing validation command

`--validate` now means every applicable check and no longer silently limits checks to files that were successfully indexed. Document warnings and graph findings can make a previously successful invocation fail. Add `--require-profile` where repository policy requires profile enforcement even if the profile is accidentally removed.

For a formatting-only workflow, change the invocation to `--validate-docs`. This is a narrower concern, not a reproduction of the old omissions: it validates all selected files and treats document warnings as blocking. Supply a profile when document types must be constrained, and inspect `type_vocabulary_checked` when a profile is optional.

For a profile edit, run `--validate-profile`. For a relationship-only investigation, run `--validate-graph`; missing or malformed types fail, and undeclared types fail when a profile defines the vocabulary. The full local/CI command should normally remain `--validate`.

The included pre-commit hook invokes `--validate`, so the applicable checks also apply to it. Before enabling the hook, choose the intended documentation scope and add `--require-profile` if profile enforcement is mandatory. Repository guidance, source README files and native skill metadata are not automatically exempt from a selected Markdown corpus.

## Reusable GitHub Action

The repository publishes a composite action in [`action.yml`](../action.yml). It builds the validator from the action's own source revision and validates the caller's checked-out repository. Consumers do not need their own Go module or an installed `okf-mcp` binary. The action supports Linux runners and sets up the Go version declared in its pinned `go.mod`; the setup action is pinned by full commit.

This repository's Action workflow also runs complete validation from the repository root (`path: .`), governed by the committed `.okfignore`, with the root profile required and hidden directories enabled. The separate fixture job exercises clean success and deliberate violations; the real-corpus job prevents the published documentation and its governing profile from drifting apart.

Add this job to an existing workflow, or save the example as `.github/workflows/documentation.yml`. Retain the repository's other workflows and required checks. Replace `FULL_40_CHARACTER_COMMIT` with a reviewed immutable commit containing the action, and adapt the default branch name:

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
    steps:
      - uses: actions/checkout@9c091bb21b7c1c1d1991bb908d89e4e9dddfe3e0 # v7
        with:
          persist-credentials: false
      - name: Validate documentation
        id: documentation
        uses: nrkno/okf-mcp@FULL_40_CHARACTER_COMMIT
        with:
          path: docs
          profile: .okf-profile.yaml
          enable-hidden: 'true'
          mode: all
```

A blocking finding fails the action step and job. The `exit-code` output records `0`, `1` or `2` after the validation step runs; do not add `continue-on-error` to the enforcement job. Setup failures also fail the job and may occur before that output exists. The action does not upload reports or request write permissions. Its native JSON report appears in the job log. GitHub documents [composite actions](https://docs.github.com/en/actions/sharing-automations/creating-actions/creating-a-composite-action) and [pinning actions to full commit SHAs](https://docs.github.com/en/actions/security-for-github-actions/security-guides/security-hardening-for-github-actions#using-third-party-actions).

## Reusable GitLab CI template

[`templates/validate-docs.yml`](../templates/validate-docs.yml) is a reusable remote-include template for GitLab 17.0 or later. It uses typed `spec:inputs`, adds one job, and leaves the consumer's `stages`, `workflow`, `default` and existing jobs in place. It is a remote template hosted on GitHub, not a GitLab CI/CD Catalog component.

Add the following to the existing root `.gitlab-ci.yml`, retaining its other includes and jobs. Replace both `FULL_40_CHARACTER_COMMIT` placeholders with the **same** reviewed lowercase 40-character source commit containing the template and shared runner. Use an existing stage; `test` is the default.

```yaml
include:
  - remote: 'https://raw.githubusercontent.com/nrkno/okf-mcp/FULL_40_CHARACTER_COMMIT/templates/validate-docs.yml'
    inputs:
      source-ref: 'FULL_40_CHARACTER_COMMIT'
      path: docs
      profile: .okf-profile.yaml
      enable-hidden: 'true'
      mode: all
      stage: test

# Keep these matching rules in the root file for merge-request pipelines.
# This extends the job from the template; it does not replace its script.
okf-documentation:
  rules:
    - if: '$CI_PIPELINE_SOURCE == "merge_request_event"'
    - if: '$CI_COMMIT_BRANCH == $CI_DEFAULT_BRANCH'
```

GitLab requires a matching merge-request `rules` or `workflow: rules` condition directly in the root `.gitlab-ci.yml`; a condition only in an include does not satisfy that prerequisite. The local job fragment above supplies it without replacing a repository-wide workflow. If existing workflow rules exclude merge requests, update them deliberately while preserving other required pipeline types. Verify the merged configuration and retained jobs with GitLab CI Lint. See GitLab's [input syntax](https://docs.gitlab.com/ci/inputs/), [remote includes](https://docs.gitlab.com/ci/yaml/#includeremote) and [merge-request pipeline prerequisites](https://docs.gitlab.com/ci/pipelines/merge_request_pipelines/).

The template uses `allow_failure: false`, a ten-minute job timeout and an empty `before_script`. Its own rules select merge-request and default-branch pipelines. Choose a unique `job-name` when including it more than once, and use that same name for any local rule override. Names must begin with `okf-`, followed by letters, digits, underscores or hyphens, with a letter or digit immediately after the prefix.

The job fetches `https://github.com/nrkno/okf-mcp.git` into a private temporary checkout, verifies that its detached commit equals `source-ref`, and runs that revision's shared adapter. It builds in this image:

```text
golang:1.26.12-bookworm@sha256:3b99e9aac875be108f84977411858dff8155b1ee26f154a4c025139f7b3353ff
```

The multi-platform digest from Docker Hub’s official Go image pins the build environment independently of the validator source. Use a Linux container executor that honors the job image. A shell executor uses its own toolchain. Review both pins when upgrading. Fetch and build errors fail the job. The job never falls back to a branch or relies on a redirect from the older Go module path.

The declared include inputs are authoritative for the validation invocation. The bootstrap binds them inside the script before fetching source or starting validation, overwriting inherited `OKF_*` values. Pipeline, project, group, instance and dotenv variables cannot select a different `source-ref`, scope, profile, mode or profile requirement. Change these through the include's `inputs` mapping. GitLab resolves inputs while creating the pipeline; mapping them only to job variables would let [higher-precedence CI/CD variables](https://docs.gitlab.com/ci/variables/#cicd-variable-precedence) replace them. This protects input selection from variable precedence; a consumer can still deliberately replace the job's script or other YAML configuration.

## CI inputs and shared execution

Both integrations accept these string inputs:

| Input | Default | Meaning |
|---|---|---|
| `mode` | `all` | `all` maps to `--validate`; `documents`, `profile` and `graph` select the corresponding focused modes |
| `working-directory` | `.` | Validation root relative to the checked-out repository; root-relative document links resolve here |
| `path` | `.` | Documentation directory inside that validation root |
| `profile` | empty | Profile path relative to the validation root, or automatic `.okf-profile.yaml` discovery when empty |
| `require-profile` | `'true'` | Fail when a profile is missing; `'false'` permits applicable checks when automatic discovery finds none |
| `enable-hidden` | `'false'` | `'true'` includes hidden descendants while continuing to exclude VCS internals and dependency/custom directory names |
| `exclude-dirs` | `''` | Comma-separated additional exact directory basenames; `node_modules` is always excluded |
| `timeout` | `30s` | Positive validation deadline; the job timeout separately bounds setup and build |

The GitLab template also accepts `source-ref` (required full commit), `job-name` (default `okf-documentation`) and `stage` (default `test`). The GitHub action's `uses` revision selects its source instead of a separate `source-ref` input. All commit placeholders in these examples must be replaced before use; an older release without these files cannot supply the integrations.

For profile-free CI, leave `profile` empty and set `require-profile: 'false'`. Keeping an explicit missing `profile` path is an error even when the requirement input is false. The default true preserves established CI enforcement when a profile is accidentally deleted. Both variants still validate any profile that is present; an invalid profile never causes a successful downgrade.

For a monorepo, set `working-directory` to the subtree that owns its profile and root-relative links, then select a `path` within it. Working directories and explicitly supplied profiles must resolve inside the caller's workspace. The native checker further constrains the corpus to its validation root. The integrations pass values to the shared adapter through environment variables, and the adapter uses quoted arguments. The GitHub action supplies these variables directly. The GitLab bootstrap reads its compile-time inputs from a quoted here-document with a prefix on each data line, preserving quotes, spaces, dollar signs, backticks and backslashes literally. GitLab input constraints reject line breaks, carriage returns and NUL bytes; these constraints and the prefixes prevent inputs from ending that data block. Runtime variables are not expanded inside an input value.

The shared adapter builds only the selected OKF-MCP source, with `GOTOOLCHAIN=local` and `GOWORK=off`; it does not build the caller's Go project. Temporary source and binary directories are removed when execution ends. The integrations add no report artifacts and do not modify the documentation checkout. Native validation reports go to stdout as JSON and the exit status is preserved. Setup failures and invalid command usage can fail before a JSON report exists; the shared runner reports setup diagnostics on stderr and exits `2`.

On a custom runner, keep the Go executable, `GOCACHE`, `GOMODCACHE` and build temporary directory outside the caller workspace. The adapter uses `RUNNER_TEMP`, then `TMPDIR`, then `/tmp` as its temporary parent and rejects an in-workspace location. An optional `GITHUB_OUTPUT` file must also be outside the workspace. Caller Go workspace and build-flag settings are cleared for the build; only external Go caches and the numeric GitHub output persist.

For a different CI provider, an installed pinned binary can run the local command unchanged. Alternatively, invoke `bash /path/to/pinned/okf-mcp/ci/run-validation.sh` with `OKF_SOURCE_DIR` set to that source checkout, `OKF_WORKSPACE` set to the caller checkout, and `OKF_MODE`, `OKF_WORKING_DIRECTORY`, `OKF_PATH`, `OKF_PROFILE`, `OKF_REQUIRE_PROFILE`, `OKF_ENABLE_HIDDEN` and `OKF_TIMEOUT` corresponding to the inputs above. This entry point requires Linux, Bash, util-linux (`setsid`) and the Go toolchain declared in the pinned source. It preserves the same `0`/`1`/`2` result contract.

## Adoption evidence and limits

Before calling a repository's gate operational, run its actual pipeline on a controlled violating change, confirm this job fails, then correct the change and confirm it passes. Inspect the executed tool revision, scope, profile and job rules. Reusable integration files and local adapter tests do not establish that a consuming GitLab or GitHub repository has run the gate. Confirm its actual pipeline before claiming operational enforcement.

A failing job and a blocked merge are separate claims. Verify the hosting service's required-check or successful-pipeline settings, protected branches and any bypass permissions before claiming that merging is prevented. Merely adding the job does not establish those settings.

Passing establishes the implemented structural checks over the selected files and loaded profile. It does not prove that a source is accepted, that a link represents valid semantic provenance, that a requirement is satisfied, or that code conforms to documentation. Human review and any domain-specific acceptance checks remain necessary. The shared graph's link-extraction boundaries also remain in effect: for example, external links and paths escaping the scan root are not graph references, and unrecognized headings produce untyped edges only to indexed concepts. See [Configuring an OKF Profile](/docs/okf-profile.md) and [OKF Profile Format](/docs/okf-profile-format.md).
