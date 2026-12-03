---
type: Playbook
title: Documentation Graph Rendering
description: Export the OKF documentation graph as Mermaid, plain text, Graphviz DOT or JSON, with reproducible graph semantics, explicit omissions, profile selection and separate validation.
tags: [graph, rendering, mermaid, graphviz, cli, export, documentation]
timestamp: 2026-12-03T15:46:00Z
---

# Documentation Graph Rendering

Run `okf-mcp --render` from the repository root to export its documentation graph. The default format is Mermaid. Select `text`, `dot` or `json` with `--render-format` for terminal inspection, Graphviz or downstream processing.

```sh
okf-mcp --render --path docs > okf-graph.mmd
okf-mcp --render --path docs --render-format text
okf-mcp --render --path docs --render-format dot > okf-graph.dot
okf-mcp --render --path docs --render-format json > okf-graph.json
```

The artifact goes to stdout. Profile notices, omitted-file diagnostics, an export summary and errors go to stderr. Mermaid and DOT output are raw source, without Markdown fences. No MCP client, browser or diagram renderer is required to generate these files.

Rendering exports the graph as it exists. It does not run document conformance, endpoint or cardinality checks. Use [CI Documentation Validation](/docs/ci-validation.md) when the result must enforce documentation policy.

## Formats

| `--render-format` | Output | Typical use |
|---|---|---|
| `mermaid` (default) | Top-down flowchart source | Paste the source into a fenced `mermaid` block in a Markdown viewer that supports Mermaid |
| `text` | Concept inventory with outgoing relationships and separate diagnostics | Inspect a graph in the terminal or retain a readable build artifact |
| `dot` | Directed Graphviz DOT source | Generate an SVG or PNG with an external Graphviz installation |
| `json` | Versioned nodes, authored edges, dangling references and capture metadata | Process the graph with scripts or another visualization tool |

With Graphviz installed, convert the exported DOT source separately:

```sh
dot -Tsvg okf-graph.dot -o okf-graph.svg
dot -Tpng okf-graph.dot -o okf-graph.png
```

`okf-mcp` does not invoke Graphviz or include an SVG/PNG renderer. Its Mermaid and DOT labels contain the concept type, title when present, and source path. Edges are labeled with their canonical relationship type. Diagram identifiers are generated from sorted concept paths; label text is escaped against diagram syntax, and no click directives are generated.

Mermaid viewers can interpret label content after parsing the graph. Depending on the viewer's version and configuration, `API **deprecated**` may display emphasis, `fa:fa-server` may become an icon, and `$$x+y$$` may become a mathematical expression. The [Mermaid 11.12.1 label pipeline](https://github.com/mermaid-js/mermaid/blob/mermaid%4011.12.1/packages/mermaid/src/rendering-util/createText.ts) and [Markdown conversion](https://github.com/mermaid-js/mermaid/blob/mermaid%4011.12.1/packages/mermaid/src/rendering-util/handle-markdown-text.ts) perform this presentation processing separately from graph parsing. Syntax escaping does not guarantee a literal visual rendering of every label. Use JSON when exact original metadata is required, or text output for readable, quoted strings with visible control-character escapes.

Dangling references and excluded Markdown files appear in Mermaid/DOT comments, and in separate text or JSON sections. They are not drawn as invented concepts. Inspect the source, select text/JSON or run validation when you need those diagnostics; diagram viewers normally hide comments.

## Scope and profile selection

The current working directory is the root for all concept paths and root-relative Markdown links. `--path` selects a directory within that root, defaulting to `.`. Only concepts in the selected directory participate in the graph. Selecting `docs` does not change `/docs/example.md` into `/example.md`.

```sh
okf-mcp --render --path docs --profile profiles/engineering.yaml
okf-mcp --render --path docs --require-profile --enable-hidden --timeout 1m
```

These options share their meaning with [Configuration](/docs/configuration.md):

| Option | Rendering behavior |
|---|---|
| `--path` | Select a real directory inside the working directory; symlink and VCS-directory selections are rejected |
| `--profile` | Load this profile instead of root `.okf-profile.yaml`; an explicit path must exist and parse strictly |
| `--require-profile` | Fail if automatic profile discovery finds no file |
| `--enable-hidden` | Include hidden directories; `.git`, `.hg` and `.svn` remain excluded |
| `--timeout` | Positive capture/rendering duration, default `30s` |

Without a discovered profile, rendering succeeds with a stderr notice and all concept relationships are `untyped`. An existing invalid profile is an error; rendering does not fall back to the empty profile after a parse failure. A profile provides relationship classification, but rendering does not apply its closed concept vocabulary or graph obligations. For example, a document with a new, undeclared type remains visible so that the graph can be inspected before the profile is updated.

The scanner shares the validation scope policy: it rejects Markdown symlinks, symlinked directories and non-regular Markdown inputs, but ignores unrelated non-Markdown symlinks to non-directory or missing targets. Target metadata is inspected only to distinguish directories, without traversing links or reading linked content. Other target metadata errors fail capture. The selected profile must still be a regular file. It checks ordinary resource targets inside the working-directory root and rejects symlink components or unsupported resource kinds. File read failures and changing captured inputs prevent an export from being published.

## What is represented

The renderer consumes the same graph projection as the existing [graph tools](/docs/tools.md#graph_concept):

- A concept is a parsed Markdown document with recognized frontmatter and a non-empty `type`. The export includes isolated concepts, cycles and self-links.
- Each authored forward link between concepts produces an edge. Repeated links remain repeated edges. Incoming inverse relationships are query views and are not additional exported edges.
- Relationship names come from the selected profile. Links under unrecognized headings become `untyped` when they target indexed concepts.
- A declared relationship must target a concept in the selected scope. A link to an ordinary resource, reserved file or out-of-scope concept is recorded as dangling even when the target file exists.
- Under an unrecognized heading, a link to an existing local file or directory outside the concept set is ordinary navigation and produces no graph edge. A missing local target is dangling.
- `index.md` and `log.md` are reserved Markdown files and never become concepts. Other Markdown without recognized frontmatter or a non-empty type is listed as unindexed. This includes an unclosed frontmatter block, following the existing parser gate; rendering does not diagnose its conformance.

Malformed YAML inside a non-reserved file's recognized frontmatter block aborts rendering. Reserved-file conformance is checked by validation, not rendering. Missing titles, descriptions or tags do not remove concepts; missing title/description warnings use quoted paths in stderr. Rendering therefore reports ordinary non-concept Markdown explicitly while refusing to produce a partial graph after a parsing or I/O error.

The existing link extractor strips query/fragment suffixes from file links and decodes URL-encoded paths. It does not validate section identifiers. External URLs, fragment-only links, links inside code/HTML, and paths escaping the working-directory root are outside the graph projection. See [Architecture](/docs/architecture.md#graph-projection) for the underlying graph model.

## JSON contract

`--render-format json` emits one JSON object with `schema_version: 1`. This is a graph export schema, separate from the validation report schema. Collections are arrays, including when empty; no timestamp or absolute checkout root is inserted.

| Field | Meaning |
|---|---|
| `schema_version` | Export schema version, currently `1` |
| `scope` | Selected corpus directory relative to the working-directory root |
| `profile_loaded` | Whether a profile was loaded, including a type-only profile with no relationships |
| `profile_path` | Selected or automatically discovered profile path, relative to the working directory when possible; also present when the optional profile is absent |
| `input_sha256` | Fingerprint of captured profile/Markdown bytes and observed resource path/existence/kind states |
| `nodes` | Indexed concepts, sorted by `file_path` |
| `edges` | Authored forward relationships, sorted by source, target, type, heading and line |
| `dangling` | Unresolved references, sorted by source, raw target, heading and line |
| `unindexed_files` | Sorted non-reserved Markdown paths omitted by the parser gate |
| `reserved_files` | Sorted selected `index.md` and `log.md` paths |

Each `nodes` entry has `file_path`, `type`, `title`, `description`, `tags` and `bundle`. `file_path` is the concept identity; titles need not be unique. `tags` preserves source order. Each `edges` entry has `source`, `target`, `type`, `heading` and `line`. A `dangling` entry has `source`, `target`, `heading` and `line`; its target is the raw authored destination, not a resolved concept path. Lines are relative to the Markdown body after frontmatter, starting at 1.

`bundle` is resolved within the selected snapshot: the nearest ancestor with a selected `index.md`, or the concept's immediate parent directory if none exists. An ancestor index outside `--path` is not read. For example, `docs/sub/note.md` belongs to `docs` when `docs/index.md` is selected, but reports `docs/sub` when the selection starts at `docs/sub` and contains no index. The concept's `file_path` remains unchanged.

For example, with `jq` installed:

```sh
okf-mcp --render --path docs --render-format json > okf-graph.json
jq '.edges[] | select(.type == "untyped")' okf-graph.json
jq '.dangling, .unindexed_files' okf-graph.json
```

JSON preserves metadata as data through normal JSON escaping. Text and diagram outputs display control characters visibly, and diagram labels escape format syntax. Invalid UTF-8 metadata or paths are rejected instead of silently replacing bytes and potentially conflating distinct paths.

## Exit behavior and validation

| Exit | Meaning |
|---|---|
| `0` | The graph export was captured and written successfully |
| `2` | Invalid usage, profile/parsing/input failure, timeout/cancellation, inconsistent inputs, unsupported output data or an output-write failure |

Rendering does not use exit `1` to signal graph findings. A successful export may contain dangling references, unknown types, invalid relationship endpoints or missing required relationships. It may also be an empty graph. Such output is useful for diagnosis and is not a validation pass, proof of accepted provenance or proof that a requirement is semantically satisfied.

`--render` is mutually exclusive with every `--validate*` mode. `--render-format` requires `--render`; `--format` selects validation reports only and cannot accompany `--render`. Both single- and double-dash flag spellings are accepted by the existing Go flag parser.

Run a gate and an export as separate commands when both are required:

```sh
okf-mcp --validate --path docs --require-profile &&
  okf-mcp --render --path docs --require-profile > okf-graph.mmd
```

The two commands capture inputs independently. On mutable filesystems, a successful earlier validation does not certify a later export; use an immutable checkout in CI. The export itself captures bytes and rechecks the profile, selected inventory, input contents and consulted resource metadata before publishing. These are observed consistency checks, not an atomic filesystem snapshot or protection against edits after the command returns. Resource contents are neither read nor fingerprinted because only their existence and kind affect navigation.

Ordering is deterministic for identical captured inputs and options. Exporting source does not promise an identical visual layout across different Mermaid/Graphviz versions. The timeout covers capture and in-memory rendering, not time spent publishing to output streams. Synchronous filesystem operations can remain blocked until the CLI process exits.

An explicit interrupt (`SIGINT`, normally Ctrl-C) remains effective during capture, rendering and output publication. The CLI exits `2` without waiting for a blocked stdout or stderr consumer to resume reading, and it does not wait to publish another diagnostic on interruption. This is process termination: it is not a guarantee that an arbitrary output writer can be cancelled and reused in a long-lived process. Output is assembled before publication, but interruption or a failed write can leave a partial redirected artifact. Discard output whenever the command fails.

## References

- [Configuration](/docs/configuration.md)
- [Architecture](/docs/architecture.md)
- [CI Documentation Validation](/docs/ci-validation.md)
- [Mermaid flowcharts](https://mermaid.js.org/syntax/flowchart.html)
- [Graphviz command line](https://graphviz.org/doc/info/command.html)
