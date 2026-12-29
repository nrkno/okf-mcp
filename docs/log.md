---
type: Log
title: Documentation Change Log
description: Chronological record of changes to the docs/ bundle for plattform-okf-mcp.
tags: [changelog, log, okf, multi-bundle]
timestamp: 2026-12-29T13:08:36Z
---

# Directory Update Log

## 2026-12-29

**Update**: `docs/configuration.md` — [Symbolic links](/docs/configuration.md#symbolic-links) describes which links MCP navigation follows. Documents, reserved files and discovered profiles that resolve outside the scan root are now omitted with a stderr warning; previously their content was indexed and returned. Links that stay inside the root still work. The section also lists the remaining limits: symlinked working directories, links into excluded directories, hard links, bind mounts and named pipes. [Architecture](/docs/architecture.md) and `AGENTS.md` record this as invariant I-32, and the [MCP tools reference](/docs/tools.md) and [troubleshooting guide](/docs/troubleshooting.md) cover the resulting responses.

**Update**: `docs/architecture/design/get-doc-response-shape.md` — The [response-shape evaluation](/docs/architecture/design/get-doc-response-shape.md) no longer accepts a crafted symlink as a residual risk, because reads are confined to the scan root.

**Update**: `docs/okf-authoring.md` — The portable skill now joins document references to code with [direct MCP calls](/docs/okf-authoring.md#use-for-independent-and-parallel-work) and no longer has agents submit generated JavaScript for execution. It limits what [repository content can decide](/docs/okf-authoring.md#trust-and-approval), asks for explicit approval before changing shared state, runs tests only on request, and pins the upstream v0.2 specification link.

**Update**: `docs/okf-profile.md` — The [setup guide](/docs/okf-profile.md) states which steps an agent must propose for approval. The [CI example](/docs/okf-profile.md#check-declarations-and-behavior) now fails on unset variables, checks a pinned code-intel revision and asks for a separate reviewer for `bindings.json`. Updated the [profile format](/docs/okf-profile-format.md) restart guidance and the packaged references to match.

**Update**: `docs/okf-standard.md` — Consumers must pass [external reference values](/docs/okf-standard.md#external-references) as structured arguments, never inside a shell command. The [MCP tools reference](/docs/tools.md#external_references) says the same.

## 2026-12-16

**Update**: `docs/okf-authoring.md` — The [evaluation overview](/docs/okf-authoring.md#cases-and-checks) describes what the cases cover. The corpus and package test track the inventory.

**Update**: `docs/okf-standard.md` — The [log example](/docs/okf-standard.md#logmd) shows how to record a change while keeping the current rule and exceptions together. Updated the portable authoring guidance, assessment and exercises to match.

**Update**: `go.mod` — Raised the [minimum Go version](/docs/deployment.md#prerequisites) to 1.26.12 and pinned the [GitLab validation image](/docs/ci-validation.md#reusable-gitlab-ci-template) to the same patch so the job can build with its local toolchain.

## 2026-12-08

**Update**: Group the [documentation index](/docs/index.md) by task and link to the [design records](/docs/architecture/design/index.md). The [authoring conventions](/docs/okf-standard.md) explain how to label links, organize larger indexes and choose a path for a link to a nearby file. The main index now names the architecture guide and the instructions for installing and using the authoring skill.

## 2026-12-07

Updated the [profile example](/docs/okf-profile.md#check-declarations-and-behavior), [portable skill](/docs/okf-authoring.md) and [CI guide](/docs/ci-validation.md) with executable structural and revision-bound unittest checks, whole-file citations and partial impact results.

**Update**: [Portable OKF Authoring Skill](/docs/okf-authoring.md), [OKF Standard](/docs/okf-standard.md) — Teach document-to-code declarations, lookup in both directions and revision-specific interpretation of code and test evidence. The [profile setup example](/docs/okf-profile.md#combine-document-relationships-with-code-and-test-references) and [CI guide](/docs/ci-validation.md) show how to combine document graph rules with code and test references.

**Update**: [OKF Standard](/docs/okf-standard.md) — Document the external-reference extension and preserve concept admission for Markdown that uses that key for unrelated metadata. Exercise forward and inverse lookup and filtered exports on Windows using a real mixed-format corpus.

**Update**: [MCP Tools Reference](/docs/tools.md), [Architecture](/docs/architecture.md), [Configuration](/docs/configuration.md), [CI Documentation Validation](/docs/ci-validation.md), [Graph Rendering](/docs/graph-rendering.md), [Documentation Index](/docs/index.md) — Add declarative file, symbol and test references with forward and inverse lookup, strict validation, and JSON and HTML inspection.

## 2026-12-04

**Update**: [Configuration](/docs/configuration.md), [CI Documentation Validation](/docs/ci-validation.md) — Require exact directory-entry spelling for explicit corpus selections on all platforms, preventing case-insensitive aliases from bypassing exclusions. Describe the actual root-wide documentation gate.

**Update**: [Configuration](/docs/configuration.md#okfignore), [CI Validation](/docs/ci-validation.md), [Graph Rendering](/docs/graph-rendering.md), [OKF Authoring](/docs/okf-authoring.md) — Introduce a root `.okfignore` corpus boundary independent of the profile, disclose ignored paths, capture and recheck the policy, and validate the repository root without treating native Markdown assets as concepts.

**Update**: [CI Documentation Validation](/docs/ci-validation.md), [Configuration](/docs/configuration.md), [Architecture](/docs/architecture.md), [Documentation Graph Rendering](/docs/graph-rendering.md), [MCP Tools Reference](/docs/tools.md), `AGENTS.md` — Prune dependency and explicitly excluded directory names before traversal or symlink inspection; share policy across indexing, validation and rendering, disclose observed exclusions and incomplete checks, and preserve dangling-reference enforcement and strict input safety.

**Update**: [CI Documentation Validation](/docs/ci-validation.md), [MCP Tools Reference](/docs/tools.md), [Configuring an OKF Profile](/docs/okf-profile.md), [OKF Profile Format](/docs/okf-profile-format.md), `AGENTS.md` — Report authored untyped concept references as nonblocking warnings when a profile is loaded, retain blocking dangling warnings with or without a profile, and expose explicit body-line locations for graph link findings. Distinguish loaded concept-only profiles from the navigation fallback, document executed/skipped checks and inspection filters, and preserve intentional untyped reading links and focused document/profile validation.

## 2026-12-03

**Update**: [Documentation Graph Rendering](/docs/graph-rendering.md), `internal/render/html.go`, `internal/render/html/app.js`, `testdata/render-browser/` — Normalize script line endings before CSP hashing and embedding; retain group selection by view and semantic key across filtering; preserve keyboard focus during concept inspection. Add actual CLI/browser regressions for CRLF and bare-CR source builds, changed group positions, removed selections and continued keyboard navigation.

**Update**: [Documentation Graph Rendering](/docs/graph-rendering.md), [Configuration](/docs/configuration.md), [Architecture](/docs/architecture.md), [Documentation Index](/docs/index.md), `README.md`, `AGENTS.md` — Add full, semantic, type overview, bundle and focused graph views; exact vocabulary filters; original/included/excluded counts; and an offline HTML explorer. Preserve the complete schema-1 export and authored provenance while introducing schema-2 selections with a separate display projection. Document capture-before-filter semantics, HTML data visibility, profile requirements and the unchanged separation from validation.

**Update**: [CI Documentation Validation](/docs/ci-validation.md), [Documentation Graph Rendering](/docs/graph-rendering.md), [Architecture](/docs/architecture.md), `internal/scanner/scanner.go` — Ignore unrelated non-Markdown file symlinks in strict corpus scans; preserve rejection of Markdown symlinks, directory links, selected profile symlinks and referenced resource symlinks. Cover the shared scanner and CLI/MCP/render boundaries with regression tests.

**Update**: [Documentation Graph Rendering](/docs/graph-rendering.md), [Architecture](/docs/architecture.md), `cmd/okf-mcp/render.go`, `cmd/okf-mcp/render_test.go` — Keep explicit interruption effective during output publication, including open but undrained pipes, while retaining the capture/rendering timeout scope and partial-artifact warning. Clarify that Mermaid viewers may interpret Markdown, icon tokens and mathematical expressions after graph parsing; JSON retains exact original metadata.

**Creation**: [Documentation Graph Rendering](/docs/graph-rendering.md) — Export the captured documentation graph as Mermaid, plain text, Graphviz DOT or versioned JSON. Document authored-edge semantics, non-concept omissions, strict profile selection, safe output, deterministic ordering, failure behavior and the separation from validation.

**Update**: [Configuration](/docs/configuration.md), [Architecture](/docs/architecture.md), [Documentation Index](/docs/index.md), `README.md`, `AGENTS.md` — Add rendering flags, shared capture and renderer responsibilities, usage examples, and quoted parser warning paths without changing validation or the thirteen MCP tools.

**Update**: [CI Documentation Validation](/docs/ci-validation.md), [Configuring an OKF Profile](/docs/okf-profile.md), [OKF Profile Format](/docs/okf-profile-format.md), [MCP Tools Reference](/docs/tools.md), [Architecture](/docs/architecture.md), `AGENTS.md`, `skills/okf-authoring/references/profile-format.md` — Distinguish indexed concept relationships from ordinary resource navigation; document file-fragment resolution, missing-target failures, captured resource observations and unchanged-input limits. Bound active validation workers while preserving cooperative timeout semantics. Explain authoritative GitLab inputs and the real repository documentation CI gate.

**Update**: `.okf-profile.yaml`, `.github/workflows/action.yml` — Declare the canonical published documentation types alongside the existing engineering vocabulary without weakening relationships or invariants. Run full profile-required validation of this repository's actual documentation through the packaged Action, in addition to the positive and negative fixtures.

**Update**: [MCP Tools Reference](/docs/tools.md), [Configuration](/docs/configuration.md), [Architecture](/docs/architecture.md), [CI Documentation Validation](/docs/ci-validation.md), [Configuring an OKF Profile](/docs/okf-profile.md), [OKF Profile Format](/docs/okf-profile-format.md), [OKF Standard](/docs/okf-standard.md), [Portable OKF Authoring Skill](/docs/okf-authoring.md), `README.md`, `AGENTS.md`, `skills/okf-authoring/` — Make MCP validation default to all applicable checks, document the explicit `doc` selection and retained `docs` alias, and require that selection for single-file and caller-vocabulary inputs. Explain the nonblocking missing-profile warning in MCP all/graph results and its document-only suggestion, while preserving strict profile requirements and CLI/CI mode behavior. Synchronize portable references and examples.

**Update**: [CI Documentation Validation](/docs/ci-validation.md), [MCP Tools Reference](/docs/tools.md), [Configuration](/docs/configuration.md), [Deployment](/docs/deployment.md), [Architecture](/docs/architecture.md), [Configuring an OKF Profile](/docs/okf-profile.md), [OKF Profile Format](/docs/okf-profile-format.md), [Portable OKF Authoring Skill](/docs/okf-authoring.md), `README.md`, `AGENTS.md`, `skills/okf-authoring/` — Make local all/docs/graph validation run applicable checks when automatic profile discovery finds no file, disclose skipped profile rules, and add explicit profile requirements. Keep reusable CI profile enforcement enabled by default with an opt-out input. Document MCP concern selection, shared lowercase reports and tool-level failures, strict profile reload versus navigation caching, reserved-file limits and the empty-corpus boundary. Synchronize the portable profile reference and retain capability checks for older installations.

**Creation**: `action.yml`, `ci/run-validation.sh`, `templates/validate-docs.yml` — Package complete and focused validation as a reusable Linux GitHub Action and an additive GitLab remote-include template. Share one native CLI adapter, pin source/toolchain inputs, preserve nonzero outcomes and keep temporary build files outside the consuming workspace. Update [CI Documentation Validation](/docs/ci-validation.md), [Deployment](/docs/deployment.md), [Configuration](/docs/configuration.md) and `README.md` with consumption examples, input mapping and the distinction between packaged checks and observed pipeline or merge enforcement.

**Update**: [Configuring an OKF Profile](/docs/okf-profile.md), [OKF Profile Format](/docs/okf-profile-format.md), [Portable OKF Authoring Skill](/docs/okf-authoring.md), [Architecture](/docs/architecture.md), `AGENTS.md`, `skills/okf-authoring/` — Reconcile the complete and focused validation modes with server-only behavior, strict profile checks and captured-input reports. Synchronize the portable field reference and teach installed-capability checks before relying on CLI enforcement. Correct only obsolete CLI assumptions in the existing evaluation specifications; no agent evaluation result is claimed.

**Creation**: [CI Documentation Validation](/docs/ci-validation.md) — Document the complete `--validate` gate and focused `--validate-docs`, `--validate-profile` and `--validate-graph` modes, complete selected-file inventory, strict profile vocabulary and rule checks, blocking document/graph findings, input consistency, versioned output and distinct violation/incomplete exit statuses. Include additive GitLab and GitHub examples using a shared repository command and pinned tooling; distinguish structural success from semantic acceptance and hosting-service merge enforcement.

**Update**: [Deployment](/docs/deployment.md), [Configuration](/docs/configuration.md), `README.md`, `docs/index.md` — Make `--validate` request all checks and document the narrower modes, migration from indexed-document-only validation, and the stronger pre-commit behavior. Explain scope, hidden directories, required/optional profile selection, explicit unchecked type vocabulary, timeout and output controls.

**Update**: [Portable OKF Authoring Skill](/docs/okf-authoring.md), `skills/okf-authoring/SKILL.md`, `skills/okf-authoring/ASSESSMENT.md`, `skills/okf-authoring/evals/cases.json`, `testdata/okf-authoring-behavior/` — Distinguish explicitly requested profile competence from independent workspace behavior; add isolated ordinary-authoring scenarios and matched comparison procedure with evaluator-only criteria. Require unique concept/relationship names and invariant IDs and consolidation of equivalent relationship definitions. No live agent evaluation is claimed.

**Update**: `go.mod` — Raised the Go minimum from 1.26.9 to 1.26.11 to address the standard-library vulnerabilities GO-2026-6859 and GO-2026-6809 reported by PR #22 security CI. Verification requires the updated CI run.

**Update**: [Portable OKF Authoring Skill](/docs/okf-authoring.md), `skills/okf-authoring/SKILL.md`, `skills/okf-authoring/ASSESSMENT.md`, `skills/okf-authoring/evals/cases.json`, `cmd/okf-mcp/skill_authoring_test.go` — Teach proactive profile creation during documentation-only project bootstrap, profile evolution, concept types versus topics and records, maintenance of accepted relationships and invariants, and distinct enforcement checks. Add three behavioral eval specifications; preserve the existing server schema and formatting-only scope. No agent evaluation or server behavior change is claimed.

## 2026-10-14

**Update**: [Portable OKF Authoring Skill](/docs/okf-authoring.md), `skills/okf-authoring/SKILL.md`, `skills/okf-authoring/ASSESSMENT.md`, `skills/okf-authoring/evals/cases.json`, `cmd/okf-mcp/skill_authoring_test.go`, `docs/index.md` — Added bounded context consumption, shared-document integration guidance and three negative/positive eval specifications; distinguished local v0.1-based validation from upstream OKF v0.2 format rules. This is skill/documentation work, not a server behavior change or a claim of live eval success.

## 2026-10-10

**Update**: `skills/okf-authoring/evals/cases.json`, `cmd/okf-mcp/skill_authoring_test.go` — Removed unsupported midnight-only timestamp and mandatory profile-name oracle constraints. Rubrics accept supported scenario-date ISO timestamps and optional profile names while retaining required version, valid inline artifacts, preserved content/history and inventory checks. Added an editorial rubric regression, not a model-judge execution or live usefulness result.

**Update**: [Portable OKF Authoring Skill](/docs/okf-authoring.md), [OKF Profile Format](/docs/okf-profile-format.md), `skills/okf-authoring/`, `cmd/okf-mcp/skill_authoring_test.go`, `cmd/okf-mcp/profile_docs_test.go` — Added practical mixed-corpus vocabulary selection and justified omissions, artifact-focused fair inline evals, portable profile setup, and real-MCP walkthrough regressions. Separated published package version/shape checks from central loader support; formatting-only assessment unchanged. No live paid ablation or native integration result is claimed.

**Update**: [Portable OKF Authoring Skill](/docs/okf-authoring.md), `skills/okf-authoring/evals/cases.json`, `cmd/okf-mcp/skill_authoring_test.go` — Corrected the eight-case corpus to the supplied skill/version/shape and named trap/prompt/positive-negative contract, preserved scenario IDs and incident lineage, and added strict artifact and malformed-contract tests. Inline-response cases require no mutation; these checks do not claim live agent ablation or native integration results.

**Update**: [OKF Profile Format](/docs/okf-profile-format.md), `skills/okf-authoring/` — Added directional source/target teaching, exact type allow-lists, incoming checked-node selectors and inverse-query distinctions; retained synchronized portable references and formatting-only assessment. Added positive/negative eval specifications and real-MCP example regressions, not an agent-ablation result.

**Creation**: `skills/okf-authoring/`, [Portable OKF Authoring Skill](/docs/okf-authoring.md) — Added practitioner methodology, formatting-only assessment, synchronized direct reference snapshots, license and positive/negative eval specifications. No agent-ablation baseline is claimed.
**Creation**: `cmd/okf-mcp/skill_authoring_test.go` — Verified portable reference synchronization and relocated links, native metadata separation, and positive/negative artifact cases exposing index-completeness, log-currency and skipped-file limits of implemented validation.
**Update**: [OKF Standard](/docs/okf-standard.md), `docs/index.md`, `README.md`, [Deployment](/docs/deployment.md) — Clarified actual validator checks versus authoring obligations, native metadata and indexed-corpus boundaries; the existing pre-commit hook is unchanged.

**Update**: `internal/graph/graph.go`, `cmd/okf-mcp/context_depth_test.go` — Bounded `graph_context` depth-2 expansion to the original depth-1 frontiers; added real-MCP mixed-direction and mirrored depth/budget regressions for the third-hop leak found during independent review.

**Update**: `.okf-profile.yaml` — Preserved the main-branch AOS vocabulary; repaired its requirement-source invariant with explicit `relationship: derived-from`, outgoing direction, and unlimited `max: -1`.
**Update**: `docs/okf-profile.md`, `docs/okf-profile-format.md`, `docs/configuration.md`, `docs/index.md`, `README.md` — Reconciled recovered profile support with repository setup guidance; removed inert-template claims, corrected schema defaults/alias semantics, and separated document conformance from graph validation.
**Update**: `go.mod` — Raised the Go minimum from 1.26.6 to 1.26.9 to include the standard-library fixes reported by PR20 security CI, which selects its toolchain from this file.
**Update**: `docs/architecture.md`, `AGENTS.md` — Removed stale no-profile/no-config descriptions from adjacent current-reality guidance.
**Creation**: `cmd/okf-mcp/profile_docs_test.go` — Exercised published YAML/Markdown and the root AOS profile through the real MCP pipe, including inverse queries, missing sources, wrong target types, nearest-heading classification, and separate document validation.

## 2026-09-01

**Creation**: `docs/okf-profile-format.md` — complete schema reference for `.okf-profile.yaml`, including concept types, relationships, invariants, heading classification, worked example, loading order, and validation errors.
**Update**: `README.md` — tool count bumped to thirteen, `--profile` flag documented, permissions updated to all thirteen tools, and new Graph tools + Profile sections added.
**Update**: `docs/index.md` — added link to the OKF Profile Format reference.

## 2026-08-31

**Update**: `cmd/okf-mcp/main.go` — `WithInstructions` graph sentence rewritten as a workflow guide; updated `graph_relationships`, `graph_trace`, `graph_search`, `graph_integrity`, `graph_coverage`, and `graph_context` tool descriptions to emphasize when to use each tool and how to discover relationship types from the active profile.
**Update**: `docs/tools.md`, `docs/configuration.md`, `docs/architecture.md` — synced graph tool descriptions and `WithInstructions` guidance.
**Update**: `internal/profile/profile.go` — empty/nil `allowed_source_types` or `allowed_target_types` on a relationship is now treated as "any type allowed" (wildcard), matching the intuitive semantics for minimal profiles.
**Update**: `internal/graph/graph.go` — the `superseded_deps` integrity check identifies supersession relationships from profile invariants whose `relationship` name contains `"supersede"` (case-insensitive) and whose `direction` is `"outgoing"`. This works with the design's canonical P3 shape (`max: 1`) as well as `max: 0` and any other cardinality, and avoids misclassifying non-supersession relationships that happen to have a bounded outgoing cardinality. If no such invariant is present, the check is skipped to avoid false negatives.
**Update**: `internal/graph/graph_test.go` — added `TestBuildSupersededRels` covering canonical `max: 1`, `max: 0`, case-insensitive match, supersede-variant names, and non-supersession exclusions; updated renamed-relationship supersession test to use a relationship name containing `"supersede"`; added `TestIntegrity_SupersededMaxOne` for the canonical P3 shape.
**Note**: `docs/architecture/design/graph-projection.md` still describes the old hard-coded `"supersedes"` superseded-dependency behavior. Edits to `docs/architecture/**` are not permitted in this session; update when the directory is writable.
**Update**: `AGENTS.md` — recorded invariants I-20 through I-31; added `internal/graph`, `internal/linkextract`, and `internal/profile` to the package table; updated overview and key-documentation summary to reflect thirteen tools.
**Update**: `docs/architecture.md` — documented `internal/graph`, `internal/linkextract`, and `internal/profile`; added the graph-projection data model and profile-loading sections; extended the invariants table to I-1→I-31.
**Update**: `docs/tools.md` — documented `graph_integrity`, `graph_coverage`, and `graph_context`; updated frontmatter and intro to reference all thirteen tools and seven graph tools.
**Update**: `docs/configuration.md` — added permission strings for `graph_integrity`, `graph_coverage`, and `graph_context`; updated auto-registration tool list to all thirteen tools.
**Update**: `docs/index.md` — updated the MCP Tools Reference link to note all thirteen tools and the seven graph tools.
**Note**: `docs/architecture/design/graph-projection.md` states that the `internal/index.New()` signature change affects 9 call sites, but the actual count is 29. Flagged here per scope; the design doc was not edited.
**Creation**: `graph_concept` MCP tool — returns metadata and edge counts for a single concept by relative `file_path`.
**Creation**: `graph_relationships` MCP tool — returns outgoing and incoming relationships for a concept, with optional `direction` and `type` filters.
**Creation**: `graph_trace` MCP tool — BFS traversal of upstream or downstream relationships from a starting concept, with optional `type` filter and `max_depth` clamped to 1–20.
**Creation**: `graph_search` MCP tool — text search over indexed concepts using the existing weighted-token scorer, with optional `type`/`tags` filters and `limit` clamped to 1–100.
**Update**: `cmd/okf-mcp/main.go` — added `--profile` CLI flag; profile loading follows the order explicit flag → auto-discovered `.okf-profile.yaml` in scan root → default profile. An invalid explicit path exits code 2; an invalid discovered file logs a warning and falls back to default. Profile selection is always logged to stderr.
**Update**: `docs/tools.md` — documented the four new graph navigation tools (`graph_concept`, `graph_relationships`, `graph_trace`, `graph_search`).
**Update**: `docs/configuration.md` — documented the `--profile` flag, profile resolution order, exit-code behaviour, and added the four new graph tool permission strings.

## 2026-07-23

**Update**: `cmd/okf-mcp/main.go` — `WithInstructions` string rewritten to lead with use cases (documentation, code definitions, architecture design, decision records, reports) so any agent that hits a documentation-adjacent question routes to okf-mcp before reading files directly; per-tool guidance updated to reflect 0.4.0 behavior (`get_index` first to discover tree + bundles, `bundle` field on responses, per-entry `source` on `get_log`, `--enable-hidden` for multi-bundle repos, VCS always-skip).
**Update**: `docs/architecture.md` — `WithInstructions` auto-registration section rewritten to match the new instructions language (use-case-led, `get_index` first, bundle-aware, hidden-dir note).
**Update**: `docs/configuration.md` — Auto-registration section rewritten to match the new instructions language (tools reordered, bundle/hidden-dir context added).
**Update**: `cmd/okf-mcp/main.go` — added `--enable-hidden` CLI flag; threaded through `index.New` in both the MCP server path and the `--validate` path so hidden-dir OKF bundles (e.g. `.opencode/architecture/`) become first-class indexable bundles.
**Update**: `cmd/okf-mcp/main.go` — `get_log` response now aggregates entries from all `log.md` files in the index (multi-bundle), each entry tagged with its source; top-level `source` field removed (the prior first-wins behavior was a latent bug that silently dropped non-first `log.md` entries).
**Update**: `cmd/okf-mcp/main.go` — `list_docs`, `get_doc`, and `get_index` response shapes now include a `bundle` field on each doc and on every leaf tree node; the field is the relative path to the nearest ancestor directory containing `index.md` (or the file's immediate parent directory as fallback).
**Update**: `internal/scanner/scanner.go` — added `ScanOptions{EnableHidden}` parameter, VCS always-skip list (`.git`, `.hg`, `.svn`).
**Update**: `internal/index/index.go` — added `Bundle` field to `parser.Doc` and `TreeNode`, added `resolveBundle` function that walks the directory tree to find the nearest ancestor `index.md`; `index.New` now accepts `scanner.ScanOptions`.
**Update**: `AGENTS.md` — invariants I-5 and I-12 restated; I-17, I-18, I-19 added (5 invariants amended/added, 14 preserved).
**Update**: `docs/architecture.md` — added `Multi-bundle support` section (flag, bundle resolution, multi-log aggregation); scanner and index sections reflect `ScanOptions` and the `Bundle` field; invariants table extended to I-1→I-19.
**Update**: `docs/configuration.md` — added `CLI flags` section documenting `--validate`, `--path`, and `--enable-hidden`; VCS always-skip list and the byte-identical-when-off default are explicit.
**Update**: `docs/tools.md` — `list_docs`, `get_doc`, and `get_index` response shapes include `bundle`; `get_log` per-entry `source` documented, top-level `source` removal noted, sort-order tiebreak (date desc → source asc → document order) explicit.
**Update**: `cmd/okf-mcp/main_test.go` — `TestGetLog_SameSourceTiebreak` exercises the tertiary tiebreak (document order for same-date same-source entries); `TestGetLog_Filtered` switched from typed `logparser.LogEntry` to generic `[]map[string]any` so the per-entry `source` is observable through the filter; `TestGetLog_MissingLog` removed (subsumed by `TestGetLog_NoLogMd`); `TestCLI_Validate_HiddenBundle` exercises `--validate --enable-hidden` end-to-end via `exec.Command`.

## 2026-07-19

**Update**: `cmd/okf-mcp/main.go` — `WithInstructions` string now mentions all six tools (added `validate_doc`, `get_index`, `get_log`), not just `list_tags` and `get_doc`.
**Update**: `docs/configuration.md` — auto-registration section lists all six tools in the injected instructions.
**Update**: `docs/architecture.md` — `WithInstructions` auto-registration section mentions all six tools.

## 2026-07-18

**Creation**: `validate_doc` MCP tool — validates OKF-conformant documents with error/warning/notification findings (E0–E3, W1–W4, N1).
**Creation**: `get_index` MCP tool — returns the bundle tree showing all documents and their directory structure.
**Creation**: `get_log` MCP tool — returns structured log entries from the documentation change log with date/action/target filters.
**Creation**: `--validate` CLI flag — validates OKF docs and exits with code 0/1/2 without starting the MCP server.
**Creation**: pre-commit hook — `.githooks/pre-commit` validates the entire bundle before each commit.

## 2026-07-16

**Update**: `docs/okf-standard.md` — added clarifying note after type vocabulary table that `Metrics Reference` is for services exposing numeric metrics and no example exists in this repo.

## 2026-07-16

**Creation**: `docs/troubleshooting.md` — initial creation: common issues and solutions covering empty index, document not found, frontmatter warnings, permission errors, wrong directory, and missing binary.

## 2026-07-15

**Creation**: `docs/architecture.md` — initial creation: internal package structure, design invariants, scoring model.
**Creation**: `docs/configuration.md` — initial creation: MCP host registration, opencode and Claude Desktop examples, permission strings.
**Creation**: `docs/okf-standard.md` — initial creation: OKF frontmatter schema, type vocabulary, skip rules, authoring conventions.
**Creation**: `docs/deployment.md` — initial creation: build, install, run, test, and release procedures.
**Creation**: `docs/tools.md` — initial creation: complete reference for list_tags, list_docs, and get_doc.
