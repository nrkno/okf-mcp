---
type: Configuration
title: OKF Profile Format
description: Complete reference for the .okf-profile.yaml relationship profile used by okf-mcp to classify Markdown links into typed graph edges and enforce graph integrity invariants.
tags: [profile, okf, yaml, schema, graph, relationships, invariants]
timestamp: 2026-12-29T12:45:07Z
---

# OKF Profile Format

For profile setup, start with [Configuring an OKF Profile](/docs/okf-profile.md). Complete linked-document examples are included below.

## 1. What `.okf-profile.yaml` is

`.okf-profile.yaml` is a YAML file at the scan root of an OKF bundle. It is optional for navigation and profile-independent validation; profile-only checks, explicit paths and profile-required invocations require one. It defines the domain relationship vocabulary: heading classifications, inverses, endpoint types and cardinality invariants. Navigation loads the profile on startup; CLI and MCP validation reread the selected file strictly for each run. With no profile, links remain `untyped`, dangling checks still work, and unavailable profile checks are disclosed. See section 10 for validation behavior.

## 2. Top-level schema

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `name` | string | no | Human-readable profile name, logged on load |
| `version` | string | **yes** | MUST be `"1.0"` |
| `concept_types` | list | Strict validation: **yes**; navigation loader: no | Canonical document categories; strict validation requires a non-empty vocabulary in a present profile |
| `relationships` | list | no | Heading → edge-type mappings |
| `invariants` | list | no | Cardinality rules over relationships |

Strict profile validation rejects unknown keys. Put `external_refs` in a concept's document frontmatter when it names code or tests. Profile relationships and invariants count links between indexed documents. A CI verifier can separately require a declaration with a `required_refs` policy rule. Use the worked project in [Configuring an OKF Profile](/docs/okf-profile.md) to check each rule independently.

## 3. `concept_types[]`

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `name` | string | Strict validation: **yes**; navigation loader: recommended | Canonical concept type name; strict loading requires a unique, trimmed, non-empty name other than `*` |
| `aliases` | string[] | no | Alternative names for the type |

Aliases are stored verbatim and deduplicated; they are **not** normalized like heading aliases. They do not rewrite document frontmatter types or expand relationship allow-lists. Type checks use exact, case-sensitive frontmatter values. The tolerant navigation loader does not enforce unique or non-empty concept names. Strict CLI and MCP validation rejects duplicate, empty, untrimmed and wildcard names; complete/document/graph modes use the resulting canonical names to check document types.

## 4. `relationships[]`

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `name` | string | **yes** | Canonical relationship name (e.g. `"depends_on"`) |
| `heading_aliases` | string[] | **yes** | One or more headings that map to this relationship |
| `inverse` | string | no | Inverse relationship name; defaults to `"referenced_by"` |
| `allowed_source_types` | string[] | no | Allowed source concept types; empty or `["*"]` means any |
| `allowed_target_types` | string[] | no | Allowed target concept types; empty or `["*"]` means any |

### Heading alias normalization

Each heading alias is normalized before it is stored: lowercased, trimmed, and consecutive whitespace collapsed to a single space. For example:

```text
"  DEPENDS   on " → "depends on"
```

### Wildcard semantics

An empty list, a missing field, or a list containing `"*"` means "any type allowed". The fields are lists, not scalar strings. A named list restricts the edge to only those exact concept types. Type violations are reported as warnings by `graph_integrity`; the edges are retained.

### I-31 uniqueness

No two relationships may share the same normalized heading alias. If two relationships claim `"depends on"`, `profile.Load()` rejects the profile with a descriptive error naming the alias and both relationship definitions. Duplicate aliases **within** a single relationship are deduplicated rather than rejected.

### Inverse fallback

If `inverse` is omitted or empty, the runtime inverse for that relationship is `"referenced_by"`.

### Concept relationships and resource navigation

A link to an indexed concept creates a graph edge. Its nearest heading selects a declared relationship, or `untyped` when no heading alias matches. Under a declared relationship heading, the target must be indexed: an existing resource, reserved `index.md`/`log.md`, directory or document outside the selected corpus cannot satisfy the relationship and is reported as dangling.

Under other headings, links to existing local regular files or directories are ordinary navigation and create no graph edges. Missing local targets remain dangling. This permits documentation links to source, configuration and reserved files without turning those resources into concepts or counting them toward invariants. Selected malformed Markdown still fails document validation.

File queries/fragments are removed for resolution, and URL-encoded path characters are decoded. `anchor.md#section` targets the same concept as `anchor.md`; section identifiers themselves are not checked. External and fragment-only links, code examples and paths escaping the scan root remain outside graph checks. Ordinary resource lookups are confined to that root and reject symlink components and special files during blocking validation.

### Source and target: follow the written link

The **source** is the document containing the Markdown link; the **target** is the linked document. Read the forward edge as `source → relationship → target`, not in the order that you happen to query the graph.

For example, given accepted content that a requirement is derived from an anchor, `requirement.md` contains:

```markdown
---
type: requirement
---
# Example requirement

## Derived from

- [Example anchor](anchor.md)
```

The linked `anchor.md` contains:

```markdown
---
type: anchor
---
# Example anchor
```

The forward edge is `requirement.md → derived-from → anchor.md`: source type `requirement`, target type `anchor`. This complete teaching profile represents that direction:

```yaml
version: "1.0"
concept_types:
  - name: anchor
  - name: requirement
relationships:
  - name: derived-from
    heading_aliases: [Derived from]
    inverse: derives
    allowed_source_types: [requirement]
    allowed_target_types: [anchor]
invariants:
  - id: anchor-has-requirement
    description: Each anchor has at least one incoming derivation in this example.
    source_type: anchor
    relationship: derived-from
    direction: incoming
    min: 1
    max: -1
    severity: error
```

`allowed_source_types: [requirement]` accepts only the exact frontmatter value `type: requirement` at the link-containing endpoint; `allowed_target_types: [anchor]` accepts only `type: anchor` at the linked endpoint. `Requirement` or a declared concept alias is not a substitute. Reversing these lists would generate both source- and target-type warnings for this edge, even though the YAML loads. The links remain in the graph.

Querying incoming relationships on `anchor.md` displays the inverse `derives`, pointing back to `requirement.md`. That query does **not** swap the forward relationship's allow-list constraints: they still check requirement as source and anchor as target. An inverse view is not a second authored forward relationship.

The invariant's `source_type` is a separate **checked-node selector**, not `allowed_source_types`. Here `source_type: anchor` selects anchors and counts their incoming `derived-from` links using the forward name. Selecting `requirement` instead would check requirements for incoming links, not check anchors or reverse the edge. This incoming obligation is illustrative; do not impose it unless accepted content requires it.

## 5. `invariants[]`

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `id` | string | **yes** | Short invariant identifier (e.g. `"P1"`) |
| `description` | string | no | Human-readable explanation |
| `source_type` | string | Strict validation: **yes**; navigation loader: no | Type of the node checked, in either direction; use `"*"` explicitly for all types. Strict loading rejects omission; tolerant navigation omission matches an empty type. |
| `relationship` | string | **yes** | Relationship the invariant applies to |
| `direction` | string | **yes** | `"incoming"` or `"outgoing"` |
| `min` | int | no | Minimum required edge count; default `0` |
| `max` | int | no | Maximum allowed edge count; default `0`; `-1` means unlimited; `0` means forbidden |
| `severity` | string | **yes** | `"error"`, `"warning"`, or `"notification"` |

A positive `min` greater than a non-negative `max` is rejected as contradictory. A `max` of `0` (also the omitted default) forbids the relationship in the given direction, while `max: -1` places no upper bound. Use integer, non-negative minima and `-1` or non-negative maxima. Strict CLI and MCP validation rejects null, float and other non-integer values; the tolerant navigation loader can coerce values such as null to zero.

Incoming checks count the original forward `relationship` name, not its displayed inverse. For example, to require an incoming `implements` link to a requirement, use `source_type: requirement`, `relationship: implements`, `direction: incoming`. Counts are extracted links, not unique target documents. Descriptions are explanatory and do not override fields.

## 6. How heading classification works

When `okf-mcp` extracts a Markdown link, it records the nearest preceding heading, not a matching ancestor heading. That heading is normalized using the same rules as `heading_aliases` and matched against the profile. If a match is found, the edge is typed with the corresponding relationship. If no match is found, the edge is recorded as `untyped` (per I-25), and type allow-list checks skip it. With no profile loaded, every edge is `untyped` (per I-26).

With a loaded profile, `graph_integrity` and all/graph validation report a separate `untyped_references` warning for each authored untyped concept link, including a link before any heading. This advisory also applies to concept-only profiles and does not block validation. Derived inverse edges and ordinary resource navigation do not create additional warnings. Inspect the nearest heading, target and body line; correct a mistaken link or heading, or add an accepted semantic mapping when appropriate. Ordinary reading links may remain untyped and should not be reclassified merely to silence the warning. Without a profile, untyped-reference warnings are skipped while dangling checks remain active.

## 7. Worked example

The following is a complete alternative profile for the documentation type vocabulary, annotated with inline comments. It is not the repository's AOS profile; choose the vocabulary that fits your documents:

```yaml
# Human-readable name, logged to stderr when the profile is loaded.
name: "plattform-okf-mcp"

# Profile format version. Only "1.0" is supported.
version: "1.0"

# Concept types mirror the OKF type vocabulary used by the docs bundle.
concept_types:
  - name: "Architecture"
    aliases: ["architecture", "system-design"]
  - name: "Playbook"
    aliases: ["playbook", "runbook", "how-to"]
  - name: "Configuration"
    aliases: ["configuration", "setup"]
  - name: "API Reference"
    aliases: ["api-reference", "reference"]
  - name: "Metrics Reference"
    aliases: ["metrics-reference", "metrics"]
  - name: "Log"

# Relationships map Markdown headings to canonical edge types.
relationships:
  # A general "see also" / reference edge. "Running" catches the
  # deployment.md → configuration.md link under the "Running" heading.
  - name: "references"
    heading_aliases: ["See also", "References", "Related", "Related work", "Running"]
    inverse: "referenced_by"
    allowed_source_types: ["*"]
    allowed_target_types: ["*"]

  # Dependency edge: source depends on target.
  - name: "depends_on"
    heading_aliases: ["Depends on", "Dependencies", "Requires"]
    inverse: "depended_on_by"
    allowed_source_types: ["*"]
    allowed_target_types: ["*"]

  # Implementation edge: source implements a target architecture/config/API.
  - name: "implements"
    heading_aliases: ["Implements", "Implementation of", "Realizes"]
    inverse: "implemented_by"
    allowed_source_types: ["*"]
    allowed_target_types: ["Architecture", "Configuration", "API Reference"]

  # Supersession edge: source replaces a target document.
  - name: "supersedes"
    heading_aliases: ["Supersedes", "Replaces", "Obsoletes"]
    inverse: "superseded_by"
    allowed_source_types: ["*"]
    allowed_target_types: ["*"]

# Integrity invariants enforce cardinality rules over the graph.
invariants:
  - id: "P1"
    description: "Supersession is one-to-one: no document should supersede more than one predecessor."
    source_type: "*"
    relationship: "supersedes"
    direction: "outgoing"
    min: 0
    max: 1
    severity: "warning"
```

## 8. Loading order

The MCP server resolves its navigation profile at startup in this order:

1. **Explicit `--profile <path>`** — if given, the file must be valid. An invalid explicit path exits code 2.
2. **Auto-discovered `<scan-root>/.okf-profile.yaml`** — if present, it is loaded. An invalid discovered file logs a warning and falls through to the default profile.
3. **`profile.Default()`** — used when no explicit path is given and no `.okf-profile.yaml` exists, or when the discovered file is invalid. All edges are `untyped`.

Profile selection is always logged to stderr.

The scan root is the server process working directory. Explicit relative paths resolve from that directory. One startup-selected profile applies across all scanned bundles; nested bundle profiles are not independently discovered. Navigation tools need a server restart/reconnect to use a changed profile; their graph rebuilds do not reload it. An agent asks the user to approve the restart. Validation rereads the selected profile and applies strict checks on every call, including when navigation fell back after an invalid discovered profile.

`graph_integrity` evaluates type and cardinality constraints; its `profile_violations` filter includes cardinality findings. Select `untyped_references` separately to inspect unclassified concept links, or omit `checks` to run all graph diagnostics. Current `validate_doc` defaults to `type: all` and supports focused `doc`, `profile` and `graph` selections using the shared strict checker; `docs` is an accepted alias for `doc`. A loaded profile supplies canonical document types. Single-file `file_path` and additional `known_types` restrictions require explicit doc/docs selection. `type: all` combines conformance and graph checks and reports `isError` on blocking findings. Check installed tool schemas and CLI capabilities: older versions exposed only conformance through `validate_doc` and `--validate`.

The tolerant navigation loader is not a strict, exhaustive schema validator: unknown fields and undeclared concept/relationship references are not all rejected. Keep field names and relationship/type spellings consistent. `graph_integrity` reports `profile_loaded: true` for any successfully loaded navigation profile, including one with neither relationships nor invariants. `false` identifies the default fallback for a missing or invalid discovered profile. The strict validation report likewise marks a successfully validated profile as loaded regardless of whether it defines relationship rules, but additionally requires a non-empty canonical concept vocabulary.

## 9. Shared validation errors

| Error | Cause | Fix |
|-------|-------|-----|
| `unsupported profile version` | `version` is not `"1.0"` | Set `version: "1.0"` |
| `relationship name is empty` | A relationship has no `name` | Add a non-empty `name` |
| `relationship ... has no heading aliases` | `heading_aliases` is empty or missing | Add at least one heading alias |
| `heading alias ... is shared by relationships ...` (I-31) | Two relationships normalize to the same alias | Ensure each normalized alias is unique across all relationships |
| `invariant id is empty` | An invariant has no `id` | Add a non-empty `id` |
| `invariant ... has empty relationship` | Missing or blank invariant `relationship` | Supply the forward relationship name |
| `invariant ... has invalid direction` | `direction` is not `"incoming"` or `"outgoing"` | Use `"incoming"` or `"outgoing"` |
| `invariant ... has invalid severity` | `severity` is not one of the allowed values | Use `"error"`, `"warning"`, or `"notification"` |
| `invariant ... has contradictory cardinality` | Positive `min` exceeds non-negative `max` | Adjust bounds or set `max: -1` for unlimited |


## 10. Strict CLI and MCP validation

Check `okf-mcp --help` for all four modes before relying on this interface. An installed older binary can expose `--validate` without performing graph checks.

| Mode | Profile and validation behavior |
|---|---|
| `--validate` | Validate every selected document and profile-independent graph check; include strict profile, canonical types and relationship rules when available |
| `--validate-docs` | Validate every selected document; use a discovered or explicit strict profile for known types when available |
| `--validate-profile` | Require and validate only the strict profile; do not scan a corpus |
| `--validate-graph` | Check indexability and dangling references; include declared types, endpoints, cardinality and untyped-reference advisories when a profile is present; do not require titles/descriptions/tags |

The modes are mutually exclusive. Complete/docs/graph validation permits an absent automatically discovered `.okf-profile.yaml`; profile-only mode, an explicit `--profile` path or `--require-profile` requires a valid profile. Missing optional profiles are disclosed through `profile_loaded: false`, `type_vocabulary_checked: false` and `checks_skipped`. Existing malformed or inaccessible profiles never trigger a successful downgrade. MCP `validate_doc` selects the same checker through `type` (`all` by default), with corresponding `profile` and `require_profile` inputs. A `type: doc` call (or `docs` alias) supplying `known_types` can check that vocabulary without a profile and reports `type_vocabulary_checked: true`.

MCP all/graph results add a nonblocking `PROFILE_MISSING` warning when an optional profile is absent. It points to `type: doc` for intentional document-only validation; doc/docs selection omits that warning. The warning contributes to `summary.warnings` but does not cause `isError` or a failed status. CLI output discloses skipped checks without this additional warning.

Corpus validation requires selected Markdown files. A valid reserved-only selection can pass docs validation and profile-free all/graph validation; all/graph with a loaded profile requires at least one concept document. This preserves the profile-backed gate against an accidentally emptied corpus.

Strict loading uses the same version `1.0` schema and relationship semantics, with these additional checks:

- Accept exactly one YAML document. Reject duplicate YAML keys and unknown fields, including unrecognized rule extensions.
- Require a non-empty canonical concept vocabulary with unique, trimmed, non-empty names. The wildcard `*` is a selector, not a concept name.
- Require unique relationship names and invariant IDs after their existing name trimming. Reserve the relationship name `untyped` for unclassified links.
- Require every named endpoint type and invariant `source_type` to name a declared concept, or use `*` explicitly. Invariant `relationship` must name a declared forward relationship, even for incoming rules.
- When supplied, require integer `min`/`max` scalar values, `min >= 0`, `max >= -1` and consistent bounds. Existing direction, severity and heading-alias checks also apply.

Concept aliases remain descriptive metadata. They do not add accepted type spellings. New declared types need not have documents yet; graph reports expose invariant match counts so that an unused type is distinguishable from a checked document population. Endpoint-invalid edges can still count toward cardinality, but their endpoint findings independently block complete/graph validation.

For every mode, exit `0` means all applicable and required checks completed without blocking findings; `1` means violations; `2` means invalid usage or inability to complete. MCP `validate_doc` sets `isError: true` for either nonzero outcome and retains the structured report. Complete/docs validation blocks document errors and warnings, while notifications are informational. Complete/graph validation blocks required dangling, endpoint and invariant findings regardless of severity. Dangling warnings block with or without a profile. Untyped-reference warnings, orphan and superseded-dependency findings are nonblocking advisories. The `blocking` field controls gate failure; severity alone does not.

Complete/graph reports record `untyped_references` in `checks_completed` with a loaded profile and in `checks_skipped` when an optional profile is absent. Document-only and profile-only modes do not select graph diagnostics. Link findings carry an optional `body_line`, a 1-based line within the Markdown body after frontmatter, including blank lines. It is separate from the existing document-validation `line` field; text reports label it `body line N`. `graph_integrity` uses the same location and exposes `summary.untyped_refs` for the selected untyped-reference findings.

`--format json` emits `schema_version: 1`, `mode`, `status`, `complete`, `profile_required`, `profile_loaded`, `checks_completed`, `checks_skipped`, `type_vocabulary_checked`, findings and counts. MCP returns the same report as JSON text and `structuredContent`, with the requested `type`. `complete` concerns applicable/required checks, not unavailable optional profile rules. `input_sha256` identifies captured profile and selected file paths/content plus the paths/existence/kinds of ordinary resources consulted by graph resolution. Resource contents are not hashed or validated. Resource metadata and document inputs are rechecked before success; these checks do not make capture atomic or cover later edits. Text CLI output goes to stderr. Use `--path` for the corpus and `--enable-hidden` for hidden descendants; VCS internals remain excluded. A positive `--timeout` defaults to `30s`. Structural success does not establish acceptance, semantic provenance, requirement satisfaction or merge protection.
