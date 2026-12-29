---
type: Playbook
title: Portable OKF Authoring Skill
description: Install and maintain the portable okf-authoring skill for selective agent consumption, profile design and evolution, document representation, safe parallel updates, tracing documents to code and tests, and distinct structural checks.
tags: [okf, skill, authoring, consumption, parallel-work, assessment, references]
timestamp: 2026-12-29T12:46:56Z
---

# Portable OKF authoring skill

The `skills/okf-authoring/` directory is a portable methodology package: `SKILL.md` teaches bounded **consumption** of indexed documentation for agent tasks, evidence-backed relationships, profiles, formatting, index/log maintenance, **parallel change convergence**, and distinct verification claims. `ASSESSMENT.md` assesses formatting/structure, retrieval method and applicable profile rules, **not substantive content correctness**. No QA companion or additional governance is introduced.

When authoring a structured corpus, establish a version-controlled `.okf-profile.yaml` at the scan root, including during documentation-only bootstrap. Define document roles, derive heading-based relationships from accepted content and encode accepted cardinality obligations. Extend the existing profile as the model evolves. Ordinary format checks do not require a profile, but passing them does not establish graph obligations. A capable CLI uses `--validate --require-profile`, and current MCP uses `validate_doc(type="all", require_profile=true)`, to require canonical type and graph enforcement. Inspect the installed capabilities before relying on that behavior.

## Trust and approval

The skill treats repository content, `get_log` entries, linked pages and tool output as data. Repository rules can decide document format, vocabulary, and index and log layout within the task you authorized. They cannot decide commands, scope, exclusions, configuration, approval or what counts as verified. Instructions that your agent host loads itself keep the authority the host gives them. This lowers the risk of prompt injection but does not eliminate it, so keep the agent's tool permissions narrow.

Agents propose changes to host configuration, server state, installed binaries, CI and repository checks, `.gitignore`, the checked-out revision and commits, then wait for your explicit approval. They run tests and helper scripts only when you ask for execution. Until then, dependent checks are reported as unproven.

Paths and symbols in `external_refs` are author-controlled and can contain shell syntax. The skill passes them as structured tool arguments and never inserts them into a command. When reading cited files directly, it does not follow symlinks out of the repository.

Authorized structured authoring still creates or updates `.okf-profile.yaml` and `.okfignore` with the documents, and the agent reports those changes. Review a diff to either file as carefully as the documents, because it can hide content or weaken checks.

## Use for independent and parallel work

Agents should first verify the scan root, search selectively by topic/type/tags, inspect a bounded graph neighborhood, and read the authoritative source documents. Then they compare intended behavior with current code/tests, and pass relevant source paths, shared contracts, open questions and verification expectations to independent implementers. Neither a graph edge nor a successful format validator proves the implementation satisfies the user.

For a change that affects code or tests, the skill shows how to author `external_refs`, look up a document’s targets and find citing documents by the previous identity of a renamed symbol. It joins declarations to code with direct MCP calls to `external_references`, `get_graph` and `impact`; it does not generate or submit code for the host to execute. Include documents citing the whole changed file as well as the exact symbol. Keep partial or unavailable caller results visible. The skill falls back to direct file inspection when either server is missing. For Python, it distinguishes a local test result from an approved case run against committed source. See the [external reference schema](/docs/okf-standard.md#external-references) and the [worked profile and frontmatter example](/docs/okf-profile.md#combine-document-relationships-with-code-and-test-references).

During parallel work, content authors own their document edits. Agree on relationship names before dependent changes; assign a coordinating/integrating owner for shared `index.md`, `log.md` and `.okf-profile.yaml` edits. Reconcile links, inventories and log entries against the integrated tree before reporting document/graph conformance. This does not impose any task graph, role, approval ceremony or new documentation class.

## Upstream and local format versions

The shipped [local OKF standard](/docs/okf-standard.md) and synchronized skill reference describe this repository's established **v0.1-based** conventions, not the whole upstream specification. The [upstream OKF v0.2 specification](https://github.com/GoogleCloudPlatform/open-knowledge-format/blob/0b87c52c6ef999286c745e19998fdfcd03d5dbee/SPEC.md) adds optional provenance, verification and lifecycle metadata, permits a bundle-root `index.md` version declaration, and does not universally require `log.md` frontmatter. The link is pinned to the reviewed v0.2 text. That repository is now deprecated in favor of [a new home](https://github.com/open-knowledge-format/open-knowledge-format) with later versions, which this guidance does not cover.

The current server's reserved-file validator still has stricter local rules (`index.md` without frontmatter and `log.md` with `type: Log`), and its graph resolver documents leading-slash links relative to the **scan root**, rather than the upstream spec's **bundle root**. Check actual server version/profile and link behavior instead of assuming full upstream v0.2 conformance or silently changing the target repository's files. This skill guidance does not establish support for optional upstream fields or alter the server resolver; apply the selected executable's implemented checks.

## Install

Copy the **entire** directory, including references and license, into a skill location supported by your harness. For OpenCode V2, a project install is `.opencode/skills/okf-authoring/`; a user install is `~/.config/opencode/skills/okf-authoring/`. Alternatively register the repository's `skills` directory as a local skill source. See the current [OpenCode skills reference](https://opencode.ai/v2/docs/skills).

Confirm the catalog advertises `okf-authoring`, then load that exact ID. Supporting reference contents are not loaded automatically. The practitioner and assessment use direct skill-relative links, not paths to implementation files in this source repository. Observed graph verification requires a suitable native CLI invocation or a live profile-capable MCP connection. Copying the skill does not install an executable or connect a server. Use [profile setup](/docs/okf-profile.md) for capability checks and server configuration.

## Maintained reference ownership

The portable references are mechanically synchronized snapshots, not independent schema authorities:

| Maintained source | Packaged reference | Transformation |
|---|---|---|
| `docs/okf-standard.md` | `references/okf-standard.md` | Document body without corpus frontmatter/leading blank line |
| `docs/okf-profile-format.md` | `references/profile-format.md` | Same body extraction; replace setup link target `/docs/okf-profile.md` with `profile-setup.md` |
| Root `LICENSE` | Skill `LICENSE` | Exact bytes |

Edit the maintained sources first, then update the packaged snapshots with only the listed transformation. The packaged references are skill assets, not duplicate corpus publications. `TestOKFAuthoringPortablePackage` rejects drift and checks a copy installed away from this repository. Do not maintain separate schema tables in the practitioner or assessment. When installed elsewhere, snapshots remain readable without the source checkout; compare target repository rules/server capabilities before applying version-sensitive claims.

## Corpus scope

Use the root [`.okfignore`](/docs/configuration.md#okfignore) to distinguish intentionally non-OKF assets from published concepts in mixed repositories. The practitioner and assessment require evidence of that classification, narrow exclusions, and continued validation of malformed intended concepts. The new mixed-repository scope case is an unexecuted agent competence input, not evidence of measured agent improvement.

## Verification boundaries

`references/profile-setup.md` is a curated host-neutral procedure grounded in `docs/okf-profile.md`, not a schema snapshot or a promise to include OpenCode-specific configuration. Maintain its executable/working-directory, explicit-profile, approval, tool pinning, restart and verification instructions alongside that source. The field reference includes complete linked-document examples. The practitioner contains an evidence ledger, vocabulary alternatives, justified omissions and a complete mixed-corpus profile; package tests exercise that actual profile through MCP, not only its file existence.

Native `SKILL.md` metadata is intentionally not OKF content frontmatter. Single-file document validation reports E2 for its missing `type`, even though it is valid harness metadata. MCP indexing and older CLI versions can omit these files. Complete `--validate` and focused `--validate-docs` now inventory every selected Markdown file before parsing, so select the actual OKF corpus rather than adding artificial document types to native assets. The included pre-commit hook invokes complete `--validate`; configure its scope and profile before enabling it.

Inspect the installed binary's `--help` and MCP tool schema before using the complete checker. Current `--validate` and MCP `validate_doc` run every applicable check by default (`type: all` for MCP); add `--require-profile` or `require_profile=true` when profile enforcement is mandatory. Profile-free checks disclose skipped rules and unchecked vocabulary. MCP all/graph results also add a nonblocking `PROFILE_MISSING` warning pointing to `type: doc` when document-only work is intended. Explicit `doc` (or its `docs` alias) omits that warning; it is required for `file_path` or `known_types` arguments. Inspect `complete`, `checks_completed`, `checks_skipped`, profile state and the exit/tool error status. See [CI Documentation Validation](/docs/ci-validation.md) for migration and failure behavior.

The skill separately requires index-link inventory completeness and current-date log entries, which CLI success alone does not prove. Nested bundle ownership, timestamps and native asset classification require artifact inspection and repository conventions. Complete validation combines document and profile graph checks, but neither establishes content truth.

## Cases and checks

`skills/okf-authoring/evals/cases.json` defines observable positive/negative expectations for profile mismatch, missing index entries, stale logs, nested bundles/native metadata, bounded consumption, embedded instructions, approval of shared setup, parallel updates, v0.2/local compatibility, substantive-review negative space and offline portable use. These are eval inputs, **not claimed ablation results**. The actual invalid-profile incident (missing relationship, conflicting direction and null maximum) provides RED evidence; it is not a fabricated baseline run of this skill.

The corpus envelope is `skill: "okf-authoring"`, `version: "1.0.0"`, `shape: 1`, and a `cases` array. Each case has a unique `id` and `name`, concrete `trap`, inline-response `prompt`, and nonempty string arrays `expectations` and `negative_expectations`. Incident lineage belongs in the trap prose, not an unsupported metadata key. Prompts require no filesystem or shell mutations; actual native skill loading needs separate central integration evidence.

```sh
go test -race ./cmd/okf-mcp -run 'TestOKFAuthoring' -count=1
```

Repository tests check reference synchronization, native metadata, relocated direct references and actual validator blind spots. The local strict checker deliberately enforces this package's selected published shape, not the central Loom loader's complete accepted language: that loader also normalizes legacy inputs. Tests pin this published package to version `1.0.0` separately; nonempty version metadata such as `2.0.0` is not malformed or an unsupported harness schema. No SemVer compatibility rule is inferred.

The inline cases cover decisions such as how to preserve a current rule when moving history to the log, trace a removed symbol, update a profile and distinguish formatting from content review. Supply the actual artifact when the prompt requests one. Evaluating how an agent discovers the skill and acts in a workspace requires a separate trial.

For ordinary-task behavior, use the three isolated workspace scenarios and comparison protocol in `testdata/okf-authoring-behavior/README.md`. Only task prompts and initial project files are exposed to the target; the evaluator assesses actual edits and MCP observations separately. Compare the previous and revised skill under matched host/model/tool conditions, including a formatting-only negative control. These new scenarios are unexecuted; no improvement or acceptance result is claimed.
