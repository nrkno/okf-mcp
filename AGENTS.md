# AGENTS.md: OKF MCP Server

## 1. Overview

**plattform-okf-mcp** is a standalone Go MCP server that scans an OKF-conformant repository for markdown files, builds an in-memory index from YAML frontmatter, and exposes fourteen tools — six core tools (`list_tags`, `list_docs`, `get_doc`, `validate_doc`, `get_index`, `get_log`), seven graph tools (`graph_concept`, `graph_relationships`, `graph_trace`, `graph_search`, `graph_integrity`, `graph_coverage`, `graph_context`), and `external_references` for declared code and test references — so agents can query documentation and navigate relationships between documents without traversing files directly. It also provides complete `--validate` CLI checks, focused `--validate-docs`, `--validate-profile` and `--validate-graph` modes, profile selection and a pre-commit hook invoking complete validation. A separate `--render` mode exports the graph as Mermaid (default), text, Graphviz DOT, JSON or self-contained HTML through `--render-format`, with views, filters and focused neighborhoods.

Single binary — repository relationship profile optional for server navigation and applicable validation; required by profile-only checks, explicit paths or `--require-profile`; no database, no HTTP, no CGO. The current working directory is the scan root. Profile setup/schema are documented in `docs/okf-profile.md` and `docs/okf-profile-format.md`. CLI `--path` selects a directory inside cwd while retaining cwd-relative links. MCP `validate_doc` defaults to `type: all`; focused types are `doc`, `profile` and `graph`, with `docs` accepted as a `doc` alias. `file_path` and `known_types` require explicit doc/docs selection. Validation reloads the selected profile and returns `isError` for violations/incomplete results. A missing optional profile adds a nonblocking `PROFILE_MISSING` warning in all/graph results, pointing to `type: doc` for intentional document-only work. See `docs/ci-validation.md` for scope and exit semantics.

Complete/graph validation reports dangling references as blocking warnings with or without a profile. A loaded profile also enables `untyped_references`: nonblocking warnings for authored concept links under unmapped or missing headings. Intentional reading links may remain untyped; do not add semantic mappings solely to remove warnings. Document-only and profile-only modes keep their focused scope. Graph link findings expose optional `body_line` locations, distinct from document-validation `line`; text labels them as body lines. `graph_integrity` shares these diagnostics, reports `summary.untyped_refs`, and marks any actually loaded profile as loaded, including a concept-only profile; the default fallback remains distinguishable.

The optional root `.okfignore` defines the corpus independently of the profile. Use explicit patterns for known non-OKF artifacts, never missing frontmatter as an exclusion criterion. It applies to every corpus consumer, is captured/rechecked with the inputs, and is fingerprinted when present. Malformed or non-regular policy files fail corpus operations. Profile-only validation does not scan the corpus. See `docs/configuration.md` for the supported pattern subset and `docs/ci-validation.md` for reporting.

Corpus selection prunes `node_modules` at any descendant depth before symlink checks. Repeated `--exclude-dir NAME` adds literal directory basenames to MCP startup, CLI validation and rendering; MCP validation inherits the startup exclusions. CI adapters accept comma-separated `exclude-dirs`. Reports disclose observed pruned paths and incomplete selected checks separately from optional profile skips. The selected profile, referenced resources, and symlinks within the remaining scope retain their existing safety checks.

Entry point: `cmd/okf-mcp/main.go` — selects CLI validation or rendering, or wires the fourteen MCP tool handlers and starts a stdio MCP server via `server.ServeStdio`. `cmd/okf-mcp/validation.go` formats validation reports and handles deadlines. `cmd/okf-mcp/render.go` captures and renders the graph under a deadline, writing artifacts to stdout and diagnostics to stderr.

Rendering is an export, not validation: successful output exits 0 even for empty graphs, dangling references or graph rule violations; inability to produce the artifact exits 2. It preserves parser membership and reports non-concept/reserved Markdown separately. Malformed frontmatter YAML in non-reserved files, invalid selected/discovered profiles, input/read failures and observed changes fail export. `--render` is exclusive with validation modes and `--format`; every `--render-*` option requires `--render`. Rendering shares `--path`, `--profile`, `--require-profile`, `--enable-hidden` and `--timeout`. View selection follows complete capture: `full`, `semantic`, `overview` (type groups), `bundles` or `focused`. Type/relationship filters match exact canonical values. Focus uses a cwd-relative concept path and depth 0–20; semantic view requires a loaded profile. Existing full exports retain schema 1; selections use schema 2 with canonical records and a separate display projection. HTML defaults to overview and embeds the CLI-selected dataset; its UI cannot recover excluded data, and hidden metadata is not redacted. See `docs/graph-rendering.md`.

---

## 2. Package Structure

| Package            | Role                                                                                                                                       |
| ------------------ | ------------------------------------------------------------------------------------------------------------------------------------------ |
| `internal/scanner` | `ScanAll(dir, opts)` — walks `*.md` recursively, applies skip rules (hidden dirs per `ScanOptions.EnableHidden`, non-`.md` files); returns indexable and reserved file paths; `ReadFile(root, rel)` — symlink-aware read confined to the scan root (I-32)   |
| `internal/parser`  | `ParseContent(path, data)` — extracts YAML frontmatter into `Doc` struct without reading files; `DetectFrontmatter` is the single source of truth (I-15)                    |
| `internal/index`   | `Index.Rebuild()` — calls scanner+parser, stores relative paths, computes the `Bundle` field per doc/reserved file (I-17), builds the graph projection, mutex-guarded; `Docs()` + `Tags()` + `Reserved()` + `Tree()` + `Graph()` for reads  |
| `internal/matcher` | `Score()` + `FindBest()` — weighted token scoring (title 3×, tags 2×, description 1×); AND/OR tag filter                                  |
| `internal/validator` | `ValidateDoc()`, `ValidateReserved()`, `ValidateBundle()` — frontmatter conformance checks (E0–E3, W1–W4, N1)                           |
| `internal/logparser` | `Parse(body)` — parses log.md body into structured `LogEntry` slices (date, action, target, detail)                                     |
| `internal/graph`   | `Build()` — builds the directed graph projection from parsed docs and a profile; concept/relationship/trace/search/integrity/coverage/context queries |
| `internal/linkextract` | `Extract(body, docDir, corpusRoot)` — parses Markdown AST with goldmark, extracts links, resolves targets, enforces corpus-root containment (I-30) |
| `internal/profile` | `Load(path)`/`Parse(data)`/`Default()` for MCP; `LoadStrict(path)`/`ParseStrict(data)` for blocking CLI schema, vocabulary and rule-reference checks; shared relationship classification |
| `internal/checker` | `Run(ctx, opts)` — blocking validation reports; `CaptureGraph(ctx, opts)` — captured graph and file inventories without conformance/invariant checks; both reuse input, scope and resource consistency helpers |
| `internal/render` | `Render(ctx, graph, opts)` — deterministic Mermaid/text/DOT/JSON/HTML output; canonical selection, aggregate display views, offline exploration and separate dangling/omission diagnostics |

Tool handlers (`listTagsHandler`, `listDocsHandler`, `getDocHandler`, `validateDocHandler`, `getIndexHandler`, `getLogHandler`, `graphConceptHandler`, `graphRelationshipsHandler`, `graphTraceHandler`, `graphSearchHandler`, `graphIntegrityHandler`, `graphCoverageHandler`, `graphContextHandler`) live in `cmd/okf-mcp/main.go`. Tool definitions (`listTagsTool`, `listDocsTool`, `getDocTool`, `validateDocTool`, `getIndexTool`, `getLogTool`, `graphConceptTool`, `graphRelationshipsTool`, `graphTraceTool`, `graphSearchTool`, `graphIntegrityTool`, `graphCoverageTool`, `graphContextTool`) are package-level variables — tests in `cmd/okf-mcp/` share them directly for schema parity.

---

## 3. Design Invariants

Every change must preserve these. When a change would break one, stop and escalate.

- **I-1**: Every `file_path` in tool responses is relative to cwd (enforced in `Index.Rebuild` via `filepath.Rel`)
- **I-2**: `get_doc` and `get_log` content is live-read from disk (`scanner.ReadFile` in handlers, confined to the scan root per I-32; not cached in `Rebuild`)
- **I-3**: Files missing the `type` field are silently skipped — never indexed
- **I-4**: `index.md` and `log.md` are never indexed (scanner basename skip-list); surfaced via `Reserved()` (I-8)
- **I-5**: Hidden directories (names starting with `.`) are skipped by default; `--enable-hidden` opts in to traversing them, except VCS internals (`.git`, `.hg`, `.svn`) which are always skipped
- **I-6**: `get_doc` is deterministic — tie-break by alphabetical `file_path` ascending
- **I-7**: Zero-doc startup does not crash — returns empty results, not panic
- **I-8**: `index.md` and `log.md` appear in `Reserved()` but never in `Docs()`
- **I-9**: `validate_doc(type="doc")` returns zero errors for a conformant bundle
- **I-10**: `validate_doc` returns at least one error for a file with frontmatter but no `type` field
- **I-11**: `get_index` returns a tree whose leaves are indexed `.md` files and reserved files
- **I-12**: `get_log` returns entries from all `log.md` files in the index, merged in reverse-chronological order, each tagged with `source` (relative path to its log.md); ties broken by source ascending, then document order
- **I-13**: `--validate` runs all applicable document/profile/graph checks, explicitly discloses checks skipped for an absent optional profile, and exits 0 only after complete applicable success, 1 for violations, 2 when validation cannot complete. Profile-only checks, explicit profile paths and `--require-profile` require a valid profile. Focused CLI modes and MCP `validate_doc` use the same checker/status contract; the MCP result sets `isError` for nonzero outcomes.
- **I-14**: Pre-commit hook invokes complete `okf-mcp --validate` and blocks commit on any nonzero exit
- **I-15**: `parser.DetectFrontmatter` is the single source of truth for frontmatter detection
- **I-16**: `ValidateReserved` checks E3 structure and log N2/N3 notifications (E0 on read failure); `ValidateDoc` applies E0/E1/E2/W1–W4/N1
- **I-17**: Every document response (`list_docs`, `get_doc`, `get_index` leaf) includes a `bundle` field: the relative path to the nearest ancestor directory containing `index.md`, or the file's immediate parent directory if no ancestor has one
- **I-18**: `--enable-hidden` defaults to off. When off, all dot-dirs remain skipped; dependency/custom exclusions apply independently
- **I-19**: VCS directories (`.git`, `.hg`, `.svn`) are always skipped regardless of `--enable-hidden`. `node_modules` and explicitly excluded directory basenames are pruned before symlink inspection across all corpus consumers.
- **I-20**: Every node and edge in the graph is derived from an OKF source document. No graph mutation API exists.
- **I-21**: Two consecutive `Rebuild`s on identical documents and local resource state produce identical graph output (same nodes, same edges, same ordering).
- **I-22**: Every node in the graph corresponds to an indexed document (one that passed the parser gate: has frontmatter with non-empty `type`).
- **I-23**: Every graph edge joins indexed concepts. A declared relationship whose target is not indexed is recorded as dangling with source file, raw target and heading context; an existing resource cannot satisfy it.
- **I-24**: For every edge A→B with type T, querying B's incoming relationships returns A with type `inverse(T)`. Inverse edges are derived, not stored as separate facts.
- **I-25**: Under unrecognized headings, links to indexed concepts are `untyped` relationships. Links to other existing local regular files/directories are ordinary navigation and create no graph edges; missing local targets are dangling.
- **I-26**: With no profile loaded, all relationships are `untyped`. Graph tools still function: navigation, search, trace, context all work with untyped edges. Integrity queries that depend on profile rules return empty results with a note that no profile is loaded.
- **I-27**: All file paths in graph tool responses are relative to the scan root, consistent with I-1.
- **I-28**: Graph tools handle zero-document and zero-edge corpora without panic. Empty graph returns empty results, not errors.
- **I-29**: Every unresolvable link is recorded with: source file path, raw link target string, and the heading context under which it was found.
- **I-30**: Every resolved Markdown path in the graph MUST remain inside the configured OKF scan root. Path traversal inputs such as `../../../../etc/passwd` MUST NOT escape the corpus root during link resolution, graph inspection, or any query operation. A link whose resolved path falls outside the scan root is silently dropped — not returned by the extractor, not recorded as a graph node, edge, or dangling reference.
- **I-31**: No two relationship definitions in a loaded profile MAY share the same normalized heading alias. If two relationships claim the same alias, `profile.Load()` rejects the profile with a descriptive error naming the conflicting alias and the two relationship definitions involved.
- **I-32**: Navigation MUST NOT index or return content whose real location is outside the scan root. Document, reserved-file and discovered-profile reads go through `scanner.ReadFile`, including live reads after indexing. A symlink whose real target is inside the root is followed; one that points outside, or cannot be resolved, is omitted with a stderr warning that names only the link. An explicit `--profile` is operator configuration and may be outside the root.

---

## 4. Using gopls in This Repo

**gopls is registered as an MCP server in this opencode environment. Use it for Go symbol work — it is faster and more accurate than grep for this codebase.**

Reach for gopls instead of Read/Grep when:

- **Finding where a function or type is defined** → `gopls_go_search` to locate it, then `gopls_go_file_context` for cross-file dependencies
- **Finding all callers of a function** → `gopls_go_symbol_references` (e.g. all callers of `Index.Rebuild`)
- **Checking what a package exports** → `gopls_go_package_api` with the import path
- **Checking for build errors or type diagnostics** → `gopls_go_diagnostics`
- **Renaming a symbol safely across the repo** → `gopls_go_rename_symbol`

Internal package import paths for `gopls_go_package_api`:

```
github.com/nrkno/plattform-okf-mcp/internal/scanner
github.com/nrkno/plattform-okf-mcp/internal/parser
github.com/nrkno/plattform-okf-mcp/internal/index
github.com/nrkno/plattform-okf-mcp/internal/matcher
github.com/nrkno/plattform-okf-mcp/internal/validator
github.com/nrkno/plattform-okf-mcp/internal/logparser
github.com/nrkno/plattform-okf-mcp/internal/graph
github.com/nrkno/plattform-okf-mcp/internal/linkextract
github.com/nrkno/plattform-okf-mcp/internal/profile
github.com/nrkno/plattform-okf-mcp/internal/checker
github.com/nrkno/plattform-okf-mcp/internal/render
```

Do **not** reach for gopls to read file content, check test output, or run builds — use `Read` and `Bash` for those.

---

## 5. Build, Test & Verify

```bash
# Build
go build ./cmd/okf-mcp
CGO_ENABLED=0 go build ./cmd/okf-mcp   # static binary (production)

# Test — always with race detector
go test -race ./...
go test -race -shuffle=on -count=3 ./cmd/okf-mcp/...   # integration: shuffle for order-independence

# Vet + lint
go vet ./...
golangci-lint run ./...

# Vulnerability check
govulncheck ./...
```

**Pre-commit:** `go test -race ./...` and `go vet ./...` must both be clean before pushing.

The integration test suite in `cmd/okf-mcp/` drives all assertions through the real MCP JSON-RPC pipe using `mcptest` — do not bypass it with direct handler calls. Tests that reassign the global `idx` must NOT call `t.Parallel()`.

---

## 6. OKF Documentation Standard

The full standard is in `docs/okf-standard.md` (queryable via `get_doc(topic="okf standard")`). Key rules for agents modifying docs in this repo:

- Every `docs/*.md` file (except `index.md`) must have YAML frontmatter with a non-empty `type:` field
- `index.md` has **no frontmatter** — required by OKF spec
- Canonical concept `type` values are declared in `.okf-profile.yaml`; extend that vocabulary with accepted new types in the same change as their documents. Reserved `log.md` uses `type: Log` separately from the concept vocabulary.
- Tags: lowercase, hyphenated strings
- Cross-links: bundle-relative paths (e.g. `/docs/file.md`)

### Update obligation

Any code change that alters documented behavior triggers this section — you do not have to be told separately. If a change affects tool behavior, configuration, or deployment, update the relevant `docs/*.md` in the SAME commit as the code change. When modifying any `docs/` file: (1) update its `timestamp:` field to the current date; (2) add a dated entry to `docs/log.md` (newest first, bold action prefix: `**Update**`, `**Creation**`, `**Migration**`, `**Deprecation**`).

---

## 7. Conventional Commits & Release Triggers

This repo uses **semantic-release** (`@semantic-release/commit-analyzer` with the `conventionalcommits` preset) to automate releases on push to `main`. The `Conventional Commits` prefix in each merged commit message determines whether a release fires, and at what level. Configuration lives in `.releaserc.json`.

| Prefix | Release level | Version bump (from 0.4.0) |
|--------|---------------|---------------------------|
| `feat!:` or `BREAKING CHANGE:` footer | Major | 0.4.0 → 1.0.0 |
| `feat:` | Minor | 0.4.0 → 0.5.0 |
| `fix:` | Patch | 0.4.0 → 0.4.1 |
| `perf:` | Patch | 0.4.0 → 0.4.1 |
| `chore:`, `docs:`, `style:`, `refactor:`, `test:`, `ci:`, `build:`, `revert:` | **No release** | (no version change) |

> **A `chore:`, `docs:`, `refactor:`, `test:`, or other non-triggering prefix WILL merge cleanly but will NOT produce a release.** This is the gotcha that just bit us.

**Worked example (this session):** PR #13 used `chore(instructions):` and merged without producing a patch release. PR #14 used `fix(instructions):` to land the same content with a patch-release trigger. The content was identical — only the commit prefix differed. `chore:` is invisible to the release pipeline.

**Pre-commit self-check:** Before pushing, read the commit message and ask: *"Does the prefix match the release impact I want?"* Default to `fix:` for any user-facing behavior change, even small ones.

The canonical mapping is in the `conventionalcommits` preset of `@semantic-release/commit-analyzer`. To verify the current rules, check `.releaserc.json` and the workflow in `.github/workflows/create-release.yaml`.

---

## 8. Key Documentation

These docs are served by the `okf-mcp` server itself when running in this repo — agents can call `get_doc(topic="architecture")` directly rather than opening files.

| Document                | Content                                                               |
| ----------------------- | --------------------------------------------------------------------- |
| `docs/architecture.md`  | Package responsibilities, invariants I-1→I-32, scoring model, graph projection data model          |
| `docs/tools.md`         | `list_tags`, `list_docs`, `get_doc`, `validate_doc`, `get_index`, `get_log`, `graph_concept`, `graph_relationships`, `graph_trace`, `graph_search`, `graph_integrity`, `graph_coverage`, `graph_context`, `external_references` — params, response shapes, errors |
| `docs/configuration.md` | MCP client setup, permission strings for all fourteen tools, `--profile` flag, opencode/Claude examples |
| `docs/okf-standard.md`  | OKF frontmatter schema, type vocabulary, conventions                  |
| `docs/deployment.md`    | Build, install, release binaries, validation CLI modes, pre-commit hook   |
| `docs/ci-validation.md` | Complete and focused validation modes, strict profile rules, scope, reports, exit codes, migration and CI examples |
| `docs/graph-rendering.md` | Graph views and filters, offline HTML exploration, Mermaid/text/DOT/JSON exports, scope, versioned schemas, failure semantics and validation limits |
| `docs/log.md`           | Chronological record of changes to docs/ files                        |
