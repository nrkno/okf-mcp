# okf-mcp

An MCP server that makes OKF-conformant documentation queryable by agents.

## Overview

`okf-mcp` runs as a stdio MCP server alongside your existing MCP host. On every tool call it scans the working directory recursively, builds an in-memory index from the YAML frontmatter of every conformant markdown file it finds, and serves fourteen tools — six core tools (`list_tags`, `list_docs`, `get_doc`, `validate_doc`, `get_index`, `get_log`), seven graph tools (`graph_concept`, `graph_relationships`, `graph_trace`, `graph_search`, `graph_integrity`, `graph_coverage`, `graph_context`), and `external_references` for declared code and test references — so agents can look up docs and navigate relationships between them without traversing the file tree themselves.

The index is rebuilt on each call, so newly added or updated documents are reflected. The optional `.okf-profile.yaml` is loaded at startup to classify relationships and check graph constraints. No database or file watcher is required. See [Configuring an OKF Profile](docs/okf-profile.md) for repository setup and OpenCode examples.

To connect a requirement to an architecture document, its implementation and a test, follow the [worked profile and frontmatter example](docs/okf-profile.md#combine-document-relationships-with-code-and-test-references). It shows which file owns each relationship and how to query the result.

**Frontmatter quality is a functional requirement.** A missing or vague `description` means the wrong document gets returned, or none at all. Treat `title`, `description`, and `tags` as part of the feature, not optional metadata.

For reusable agent methodology, install the [portable OKF authoring skill](docs/okf-authoring.md). It includes a formatting-focused assessment and synchronized direct reference material without requiring this source checkout after installation.

Use a repository-root [`.okfignore`](docs/configuration.md#okfignore) to keep ordinary Markdown, native skill assets and generated documents outside the OKF corpus. Indexing, validation and rendering apply the same policy, including in CI.

For blocking local and CI checks, use the native [profile-driven validation command](docs/ci-validation.md). It validates the complete selected Markdown corpus and reports document, profile and graph violations through process exit codes, without an MCP client or agent.

Reusable CI integrations are included: a [GitHub Action](action.yml) consumed with `uses: nrkno/okf-mcp@<full-commit>` and a [GitLab remote-include template](templates/validate-docs.yml). Both build pinned validator source and default to complete validation with `require-profile: 'true'`. Set that input to `'false'` for an intentional profile-free corpus. See the [integration guide](docs/ci-validation.md#reusable-github-action) for inputs, immutable pins and additive pipeline setup.

For a visual or machine-readable export, use `okf-mcp --render --path docs`. Choose Mermaid (default), plain text, Graphviz DOT, JSON or an offline HTML explorer with `--render-format`. Views, type/relationship filters and focused neighborhoods make dense graphs easier to inspect. See [Documentation Graph Rendering](docs/graph-rendering.md) for the full interface and the distinction between exporting and validating a graph.

## Installation

Build from source:

```sh
go build ./cmd/okf-mcp
```

Or install from the source checkout:

```sh
go install ./cmd/okf-mcp
```

## Pre-commit hook

A git pre-commit hook is included in `.githooks/pre-commit`. It invokes `--validate` for every applicable check. Before enabling it, choose the intended documentation scope; the unmodified hook selects the working-directory tree. Add `--require-profile` when profile enforcement is mandatory, and use `--path` when unrelated Markdown files are outside the OKF corpus. See [CI Documentation Validation](docs/ci-validation.md) for migration and limits.

Install the hook:

```sh
git config core.hooksPath .githooks
```

The hook requires `okf-mcp` to be on `PATH` (see [Installation](#installation) above). If `okf-mcp` is not found, the commit is blocked with an installation hint.

## Usage

`okf-mcp` must be run from the repo root — the working directory is the scan root. With no validation or rendering mode selected, it speaks stdio MCP (JSON-RPC over stdin/stdout).

Add it to your MCP host config. For Claude Desktop (`~/Library/Application Support/Claude/claude_desktop_config.json`):

```json
{
  "mcpServers": {
    "okf-mcp": {
      "command": "okf-mcp",
      "args": []
    }
  }
}
```

On startup, `okf-mcp` prints to stderr:

```
okf-mcp: serving /path/to/repo
```

That line confirms which directory is being scanned. If you see the wrong path, adjust the working directory in your host config.

If an `.okf-profile.yaml` file exists in the scan root, it is loaded automatically; otherwise `okf-mcp` falls back to the default profile (all edges are `untyped`). Use `--profile` to override the auto-discovered file.

## Permissions

MCP hosts require an explicit allow-list of tool calls before an agent can invoke them. The permission string format depends on the host.

### opencode

The examples below use an earlier host configuration format. For OpenCode V2, including scan-root `cwd` and explicit profile loading, use [Configuring an OKF Profile](docs/okf-profile.md).

In opencode, tool permissions follow the pattern `mcp__<server-key>__<tool-name>`, where the server key matches the key you used in the `mcp` block of `opencode.json`. Using the server key `okf-mcp` (as shown in the Usage section above), the fourteen permission strings are:

```
mcp__okf-mcp__list_tags
mcp__okf-mcp__list_docs
mcp__okf-mcp__get_doc
mcp__okf-mcp__validate_doc
mcp__okf-mcp__get_index
mcp__okf-mcp__get_log
mcp__okf-mcp__graph_concept
mcp__okf-mcp__graph_relationships
mcp__okf-mcp__graph_trace
mcp__okf-mcp__graph_search
mcp__okf-mcp__graph_integrity
mcp__okf-mcp__graph_coverage
mcp__okf-mcp__graph_context
mcp__okf-mcp__external_references
```

A complete `opencode.json` snippet that wires the server registration and the permission allow-list together:

```json
{
  "mcp": {
    "okf-mcp": {
      "type": "local",
      "command": "okf-mcp",
      "args": []
    }
  },
  "permissions": {
    "allow": [
      "mcp__okf-mcp__list_tags",
      "mcp__okf-mcp__list_docs",
      "mcp__okf-mcp__get_doc",
      "mcp__okf-mcp__validate_doc",
      "mcp__okf-mcp__get_index",
      "mcp__okf-mcp__get_log",
      "mcp__okf-mcp__graph_concept",
      "mcp__okf-mcp__graph_relationships",
      "mcp__okf-mcp__graph_trace",
      "mcp__okf-mcp__graph_search",
      "mcp__okf-mcp__graph_integrity",
      "mcp__okf-mcp__graph_coverage",
      "mcp__okf-mcp__graph_context",
      "mcp__okf-mcp__external_references"
    ]
  }
}
```

#### Auto-registration via instructions

`okf-mcp` uses the MCP `instructions` field to inject usage guidance directly into the agent's system prompt on every session start. opencode reads this field from the server's `initialize` response and includes it automatically — no explicit agent instruction or AGENTS.md entry is needed. The agent will know to call `list_tags` first and `get_doc` to retrieve content, without any further configuration beyond the server registration and permissions above.

### Other hosts

Claude Desktop (covered in the Usage section above) does not use a separate allow-list — registering the server is sufficient. Other MCP hosts (Cursor, Zed, VS Code extensions, etc.) each have their own permission model; consult their documentation for the correct format.

## OKF Frontmatter Requirements

Files are indexed only when they have valid YAML frontmatter with a `type` field.

### Required fields

| Field | Required | Notes |
|-------|----------|-------|
| `type` | **yes** | Files without this field are silently skipped |
| `title` | no | Strongly recommended — used for scoring in `get_doc` |
| `description` | no | Strongly recommended — used for scoring in `get_doc` |
| `tags` | no | Strongly recommended — enables tag-filtered search |

### Example frontmatter block

```yaml
---
type: Playbook
title: Authentication Setup
description: How to configure OAuth2 for internal services
tags:
  - auth
  - setup
  - go
---
```

### Skip rules

Files are skipped when any of the following apply:

- The file does not begin with `---` YAML frontmatter
- The frontmatter is missing the `type` field
- The filename is `index.md` or `log.md` (OKF reserved files — always skipped)
- The file is inside a hidden directory (names starting with `.` — skipped by default; pass `--enable-hidden` to traverse, except VCS internals `.git`, `.hg`, `.svn` which are always skipped)

When `title` or `description` is missing, a warning is written to stderr but the file is still indexed:

```
okf-mcp: WARN: "docs/auth.md": missing title
okf-mcp: WARN: "docs/auth.md": missing description
```

## CLI flags

Pass flags on the command line. The repository `.okf-profile.yaml` configures document types, relationships and graph constraints for validation. It is optional for the MCP server. See [Configuring an OKF Profile](docs/okf-profile.md), the [format reference](docs/okf-profile-format.md) and [CI Documentation Validation](docs/ci-validation.md).

```
okf-mcp [flags]

Flags:
  -validate         Validate documents, profile and graph, then exit
  -validate-docs    Validate document conformance, then exit
  -validate-profile Validate profile schema and rule references, then exit
  -validate-graph   Validate graph prerequisites and relationships, then exit
  -render           Export the documentation graph, then exit
  -render-format string Graph output: mermaid, text, dot, json or html (default "mermaid")
  -render-view string   View: full, semantic, overview, bundles or focused
  -render-type value    Exact concept types; comma-separated or repeated
  -render-relationship value Exact relationship names; comma-separated or repeated
  -render-focus string  Cwd-relative concept path; implies focused view
  -render-depth int     Focus neighborhood distance, 0-20 (default 1)
  -path string      Validation or rendering directory within cwd (default ".")
  -enable-hidden    Traverse hidden directories (except .git, .hg, .svn)
  -profile string   Path to an .okf-profile.yaml file (auto-discovered by default)
  -require-profile  Require a profile for validation or rendering
  -format string    Validation output: text or json (default "text")
  -timeout duration Validation or rendering deadline (default 30s)
```

### Validation modes

`--validate` runs every applicable check in one native CLI invocation:

```sh
okf-mcp --validate --path docs --profile .okf-profile.yaml --enable-hidden
okf-mcp --validate --path docs --format json > okf-validation.json
```

It inventories selected `.md` files before parsing and checks document/reserved-file conformance and profile-independent graph integrity. When a profile is available, it validates that profile strictly, derives canonical types and enforces endpoint/cardinality rules. An absent automatically discovered profile is disclosed through `profile_loaded`, `type_vocabulary_checked` and `checks_skipped`. Add `--require-profile` to fail when the profile is absent. Existing malformed profiles, explicit missing paths, operational failures and changing inputs never trigger a successful downgrade.

For a narrower concern, select one of these mutually exclusive modes:

| Flag | Checks |
|---|---|
| `--validate-docs` | Conformance of every selected document and reserved file; canonical types when a profile is available |
| `--validate-profile` | Strict profile schema, canonical identifiers and rule references without scanning documents |
| `--validate-graph` | Indexability, dangling links and orphan advisories; declared types, endpoint restrictions and cardinality when a profile is available |

Complete, document-only and graph-only modes can run when the automatically discovered profile is absent. Profile-only mode, an explicit `--profile` path or `--require-profile` requires a profile. Existing malformed profiles still fail. Graph-only mode does not require titles, descriptions or tags; document/all modes do. Document warnings and required graph findings block success, while notifications and graph advisories remain informational.

All validation modes exit `0` only when their applicable and required checks complete without blocking findings, `1` for violations and `2` when validation could not complete. The default text report goes to stderr; `--format json` produces a versioned report with its `mode` on stdout. `--timeout` defaults to `30s` and accepts positive durations.

**Migration:** `--validate` now means every applicable check. Existing callers that need document-only checks should select `--validate-docs`; this mode still validates formerly omitted files and makes document warnings blocking. Add `--require-profile` for mandatory profile enforcement. The included pre-commit hook calls `--validate`. See [CI Documentation Validation](docs/ci-validation.md) for scope, failure semantics and reusable integrations. Passing establishes selected structural checks, not semantic satisfaction or merge-protection settings.

### Graph rendering

Export graph source or structured data without starting the MCP server:

```sh
okf-mcp --render --path docs --render-format html > okf-graph.html
okf-mcp --render --path docs --render-view overview > okf-overview.mmd
okf-mcp --render --path docs --render-view semantic --render-format dot > okf-semantic.dot
okf-mcp --render --path docs --render-focus docs/example.md --render-depth 2
okf-mcp --render --path docs > okf-graph.mmd
okf-mcp --render --path docs --render-format json > okf-graph.json
```

Mermaid is the default format, and existing formats retain the full view by default. HTML opens at a type overview and includes search, filters, focus controls, metadata, a concept list and pan/zoom without a server or network connection. `--render-view` selects `full`, `semantic`, `overview`, `bundles` or `focused` independently of format. Use `--render-type` and `--render-relationship` with your repository's exact canonical vocabulary to reduce the selection. Replace `docs/example.md` with an indexed concept path for a focused neighborhood.

DOT can be converted separately with Graphviz, for example `dot -Tsvg okf-semantic.dot -o okf-semantic.svg`. The binary does not require or invoke an external renderer. Artifacts go to stdout; diagnostics go to stderr.

The export retains indexed concepts and authored forward relationships, preserving duplicate provenance without adding derived inverse edges. Visual views can aggregate concepts or consolidate repeated connections with occurrence counts. Filters apply after full graph capture, so excluded endpoints do not become artificial dangling references. Reserved and unindexed Markdown are listed separately. The complete JSON export retains schema `1`; selections use schema `2` with included canonical records, explicit selection counts and a separate display projection.

HTML embeds the CLI-selected dataset. Browser filters can narrow it further but cannot recover CLI-excluded facts. Metadata remains in the file when hidden by browser controls; filtering is not redaction.

Empty graphs and graphs with rule violations remain exportable. An absent optional profile produces an untyped graph and a notice. Requesting the semantic view without a profile, an invalid discovered profile or a missing explicit/required profile fails. All `--render-*` options require `--render`, which cannot be combined with validation modes or `--format`. Successful rendering exits `0`; usage, capture, timeout and output failures exit `2`. Success establishes that an export was produced, not that documentation or relationships passed validation. See [Documentation Graph Rendering](docs/graph-rendering.md) for the JSON contract, omitted files, deterministic ordering and consistency limits.

### `--path string`

Path of the directory to validate or render, relative to cwd by default. Defaults to `.` (the cwd). Applies to rendering and validation modes that scan documents; profile-only validation needs no corpus scan.

```sh
okf-mcp --validate --path docs
okf-mcp --validate-docs --path docs
```

The selected directory must stay within cwd, which remains the root for reported paths and root-relative Markdown links. Include all required graph concepts in the selected directory. When running as an MCP server, the working directory itself is the scan root; `--path` does not change it.

### `--enable-hidden`

The scanner skips hidden directories by default — any directory whose name starts with `.` (e.g. `.git`, `.opencode`) is invisible to the index. `--enable-hidden` opts in to traversing those directories. The flag composes with the server, rendering and all validation modes that scan documents:

```sh
# Serve a multi-bundle repo where one bundle lives in .opencode/architecture/
okf-mcp --enable-hidden

# Validate all bundles, including hidden ones
okf-mcp --validate --enable-hidden
```

**VCS internals are always skipped.** The flag is opt-in for general hidden directories, but `.git`, `.hg`, and `.svn` are always skipped regardless of the flag. This is a structural safety guard, not a policy knob — even with `--enable-hidden`, no VCS content is ever indexed. See [Multi-bundle support](#multi-bundle-support) below for the rationale.

**Default is off.** When `--enable-hidden` is not set, the scanner behavior is byte-identical to pre-flag behavior — every dot-dir is skipped, including the canonical `.opencode/architecture/` bundle shipped with this repo's own docs tooling.

## Tools

### `list_tags`

Returns a sorted JSON array of all unique tags across every indexed document.

No parameters.

**Example response:**

```json
["api", "go", "observability", "setup"]
```

---

### `list_docs`

Returns a JSON array of every indexed document with its metadata. File content is not included.

No parameters.

**Example response:**

```json
[
  {
    "title": "User Guide",
    "description": "End-to-end walkthrough for new users",
    "tags": ["api", "setup"],
    "file_path": "docs/guide.md",
    "bundle": "docs"
  }
]
```

---

### `get_doc`

Finds the best-matching document for a topic query and returns its full content and metadata.

**Parameters:**

| Param | Type | Required | Default | Description |
|-------|------|----------|---------|-------------|
| `topic` | string | yes | — | Topic or title to search for |
| `tags` | string[] | no | — | Optional tag filter |
| `match` | string | no | `"and"` | Tag filter mode: `"and"` (all tags must match) or `"or"` (any tag matches) |

**Scoring:** the query is tokenised and matched against each document. Title matches contribute `3×` per token, tag matches `2×`, description matches `1×`. The single highest-scoring document is returned. Ties are broken alphabetically by `file_path`.

**Example response:**

```json
{
  "content": "# User Guide\n...",
  "file_path": "docs/guide.md",
  "tags": ["api", "setup"],
  "title": "User Guide",
  "description": "End-to-end walkthrough for new users",
  "bundle": "docs"
}
```

**Error cases:**

| Situation | Error message |
|-----------|---------------|
| No conformant docs found in cwd | `index is empty: no OKF-conformant markdown docs found in cwd` |
| Index has docs but none match topic/tags | `no document matched topic "<topic>" with tags [...]` |
| Invalid `match` value | `invalid match value "<value>": must be "and" or "or"` |

---

### `validate_doc`

Runs every applicable structural check through MCP by default (`type: all`). Select `type: doc` for document-only validation, or `profile` or `graph` for those concerns. `docs` remains an accepted alias for `doc`. Single-file `file_path` and additional `known_types` restrictions require explicit `type: doc` or `type: docs`; use `path` for a corpus directory. Other inputs include `profile`, `require_profile`, `enable_hidden` and `timeout`.

The result includes JSON text and `structuredContent`, with `status: passed|violations|incomplete`, `complete`, executed/skipped checks, profile state, findings and counts. **`isError` is true when validation finds blocking violations or cannot complete.** Document warnings block doc/all validation; a zero error count alone is insufficient.

```text
validate_doc(path="docs")
validate_doc(type="doc", path="docs")
validate_doc(type="doc", file_path="docs/index.md")
validate_doc(type="doc", path="docs", known_types=["anchor", "requirement"])
validate_doc(path="docs", require_profile=true)
```

When an optional profile is absent, all/graph validation adds a nonblocking `PROFILE_MISSING` warning that identifies the skipped profile checks and points to `type: doc` for intentional document-only work. That warning alone leaves `status: passed` and `isError: false`; explicit doc/docs selection omits this warning. `checks_skipped` still discloses unavailable rules. Explicit missing paths and existing invalid profiles fail. A loaded profile supplies canonical types, which `known_types` can further restrict. See the [complete tool reference](docs/tools.md#validate_doc) and [CLI/CI validation contract](docs/ci-validation.md).

---

### `get_index`

Returns the bundle tree showing all documents and their directory structure. Useful for seeing what files exist without fetching their content.

**Parameters:**

| Param | Type | Required | Default | Description |
|-------|------|----------|---------|-------------|
| `path` | string | no | — | Relative path to a subtree root. If omitted, returns the full tree. |

**Tree node fields:**

| Field | Type | Description |
|-------|------|-------------|
| `name` | string | Filename or directory name |
| `path` | string | Relative path from scan root |
| `type` | string | `"file"`, `"directory"`, or `"reserved"` |
| `doc_type` | string | From frontmatter (e.g. `"Architecture"`); omitted for directories |
| `title` | string | From frontmatter; omitted for directories |
| `bundle` | string | **Leaf-only** — present on `file` and `reserved` nodes, omitted on `directory` nodes |
| `children` | array | Child nodes (only present for directories) |

**Example response:**

```json
{
  "name": ".",
  "path": "",
  "type": "directory",
  "children": [
    { "name": "index.md", "path": "index.md", "type": "reserved", "bundle": "." },
    { "name": "docs", "path": "docs", "type": "directory", "children": [
      { "name": "architecture.md", "path": "docs/architecture.md", "type": "file", "doc_type": "Architecture", "title": "Architecture", "bundle": "docs" }
    ]}
  ]
}
```

---

### `get_log`

Returns structured log entries from the documentation change log (`log.md`). Entries are parsed from the markdown body and returned in reverse-chronological order (newest first).

In a multi-bundle repository, `get_log` aggregates entries from **all** `log.md` files (one per bundle). Each entry is tagged with the relative path of the `log.md` it came from. Hidden-dir `log.md` files (e.g. `.opencode/architecture/log.md`) are aggregated only when the server was started with `--enable-hidden`; otherwise the visible `log.md` (typically `docs/log.md`) is the only source.

**Parameters:**

| Param | Type | Required | Default | Description |
|-------|------|----------|---------|-------------|
| `since` | string | no | — | Only return entries on or after this date (`YYYY-MM-DD`) |
| `action` | string | no | — | Filter by action type (e.g. `"Creation"`, `"Update"`) |
| `limit` | number | no | all | Maximum number of entries to return |

**Entry fields:**

| Field | Type | Description |
|-------|------|-------------|
| `date` | string | Date of the heading (`YYYY-MM-DD`) |
| `action` | string | Action type (e.g. `"Creation"`, `"Update"`) |
| `target` | string | Target file path |
| `detail` | string | Full description text |
| `source` | string | Relative path of the `log.md` the entry came from (e.g. `"docs/log.md"` or `".opencode/architecture/log.md"`) |

**Sort order:** primary key is `date` descending (newest first); ties are broken by `source` ascending, then by document order in the source `log.md`. The top-level `source` field is intentionally absent — with multiple sources, a single top-level value is ambiguous; the per-entry `source` is the source of truth.

**Example response:**

```json
{
  "entries": [
    {
      "date": "2026-07-23",
      "action": "Update",
      "target": "docs/tools.md",
      "detail": "Document get_log and get_index response shapes.",
      "source": "docs/log.md"
    }
  ]
}
```

When no `log.md` is found in any bundle, the response is `{"entries": [], "note": "no log.md found"}`. A malformed `log.md` is reported via `"note": "log.md has malformed entries"` while the successfully parsed entries are still returned.

## Graph tools

`okf-mcp` exposes seven graph tools for navigating relationships between documents. They rebuild the same OKF index as the core tools and operate over a directed graph projection derived from Markdown links and the active `.okf-profile.yaml`.

- `graph_concept` — returns metadata and incoming/outgoing edge counts for a single concept.
- `graph_relationships` — returns direct one-hop incoming, outgoing, or bidirectional edges for a concept.
- `graph_trace` — follows relationships transitively upstream or downstream from a starting concept.
- `graph_search` — searches indexed concepts by topic/type/tags when you don't know the file path.
- `graph_integrity` — audits the graph for dangling links, orphans, profile violations, and superseded dependencies.
- `graph_coverage` — tests whether concepts of one type reach concepts of another through relationship paths.
- `graph_context` — returns a bounded neighborhood around a concept for lightweight reasoning.

See [`docs/tools.md`](docs/tools.md) for the full parameter and response reference.

## Code and test references

Use Markdown links or [frontmatter relationships](docs/okf-standard.md#document-relationships) to connect concepts. Use the exact indexed source path for relationship, trace and external reference queries. An unknown source returns a tool error. If a document fails parsing, relationship and trace queries identify the file. Use `validate_doc` with `type: graph` to diagnose it. For editor navigation use `file_line`.

Declare a source file or test in a document’s optional `external_refs` frontmatter. Query `external_references` by document to find its targets or by target path and symbol to find the documents that depend on it. Complete and graph validation check that the file exists. A code index can resolve the symbol against the current checkout. A test runner can supply execution evidence for the behavior described in the document. The [MCP tools reference](docs/tools.md#external_references) includes the schema and working queries.

## Profile

`.okf-profile.yaml` is an optional profile file at the scan root that defines a relationship vocabulary for the bundle. It controls how Markdown headings classify links into typed edges (for example `depends_on`, `implements`, or `supersedes`), what inverse edges are reported, and what cardinality invariants `graph_integrity` checks. If no profile is present, `okf-mcp` uses a default profile in which every edge is `untyped`.

See [`docs/okf-profile-format.md`](docs/okf-profile-format.md) for the complete schema reference.

## Multi-bundle support

A repository can contain more than one OKF bundle. A **bundle** is a directory that owns a self-contained documentation corpus: it has its own `index.md`, its own `log.md`, and any number of frontmatter-bearing `.md` files. A repo with a canonical `docs/` bundle and a `.opencode/architecture/` bundle ships two independent bundles side-by-side.

`okf-mcp` treats each bundle as a first-class peer. Three coordinated capabilities make this work.

### The `bundle` field

Every document response (`list_docs`, `get_doc`, and leaf nodes of `get_index`) carries a `bundle` field. It is the relative path of the nearest ancestor directory that contains an `index.md`, or the file's immediate parent directory if no ancestor has one. The same field is set on reserved files (`index.md`, `log.md`) so you can tell which bundle they belong to. `"."` is used for the root bundle.

| File | Bundle | Why |
|------|--------|-----|
| `docs/architecture.md` | `docs` | `docs/index.md` exists |
| `docs/sub/deep.md` | `docs` | `docs/index.md` is the closest ancestor |
| `docs/log.md` | `docs` | reserved file; bundle is the owning dir |
| `guide.md` | `.` | `index.md` lives at the root |
| `random/notes.md` | `random` | no ancestor has `index.md`; parent is the fallback |
| `.opencode/architecture/design.md` | `.opencode/architecture` | its own bundle (only visible with `--enable-hidden`) |

### `--enable-hidden` for hidden bundles

Bundles placed inside a hidden directory (one whose name starts with `.`) are invisible to the scanner by default. `.opencode/architecture/` is the canonical example — it is the doc bundle shipped with this repo's own `opencode` tooling, and the scanner will not see it unless you opt in:

```sh
okf-mcp --enable-hidden
```

Once opted in, the hidden bundle's docs, its `index.md`, and its `log.md` are all indexed and aggregated alongside the visible bundle. The VCS internals (`.git`, `.hg`, `.svn`) are always skipped, with or without the flag — see [CLI flags](#cli-flags) for the rationale.

### Multi-`log.md` aggregation

A multi-bundle repo has multiple `log.md` files. `get_log` aggregates all of them in a single response, tagging each entry with the relative path of its `log.md`. Entries are sorted by `date` descending; ties are broken by `source` ascending (so `.opencode/...` sorts before `docs/...`), then by document order within the source. The filters (`since`, `action`, `limit`) apply after merging. See [`get_log`](#get_log) above for the full response shape.

A visible-only setup (no `--enable-hidden`) returns just the entries from the visible `log.md` — the hidden bundle is invisible to the rest of the server, not just to `get_log`.

## Development

```sh
go test ./...
go test -race ./...
go vet ./...
go build ./cmd/okf-mcp
```

```sh
# Static binary (recommended for containers and portable distribution):
CGO_ENABLED=0 go build ./cmd/okf-mcp
```
