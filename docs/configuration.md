---
type: Configuration
title: Configuration
description: How to register okf-mcp in MCP hosts and configure repository profiles, CLI flags, working directories, graph validation and graph rendering.
tags: [configuration, mcp, opencode, claude, permissions, client-setup, multi-bundle, hidden, okf-profile]
timestamp: 2026-12-29T13:08:36Z
---

# Configuration

## Repository profile and scan root

The process working directory becomes the scan root. Run the binary from the repository root you want to index, or set that directory in the host configuration.

Create `.okf-profile.yaml` at that root to configure relationship classification and graph integrity checks. See [Configuring an OKF Profile](/docs/okf-profile.md) for complete examples and OpenCode V2 setup, and [OKF Profile Format](/docs/okf-profile-format.md) for fields and defaults.

### Symbolic links

MCP navigation follows a symlinked Markdown file, `index.md` or `log.md` only when its real location is inside the scan root. This applies to relative and absolute links. A link to a file outside the root, or a broken link, is left out of every navigation tool, and stderr names the link without its target:

```
okf-mcp: WARN: skipping /path/to/repo/docs/link.md: path does not resolve inside the scan root: "docs/link.md"
```

To serve such a document, copy it into the repository or start the server from a directory that contains both locations. Symlinked directories are not traversed. Validation, rendering and `external_references` are stricter: they reject every Markdown symlink in scope, including links that stay inside the root.

These limits remain:

- **Symlinked working directory:** if the working directory path itself ends in a symlink and the server sees that path, for example through `PWD`, it can index nothing. Start it from the real directory. A symlink higher up the path works.
- **Links into excluded directories:** a link whose target is inside the root is served even if the target is in a directory that the scan skips, such as `.git`, a hidden directory or `node_modules`, or matches `.okfignore`. Exclusions apply to the link's own path.
- **Hard links and bind mounts:** these look like ordinary files and directories, so content they bring in from outside the root is not detected.
- **Named pipes:** a named pipe with a `.md` name inside the root blocks navigation calls until something writes to it, and the blocked server may ignore a normal termination signal. Remove it or exclude it with `.okfignore`.

## CLI flags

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
  -profile string   Path to an OKF relationship profile YAML file
  -require-profile  Require a profile for validation or rendering
  -format string    Validation output: text or json (default "text")
  -timeout duration Validation or rendering deadline (default 30s)
```

Choose one validation mode or `--render`. With none selected, the binary starts the MCP server. CLI runs and `validate_doc` calls read the current selected profile. Restart the MCP server after profile edits before using the other graph tools, whose projection retains the startup-loaded profile.

### Validation modes

| Flag | Scope |
|---|---|
| `--validate` | Complete selected-file inventory, document conformance and graph checks; strict profile and its rules when available |
| `--validate-docs` | Exhaustive per-file document conformance; types checked against a profile when available |
| `--validate-profile` | Strict profile schema and supported rule references; no corpus scan |
| `--validate-graph` | Indexability, dangling references and orphan advisories; declared types, endpoint restrictions and invariants when a profile is available |

Run the complete gate from the repository root:

```bash
okf-mcp --validate --path docs --profile .okf-profile.yaml --enable-hidden
```

Complete and graph-only validation run profile-independent checks when no profile is discovered, and include canonical type, endpoint and invariant checks when a profile is available. Use `--require-profile` when all profile checks are mandatory. Document errors and warnings block complete/document-only validation. Graph-only mode checks indexability but does not require title, description or tags. Required dangling, endpoint and invariant findings block regardless of severity labels.

An absent automatically discovered profile is permitted in complete, document-only and graph-only modes, with unavailable checks listed in `checks_skipped`. Profile-only mode, `--require-profile` or an explicit `--profile` path requires a profile. Any existing malformed or inaccessible profile fails. Document-only checks can validate frontmatter and reserved files without a closed type vocabulary.

All validation modes share these exit codes:

- `0` — all applicable and required checks completed without blocking findings.
- `1` — document, profile or graph violations.
- `2` — invalid usage or inability to complete.

`--format text` writes the report to stderr. `--format json` writes a report with `schema_version: 1` and an explicit `mode` to stdout. `--timeout` accepts a positive Go duration such as `30s` or `2m` and defaults to `30s`. See [CI Documentation Validation](/docs/ci-validation.md) for the complete contract and reusable integrations.

**Migration:** `--validate` previously checked only indexed-document conformance. It now requests all applicable checks and explicitly discloses checks skipped for an absent optional profile. Use `--validate-docs` for document-only work and `--require-profile` for mandatory profile enforcement. All selected documents are inventoried and document warnings are blocking. The included pre-commit hook calls `--validate`.

### Rendering mode

`--render` exports the selected graph. `--render-format` accepts `mermaid` (default), `text`, `dot`, `json` or `html`. The artifact goes to stdout and diagnostics to stderr. `--path`, `--profile`, `--require-profile`, `--enable-hidden`, `--exclude-dir` and `--timeout` apply to rendering as well as validation.

```bash
okf-mcp --render --path docs > okf-graph.mmd
okf-mcp --render --path docs --render-format json > okf-graph.json
okf-mcp --render --path docs --render-format html > okf-graph.html
okf-mcp --render --path docs --render-view overview > okf-overview.mmd
```

`--render-view` accepts `full`, `semantic`, `overview`, `bundles` or `focused`. Existing formats default to `full`; HTML defaults to `overview`, with interactive search and navigation in a self-contained offline file. The semantic view requires a loaded profile and includes classified relationships without asserting their validity.

`--render-type` and `--render-relationship` accept exact canonical values as comma-separated lists or repeated flags. Whitespace around values is trimmed; empty components are errors. `--render-focus` selects an indexed cwd-relative concept path and implies the focused view. `--render-depth` requires a focus, accepts `0` through `20`, and defaults to `1`; neighborhood traversal follows both directions while preserving authored edge direction. Unknown focus paths and incompatible options fail with exit `2`.

Filters select from a fully captured graph, with original, included and excluded counts. They do not change link resolution or create dangling references. The existing complete JSON export remains schema `1`; selected views use schema `2`, preserving canonical concept and occurrence records alongside a separate display projection. HTML embeds only the CLI-selected graph; browser controls cannot recover CLI-excluded facts, and hiding embedded metadata does not remove it from the file.

Rendering exits `0` after a successful export and `2` for invalid usage or inability to produce the artifact. It does not use validation exit `1`: dangling references, unknown concept types and profile invariant violations remain exportable. Empty graphs also succeed. Ordinary Markdown omitted by the parser gate is listed explicitly. Malformed frontmatter YAML in non-reserved files, an invalid profile, input/read failures and observed changes fail rendering. See [Documentation Graph Rendering](/docs/graph-rendering.md) for the full format and scope contract.

Do not combine `--render` with a validation mode. All `--render-*` options require `--render`; `--format` requires a validation mode. Select validation separately when the result must enforce documentation policy.

### CI integration inputs

The reusable GitHub action and GitLab remote template use `mode: all` and `require-profile: 'true'` by default. Their focused modes are `documents`, `profile` and `graph`. Both accept `working-directory`, `path`, `profile`, `require-profile`, `enable-hidden`, `exclude-dirs` and `timeout`, and always request JSON output. Set `require-profile: 'false'` and leave `profile` empty to permit intentional profile-free CI. Paths resolve from the selected validation root, with the caller workspace as the outer containment boundary.

Pin the GitHub action's `uses` reference to a reviewed full commit. For GitLab, pin the remote-include URL and required `source-ref` input to the same commit; `job-name` and `stage` let the added job fit an existing pipeline. The template does not replace global workflow or stage configuration. See [CI Documentation Validation](/docs/ci-validation.md) for exact defaults, root merge-request rules and consumption examples.

### `--path string`

Path of the directory to validate or render, relative to cwd by default. Defaults to `.` (the cwd). Applies to rendering and validation modes that scan documents; profile-only validation does not need a corpus scan.

```bash
okf-mcp --validate --path docs
okf-mcp --validate-docs --path docs
okf-mcp --validate-graph --path docs
```

The selected directory must remain within cwd. Explicit corpus paths and MCP `file_path` selections must use the exact on-disk spelling of every component beneath the scan root; absolute selections must also match the root spelling. Case variants or other noncanonical filesystem aliases are rejected even if the filesystem resolves them. This preserves the case-sensitive ignore and directory-exclusion rules and is checked again before completion. Paths in findings and root-relative links retain cwd as their root; only selected documents participate in the graph. Choose a selection containing all required concept endpoints. `--path` does not change the MCP server's scan root.

### `.okfignore`

Place an optional UTF-8 `.okfignore` file at the working-directory scan root. It is independent of the relationship profile and works without one. MCP indexing, CLI/MCP corpus validation, rendering, and both CI adapters use it automatically. `--path` narrows the corpus without rebasing the patterns; nested `.okfignore` files are not loaded. The current root policy is reloaded for each corpus operation, including MCP rebuilds. Profile-only validation does not read it.

```gitignore
# Root repository guidance (not OKF documents)
/README.md
/AGENTS.md
/tests/trace-matrix.md

# Non-document artifacts
/generated/
vendor/
**/*.draft.md
```

The syntax is a deliberately bounded, exclusion-only subset of familiar gitignore patterns:

| Pattern | Meaning |
|---------|---------|
| `# comment` or blank line | Ignored; leading/trailing whitespace is trimmed |
| `README.md` | Match that basename at any depth, case-sensitively |
| `/README.md` | Match only at the scan root |
| `tests/trace-matrix.md` | Match that root-relative path |
| `vendor/` | Prune matching directories at any depth |
| `*.draft.md`, `file?.md`, `[ab].md` | Single-component glob using Go path matching; `[^ab]` is a negated character class |
| `**/*.draft.md`, `foo/**/bar.md`, `foo/**` | `**` matches zero or more whole components; trailing `/**` matches descendants |

LF and CRLF are accepted. Backslash escapes, `!` re-inclusion rules, embedded double-stars within a component, empty/parent/current path components and invalid glob syntax are rejected rather than silently interpreted. Patterns have no inline comments. Use `/` separators on every platform. This is not full Git ignore compatibility; rules never re-include anything. The file must be a regular file no larger than 1 MiB, not a symlink or special file.

Built-in VCS, hidden-directory, dependency and `--exclude-dir` policies remain independent. Ignore rules are applied before strict symlink checks and Markdown parsing; a matching non-Markdown symlink is eligible for directory-pattern pruning without following its target. Directory subtrees are not enumerated. The policy itself and the selected profile are not exempt from their own input checks.

Use narrow patterns for independently identified non-OKF material. Do not ignore a malformed intended concept just to pass validation. Explicitly selecting an ignored file or subtree fails; declared relationships to ignored concepts remain dangling, while ordinary links to existing local resources still use the existing resource-safety checks. Reports disclose `ignore_file`, observed `ignored_files` (Markdown files or symlink entries) and `ignored_directories` (pruned real directories), omitting empty fields. The policy's bytes participate in the corpus fingerprint; its presence, identity, metadata and contents, and observed ignored-path membership are rechecked before strict completion.

### `--exclude-dir NAME`

`node_modules` directories and matching symlink entries are always outside the scan, at any descendant depth. Repeated `--exclude-dir NAME` options add exact, case-sensitive directory basenames. Names are literal, not glob patterns or paths; Markdown filenames are not accepted. For example:

```sh
okf-mcp --validate --exclude-dir generated --exclude-dir build-output
okf-mcp --render --exclude-dir generated --render-format html > graph.html
okf-mcp --enable-hidden --exclude-dir generated
```

Pass the same flags when registering the MCP server; its validation calls inherit the startup directory exclusions. For CI, use `exclude-dirs: 'generated,build-output'`. Directly selecting an excluded subtree is an error. Reports list observed dependency/custom exclusions, and declared graph relationships targeting excluded concepts remain dangling. Hidden-directory and VCS policies continue to apply independently. Choose additional exclusions carefully: they define the corpus boundary, not a way to silence findings inside the intended corpus.

### `--enable-hidden`

The scanner skips hidden directories by default — any directory whose name starts with `.` (e.g. `.git`, `.opencode`) is invisible to the index. The `--enable-hidden` flag opts in to traversing those directories (I-5, I-18). The flag composes with the MCP server, rendering and all validation modes that scan documents:

```bash
# Serve a multi-bundle repo where the second bundle lives in .opencode/architecture/
okf-mcp --enable-hidden

# Validate both bundles in CI
okf-mcp --validate --enable-hidden

# Check document conformance only, including hidden bundles
okf-mcp --validate-docs --enable-hidden
```

**VCS always-skip list (I-19).** The flag is opt-in for general hidden directories, but the VCS internals (`.git`, `.hg`, `.svn`) are **always** skipped regardless of the flag. This is a structural safety guard, not a policy knob — even with `--enable-hidden`, no VCS content is ever indexed. If you have a non-standard VCS tool that produces a directory you actually want indexed, do not place it under a name in the skip list.

**Default is off.** When `--enable-hidden` is not set, every dot-dir is skipped, independently of dependency/custom exclusions, including the canonical `.opencode/architecture/` bundle shipped with this repo's own docs tooling. If your repo places an OKF bundle under `.opencode/`, you must launch `okf-mcp` with the flag to see it.

### `--profile string`

Loads an OKF relationship profile YAML file that defines typed relationships between documents. MCP server profile loading uses this resolution order:

1. Explicit path from `--profile`.
2. Auto-discovered `.okf-profile.yaml` in the scan root (current working directory).
3. The built-in default (empty) profile, which classifies every link as `"untyped"`.

For the MCP server, if `--profile` points to a missing or invalid file, the process exits with code `2`. If an auto-discovered `.okf-profile.yaml` is invalid, a warning is logged to stderr and the server falls back to the default profile so it can still start. A discovered profile that links outside the scan root is treated the same way; pass its path with `--profile` to use a shared profile.

CLI validation and MCP `validate_doc` use strict loading. A profile is required only for profile-only checks, an explicit path or a profile-required invocation. Other modes permit an absent automatically discovered profile and disclose unchecked vocabulary/profile rules. Invalid schema, identifiers and rule references are violations; file access failures mean validation could not complete. Validation never substitutes the empty default after a malformed profile. A loaded profile supplies canonical `concept_types`; MCP `known_types` can further restrict validation selected with explicit `type: doc` or its `docs` alias. Server startup/navigation retains the tolerant behavior above.

MCP `validate_doc` defaults to `type: all`. Use `type: doc` for document-only work (`docs` remains an alias), or select `profile` or `graph`. `file_path` and `known_types` require explicit doc/docs selection. In all/graph results, an absent optional profile adds the nonblocking `PROFILE_MISSING` warning pointing to `type: doc`; explicit doc/docs selection omits that warning. Skipped checks remain visible, and requiring a profile still makes its absence fail. CLI output continues to disclose missing optional rules through `checks_skipped` without this MCP warning.

Rendering also parses selected profiles strictly, with no fallback after an invalid discovered profile. It allows an absent optional profile with a stderr notice; explicit missing profiles and `--require-profile` fail. Profile loading supplies relationship classification, while vocabulary and invariant enforcement remain validation concerns.

The MCP server logs profile loading to stderr. CLI validation includes profile selection in its report; graph exports include profile selection metadata.

```bash
# Explicit profile
okf-mcp --profile ./profiles/domain.yaml

# Auto-discovered .okf-profile.yaml in cwd
okf-mcp
```

## Runtime behaviour

In MCP server mode, `okf-mcp` communicates exclusively over stdio (JSON-RPC). It has no network interface and no authentication. It is designed to run as a subprocess of the MCP host process — the host starts it, pipes stdin/stdout, and terminates it when the session ends.

On startup, `okf-mcp` prints to stderr:

```
okf-mcp: serving /path/to/repo
okf-mcp: loaded profile "Domain" from /path/to/repo/.okf-profile.yaml
```

This confirms which directory is being scanned and which profile was loaded. If the path is wrong, adjust the working directory in the host configuration.

## opencode

The example below uses an earlier OpenCode host format. For current OpenCode V2, including explicit profile loading and `cwd`, use [Configuring an OKF Profile](/docs/okf-profile.md).

Add a server entry to `opencode.json` and include all tool names in the `permissions.allow` list:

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

The permission strings follow the opencode pattern `mcp__<server-key>__<tool-name>`. If you register the server under a different key than `okf-mcp`, update the permission strings to match.

## Claude Desktop

Register the server in `~/Library/Application Support/Claude/claude_desktop_config.json` (macOS) or the equivalent on your platform:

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

Claude Desktop does not use a separate permission allow-list — registering the server is sufficient.

## Auto-registration via `WithInstructions`

`okf-mcp` uses the MCP `instructions` field (set via `server.WithInstructions(...)` in mcp-go) to inject usage guidance into the agent system prompt on every session start. opencode reads this field from the server's `initialize` response and includes it automatically.

The injected instructions frame okf-mcp as the primary way to find documentation, code definitions, architecture design, decision records, and reports — and tell the agent to use the server before reading files directly. They describe each tool:

1. **`get_index`** — browse the tree and discover which OKF bundles are in scope.
2. **`list_docs`** — list all indexed documents (each tagged with its `bundle`).
3. **`list_tags`** — discover available topics and tags across all bundles.
4. **`get_doc(topic, tags?)`** — retrieve a document, scored by title/tag/description match.
5. **`validate_doc`** — run all applicable checks by default, or select doc (docs alias), profile or graph; returns `isError` for violations/incomplete runs and preserves structured findings.
6. **`get_log`** — access structured change log entries (each tagged with its source `log.md` path).
7. **`graph_concept`** — return metadata and edge counts for a single concept.
8. **`graph_relationships`** — return direct one-hop incoming/outgoing edges for a known concept; use `graph_trace` for transitive traversal.
9. **`graph_trace`** — follow relationships transitively upstream/downstream from a known concept.
10. **`graph_search`** — find graph concepts by topic/type/tags; use this when you don't yet know the file path.
11. **`graph_integrity`** — audit graph structure for dangling links, orphans, profile violations, and superseded dependencies.
12. **`graph_coverage`** — test whether concepts of one type have a relationship path to another type.
13. **`graph_context`** — return a bounded neighborhood for reasoning context when loading the entire graph would be excessive.
14. **`external_references`** — look up code and test declarations by source document or by target path and symbol.

The instructions also mention that the server is launched with `--enable-hidden` to include dot-directory bundles like `.opencode/`; VCS internals (`.git`, `.hg`, `.svn`) are always skipped.

No AGENTS.md entry is needed. No additional configuration beyond the server registration and permissions above is required.
