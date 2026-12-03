---
type: Configuration
title: OKF Profile Format
description: Complete reference for the .okf-profile.yaml relationship profile used by okf-mcp to classify Markdown links into typed graph edges and enforce graph integrity invariants.
tags: [profile, okf, yaml, schema, graph, relationships, invariants]
timestamp: 2026-12-03T12:12:37Z
---

# OKF Profile Format

For profile setup, start with [Configuring an OKF Profile](/docs/okf-profile.md). Complete linked-document examples are included below.

## 1. What `.okf-profile.yaml` is

`.okf-profile.yaml` is a YAML file at the scan root of an OKF bundle. It is optional for the MCP server and required by complete, profile-only and graph-only CLI validation. It defines a domain-specific relationship vocabulary for the bundle's Markdown documents: which headings classify links into which edge types, what the inverse of each edge is, which concept types may appear on each side of an edge, and what cardinality invariants should hold. `okf-mcp` loads it automatically on startup (auto-discover) or when given an explicit `--profile` flag. In MCP server mode, if no profile is found, `profile.Default()` is used: every link is recorded as an `untyped` edge and no integrity invariants are enforced. CLI validation has the stricter behavior in section 10.

## 2. Top-level schema

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `name` | string | no | Human-readable profile name, logged on load |
| `version` | string | **yes** | MUST be `"1.0"` |
| `concept_types` | list | CLI: **yes**; MCP: no | Canonical document categories; strict CLI loading requires a non-empty vocabulary |
| `relationships` | list | no | Heading → edge-type mappings |
| `invariants` | list | no | Cardinality rules over relationships |

## 3. `concept_types[]`

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `name` | string | CLI: **yes**; MCP: recommended | Canonical concept type name; strict CLI loading requires a unique, trimmed, non-empty name other than `*` |
| `aliases` | string[] | no | Alternative names for the type |

Aliases are stored verbatim and deduplicated; they are **not** normalized like heading aliases. They do not rewrite document frontmatter types or expand relationship allow-lists. Type checks use exact, case-sensitive frontmatter values. The tolerant MCP loader does not enforce unique or non-empty concept names. Strict CLI loading rejects duplicate, empty, untrimmed and wildcard names; complete/document/graph modes use the resulting canonical names to check document types.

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
| `source_type` | string | CLI: **yes**; MCP: no | Type of the node checked, in either direction; use `"*"` explicitly for all types. Strict CLI loading rejects omission; tolerant MCP omission matches an empty type. |
| `relationship` | string | **yes** | Relationship the invariant applies to |
| `direction` | string | **yes** | `"incoming"` or `"outgoing"` |
| `min` | int | no | Minimum required edge count; default `0` |
| `max` | int | no | Maximum allowed edge count; default `0`; `-1` means unlimited; `0` means forbidden |
| `severity` | string | **yes** | `"error"`, `"warning"`, or `"notification"` |

A positive `min` greater than a non-negative `max` is rejected as contradictory. A `max` of `0` (also the omitted default) forbids the relationship in the given direction, while `max: -1` places no upper bound. Use integer, non-negative minima and `-1` or non-negative maxima. Strict CLI loading rejects null, float and other non-integer values; the tolerant MCP loader can coerce values such as null to zero.

Incoming checks count the original forward `relationship` name, not its displayed inverse. For example, to require an incoming `implements` link to a requirement, use `source_type: requirement`, `relationship: implements`, `direction: incoming`. Counts are extracted links, not unique target documents. Descriptions are explanatory and do not override fields.

## 6. How heading classification works

When `okf-mcp` extracts a Markdown link, it records the nearest preceding heading, not a matching ancestor heading. That heading is normalized using the same rules as `heading_aliases` and matched against the profile. If a match is found, the edge is typed with the corresponding relationship. If no match is found, the edge is recorded as `untyped` (per I-25), and type allow-list checks skip it. With no profile loaded, every edge is `untyped` (per I-26).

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

The MCP server resolves the profile in this order:

1. **Explicit `--profile <path>`** — if given, the file must be valid. An invalid explicit path exits code 2.
2. **Auto-discovered `<scan-root>/.okf-profile.yaml`** — if present, it is loaded. An invalid discovered file logs a warning and falls through to the default profile.
3. **`profile.Default()`** — used when no explicit path is given and no `.okf-profile.yaml` exists, or when the discovered file is invalid. All edges are `untyped`.

Profile selection is always logged to stderr.

The scan root is the server process working directory. Explicit relative paths resolve from that directory. One startup-selected profile applies across all scanned bundles; nested bundle profiles are not independently discovered. Restart/reconnect the server after changing the profile; graph rebuilds do not reload it.

`graph_integrity` evaluates type and cardinality constraints; its `profile_violations` filter includes cardinality findings. MCP `validate_doc` checks document conformance separately and supports an explicit single-file `known_types` list; profile declarations do not configure that argument. A binary supporting the complete CLI interface combines these structural checks under `--validate`, with blocking exit statuses and canonical types derived from the profile; see section 10. Earlier binaries used `--validate` for document conformance alone, so inspect the executable rather than inferring capability from the flag name.

The tolerant MCP loader is not a strict, exhaustive schema validator: unknown fields and undeclared concept/relationship references are not all rejected. Keep field names and relationship/type spellings consistent. A loaded profile with neither relationships nor invariants reports `profile_loaded: false` in graph integrity results.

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


## 10. Strict CLI validation

Check `okf-mcp --help` for all four modes before relying on this interface. An installed older binary can expose `--validate` without performing graph checks.

| Mode | Profile and validation behavior |
|---|---|
| `--validate` | Require a strict profile; validate every selected document, canonical types and required graph checks |
| `--validate-docs` | Validate every selected document; use a discovered or explicit strict profile for known types when available |
| `--validate-profile` | Require and validate only the strict profile; do not scan a corpus |
| `--validate-graph` | Require a strict profile; check indexability and declared types, dangling references, endpoint restrictions and cardinality; do not require titles/descriptions/tags |

The modes are mutually exclusive. All except document-only mode require an explicit `--profile` file or cwd's `.okf-profile.yaml`. Document-only mode permits a missing automatically discovered profile and reports `type_vocabulary_checked: false`; it still rejects a missing explicitly requested profile or any existing malformed profile. Invalid profiles never trigger a default-profile fallback in CLI validation.

Strict loading uses the same version `1.0` schema and relationship semantics, with these additional checks:

- Accept exactly one YAML document. Reject duplicate YAML keys and unknown fields, including unrecognized rule extensions.
- Require a non-empty canonical concept vocabulary with unique, trimmed, non-empty names. The wildcard `*` is a selector, not a concept name.
- Require unique relationship names and invariant IDs after their existing name trimming. Reserve the relationship name `untyped` for unclassified links.
- Require every named endpoint type and invariant `source_type` to name a declared concept, or use `*` explicitly. Invariant `relationship` must name a declared forward relationship, even for incoming rules.
- When supplied, require integer `min`/`max` scalar values, `min >= 0`, `max >= -1` and consistent bounds. Existing direction, severity and heading-alias checks also apply.

Concept aliases remain descriptive metadata. They do not add accepted type spellings. New declared types need not have documents yet; graph reports expose invariant match counts so that an unused type is distinguishable from a checked document population. Endpoint-invalid edges can still count toward cardinality, but their endpoint findings independently block complete/graph validation.

For every mode, exit `0` means all selected checks completed without blocking findings; `1` means violations; `2` means invalid usage or inability to complete. Complete/document validation blocks document errors and warnings, while document notifications are informational. Complete/graph validation blocks every required dangling, endpoint and invariant finding regardless of its severity label. Orphan and superseded-dependency findings are reported as nonblocking advisories. The `blocking` field controls whether a finding fails the gate; severity alone does not.

`--format json` emits `schema_version: 1`, the selected `mode`, `complete`, `checks_completed`, `type_vocabulary_checked`, findings and counts. `input_sha256` identifies the captured profile and selected file paths/content; before/after consistency checks do not make the filesystem capture atomic or cover edits after validation. Text output goes to stderr by default. Use `--path` to select the intended corpus inside cwd and `--enable-hidden` for hidden descendants; VCS internals remain excluded. All validation modes use a positive `--timeout`, defaulting to `30s`. A passing structural result does not establish source acceptance, semantic provenance, requirement satisfaction or hosting-service merge protection.
