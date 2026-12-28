---
type: Architecture
title: OKF Standard
description: The Open Knowledge Format v0.1 document convention, indexing rules, reserved files, and distinction between validator checks and authoring obligations.
tags: [okf, frontmatter, standard, conventions, index, log]
timestamp: 2026-12-28T00:00:00Z
---

# OKF Standard

## What OKF is

OKF (Open Knowledge Format) v0.1 is a lightweight frontmatter convention for markdown documentation files. It was developed for the NRK Plattform ecosystem. The goal is to make documentation machine-queryable: by embedding structured metadata in a predictable YAML block at the top of each file, tools like `okf-mcp` can index, filter, and rank docs without parsing their prose content.

## Frontmatter schema

Every ordinary OKF content document must begin with a YAML frontmatter block delimited by `---`. Reserved files have their own rules below. Native skill metadata and other non-document assets are not automatically OKF content documents:

```yaml
---
type: Architecture
title: My Document Title
description: One sentence describing what this document covers and when to use it.
tags: [tag-one, tag-two, tag-three]
timestamp: 2026-07-15T00:00:00Z
---
```

| Field | Required | Weight in `get_doc` scoring | Purpose |
|-------|----------|----------------------------|---------|
| `type` | **Required** | — | Classifies the document; missing → omitted from the navigation index and reported as a validation error |
| `title` | Strongly recommended | **3×** | Primary match signal; missing → warning to stderr, still indexed |
| `description` | Strongly recommended | **1×** | Secondary match signal; missing → warning to stderr, still indexed |
| `tags` | Strongly recommended | **2×** | Tag-filtered search; missing → indexed with no tags |
| `relationships` | Optional | — | Links to indexed OKF concepts by repository-relative path |
| `external_refs` | Optional | — | Declares repository files, code symbols and tests associated with this document |
| `timestamp` | NRK convention | — | ISO 8601 timestamp of last significant edit; always include |

The parser checks the frontmatter and looks for a nonempty `type` before it interprets `relationships` and `external_refs`. Graph capture leaves a file without `type` unindexed even if another Markdown format uses that key for unrelated metadata. In an admitted concept, malformed declarations abort strict capture. Explicit document validation checks every selected Markdown file and reports invalid declarations or a missing type as `E2`. The validator also warns about missing retrieval fields and applies separate rules to reserved files. Errors and warnings fail validation. Timestamps and tag-case conventions are authoring requirements only.

### Document relationships

Use a Markdown link when readers need a link in prose. A document can also declare its connections in frontmatter.

```yaml
relationships:
  stories: [docs/stories/first.md, docs/stories/second.md]
  implements: docs/requirements/board.md
```

Map each unique, nonempty string key to a path or a list of distinct paths. Use exact repository-relative paths with forward slashes. Omit leading slashes, dot segments, queries and fragments. Each target must be an indexed concept in the selected corpus. A reserved file or an existing asset cannot satisfy this link.

An exact canonical relationship name in the active profile receives its type, inverse and endpoint checks. Other keys remain visible as `relationship_key` on an `untyped` edge with inverse `referenced_by`. Heading aliases apply only to Markdown. Each declaration and Markdown link counts as a separate occurrence, so avoid repeating a link merely to make it discoverable.

### External references

`external_refs` is a YAML sequence of mappings. Each mapping describes one target in the repository. For example:

```yaml
external_refs:
  - relation: implemented_by
    path: src/parser.py
    symbol: parse_document
  - relation: verified_by
    path: tests/test_parser.py
```

Each entry requires a lower_snake_case `relation` beginning with a letter and a canonical repository-relative file `path` using forward slashes. An optional `symbol` identifies an exact, case-sensitive name within that file. Where a code index resolves the declaration, check which name it indexes for that definition. Omit `symbol` for a file-level declaration. Values must be nonempty YAML strings without surrounding whitespace or control characters. Unknown fields, duplicate fields and repeated identical declarations are errors.

Authors choose the relation independently of the document relationship profile. Complete and graph validation require the declared path to be a regular file in the checkout. Document-only validation checks the declaration shape. A code index or test runner can verify the symbol or behavior. It adds no concept edge or cardinality credit. Call `external_references` with `document` for forward lookup, or with `path` and an optional `symbol` for inverse lookup.

## Type vocabulary

NRK Plattform uses these six `type` values:

| Type | Use for |
|------|---------|
| `Architecture` | System design, component structure, design decisions, invariants |
| `Playbook` | Step-by-step operational procedures, runbooks, how-to guides |
| `Configuration` | Setup instructions, config schemas, environment variables, client registration |
| `API Reference` | Tool parameters, response shapes, error codes, endpoint contracts |
| `Metrics Reference` | Metric names, labels, alert thresholds, SLO definitions |
| `Log` | Reserved for `log.md` — the documentation change log |

**Note:** `Metrics Reference` is intended for services that expose structured numeric metrics (e.g. Prometheus, OpenTelemetry). okf-mcp does not expose metrics, so no example of this type exists in this repository.

Any non-empty type string passes the navigation indexing gate. The vocabulary above is a convention, not an indexing filter. CLI and MCP validation derive the accepted vocabulary from the loaded profile's canonical `concept_types`. MCP document validation, selected with explicit `type: doc` (or `docs`), also accepts an optional `known_types` restriction for single files or a whole corpus; it can narrow but cannot widen a loaded profile's vocabulary. Without either vocabulary source, document format is still checked and the report explicitly discloses that type vocabulary was not checked. Graph validation separately applies the profile's exact relationship endpoint allow-lists.

## Navigation index skip rules

Files are omitted from the navigation index when any of the following apply (applied in order during scanning). Validation independently inventories selected Markdown before the parsing exclusions:

1. **Hidden directory** — directories starting with `.` are skipped by default. `--enable-hidden` permits traversal except VCS internals `.git`, `.hg`, `.svn`, which are always skipped.
2. **OKF-reserved filename** — files named exactly `index.md` or `log.md` are never indexed, regardless of their contents.
3. **Non-markdown extension** — files whose extension is not `.md` are skipped.
4. **No frontmatter** — files that do not begin with `---\n` are skipped silently.
5. **Missing `type` field** — files with frontmatter but no `type` value are skipped silently.

When `title` or `description` is absent, a warning is written to stderr but the file is still indexed:

```
okf-mcp: WARN: docs/auth.md: missing title
okf-mcp: WARN: docs/auth.md: missing description
```

## Reserved filenames

### `index.md`

- **No frontmatter** — this is a hard OKF spec requirement. A frontmatter block in `index.md` will be rendered as literal text.
- List the documents the bundle owns. For a long inventory, group links under tasks or questions that readers bring to the project. A short bundle can use one list. Link to a nested bundle through its index when readers need that route. Keep the current rule or procedure at the destination and the change history in the log.
- Never indexed by okf-mcp (invariant I-4).

### `log.md`

- **Has frontmatter** with `type: Log`.
- Contains a chronological record of changes to the docs bundle.
- Never indexed by okf-mcp (invariant I-4) — it is excluded at the scanner level regardless of its frontmatter.

Keep the rule and its exceptions together in the owning document. For example, the catalog guide might say “Reuse a snapshot for up to ten minutes. After an import, refresh immediately so readers see the new items.”

Add the entry under today’s heading in the governing log. For this server’s `get_log`, put the target path in backticks and follow it with an em dash. Give the reason and link back to the affected section in the detail.

```markdown
## 2026-12-16

**Update**: `docs/catalog.md` — The [refresh rule](/docs/catalog.md#freshness) now requires a fresh snapshot after an import so readers see new items.
```

Keep earlier entries intact. When documenting an older change today, distinguish its original date and source from the date of the documentation edit. Other repositories may use a different log convention.

## Tag formatting conventions

- All tags must be **lowercase**.
- Multi-word tags use **hyphens**, not underscores or spaces: `client-setup`, not `client_setup`.
- Tags are specified as a YAML inline list on a single line: `tags: [tag-one, tag-two]`.
- Avoid redundant tags that duplicate the document title. Tags are match signals, not decorations.

## Cross-link conventions

Give the link a label that names the subject or answers “what will I find there?” A stable identifier can follow the name when readers use it to look something up. Preserve the exact target and the heading used by the relationship profile.

This repository generally uses paths that start with a slash for links between documents. The server resolves these paths from the scan root.

```markdown
[How the server ranks document matches](/docs/architecture.md)
```

An index can link to a file in its own directory by filename. For example, the design index links to `graph-projection.md`. The server resolves that path from the directory containing the index.

## Update obligation

When modifying an existing document:

1. Update the `timestamp:` field to the current date in ISO 8601 format.
2. Add an entry to `docs/log.md` under today's date describing what changed.

When creating a new document: add it to `docs/index.md` and add a creation entry to `docs/log.md`.

These paths name this repository's documentation bundle. In another repository, resolve the affected bundle's index and governing log from its own conventions; nested bundles are not automatically flattened into their parent. Index inventories must reference all applicable owned documents, and change logs must have current-date entries for documentation changes. Existing validation checks index frontmatter and Log metadata plus log-link/order notifications; it does not prove inventory completeness, log currency, timestamps, or substantive content correctness. Inspect those obligations independently.
