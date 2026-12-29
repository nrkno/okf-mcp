---
type: Architecture
title: Architecture
description: Internal structure of okf-mcp — packages, design invariants, the weighted scoring model used by get_doc, the multi-bundle support (--enable-hidden, bundle field, multi-log aggregation), and the graph projection and exports over OKF documents (--profile, relationship classification, link extraction, --render).
tags: [architecture, scanner, parser, index, matcher, validator, logparser, graph, linkextract, profile, mcp, scoring, multi-bundle, hidden, projection, rendering]
timestamp: 2026-12-29T13:08:36Z
---

# Architecture

## What okf-mcp does

`okf-mcp` is a stdio MCP server that makes OKF-conformant documentation queryable by agents. On every tool call it scans the process working directory recursively, builds an in-memory index from the YAML frontmatter of every conformant markdown file it finds, and serves fourteen tools — six core tools (`list_tags`, `list_docs`, `get_doc`, `validate_doc`, `get_index`, `get_log`), seven graph tools (`graph_concept`, `graph_relationships`, `graph_trace`, `graph_search`, `graph_integrity`, `graph_coverage`, `graph_context`), and `external_references` for declared code and test references — so agents can look up platform documentation and navigate relationships between documents without traversing the file tree themselves. It also provides complete `--validate` CLI checks, focused `--validate-docs`, `--validate-profile` and `--validate-graph` modes, profile selection and a pre-commit hook invoking complete validation. The separate `--render` mode exports the graph as Mermaid, text, Graphviz DOT, JSON or an offline HTML explorer, with selectable views and filters.

## Internal packages

The binary is structured as eleven internal packages under `internal/`, wired together in `cmd/okf-mcp/main.go`.

### `internal/scanner`

Walks a directory tree using `filepath.WalkDir` and returns the absolute paths of all candidate `.md` files. Applies skip rules before returning any path:

1. VCS-internal directories (`.git`, `.hg`, `.svn`) are **always** skipped (I-19). Other directories whose name starts with `.` are skipped unless `ScanOptions.EnableHidden` is true (I-5, I-18). Independently, dependency/custom directory names are pruned before traversal or symlink inspection.
2. Files named exactly `index.md` or `log.md` are collected as reserved files, not indexable docs (I-4, I-8).
3. Files whose extension is not `.md` are skipped.

`ScanOptions` controls directory exclusions, hidden-directory traversal and strict file-kind checks for CLI/MCP validation and rendering:

```go
type ScanOptions struct {
    EnableHidden   bool // traverse hidden directories (except VCS internals)
    RequireRegular bool // reject non-regular Markdown inputs and symlinked directories
    ExcludeDirs    []string // additional exact directory basenames
}
```

The scanner captures the root `.okfignore` as an immutable `IgnorePolicy`. Its exclusion-only glob subset matches root-relative paths and basenames, including ancestors of scoped selections. The scanner prunes matched entries before strict symlink inspection or parsing, records observed ignored paths, and checks the policy again. Live MCP rebuilds reload the root policy; strict checker capture passes the same policy into initial and final inventories. See [configuration](/docs/configuration.md#okfignore) for exact syntax. No new production dependency is required.

The VCS always-skip list is hard-coded in the scanner — it is a structural safety guard, not a policy knob users can override. CLI and MCP corpus validation and graph capture set `RequireRegular`; ordinary MCP navigation lists Markdown symlinks as candidates and lets `scanner.ReadFile` decide whether they can be read (I-32). `node_modules` is always pruned at any descendant depth. Additional literal, case-sensitive directory names configured via `--exclude-dir` are shared by indexing, validation and rendering. Pruned real directories and matching symlinks are recorded without inspecting targets; direct selection inside them is rejected by validation/capture. Strict scans reject Markdown symlinks (including reserved names), directory symlinks and non-regular Markdown files. Non-Markdown symlinks to non-directory targets, or with missing targets, are excluded from the inventory. The scanner checks only target metadata to distinguish directories, never traverses a linked directory or reads a linked file's contents, and fails if the target kind cannot be determined for another reason. Selected profile and resource checks retain their own symlink restrictions.

Two entry points: `ScanAll(dir, opts)` returns both indexable and reserved file paths; `Scan(dir)` returns only indexable files and passes `ScanOptions{}` (hidden traversal off and default dependency exclusion active).

`ReadFile(root, rel)` is the read path for MCP navigation. It reads through `os.Root`, which refuses to leave the root even if a file or directory is replaced during the call. When that read fails, it resolves symlinks and retries the resolved path through the same handle, because `os.Root` also refuses links that return to the root through an absolute path. A location outside the root gives `ErrOutsideRoot`, which names the requested path and never the target. `ReadFile` accepts a root that is itself a symlink, but `ScanAll` does not traverse one, so such a root can produce an empty index. See [symbolic links](/docs/configuration.md#symbolic-links) for the user-visible limits.

### `internal/parser`

Takes the bytes of a single `.md` file, extracts the YAML frontmatter block delimited by `---`, unmarshals it, and returns a `Doc` struct. The parser:

- Returns `(Doc{}, false, nil)` — silently skips — if the file has no `---` prefix or is missing the required `type` field.
- Writes a warning to stderr with a quoted file path and still returns `(doc, true, nil)` if `title` or `description` is absent.
- Records `BodyOffset`: the byte offset of the first character after the closing `---\n` delimiter, so `get_doc` can strip frontmatter without re-parsing.
- Sets `doc.FilePath` from the path argument, not from frontmatter content.

The `Doc` struct fields: `Title`, `Description`, `Type`, `Tags`, `FilePath`, `BodyOffset`, `Bundle`. The `Bundle` field is set by the index package at `Rebuild` time, not by the parser — it is the relative path to the nearest ancestor directory containing `index.md`, or the file's immediate parent directory if no ancestor has one (I-17).

The `DetectFrontmatter(content)` function is the single source of truth for frontmatter detection (I-15) — used by both `ParseContent` and the validator. `ParseContent(path, data)` never reads the path; live indexing, captured-byte CLI validation and graph rendering all supply the bytes.

### `internal/index`

Owns the in-memory doc slice and exposes operations for the MCP tools:

- `New(dir string, opts scanner.ScanOptions, prof *profile.Profile) *Index` — creates an empty index rooted at `dir` with the given scan options.
- `Rebuild() error` — calls `scanner.ScanAll` (with the stored `opts`), then reads each file with `scanner.ReadFile` (I-32) and parses it, relativises paths to the scan root, computes the bundle field for each doc and reserved file (I-17), builds the graph projection via `graph.Build()` (I-20 through I-31), and atomically replaces the internal doc, reserved, and graph slices under a `sync.Mutex`.
- `Docs() []parser.Doc` — returns a defensive copy of the current slice (safe for callers to mutate).
- `Tags() []string` — returns a sorted, deduplicated list of all tags across all docs.
- `Reserved() []ReservedFile` — returns reserved file metadata (index.md, log.md) from the last Rebuild (I-8). Each entry carries a `Bundle` field. Reserved files never appear in `Docs()` (I-4).
- `Tree() TreeNode` — returns the bundle tree built from docs and reserved files (I-11). Leaf nodes (files and reserved) carry a `Bundle` field; directory nodes do not.
- `Graph() *graph.Graph` — returns the current graph projection built during the last Rebuild.

Per-file parse errors are logged to stderr and skipped; they do not abort the MCP `Rebuild` path. Zero conformant docs is logged as a warning but is not an error (invariant I-7). CLI validation uses `RebuildFromSnapshot(contents)` over captured file bytes, rejects parse failures and checks graph/index membership against its independent file inventory. Rendering uses the context-aware snapshot path too, aborting parse failures while explicitly listing ordinary non-concept Markdown. This does not change MCP indexing omissions.

### `internal/matcher`

Implements the scoring and selection logic for `get_doc`:

- `Score(query, filterTags, matchMode, doc)` — tokenises `query`, applies tag filter, and returns a `float64` score.
- `FindBest(query, filterTags, matchMode, docs)` — iterates all docs, calls `Score`, returns the highest-scoring doc (tie-break: alphabetical by `FilePath`, ascending).

### `internal/validator`

Checks OKF markdown files for frontmatter conformance. Used by both the `validate_doc` MCP tool and the `--validate` CLI flag:

- `ValidateDoc(absPath, knownTypes)` — validates a regular (non-reserved) document: checks E0/E1/E2 plus contextual warnings W1–W4, N1. Uses `parser.DetectFrontmatter` (I-15).
- `ValidateReserved(absPath, relPath)` — validates reserved files (index.md, log.md): checks only E3 with per-filename logic, plus N2/N3 for log.md.
- `ValidateBundle(idx)` — validates all files in the index (dispatches to ValidateDoc and ValidateReserved).
- `ValidatePaths(paths, knownTypes)` — validates specific absolute file paths.
- `ValidateDocContent` / `ValidateReservedContent` — apply the same rules to captured file bytes so CLI checks do not reread changing inputs during evaluation.

### `internal/checker`

Runs the native blocking validation contract. `Run(ctx, opts)` selects all, document, profile or graph checks and returns a versioned `Report`; its `ExitCode()` maps complete success to `0`, violations to `1`, and inability to complete to `2`.

The checker loads any selected profile strictly, inventories every selected Markdown file independently of parsing, captures input bytes and reuses the parser/validator/index/graph implementation. Complete validation combines document errors/warnings with required dangling checks and, when a profile is available, endpoint/cardinality checks. Orphan and superseded-dependency findings are nonblocking advisories. The `blocking` flag determines failure. Focused modes retain their concern and prerequisites. Missing automatic discovery is optional for all/docs/graph; explicit paths, profile-only mode and `RequireProfile` require a profile. `checks_skipped` makes unavailable profile checks explicit; `checks_not_completed` identifies selected checks without completed results after an early failure, while an existing malformed profile still fails. MCP `validate_doc` invokes the same checker, defaults to all, and accepts focused `doc` (or `docs`), profile and graph selections. It returns tool-level `isError` for violations/incomplete results. The MCP adapter adds a nonblocking `PROFILE_MISSING` warning for an absent optional profile in all/graph results, pointing to `type: doc` for intentional document-only validation; CLI reports and explicit doc/docs selection omit that warning.

Before success, the checker verifies that the profile, root ignore-policy presence/identity/metadata/bytes, selected file inventory, observed excluded/ignored-path lists and file contents still match the captured inputs. It also captures/rechecks existence and metadata for ordinary resource links, without reading resource contents. The input digest includes portable resource path/existence/kind observations. This is captured-byte evaluation with observed before/after consistency checks, not an atomic filesystem snapshot or a guarantee against edits after the run; CI should validate an immutable checkout. Reports include `mode`, `complete`, `checks_completed`, scope, file counts, input digest, findings and invariant match counts. No MCP subprocess, response parser or parallel vocabulary list is needed. `cmd/okf-mcp/validation.go` handles text/JSON output and the deadline, with at most two active workers per process. The deadline includes admission wait, and timed-out workers retain capacity until they return. Checker/index/graph boundaries cooperate with cancellation; synchronous reads and parsing cannot be forcibly interrupted. See [CI Documentation Validation](/docs/ci-validation.md) for the public contract and migration.

`CaptureGraph(ctx, opts)` uses the same scope, input, profile and resource helpers to return a `GraphSnapshot` for export. It captures the graph and sorted file inventories, records unindexed and reserved Markdown separately, and rechecks observed inputs before returning. It accepts empty graphs and does not call document validators or graph integrity evaluation. Missing metadata, unknown concept types and graph rule violations can therefore remain visible; recognized malformed YAML, an invalid profile, I/O failures and changing inputs prevent a snapshot from being returned. `Run` retains its independent validation and exit contract.

### `internal/render`

`Render(ctx, graph, opts)` produces Mermaid, text, Graphviz DOT, JSON or self-contained HTML bytes without filesystem or stream I/O. It orders concepts by path and authored edges by source, target, type, heading and body-relative line. It preserves duplicate occurrence records and excludes derived incoming views. Dangling references and omitted files are separate diagnostics; they do not become synthetic concept nodes. The full unfiltered JSON export remains byte-compatible schema `1`.

View selection runs after complete capture and graph construction. Exact type/relationship filters and focused neighborhoods select canonical records; excluding an endpoint never creates a dangling reference. The semantic view requires a profile and retains classified relationships without checking their validity. Type and bundle overview groups are a separate display projection, with consolidated directed connection counts. Schema `2` contains selected canonical records plus view options, original/included/excluded counts and display groups/connections. The input fingerprint continues identifying the full captured scope, independent of display selection.

HTML embeds the CLI-selected dataset and fixed local styles/scripts. Its initial overview reduces diagram density; browser search, filtering and focused neighborhoods select further from that dataset. The browser cannot recover CLI-excluded records, and metadata hidden by UI controls remains embedded. No server, CDN, library download or source-document fetch is required. Graph labels and details are rendered as text, not authored HTML.

The renderer escapes labels and comments for each output language, uses generated diagram identifiers, displays control characters visibly in human formats and rejects invalid UTF-8 instead of silently changing path identities. JSON retains metadata through JSON escaping. No external renderer is invoked, and Mermaid/DOT output includes no active diagram configuration or click directives. Mermaid viewers can still interpret Markdown emphasis, icon tokens or mathematical expressions while presenting labels; syntax isolation does not establish literal visual fidelity. The graph is an export of authored structure, without a claim that its relationships are valid.

`cmd/okf-mcp/render.go` captures and renders under the selected deadline, then writes the artifact to stdout and diagnostics to stderr. The deadline covers capture and in-memory rendering. Explicit interruption remains active through publication, including blocked writes to either stream. The process exits `2` without waiting for a blocked writer or an additional cancellation diagnostic; pending workers end with process termination. This is a one-shot CLI operation, not a cancellable writer API or an additional MCP tool. An interrupted or failed write can leave partial stdout, which callers must discard. See [Documentation Graph Rendering](/docs/graph-rendering.md) for formats, exit behavior, scope and the JSON field contract.

### `internal/logparser`

Parses the body of `log.md` (after frontmatter) into structured `LogEntry` slices:

- `Parse(body)` — scans for `## YYYY-MM-DD` date headings and `**Action**: \`target\` — detail` entry lines.
- Returns entries in document order; the `get_log` handler sorts them reverse-chronologically after merging across all `log.md` files (see [Multi-bundle support](#multi-bundle-support) below).
- Unparseable lines are skipped; entries with missing fields get empty strings.

### `internal/graph`

Builds and queries the directed graph projection over OKF documents.

- `Build(docs []parser.Doc, dir string, prof *profile.Profile) *Graph` — reads each document body from disk, extracts links via `linkextract.Extract()`, classifies each link against the profile, resolves target paths, populates nodes and adjacency maps, and records dangling references.
- `BuildSnapshot(docs, dir, prof, contents)` — builds from captured bytes, recognizing ordinary resources only if present in that snapshot; rejects missing or invalid captured concept inputs without reading disk.
- `BuildSnapshotContext(ctx, docs, dir, prof, contents, resources)` — adds cooperative cancellation and an explicit resource lookup. Validation and graph export use this path through `RebuildFromSnapshotContext`, capturing resource metadata for their final consistency checks.
- `Concept(filePath string) (*Node, bool)` — looks up a concept by relative path.
- `Search(query, typeFilter, tagFilter)` — scored text search over concepts using `internal/matcher`.
- `Outgoing(filePath, typeFilter)` / `Incoming(filePath, typeFilter)` — edge lookups.
- `Trace(filePath, direction, typeFilter, maxDepth)` — BFS traversal up or down the graph.
- `Integrity()` — structural checks: dangling references, orphan concepts, profile type/cardinality violations, superseded dependencies.
- `Coverage(sourceType, targetType, relType)` — bidirectional BFS checking whether source-type concepts reach target-type concepts through a relationship.
- `Context(filePath, depth, maxResults)` — bounded neighborhood slice around a concept.

The graph is derived entirely from OKF source documents (I-20). It is rebuilt on every `Index.Rebuild()` and swapped atomically with the doc slice under the same mutex.

Declared relationship headings require indexed concept endpoints. Other headings produce `untyped` edges to indexed concepts, permit ordinary navigation to other existing local files/directories without edges, and report missing local targets as dangling. Resource existence never satisfies a declared relationship or its cardinality rules. Live navigation tolerates resource inspection failures as dangling; blocking validation and rendering preserve them as inability to complete. Resource inspection uses `scanner.InspectResource` with root-confined filesystem operations and rejects symlink components and special files.

### `internal/linkextract`

Extracts Markdown links from document body content using AST parsing.

- `Extract(body string, docDir string, corpusRoot string) []ExtractedLink` — parses the Markdown body with `goldmark`, walks the AST for `Link` nodes, determines the nearest ancestor heading, resolves relative targets against `docDir`, and verifies the resolved path remains inside `corpusRoot` (I-30).
- Skips links inside code blocks, code spans, HTML blocks, escaped links, external URLs, anchor-only targets, and mailto links.
- Strips query/fragment suffixes from file links and decodes URL-encoded paths; preserves the raw destination for diagnostics. It does not validate section identifiers. A malformed local escape is retained as a literal path rather than silently erasing the link.
- Heading normalization (lowercase, strip formatting, collapse whitespace) is applied before profile matching.

A link whose resolved path escapes `corpusRoot` is silently dropped — it is not returned, not recorded as a node, edge, or dangling reference (I-30).

### `internal/profile`

Loads and validates OKF relationship-profile YAML files.

- `Parse(data []byte) (*Profile, error)` — applies the rules of `Load` to bytes already read; the server uses it for a discovered profile read inside the scan root (I-32).
- `Load(path string) (*Profile, error)` — loads a profile from disk and validates it (heading-alias uniqueness per I-31, required fields, cardinality consistency, direction/severity values).
- `LoadStrict(path)` / `ParseStrict(data)` — require one complete supported YAML document, canonical vocabulary, unique identifiers and declared rule references; reject unsupported fields and cardinalities for CLI enforcement.
- `Default() *Profile` — returns an empty profile; all links classify as `untyped`.
- `ClassifyHeading(heading string) (relName string, found bool)` — maps a normalized heading to a relationship type.
- `InverseName(relName string) string` — returns the inverse relationship name, or `"referenced_by"` as fallback.

MCP profile resolution at startup: explicit `--profile` path → auto-discovered `.okf-profile.yaml` in the scan root → `profile.Default()`. An invalid explicit path exits code 2; an invalid auto-discovered file logs a warning and falls back to the default. CLI and MCP validation reread the selected profile strictly without invalid-profile fallback; only profile-only checks, explicit profile paths and profile-required invocations require one. Rendering also rereads the selected profile strictly, allowing an absent optional profile but rejecting an invalid one; it uses the profile for classification rather than running its graph obligations. Other graph tools retain their startup-loaded projection.

## Design invariants

The thirty-two invariants are the correctness contracts the implementation upholds and the integration tests verify:

| ID | Invariant |
|----|-----------|
| I-1 | `file_path` in every tool response is a **relative** path (relative to the scan-root cwd), never an absolute path. |
| I-2 | `get_doc` and `get_log` return content that is **live-read from disk** (`scanner.ReadFile` in handlers, not cached in `Rebuild`). |
| I-3 | A file missing the `type` frontmatter field is **silently skipped** — never indexed, never surfaced in any tool response. |
| I-4 | The filenames `index.md` and `log.md` are **never indexed** regardless of their contents. They are surfaced via `Reserved()` (I-8). |
| I-5 | Hidden directories (names starting with `.`) are **skipped by default**; `--enable-hidden` opts in to traversing them, except VCS internals (`.git`, `.hg`, `.svn`) which are always skipped. |
| I-6 | When two docs have equal scores, the one with the **lexicographically smaller `FilePath`** wins. Results are therefore deterministic across runs. |
| I-7 | **Zero conformant docs** is not a fatal error. `Rebuild` succeeds; `get_doc` returns an `IsError: true` response with message prefix `"index is empty: ..."`. |
| I-8 | `index.md` and `log.md` are surfaced by the scanner as reserved files — they appear in `Index.Reserved()` but never in `Index.Docs()`. |
| I-9 | `validate_doc` returns zero errors for a conformant bundle. |
| I-10 | `validate_doc` returns at least one error for a file with frontmatter but no `type` field. |
| I-11 | `get_index` returns a tree whose leaves are indexed `.md` files and reserved files. |
| I-12 | `get_log` returns entries from **all** `log.md` files in the index, merged in reverse-chronological order, each tagged with a `source` field (relative path to its `log.md`); ties are broken by source ascending, then document order. |
| I-13 | `--validate` runs all applicable checks and discloses skipped optional-profile checks; exits 0 only after complete applicable success, 1 for violations, 2 when validation cannot complete. Profile-only checks, explicit paths and `--require-profile` require a profile. Focused CLI modes and MCP `validate_doc` share the checker/status contract; MCP reports `isError` for nonzero outcomes. |
| I-14 | Pre-commit hook invokes complete `okf-mcp --validate` and blocks the commit on any nonzero exit. |
| I-15 | `parser.DetectFrontmatter` is the single source of truth for frontmatter detection — used by both `ParseContent` and the validator. |
| I-16 | `ValidateReserved` checks E3 structure and log N2/N3 notifications (E0 on read failure); `ValidateDoc` applies E0/E1/E2/W1–W4/N1. |
| I-17 | Every document response (`list_docs`, `get_doc`, `get_index` leaf) includes a `bundle` field: the relative path to the nearest ancestor directory containing `index.md`, or the file's immediate parent directory if no ancestor has one. |
| I-18 | `--enable-hidden` defaults to off. When off, all dot-dirs are skipped; dependency/custom exclusions apply independently. |
| I-19 | VCS directories (`.git`, `.hg`, `.svn`) are always skipped regardless of `--enable-hidden`. |
| I-20 | Every node and edge in the graph is derived from an OKF source document. No graph mutation API exists. |
| I-21 | Two consecutive `Rebuild`s on identical documents and local resource state produce identical graph output (same nodes, same edges, same ordering). |
| I-22 | Every node in the graph corresponds to an indexed document (one that passed the parser gate: has frontmatter with non-empty `type`). |
| I-23 | Every graph edge joins indexed concepts. A declared relationship whose target is not indexed is recorded as dangling with source file, raw target and heading context; an existing resource cannot satisfy it. |
| I-24 | For every edge A→B with type T, querying B's incoming relationships returns A with type `inverse(T)`. Inverse edges are derived, not stored as separate facts. |
| I-25 | Under unrecognized headings, links to indexed concepts are `untyped` relationships. Links to other existing local regular files/directories are ordinary navigation and create no graph edges; missing local targets are dangling. |
| I-26 | With no profile loaded, all relationships are `untyped`. Graph tools still function: navigation, search, trace, context all work with untyped edges. Integrity queries that depend on profile rules return empty results with a note that no profile is loaded. |
| I-27 | All file paths in graph tool responses are relative to the scan root, consistent with I-1. |
| I-28 | Graph tools handle zero-document and zero-edge corpora without panic. Empty graph returns empty results, not errors. |
| I-29 | Every unresolvable link is recorded with: source file path, raw link target string, and the heading context under which it was found. |
| I-30 | Every resolved Markdown path in the graph MUST remain inside the configured OKF scan root. Path traversal inputs such as `../../../../etc/passwd` MUST NOT escape the corpus root during link resolution, graph inspection, or any query operation. A link whose resolved path falls outside the scan root is silently dropped — not returned by the extractor, not recorded as a graph node, edge, or dangling reference. |
| I-31 | No two relationship definitions in a loaded profile MAY share the same normalized heading alias. If two relationships claim the same alias, `profile.Load()` rejects the profile with a descriptive error naming the conflicting alias and the two relationship definitions involved. |
| I-32 | Navigation MUST NOT index or return content whose real location is outside the scan root. Document, reserved-file and discovered-profile reads go through `scanner.ReadFile`, including live reads after indexing. A symlink whose real target is inside the root is followed; one that points outside, or cannot be resolved, is omitted with a stderr warning that names only the link. An explicit `--profile` is operator configuration and may be outside the root. |

## Scoring model

`get_doc` uses a weighted token-match algorithm. The query string is tokenised (split on non-alphanumeric characters, lowercased, deduplicated). Each token is then tested against every indexed doc:

| Field | Weight per token |
|-------|-----------------|
| `title` | **3×** — substring match, case-insensitive |
| `tags` | **2×** — substring match against any tag, case-insensitive; at most one contribution per token per doc |
| `description` | **1×** — substring match, case-insensitive |

The doc with the highest total score is returned. Scores of zero or below (after tag filtering) are not eligible. Tie-break is alphabetical by `file_path` (I-6).

Tag filtering is applied before scoring: with `match=and` (the default) the doc must carry all `tags` values; with `match=or` at least one must match. Tag comparison is case-insensitive exact match.

## Graph projection

`okf-mcp` builds a rebuildable directed graph over OKF documents. Nodes are indexed documents; edges are Markdown links classified by the heading under which they appear. The graph is constructed during `Index.Rebuild()` and swapped atomically with the doc slice.

### Graph data model

| Element | Key fields | Description |
|---------|-----------|-------------|
| `Node` | `FilePath`, `Type`, `Title`, `Description`, `Tags`, `Bundle` | One node per indexed document (I-22). |
| `Edge` (outgoing) | `Source`, `Target`, `Type`, `Heading`, `Line` | A link from `Source` to `Target` classified as `Type`. |
| `Edge` (incoming) | `Source`, `Target`, `Type`, `Heading`, `Line`, `InverseOf` | Derived inverse edge: `Type` is `inverse(originalType)` and `InverseOf` points back to the original type (I-24). |
| `DanglingRef` | `Source`, `Target`, `Heading`, `Line` | A link whose target does not resolve to an indexed document (I-23, I-29). |

`Type` values come from profile heading classification. With no profile loaded, every edge is `"untyped"` (I-25, I-26). Profile-defined types include inverses: an outgoing `depends_on` edge produces an incoming `depended_on_by` edge.

### Link extraction and classification

`internal/linkextract.Extract()` parses the Markdown body with `goldmark`, finds `Link` nodes, records the nearest ancestor heading, and resolves the target path relative to the source document's directory. The extractor:

- Skips links inside code blocks, code spans, HTML blocks, and escaped links.
- Skips external URLs (`http://`, `mailto:`) and anchor-only targets (`#section`).
- Verifies resolved paths remain inside the scan root (I-30); paths that escape are silently dropped.

`internal/graph.Build()` then classifies each extracted link:

1. Normalize the heading (lowercase, strip formatting, collapse whitespace).
2. Look up the normalized heading in the loaded profile's `heading_aliases`.
3. If found, use the relationship's canonical `name` as the edge type.
4. If not found (or no profile loaded), use `"untyped"` (I-25).

### Determinism and purity

Two consecutive `Rebuild`s on the same corpus produce the same graph (I-21). The graph contains no nodes or edges that are not derived from OKF source documents (I-20), and every path in graph responses is relative to the scan root (I-27).

### Profile loading

In MCP server mode, relationship classification is driven by an optional OKF relationship-profile YAML file. The `--profile <path>` flag loads a profile explicitly; if the flag is omitted, `okf-mcp` looks for `.okf-profile.yaml` in the scan root. If neither is found, `profile.Default()` is used and every edge is `"untyped"` (I-26).

Profile resolution order:

1. Explicit path from `--profile`.
2. Auto-discovered `.okf-profile.yaml` in the scan root.
3. Built-in default (empty) profile.

An invalid explicit `--profile` path causes the server to exit with code 2. An invalid auto-discovered file logs a warning to stderr and falls back to the default profile so the server can still start. Profile loading is always logged to stderr for visibility.

### External references

The parser reads optional `external_refs` from document frontmatter. The graph collects these declarations separately from profile-classified Markdown edges. Its sorted records use repository-relative source and target paths. The `external_references` MCP tool uses the same strict, fresh capture as the renderer so malformed input produces an error before any references are returned. It can check the expected scan root before a caller joins results with a code index.

## `WithInstructions` auto-registration

`main.go` registers the MCP server with a `WithInstructions(...)` option. The mcp-go library includes this string in the `initialize` response as the `instructions` field. MCP hosts that support this field (opencode does) inject it into the agent system prompt automatically on session start. The instructions frame okf-mcp as the primary way to find documentation, code definitions, architecture design, decision records, and reports — and direct the agent to use the server before reading files directly. They describe each tool: `get_index` to discover the tree and OKF bundles, `list_docs` (each entry tagged with `bundle`), `list_tags` to discover topics, `get_doc(topic, tags?)` for scored document retrieval, `validate_doc` for conformance checking, and `get_log` for change log entries (each tagged with its source `log.md` path). They also describe the seven graph tools, including how to choose between `graph_search`, `graph_concept`, `graph_relationships`, `graph_trace`, `graph_context`, `graph_integrity`, and `graph_coverage`, and note that relationship types come from the active profile. The instructions also note that the server is launched with `--enable-hidden` to include dot-directory bundles like `.opencode/`, while VCS internals (`.git`, `.hg`, `.svn`) are always skipped.

## Why scan-on-every-call, not a file watcher

The index is rebuilt on every tool call rather than watching for file changes. This avoids stale state: a file watcher can miss events, have race windows during writes, and adds complexity (background goroutines, signal handling, OS-specific APIs). For a docs corpus of 50–500 files the directory walk completes in milliseconds, making the simplicity cost-free.

## Multi-bundle support

A repository may contain more than one OKF bundle: the canonical `docs/` bundle in this repo is one bundle, and `.opencode/architecture/` is another. Each bundle is self-contained — it has its own `index.md`, its own `log.md`, its own doc files. Three coordinated capabilities make multi-bundle repos first-class:

### `--enable-hidden` CLI flag

The scanner skips hidden directories by default (I-5, I-18). A repository that places an OKF bundle inside `.opencode/architecture/` would be invisible to the server. The `--enable-hidden` flag opts in to traversing hidden directories. Relationship vocabulary and graph constraints are configured separately through the optional repository profile; see [Configuring an OKF Profile](/docs/okf-profile.md).

```
okf-mcp                              # serve — hidden bundles invisible
okf-mcp --enable-hidden              # serve — hidden bundles included
okf-mcp --validate --enable-hidden   # all applicable checks; hidden bundles included
okf-mcp --validate-docs              # document-only checks; hidden bundles invisible
```

The VCS always-skip list (`.git`, `.hg`, `.svn`) is **not** affected by the flag (I-19). Even with `--enable-hidden`, no `.git/` content is ever indexed. This is a structural safety guard, not a policy knob.

### Bundle resolution

Every indexed file and every reserved file has a `Bundle` field (I-17) computed once at `Rebuild` time. The walk-up rule is mechanical:

1. Start from the file's parent directory.
2. Walk up toward the root, checking each ancestor for `<ancestor>/index.md` in the reserved set.
3. The first ancestor with its own `index.md` is the bundle.
4. Fallback: if no ancestor has `index.md`, the bundle is the file's immediate parent directory.

`"."` is used for the root bundle (Go-standard relative-path representation of the current directory, also used as the tree root node name). The walk uses `filepath` package operations throughout, so Windows path separators are handled uniformly.

| File | Reserved `index.md` files | Bundle |
|------|--------------------------|--------|
| `docs/arch.md` | `docs/index.md` | `docs` |
| `docs/sub/deep.md` | `docs/index.md` | `docs` |
| `docs/log.md` | `docs/index.md` | `docs` |
| `guide.md` | `index.md` | `.` |
| `random/notes.md` | (none) | `random` |
| `.opencode/architecture/design.md` | `.opencode/architecture/index.md` | `.opencode/architecture` |

The `bundle` field is included in the `list_docs` and `get_doc` response maps, and as a leaf-only field on `get_index` tree nodes (directory nodes do not carry `bundle`).

### Multi-`log.md` aggregation

A repository with multiple bundles also has multiple `log.md` files. `get_log` aggregates them:

1. Collect every reserved file where the basename is `log.md` (one per bundle).
2. Live-read each `log.md` from disk (I-2), strip frontmatter, parse via `logparser.Parse`.
3. Tag every entry with the source `log.md`'s relative path.
4. Concatenate all entries.
5. Sort: primary key = date descending (newest first), secondary key = source path ascending. `sort.SliceStable` preserves the document order of entries that share both keys (the tertiary tiebreak).
6. Apply the existing filters (`since`, `action`, `limit`).

The top-level `source` field is removed from the response — with multiple sources, a single top-level value is no longer meaningful. The per-entry `source` is the source of truth.

This is a wire-format breaking change for any consumer that previously read the top-level `result.source`. The change is justified: the prior first-wins behavior was a latent bug that silently dropped entries from any non-first `log.md` in a multi-bundle repo.
