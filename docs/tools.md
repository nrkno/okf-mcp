---
type: API Reference
title: MCP Tools Reference
description: Complete reference for the fourteen MCP tools exposed by okf-mcp — list_tags, list_docs, get_doc, validate_doc, get_index, get_log, external_references, and the graph tools (graph_concept, graph_relationships, graph_trace, graph_search, graph_integrity, graph_coverage, graph_context) — including parameters, response shapes, scoring, multi-bundle behavior, and error codes.
tags: [api, tools, list-tags, list-docs, get-doc, validate-doc, get-index, get-log, graph-concept, graph-relationships, graph-trace, graph-search, graph-integrity, graph-coverage, graph-context, external-references, mcp, scoring, match, multi-bundle, bundle, graph]
timestamp: 2026-12-28T00:00:00Z
external_refs:
  - relation: implemented_by
    path: cmd/okf-mcp/external_references.go
    symbol: externalReferencesHandler
  - relation: verified_by
    path: cmd/okf-mcp/external_references_test.go
    symbol: TestMCPExternalReferenceNavigation
---

# MCP Tools Reference

`okf-mcp` exposes navigation and analysis tools over the MCP stdio protocol. Navigation tools rebuild their index on every call; `validate_doc` independently captures and checks the current selected files. Document edits are reflected without restarting the server. Document graph navigation uses the startup-loaded profile. Validation and `external_references` reread the selected profile on each call.

## `list_tags`

Returns a sorted JSON array of all unique tags across every indexed document.

**Parameters:** none.

**Returns:** a JSON string containing a sorted array of tag strings.

**Example response:**

```json
["api", "architecture", "deployment", "mcp", "okf"]
```

**Use case:** call `list_tags` first at the start of a session to discover the vocabulary available in this repository. Use the returned tags to formulate a `get_doc` query.

---

## `list_docs`

Returns a JSON array of every indexed document with its metadata. File content is not included.

**Parameters:** none.

**Returns:** a JSON array of objects, one per indexed document.

**Response object fields:**

| Field | Type | Description |
|-------|------|-------------|
| `title` | string | Document title from frontmatter |
| `description` | string | Document description from frontmatter |
| `tags` | string[] | Document tags from frontmatter |
| `file_path` | string | Relative path from the scan root |
| `bundle` | string | OKF bundle the file belongs to (I-17) — relative path to the nearest ancestor directory containing `index.md`, or the file's immediate parent directory if no ancestor has one |

**Example response (single-bundle repo):**

```json
[
  {
    "title": "Architecture",
    "description": "Internal structure of okf-mcp ...",
    "tags": ["architecture", "scanner", "parser"],
    "file_path": "docs/architecture.md",
    "bundle": "docs"
  }
]
```

**Example response (multi-bundle repo, `--enable-hidden` set):**

```json
[
  {
    "title": "Architecture",
    "description": "Internal structure of okf-mcp ...",
    "tags": ["architecture"],
    "file_path": "docs/architecture.md",
    "bundle": "docs"
  },
  {
    "title": "API Design",
    "description": "API patterns",
    "tags": ["api"],
    "file_path": ".opencode/architecture/api-design.md",
    "bundle": ".opencode/architecture"
  }
]
```

**Use case:** catalogue — see what documents exist and their metadata without fetching full content.

---

## `get_doc`

Finds the best-matching document for a topic query and returns its full content (frontmatter stripped) plus metadata.

### Parameters

| Param | Type | Required | Default | Description |
|-------|------|----------|---------|-------------|
| `topic` | string | **yes** | — | Topic or title to search for |
| `tags` | string[] | no | — | Tag filter — must be a JSON array, not a plain string |
| `match` | string | no | `"and"` | `"and"` = all tags must match; `"or"` = any tag matches |

### Response fields

| Field | Type | Description |
|-------|------|-------------|
| `content` | string | Markdown body of the document (frontmatter stripped) |
| `file_path` | string | Relative path from the scan root |
| `tags` | string[] | Document tags from frontmatter |
| `title` | string | Document title from frontmatter |
| `description` | string | Document description from frontmatter |
| `bundle` | string | OKF bundle the file belongs to (I-17) — relative path to the nearest ancestor directory containing `index.md`, or the file's immediate parent directory if no ancestor has one |

### Scoring

The `topic` string is tokenised (split on non-alphanumeric characters, lowercased, duplicates removed). Each token contributes to a document's score:

| Field matched | Score per token |
|---------------|----------------|
| `title` | **3×** |
| `tags` | **2×** (at most once per token per doc) |
| `description` | **1×** |

The single highest-scoring document is returned. Documents scoring zero or below are not eligible. Ties are broken alphabetically by `file_path` (ascending), making results deterministic.

Tag filtering (when `tags` is provided) is applied before scoring: with `match=and` (default) the document must carry all specified tags; with `match=or` at least one tag must match. Tag comparison is case-insensitive exact match.

### Example response

```json
{
  "content": "# Architecture\n\n## What okf-mcp does\n...",
  "file_path": "docs/architecture.md",
  "tags": ["architecture", "scanner", "parser", "index", "matcher", "mcp", "scoring"],
  "title": "Architecture",
  "description": "Internal structure of okf-mcp ...",
  "bundle": "docs"
}
```

### Error responses

When `get_doc` cannot satisfy the request, it returns a tool result with `IsError: true`. The error message is a plain string:

| Situation | Error message |
|-----------|---------------|
| No OKF-conformant docs found in cwd | `index is empty: no OKF-conformant markdown docs found in cwd` |
| Docs exist but none matched topic/tags | `no document matched topic "<topic>" with tags [<tags>]` |
| `match` param is not `"and"` or `"or"` | `invalid match value "<value>": must be "and" or "or"` |
| `tags` sent as a scalar string | `"tags" must be an array of strings, not a scalar value` |

### Usage pattern

```
1. list_tags                          → discover vocabulary
2. get_doc(topic="deployment")        → retrieve a specific doc
3. get_doc(topic="build", tags=["go"], match="and")  → filtered retrieval
```

---

## `validate_doc`

Runs the shared structural checker and returns an explicit validation outcome. The default `type: all` selects every applicable document, profile and graph check. Select `type: doc` for intentional document-only validation; `docs` remains an accepted alias. `profile` and `graph` select their focused concerns. The corpus is inventoried before parsing, so malformed or missing-type documents cannot disappear from bulk validation. The root [`.okfignore`](/docs/configuration.md#okfignore) is reloaded for each corpus validation and each live navigation rebuild; explicit ignored selections and invalid policies fail. `ignore_file`, `ignored_files` and `ignored_directories` report the policy and observed ignored paths when applicable. `ignore_policy` records successful loading (including optional absence). Profile-only validation does not scan the corpus. It shares the server startup exclusions (`node_modules` by default, additional exact directory names via `--exclude-dir`). Observed pruned paths appear in `excluded_directories`; selecting a path within an excluded directory fails. `checks_not_completed` identifies selected checks prevented by an early failure, distinct from intentionally skipped optional profile rules.

### Parameters

| Param | Type | Required | Default | Description |
|-------|------|----------|---------|-------------|
| `type` | string | no | `all` | `all`, `doc`, `profile` or `graph`; `docs` is an alias for `doc` |
| `file_path` | string | no | — | Single Markdown file with explicit `type: doc` or `docs`, including reserved `index.md` or `log.md`; cannot combine with a corpus `path` |
| `path` | string | no | `.` | Corpus directory inside the server scan root |
| `profile` | string | no | Server selection | Profile override inside the scan root; an explicit missing path fails |
| `require_profile` | bool | no | `false` | Require a valid profile; profile-only validation always requires one |
| `enable_hidden` | bool | no | Server setting | Include hidden descendants except VCS internals |
| `timeout` | string | no | `30s` | Positive validation deadline, such as `30s` or `2m` |
| `known_types` | string[] | no | — | Additional vocabulary restriction with explicit `type: doc` or `docs`; applies to single-file and corpus validation and cannot widen an active profile's canonical vocabulary |

Only an absent automatically discovered profile permits profile-free validation. An existing malformed profile, an inaccessible profile or an explicit missing profile still fails. With no profile, `doc` checks document/reserved-file conformance; `all` also checks inventory, dangling links and orphan advisories. Without a profile, a nonempty `known_types` input still checks that caller vocabulary and sets `type_vocabulary_checked: true`. Typed endpoint restrictions and invariants require a profile. `graph` checks its structural prerequisites but does not require title, description or tags.

A valid reserved-only selection can pass `doc`/`docs` or profile-free `all`/`graph`. Profile-backed `all`/`graph` requires at least one concept document; a corpus selection containing no Markdown files fails in every corpus mode. Profile-only validation does not scan a corpus.

All/graph validation distinguishes concept relationships from ordinary navigation. Declared relationship headings require indexed concept targets; unrecognized headings may link to other existing local files or directories without creating graph edges. Missing local targets still fail, and selected malformed Markdown remains a document error. File fragments resolve to the file without checking section identifiers. See [CI validation scope](/docs/ci-validation.md#scope-and-required-checks).

When a profile is loaded, all/graph validation also reports a nonblocking `untyped_references` warning for each authored link to an indexed concept under an unmapped heading or before any heading. A concept-only profile still enables this check. It does not warn about derived inverse edges or ordinary resource navigation. Inspect the nearest heading and target, and correct the link, heading or profile mapping if a semantic relationship was intended. Ordinary reading links can remain untyped. Explicit doc/docs and profile selection do not run graph diagnostics.

At most two validation workers run per process. `timeout` includes the wait for capacity; timed-out workers retain their slots until the check actually returns. Cancellation is cooperative and cannot forcibly interrupt synchronous filesystem or parser operations. If both workers remain blocked, further requests time out while waiting rather than starting more active checks.

With `all` or `graph`, a missing optional profile adds a `PROFILE_MISSING` finding with `severity: warning` and `blocking: false`. It explains that profile-dependent checks were skipped and points to `type: doc` for intentional document-only validation. This warning alone does not fail the tool: an otherwise clean run returns `status: passed` and `isError: false`. Explicit `doc`/`docs` selection omits this warning but still reports skipped checks. `require_profile: true`, an explicit missing profile, or an existing invalid profile still fails.

### Results and failures

The MCP tool result sets **`isError: true`** when validation reports violations or cannot complete. It retains the report in both JSON text content and `structuredContent`; callers can inspect actionable findings instead of treating a successful tool transport as successful validation. A completed validation failure is a tool-level error, not a JSON-RPC protocol error.

The report uses the same lowercase field names as CLI JSON, including `summary.files`, `summary.errors`, `summary.warnings` and `summary.notifications`. Earlier MCP responses exposed capitalized Go fields and did not mark validation findings as tool errors; update consumers to inspect the new outcome and failure contract. Callers that relied on document-only validation must now send `type: doc` or its `docs` alias, including calls using `file_path` or `known_types`. Omitting `type` selects `all`.

The shared report includes:

| Field | Type | Description |
|-------|------|-------------|
| `type` | string | Selected MCP concern: `all`, `doc`, `profile` or `graph`; preserves `docs` when that alias was supplied |
| `mode` | string | Shared mode: `documents`, `profile`, `graph` or `all`; both `doc` and `docs` map to `documents` |
| `status` | string | `passed`, `violations` or `incomplete` |
| `complete` | bool | All applicable and required checks completed |
| `profile_required` | bool | Missing profile is a failure for this invocation |
| `profile_loaded` | bool | Strict profile validation succeeded |
| `type_vocabulary_checked` | bool | A type vocabulary was checked |
| `checks_completed` | string[] | Checks actually executed |
| `checks_skipped` | array | Unavailable optional checks, each with `check` and `reason` |
| `summary` | object | File, concept, reserved-file, severity and blocking-finding counts |
| `findings` | array | Diagnostics with `code`, `severity`, optional location, `message` and `blocking` |
| `invariant_matches` | array | Concepts selected by each invariant, including zero matches |

The graph and all modes check external file presence and concept targets. Use `file_line` for the 1-based editor position and `relationship_key` for YAML declarations. Markdown link findings include `file`, `target`, `heading` and optional `body_line`, a 1-based line within the Markdown body after frontmatter, including blank lines. This is separate from the existing document-validation `line` field. The CLI labels these locations as `body line N`. In all/graph reports, `untyped_references` appears in `checks_completed` with a loaded profile or `checks_skipped` when the optional profile is missing.

Document errors and warnings block doc/all validation; notifications remain informational. Required dangling, endpoint and invariant findings block graph/all validation regardless of severity. Dangling warnings block even without a profile. Untyped-reference warnings, orphan and supersession findings remain advisories. Untyped-reference and missing-profile warnings contribute to `summary.warnings` without alone causing a failed status or `isError`. Inspect `blocking`, `status` and skipped checks; severity counts alone do not determine success.

### Document validation codes

| Code | Severity | Check | Description |
|------|----------|-------|-------------|
| E1 | Error | Frontmatter present | File missing frontmatter delimiters |
| E2 | Error | Frontmatter and type | Invalid YAML or empty/missing `type` |
| E3 | Error | Reserved-file structure | `index.md` has no frontmatter; `log.md` has valid frontmatter with `type: Log` |
| W1 | Warning | Title present | Missing `title` |
| W2 | Warning | Description present | Missing `description` |
| W3 | Warning | Type in vocabulary | `type` is absent from a required vocabulary |
| W4 | Warning | Tags present | No tags |
| N1 | Notification | Single-tag collection | Only one tag |
| N2 | Notification | Log cross-links | No bundle-relative cross-link in the log body |
| N3 | Notification | Log date order | Log date headings are not reverse chronological |

Operational failures use an incomplete report and `isError: true`. Profile, inventory and graph checks add their own finding codes; see [CI Documentation Validation](/docs/ci-validation.md) for the shared contract.

### Usage pattern

```text
validate_doc(path="docs")
validate_doc(type="doc", path="docs")
validate_doc(type="doc", file_path="docs/new-doc.md")
validate_doc(type="doc", path="docs", known_types=["anchor", "requirement"])
validate_doc(path="docs", require_profile=true)
validate_doc(type="profile")
validate_doc(type="graph", path="docs")
```

Validation reads the current selected profile for each call. Other graph navigation tools continue using the server's startup-loaded profile; restart after profile changes before comparing those projections. Passing establishes structural checks, not substantive truth or semantic satisfaction.

---

## `get_index`

Returns the bundle tree showing all documents and their directory structure. Useful for seeing what files exist without fetching their content.

### Parameters

| Param | Type | Required | Default | Description |
|-------|------|----------|---------|-------------|
| `path` | string | no | — | Relative path to a subtree root. If omitted, returns the full tree. |

### Response — `TreeNode`

| Field | Type | Description |
|-------|------|-------------|
| `name` | string | Filename or directory name |
| `path` | string | Relative path from scan root |
| `type` | string | `"file"`, `"directory"`, or `"reserved"` |
| `doc_type` | string | From frontmatter (e.g. `"Architecture"`), omitted for directories |
| `title` | string | From frontmatter, omitted for directories |
| `bundle` | string | OKF bundle the file belongs to (I-17) — **leaf-only** field: present on `file` and `reserved` nodes, absent on `directory` nodes |
| `children` | TreeNode[] | Child nodes (only present for directories) |

### Example response

```json
{
  "name": ".",
  "path": "",
  "type": "directory",
  "children": [
    { "name": "index.md", "path": "index.md", "type": "reserved", "bundle": "." },
    { "name": "docs", "path": "docs", "type": "directory", "children": [
      { "name": "architecture.md", "path": "docs/architecture.md", "type": "file", "doc_type": "Architecture", "title": "Architecture", "bundle": "docs" },
      { "name": "tools.md", "path": "docs/tools.md", "type": "file", "doc_type": "API Reference", "title": "MCP Tools Reference", "bundle": "docs" }
    ]}
  ]
}
```

### Usage pattern

```
1. get_index                   → full bundle tree
2. get_index(path="docs")     → subtree rooted at docs/
```

---

## `get_log`

Returns structured log entries from the documentation change log (`log.md`). Entries are parsed from the markdown body and returned in reverse-chronological order (newest first).

In a multi-bundle repository, `get_log` aggregates entries from **all** `log.md` files (one per bundle — I-12). Each entry is tagged with the relative path of the `log.md` it came from. Hidden-dir `log.md` files (e.g. `.opencode/architecture/log.md`) are aggregated only when the server was started with `--enable-hidden`; otherwise the visible `log.md` (typically `docs/log.md`) is the only source.

### Parameters

| Param | Type | Required | Default | Description |
|-------|------|----------|---------|-------------|
| `since` | string | no | — | Only return entries on or after this date (YYYY-MM-DD) |
| `action` | string | no | — | Filter by action type (e.g. `"Creation"`, `"Update"`) |
| `limit` | number | no | all | Maximum number of entries to return |

### Response fields

| Field | Type | Description |
|-------|------|-------------|
| `entries` | array | Parsed log entries |
| `note` | string | Present when degraded: `"no log.md found"` or `"log.md has malformed entries"` |

The response does **not** carry a top-level `source` field. In a multi-bundle repository a single top-level value would be ambiguous; the per-entry `source` is the source of truth.

Each entry object:

| Field | Type | Description |
|-------|------|-------------|
| `date` | string | Date of the heading (YYYY-MM-DD) |
| `action` | string | Action type (e.g. `"Creation"`, `"Update"`) |
| `target` | string | Target file path |
| `detail` | string | Full description text |
| `source` | string | Relative path of the `log.md` the entry came from (I-12), e.g. `"docs/log.md"` or `".opencode/architecture/log.md"` |

### Sort order

The merged entry list is sorted with a multi-key comparator (I-12):

1. **Primary:** `date` descending (newest first).
2. **Secondary:** `source` ascending (lexicographic — `.opencode/...` sorts before `docs/...`).
3. **Tertiary:** document order. `sort.SliceStable` preserves the order entries appeared in the source `log.md` for entries that share both date and source.

### Fallback behavior

When no `log.md` is found or one is malformed, `get_log` never silently returns nothing:

| Situation | Response |
|-----------|----------|
| No log.md found in any bundle | `{"entries": [], "note": "no log.md found"}` |
| log.md has malformed entries | Parsed entries returned with `"note": "log.md has malformed entries"` |

### Usage pattern

```
1. get_log                                       → all entries, newest first
2. get_log(since="2026-07-01")                   → entries from July 2026 onwards
3. get_log(action="Creation")                    → only creation entries
4. get_log(limit=5)                              → most recent 5 entries
```

---

## `external_references`

List declarations connecting OKF documents to repository files, code symbols or tests. For example, this document declares its own implementation and integration test in its YAML frontmatter:

```yaml
external_refs:
  - relation: implemented_by
    path: cmd/okf-mcp/external_references.go
    symbol: externalReferencesHandler
  - relation: verified_by
    path: cmd/okf-mcp/external_references_test.go
    symbol: TestMCPExternalReferenceNavigation
```

Each entry requires a `relation` in lower_snake_case starting with a letter and a canonical repository-relative `path` with forward slashes. The optional `symbol` is an exact name understood by the consumer, such as a function or a qualified method. Omit it to declare a file. All values must be nonempty YAML strings without surrounding whitespace or control characters. Duplicate declarations, duplicate fields and unknown entry fields fail document validation with `E2`. The relation vocabulary is independent of the document graph profile.

| Argument | Lookup |
|---|---|
| `document` | Slash-separated, repository-relative path of the source document. |
| `relation` | Authored relation, such as `implemented_by` or `verified_by`. |
| `path` | Repository-relative target path. Use this for inverse lookup from a changed file. |
| `symbol` | Exact target name. Combine it with `path` to disambiguate names across files. |
| `expected_root` | Canonical absolute path of the server working directory. A mismatch fails the request. |

All arguments are optional. Filters use exact, case-sensitive matches and combine with AND. An empty object requests every declaration. To find this document’s targets, call with `{"document":"docs/tools.md"}`. To find documents citing this test, use `{"path":"cmd/okf-mcp/external_references_test.go","symbol":"TestMCPExternalReferenceNavigation"}`.

The structured result and its JSON text equivalent contain `references` and `input_sha256`. Each record has `document`, `relation`, `path` and the optional `symbol`. Results sort by those fields in that order. A supplied `document` must match a slash-separated indexed concept path exactly. Unknown, reserved and wrongly rooted sources return `concept not found` even with other filters. Discover paths with `get_index`. On Windows convert its separators to forward slashes for `external_references` and keep the native indexed path for graph tools. A known document with no matching declarations returns an empty array. Inverse target filters can also return zero matches. The digest fingerprints the captured documentation and graph inputs. A failed capture returns a tool error.

A caller can fetch declarations once, batch-resolve their paths and symbols in a code index for the same checkout, and run the corresponding tests. A declaration records the author’s intent. Resolving the symbol supplies evidence of its existence, and a passing test supplies evidence about the assertions it exercised. These records make no contribution to concept edges or profile cardinality.

## `graph_concept`

Returns metadata and edge counts for a single concept (indexed document) identified by its relative `file_path`.

### Parameters

| Param | Type | Required | Default | Description |
|-------|------|----------|---------|-------------|
| `file_path` | string | **yes** | — | Relative path of the concept document |

### Response fields

| Field | Type | Description |
|-------|------|-------------|
| `file_path` | string | Relative path from the scan root |
| `type` | string | Document type from frontmatter |
| `title` | string | Document title from frontmatter |
| `description` | string | Document description from frontmatter |
| `tags` | string[] | Document tags from frontmatter |
| `bundle` | string | OKF bundle the file belongs to (I-17) |
| `outgoing_count` | int | Number of outgoing relationships |
| `incoming_count` | int | Number of incoming relationships |
| `outgoing_types` | string[] | Sorted unique outgoing relationship types |
| `incoming_types` | string[] | Sorted unique incoming relationship types |

### Error responses

| Situation | Error message |
|-----------|---------------|
| `file_path` missing | `file_path is required` |
| Concept not found | `concept not found: "<path>"` |

---

## `graph_relationships`

Return direct Markdown and [frontmatter relationships](/docs/okf-standard.md#document-relationships) for a known concept. Use `graph_trace` for transitive traversal. Both tools require the exact indexed source path, even on an empty corpus. A known source with no matching links succeeds with empty arrays. A parse failure anywhere in the selected, non-reserved Markdown can hide links. Both tools return an error naming the first affected file. Run `validate_doc` with `type: graph`, correct the source and retry. Discovery tools such as `graph_search` remain available. Plain Markdown and parseable frontmatter without a `type` stay outside the graph. Validate the whole corpus before relying on absence.

For either direction, `file_line` points into the authored source. A YAML link keeps the original `relationship_key`, an empty heading and `line: 0`. For example, a `stories` declaration on file line 8 appears in the target’s incoming list with the same key and file line. A profile without that name supplies the generic inverse `referenced_by`.

### Parameters

| Param | Type | Required | Default | Description |
|-------|------|----------|---------|-------------|
| `file_path` | string | **yes** | — | Relative path of the concept document |
| `direction` | string | no | `"both"` | `"outgoing"`, `"incoming"`, or `"both"` |
| `type` | string | no | — | Filter by relationship type |

### Response fields

| Field | Type | Description |
|-------|------|-------------|
| `outgoing` | array | Outgoing edges (see below) |
| `incoming` | array | Incoming edges (see below) |

Each outgoing edge:

| Field | Type | Description |
|-------|------|-------------|
| `target` | string | Relative path of the target concept |
| `type` | string | Relationship type |
| `heading` | string | Section heading where the link appeared |
| `line` | int | 1-based body line for Markdown, zero for YAML |
| `file_line` | int | 1-based source file line including frontmatter |
| `relationship_key` | string | Original YAML key when declared in frontmatter |

Each incoming edge:

| Field | Type | Description |
|-------|------|-------------|
| `source` | string | Relative path of the source concept |
| `type` | string | Relationship type (inverse of the original edge) |
| `heading` | string | Section heading where the link appeared |
| `line` | int | 1-based body line for Markdown, zero for YAML |
| `file_line` | int | 1-based source file line including frontmatter |
| `relationship_key` | string | Original YAML key when declared in frontmatter |

### Error responses

| Situation | Error message |
|-----------|---------------|
| `file_path` missing | `file_path is required` |
| Unknown source | `concept not found: "<path>"` |
| A document could not be parsed | `incomplete link graph` with the source path and validation guidance |
| Invalid `direction` | `invalid direction "<value>": must be "outgoing", "incoming", or "both"` |

---

## `graph_trace`

Follow relationships transitively upstream/downstream from a known concept.

### Parameters

| Param | Type | Required | Default | Description |
|-------|------|----------|---------|-------------|
| `file_path` | string | **yes** | — | Relative path of the starting concept |
| `direction` | string | **yes** | — | `"upstream"` (incoming) or `"downstream"` (outgoing) |
| `type` | string | no | — | Filter by relationship type |
| `max_depth` | number | no | `5` | Maximum traversal depth, clamped to 1–20 |

### Response fields

| Field | Type | Description |
|-------|------|-------------|
| `start` | string | Starting concept file path |
| `direction` | string | `"upstream"` or `"downstream"` |
| `steps` | array | Reachable concepts in BFS order |
| `total_reachable` | int | Total number of reachable concepts |

Each step:

| Field | Type | Description |
|-------|------|-------------|
| `node` | string | Relative path of the reachable concept |
| `depth` | int | Hop count from the start concept |
| `via_type` | string | Relationship type used to reach this node |
| `path` | string[] | Edge chain as `"source → target"` strings |

### Error responses

| Situation | Error message |
|-----------|---------------|
| `file_path` missing | `file_path is required` |
| Unknown source | `concept not found: "<path>"` |
| A document could not be parsed | `incomplete link graph` with the source path and validation guidance |
| Invalid `direction` | `invalid direction "<value>": must be "upstream" or "downstream"` |

---

## `graph_search`

Find graph concepts by topic/type/tags. Use this when you don't yet know the file path.

### Parameters

| Param | Type | Required | Default | Description |
|-------|------|----------|---------|-------------|
| `query` | string | no | `""` | Search query |
| `type` | string | no | — | Exact-match concept type filter |
| `tags` | string[] | no | — | Tag filter (OR semantics) |
| `limit` | number | no | `20` | Maximum results, clamped to 1–100 |

### Response fields

| Field | Type | Description |
|-------|------|-------------|
| `concepts` | array | Matching concepts, sorted by score desc then `file_path` asc |
| `total` | int | Total number of matching concepts before `limit` |

Each concept:

| Field | Type | Description |
|-------|------|-------------|
| `file_path` | string | Relative path from the scan root |
| `type` | string | Document type from frontmatter |
| `title` | string | Document title from frontmatter |
| `description` | string | Document description from frontmatter |
| `tags` | string[] | Document tags from frontmatter |
| `bundle` | string | OKF bundle the file belongs to (I-17) |
| `score` | number | Text relevance score from `matcher.Score` |

### Scoring

Same weighted-token model as `get_doc`: title 3×, tags 2×, description 1×. Tag-filter failures (score `-1`) are excluded. An empty `query` returns all concepts that pass the type/tag filters with score `0`.

---

## `graph_integrity`

Audit graph structure for dangling links, untyped concept references, orphans, profile violations and superseded dependencies. This inspection tool returns findings without setting `isError` solely because findings exist; use `validate_doc` with `type: all` or `graph` for an explicit validation outcome.

### Parameters

| Param | Type | Required | Default | Description |
|-------|------|----------|---------|-------------|
| `checks` | string[] | no | all | Subset of: `"dangling"`, `"untyped_references"`, `"orphans"`, `"profile_violations"`, `"superseded_deps"` |

`dangling` reports unresolved targets with or without a profile. `untyped_references` reports each authored forward concept link that has no matching heading alias, including links before any heading, only when a navigation profile is loaded. These warnings leave intentional ordinary reading links valid; they do not classify them as profile violations. The `profile_violations` selection includes endpoint and cardinality findings and does not include untyped-reference warnings. Use the reported heading and location to inspect a potentially missing semantic mapping before changing a document or profile.

### Response fields

| Field | Type | Description |
|-------|------|-------------|
| `summary.dangling_refs` | int | Number of dangling-reference findings |
| `summary.untyped_refs` | int | Number of authored untyped concept-reference warnings |
| `summary.orphan_concepts` | int | Number of orphan-concept findings |
| `summary.profile_violations` | int | Number of profile type/cardinality findings |
| `summary.superseded_deps` | int | Number of superseded-dependency findings |
| `summary.total_findings` | int | Sum of all findings |
| `findings` | array | Individual findings (see below) |
| `profile_loaded` | bool | `true` when a navigation profile was loaded, including a concept-only profile or one without relationships/invariants; `false` for the default fallback |

Each finding object:

| Field | Type | Description |
|-------|------|-------------|
| `check` | string | Check name |
| `severity` | string | `"error"`, `"warning"`, or `"notification"` |
| `source` | string | Source file path (or concept path) |
| `target` | string | Target file path, when applicable; the raw authored target for a dangling reference |
| `heading` | string | Heading context, when applicable |
| `file_line` | int | Optional 1-based source file line including frontmatter |
| `relationship_key` | string | Original key for a YAML relationship |
| `body_line` | int | Optional 1-based line within the source Markdown body after frontmatter, including blank lines |
| `message` | string | Human-readable description |

### Error responses

| Situation | Error message |
|-----------|---------------|
| Unknown check in `checks` | `invalid check "<value>": must be one of ...` |

---

## `graph_coverage`

Test whether concepts of one type have a relationship path to another type. The BFS traverses the relationship in both directions so that edges authored from the target side (e.g., `Implementation` → `Requirement`) are discovered when querying from the source side (`Requirement` → `Implementation`).

### Parameters

| Param | Type | Required | Default | Description |
|-------|------|----------|---------|-------------|
| `source_type` | string | **yes** | — | Concept type to start from (e.g. `"Requirement"`) |
| `target_type` | string | **yes** | — | Concept type to reach (e.g. `"Implementation"`) |
| `relationship` | string | no | `""` (all types) | Follow only edges of this type |

### Response fields

| Field | Type | Description |
|-------|------|-------------|
| `source_type` | string | Source concept type |
| `target_type` | string | Target concept type |
| `total_sources` | int | Total number of source-type concepts |
| `covered` | int | Number of source concepts that reach at least one target |
| `uncovered` | int | Number of source concepts that reach no targets |
| `coverage_ratio` | number | `covered / total_sources` (0.0–1.0) |
| `uncovered_items` | array | Source concepts with no path to a target |

Each uncovered item:

| Field | Type | Description |
|-------|------|-------------|
| `file_path` | string | Relative path of the uncovered concept |
| `title` | string | Concept title |
| `nearest_targets` | string[] | Always `[]` for uncovered items |

### Error responses

| Situation | Error message |
|-----------|---------------|
| `source_type` missing | `source_type is required` |
| `target_type` missing | `target_type is required` |

---

## `graph_context`

Return a bounded neighborhood intended for reasoning context when loading the entire graph would be excessive. The result includes the center concept, its immediate neighbors, and optionally one more layer, bounded by `max_results`.

### Parameters

| Param | Type | Required | Default | Description |
|-------|------|----------|---------|-------------|
| `file_path` | string | **yes** | — | Center concept |
| `depth` | number | no | `1` | Neighborhood depth (`1` or `2`) |
| `max_results` | number | no | `100` | Maximum total neighbor entries across all directions and depths (`1`–`1000`) |

### Response fields

| Field | Type | Description |
|-------|------|-------------|
| `center` | object | `{file_path, type, title}` of the center concept |
| `neighbors.upstream` | array | Incoming neighbors as `{file_path, type, via}` objects |
| `neighbors.downstream` | array | Outgoing neighbors as `{file_path, type, via}` objects |
| `depth` | int | Requested depth |
| `total_neighbors` | int | Number of neighbors returned |
| `max_results` | int | Requested budget |
| `truncated` | bool | `true` when the budget was exhausted |

Neighbors are collected deterministically: upstream first, then downstream, alphabetical by `file_path` within each direction. The center concept does not count against the `max_results` budget. At `depth=2`, depth-1 neighbors are collected first, then remaining budget is allocated to depth-2 neighbors.

### Error responses

| Situation | Error message |
|-----------|---------------|
| `file_path` missing | `file_path is required` |
| Concept not found | `concept not found: "<path>"` |
