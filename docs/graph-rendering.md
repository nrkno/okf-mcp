---
type: Playbook
title: Documentation Graph Rendering
description: Explore documentation graphs with selectable views, filters and an offline HTML explorer, or export Mermaid, plain text, Graphviz DOT and versioned JSON with explicit provenance and omissions.
tags: [graph, rendering, mermaid, graphviz, html, cli, export, documentation]
timestamp: 2026-12-28T00:00:00Z
---

# Documentation Graph Rendering

Run `okf-mcp --render` from the repository root to export its documentation graph. For a dense corpus, generate an HTML explorer that opens with a type overview, then narrow the view to the concepts and relationships you need. The existing default remains a full Mermaid export.

```sh
okf-mcp --render --path docs --render-format html > okf-graph.html
okf-mcp --render --path docs --render-view overview > okf-overview.mmd
okf-mcp --render --path docs > okf-graph.mmd
okf-mcp --render --path docs --render-format text
okf-mcp --render --path docs --render-format dot > okf-graph.dot
okf-mcp --render --path docs --render-format json > okf-graph.json
```

The artifact goes to stdout. Profile notices, omitted-file diagnostics, an export summary and errors go to stderr. Open the generated HTML file in a browser; its graph data, styles and scripts are self-contained and work offline. Mermaid and DOT output are raw source, without Markdown fences. No MCP client, browser or external renderer is required to generate any format.

Rendering exports the graph as it exists. It does not run document conformance, endpoint or cardinality checks. Use [CI Documentation Validation](/docs/ci-validation.md) when the result must enforce documentation policy.

## Formats

| `--render-format` | Output | Typical use |
|---|---|---|
| `mermaid` (default) | Top-down flowchart source | Paste the source into a fenced `mermaid` block in a Markdown viewer that supports Mermaid |
| `text` | Concept inventory with outgoing relationships and separate diagnostics | Inspect a graph in the terminal or retain a readable build artifact |
| `dot` | Directed Graphviz DOT source | Generate an SVG or PNG with an external Graphviz installation |
| `json` | Versioned nodes, authored edges, dangling references and capture metadata | Process the graph with scripts or another visualization tool |
| `html` | Self-contained interactive graph explorer | Search, filter, inspect details and navigate a dense corpus offline |

The format selects the output representation. `--render-view` independently selects the graph view. Mermaid, text, DOT and JSON default to `full`; HTML defaults to `overview`. An explicit view overrides that default. Full exports remain available for complete inventories and downstream processing.

With Graphviz installed, convert the exported DOT source separately:

```sh
dot -Tsvg okf-graph.dot -o okf-graph.svg
dot -Tpng okf-graph.dot -o okf-graph.png
```

`okf-mcp` does not invoke Graphviz or produce standalone SVG/PNG files. Its full Mermaid and DOT labels contain the concept type, title when present, and source path. Edges are labeled with their canonical relationship type. Diagram identifiers are generated; label text is escaped against diagram syntax, and no click directives are generated. Aggregate views label groups and relationship multiplicities instead of drawing every concept separately.

Mermaid viewers can interpret label content after parsing the graph. Depending on the viewer's version and configuration, `API **deprecated**` may display emphasis, `fa:fa-server` may become an icon, and `$$x+y$$` may become a mathematical expression. The [Mermaid 11.12.1 label pipeline](https://github.com/mermaid-js/mermaid/blob/mermaid%4011.12.1/packages/mermaid/src/rendering-util/createText.ts) and [Markdown conversion](https://github.com/mermaid-js/mermaid/blob/mermaid%4011.12.1/packages/mermaid/src/rendering-util/handle-markdown-text.ts) perform this presentation processing separately from graph parsing. Syntax escaping does not guarantee a literal visual rendering of every label. Use JSON when exact original metadata is required, or text output for readable, quoted strings with visible control-character escapes.

Dangling references and excluded Markdown files appear in Mermaid/DOT comments, and in separate text or JSON sections. They are not drawn as invented concepts. Inspect the source, select text/JSON or run validation when you need those diagnostics; diagram viewers normally hide comments.

## Views and filters

| Option | Meaning |
|---|---|
| `--render-view full` | All selected concepts and authored relationships |
| `--render-view semantic` | Profile-classified relationships; requires a loaded profile |
| `--render-view overview` | Aggregate the selected concepts by their exact type |
| `--render-view bundles` | Aggregate the selected concepts by their captured OKF bundle |
| `--render-view focused` | A neighborhood around `--render-focus`, within the selected filters and depth |
| `--render-type` | Exact concept types, comma-separated or supplied through repeated flags |
| `--render-relationship` | Exact canonical relationship names, comma-separated or supplied through repeated flags; includes `untyped` |
| `--render-focus` | The cwd-relative `file_path` of a concept; implies the focused view |
| `--render-depth` | Neighborhood distance from `0` through `20`, default `1`; requires a focus concept |

For example, choose a compact overview, a relationship vocabulary, or one concept's neighborhood:

```sh
okf-mcp --render --path docs --render-view semantic
okf-mcp --render --path docs --render-view bundles --render-format dot
okf-mcp --render --path docs --render-relationship derived-from,satisfies
okf-mcp --render --path docs --render-type requirement,anchor
okf-mcp --render --path docs --render-focus docs/requirements/REQ-001.md --render-depth 2
```

Use canonical names declared by your repository or observed in the captured corpus. Filters match exact case-sensitive values, not heading aliases or concept-type aliases. Whitespace around list values is trimmed, repeated values are deduplicated, and empty components or unknown names are errors. A declared type or relationship with no current occurrences is a valid selector. For example, `--render-type requirement --render-type anchor` is equivalent to `--render-type requirement,anchor`.

Type filters retain only selected concepts, including isolated ones, and edges whose two endpoints remain. Relationship filters restrict edges without removing otherwise selected concepts. Existing dangling references are filtered by their source concept and by the relationship classified from their heading. Focus is then computed within that selection, so excluded relationship types do not provide traversal paths.

Focus uses a path because titles need not be unique. Depth `0` selects the center alone, including its self-links; a neighborhood follows both incoming and outgoing connections while preserving each displayed edge's authored direction. Derived inverse query relationships are never additional exported facts. An unknown center, a center excluded by the type filter, or an explicit non-focused view combined with `--render-focus` is an error.

Capture and relationship resolution happen before display selection. A type, relationship or focus filter can hide an existing concept or edge, but does not turn a hidden endpoint into a dangling reference. The view reports original, included and excluded counts. An empty selection is a valid export; it is not evidence that the entire captured graph is empty or valid.

Aggregate connections and consolidated visual edges count authored occurrences. Two links from the same source to the same target with the same relationship may share one displayed connection with a multiplicity, while their separate heading and line records remain in JSON. Group counts represent concepts, and connection counts represent occurrences; neither establishes semantic satisfaction or distinct dependencies.

The semantic view means that a profile recognizes the relationship heading. It does not mean that endpoint restrictions or invariants passed. Requesting this view without a profile fails with exit `2`, so an untyped graph cannot silently masquerade as a semantic selection. Combining it with an explicit `untyped` relationship selector is also an error.

## Offline HTML explorer

Generate the file, then open it in a browser:

```sh
okf-mcp --render --path docs --render-format html > okf-graph.html
```

The initial overview aggregates concepts by type, unless the CLI selected another view. Search matches literal text across titles, paths, descriptions, tags, types and bundles, narrowing both the graph and concept list. Type and relationship checkboxes can select all, none or individual values. The semantic view is unavailable when no profile was loaded.

Select a group to see its member concepts, then use **Show these concepts** to inspect that group in detail. **Clear group** removes that restriction. Select a concept to read its metadata and every incident authored relationship embedded in the file, with its source heading and body line or its YAML key and file line. Those details intentionally include records hidden by current display filters, and each record retains its original direction. A selected group stays selected while filters change its membership or position; removing that group or changing views clears its selection. Relationship highlights always follow the current selection.

**Focus here** opens the selected concept's neighborhood, clears the search and group restriction, restores all embedded concept types, and retains relationship filters. It starts at a depth of at least `1`; the depth control also permits `0`, and **Expand one hop** increases it up to `20`. Pan by dragging the canvas, zoom by scrolling or using the buttons, and use **Fit graph** to bring the current layout into view. **Reset view** restores the CLI's initial view, focus and depth over all embedded records. The concept list and details remain readable without enlarging the diagram's labels. Activating a concept with the keyboard keeps focus on its list button, so Tab continues to the next concept. Following a link in the details panel moves focus to the new inspection action; group drill-down moves it to the resulting concept list.

The HTML drawing uses one curve per ordered pair of display groups to reduce crossings. Its count includes all corresponding authored occurrences; hovering shows the relationship types and their multiplicities, while concept details retain each record. Type colors and labels distinguish groups, fully untyped curves are dashed, and dangling-source indicators identify sources listed in the separate diagnostics. Dangling targets are never invented concepts.

CLI filters determine which concepts and edges are embedded in the file. Browser controls can narrow that dataset further but cannot recover facts excluded by the CLI. Generate another file with broader CLI options when needed. The file still contains metadata for embedded concepts hidden by the current browser view, including descriptions and tags; interactive filtering is not redaction. Review the exported dataset before sharing the HTML.

The explorer requires JavaScript, uses no CDN, and makes no network requests to load graph data or libraries. Authored labels and metadata are treated as text. The exporter normalizes embedded JavaScript line endings before hashing and embedding the script, so LF and CRLF source checkouts produce the same executable content under the restrictive Content Security Policy. Exporting does not open a browser, start a server, change documentation or validate graph rules.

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
| `--enable-hidden` | Include hidden directories; VCS internals and dependency/custom exclusions remain excluded |
| `--exclude-dir NAME` | Repeatable exact basename exclusions at any descendant depth; `node_modules` is always excluded |
| `--timeout` | Positive capture/rendering duration, default `30s` |

Without a discovered profile, rendering succeeds with a stderr notice and all concept relationships are `untyped`, except when the semantic view or another explicit profile requirement was selected. An existing invalid profile is an error; rendering does not fall back to the empty profile after a parse failure. A profile provides relationship classification, but rendering does not apply its closed concept vocabulary or graph obligations. For example, a document with a new, undeclared type remains visible so that the graph can be inspected before the profile is updated.

The scanner shares the validation scope policy: it prunes `node_modules` and configured directory basenames before traversal or target inspection. Explicit selection inside a pruned directory fails. Observed exclusions are listed in diagnostics and JSON/HTML capture metadata and rechecked before publication. It rejects Markdown symlinks, symlinked directories and non-regular Markdown inputs, but ignores unrelated non-Markdown symlinks to non-directory or missing targets. Target metadata is inspected only to distinguish directories, without traversing links or reading linked content. Other target metadata errors fail capture. The selected profile must still be a regular file. It checks ordinary resource targets inside the working-directory root and rejects symlink components or unsupported resource kinds. File read failures and changing captured inputs prevent an export from being published.

## What is represented

The renderer consumes the same graph projection as the existing [graph tools](/docs/tools.md#graph_concept):

- A concept is a parsed Markdown document with recognized frontmatter and a non-empty `type`. The export includes isolated concepts, cycles and self-links.
- Each authored forward link between concepts produces an edge. Repeated links remain repeated canonical records, even when a visual view consolidates their presentation. Incoming inverse relationships are query views and are not additional exported edges.
- Relationship names come from the selected profile. Links under unrecognized headings become `untyped` when they target indexed concepts.
- A declared relationship must target a concept in the selected scope. A link to an ordinary resource, reserved file or out-of-scope concept is recorded as dangling even when the target file exists.
- Under an unrecognized heading, a link to an existing local file or directory outside the concept set is ordinary navigation and produces no graph edge. A missing local target is dangling.
- `index.md` and `log.md` are reserved Markdown files and never become concepts. Other Markdown without recognized frontmatter or a non-empty type is listed as unindexed. This includes an unclosed frontmatter block, following the existing parser gate; rendering does not diagnose its conformance.

Malformed YAML inside a non-reserved file's recognized frontmatter block aborts rendering. Reserved-file conformance is checked by validation, not rendering. Missing titles, descriptions or tags do not remove concepts; missing title/description warnings use quoted paths in stderr. Rendering therefore reports ordinary non-concept Markdown explicitly while refusing to produce a partial graph after a parsing or I/O error.

The existing link extractor strips query/fragment suffixes from file links and decodes URL-encoded paths. It does not validate section identifiers. External URLs, fragment-only links, links inside code/HTML, and paths escaping the working-directory root are outside the graph projection. See [Architecture](/docs/architecture.md#graph-projection) for the underlying graph model.

## JSON contract

`--render-format json` with the full view and no filters retains `schema_version: 1`, including when `--render-view full` is explicit. The optional `excluded_directories`, `ignore_file`, `ignored_files` and `ignored_directories` fields are additive and omitted when not applicable. The explorer displays the policy and observed exclusions under Capture information, independent of display filters. The root [`.okfignore`](/docs/configuration.md#okfignore) is applied before constructing the graph, not as a display filter. Other view selections or filters use `schema_version: 2`, retaining the canonical record shapes and adding selection and display-projection metadata. These are graph export schemas, separate from the validation report schema. Collections are arrays, including when empty; no timestamp or absolute checkout root is inserted.

| Field | Meaning |
|---|---|
| `schema_version` | `1` for the existing complete export; `2` for a selected view |
| `scope` | Selected corpus directory relative to the working-directory root |
| `profile_loaded` | Whether a profile was loaded, including a type-only profile with no relationships |
| `profile_path` | Selected or automatically discovered profile path, relative to the working directory when possible; also present when the optional profile is absent |
| `input_sha256` | Fingerprint of the full captured scope's profile/optional ignore policy/Markdown bytes and observed resource path/existence/kind states, before display filtering |
| `nodes` | Included indexed concepts, sorted by `file_path`; never synthetic aggregate groups |
| `edges` | Included authored forward relationships, sorted by source, target, type, heading and line, then YAML key and file line. Each record retains its source location in `file_line`. YAML declarations also include `relationship_key` and use zero for the body `line` |
| `external_refs` | Optional declarations from included concepts, sorted by document, relation, path and symbol. Both JSON schemas omit the field when no declarations are included. |
| `dangling` | Unresolved references, sorted by source, raw target, heading and line, then YAML key and file line. Locations follow the same rules as edges |
| `unindexed_files` | Sorted non-reserved Markdown paths omitted by the parser gate |
| `reserved_files` | Sorted selected `index.md` and `log.md` paths |
| `excluded_directories` | Optional sorted root-relative dependency/custom directory entries pruned before scanning |
| `ignore_file` | Root `.okfignore` when loaded |
| `ignored_files` | Optional sorted root-relative ignored Markdown files and symlink entries |
| `ignored_directories` | Optional sorted root-relative pruned directories matched by ignore rules |

The HTML concept inspector shows each selected document’s declared external targets as literal path and symbol text. File and symbol declarations do not add diagram nodes, edges, dangling references or profile cardinality. Verifying a declaration requires a separate check of the target checkout. See [MCP Tools Reference](/docs/tools.md#external_references).

Each `nodes` entry has `file_path`, `type`, `title`, `description`, `tags` and `bundle`. `file_path` is the concept identity; titles need not be unique. `tags` preserves source order. Each `edges` entry has `source`, `target`, `type`, `heading` and `line`. A `dangling` entry has `source`, `target`, `heading` and `line`; its target is the raw authored destination, not a resolved concept path. Lines are relative to the Markdown body after frontmatter, starting at 1.

`bundle` is resolved within the selected snapshot: the nearest ancestor with a selected `index.md`, or the concept's immediate parent directory if none exists. An ancestor index outside `--path` is not read. For example, `docs/sub/note.md` belongs to `docs` when `docs/index.md` is selected, but reports `docs/sub` when the selection starts at `docs/sub` and contains no index. The concept's `file_path` remains unchanged.

For example, with `jq` installed:

```sh
okf-mcp --render --path docs --render-format json > okf-graph.json
jq '.edges[] | select(.type == "untyped")' okf-graph.json
jq '.dangling, .unindexed_files' okf-graph.json
```

JSON preserves metadata as data through normal JSON escaping. Text and diagram outputs display control characters visibly, and diagram labels escape format syntax. Invalid UTF-8 metadata or paths are rejected instead of silently replacing bytes and potentially conflating distinct paths.

### Selected-view schema

Schema `2` adds one `view` object:

| Field within `view` | Meaning |
|---|---|
| `mode` | Effective view: `full`, `semantic`, `overview`, `bundles` or `focused` |
| `types`, `relationships` | Sorted, deduplicated exact selectors; empty arrays mean no filter |
| `focus`, `depth` | Exact captured center path and neighborhood depth; matching normalizes path spelling without changing the captured identity; no focus uses an empty path and depth `0` |
| `original` | Complete captured graph counts before display selection |
| `included` | Counts of the canonical records retained by the selection |
| `excluded` | Original counts minus included counts |
| `groups` | Display nodes: individual concepts or aggregates, separate from canonical `nodes` |
| `connections` | Directed connections between display groups with occurrence counts |

Each count object contains `concepts`, `relationships` and `dangling`. A group contains `id`, `key`, `label`, `type`, `members` and `dangling`. `members` lists the canonical concept paths in the group; `dangling` counts its included unresolved references. `key` identifies the concept path, concept type or bundle according to the view. Generated `id` values are display identifiers for this projection, not durable concept identities. In bundle view, `type` is the bundle grouping key rather than a concept type.

Each connection contains `source` and `target` group IDs, canonical relationship `type`, and `count`. Connections with the same source, target and relationship are consolidated; self-group connections are retained. The count includes repeated authored occurrences. Aggregates do not replace canonical concept identities in `nodes`, and connection multiplicities do not replace the authored occurrence records in `edges`.

The capture fingerprint does not change when only a view, filter or output format changes. Use the view options alongside `input_sha256` when identifying a particular selection. Reserved and unindexed file inventories describe the captured corpus and remain separate from concepts excluded by a display filter.

## Exit behavior and validation

| Exit | Meaning |
|---|---|
| `0` | The graph export was captured and written successfully |
| `2` | Invalid usage, profile/parsing/input failure, timeout/cancellation, inconsistent inputs, unsupported output data or an output-write failure |

Rendering does not use exit `1` to signal graph findings. A successful export may contain dangling references, unknown types, invalid relationship endpoints or missing required relationships. It may also be an empty graph. Such output is useful for diagnosis and is not a validation pass, proof of accepted provenance or proof that a requirement is semantically satisfied.

`--render` is mutually exclusive with every `--validate*` mode. All `--render-*` options require `--render`; `--format` selects validation reports only and cannot accompany `--render`. Unsupported views, invalid depth, an unknown focus concept or conflicting focus/view options fail with exit `2` and diagnostics on stderr. Both single- and double-dash flag spellings are accepted by the existing Go flag parser.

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
