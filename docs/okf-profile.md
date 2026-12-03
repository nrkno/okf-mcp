---
type: Configuration
title: Configuring an OKF Profile
description: Create .okf-profile.yaml in your repository, configure okf-mcp in OpenCode, and verify typed Markdown relationships and graph constraints with complete examples.
tags: [okf-profile, profile, configuration, yaml, relationships, invariants, opencode]
timestamp: 2026-12-03T14:01:46Z
---

# Configuring an OKF profile

`.okf-profile.yaml` configures your repository's relationship vocabulary and graph checks. It maps Markdown headings to relationship names, restricts document types on each side of a link, and defines relationship-count constraints. Put it in the repository being indexed, not in an agent prompt or OpenCode's configuration directory. For all fields and defaults, see [OKF Profile Format](/docs/okf-profile-format.md).

## 1. Configure the harness

Use a profile-capable `okf-mcp` binary exposing `--profile` and graph tools. Check the executable your harness actually launches with `--help`; an older six-tool binary is not sufficient. Building the restored source in this repository produces a profile-capable server.

For OpenCode V2, merge this entry into your repository's `opencode.json`, preserving other settings. Replace the executable path:

```json
{
  "$schema": "https://opencode.ai/config.json",
  "mcp": {
    "servers": {
      "okf-mcp": {
        "type": "local",
        "command": ["/absolute/path/to/okf-mcp", "--profile", ".okf-profile.yaml"],
        "cwd": "."
      }
    }
  }
}
```

OpenCode resolves `cwd` from the workspace; this becomes the server's scan root. For a subdirectory workspace, use the intended repository's absolute path as `cwd`. The profile path is relative to that process directory. Other harnesses need the same executable, arguments, and directory in their own configuration format. See OpenCode's [V2 MCP reference](https://opencode.ai/v2/docs/mcp-servers); older host examples elsewhere in this repository use an earlier format.

Explicit `--profile` is useful during setup: an unreadable/invalid profile fails startup with exit code **2**, instead of falling back. To use automatic discovery, remove `"--profile", ".okf-profile.yaml"` from `command`. The server discovers `.okf-profile.yaml` at the scan root. An invalid discovered profile warns on stderr and falls back to the default; missing profiles also use the default, where links are `untyped` and no profile constraints run.

Check stderr for `loaded profile`, `loaded discovered profile`, or `using default profile`. One startup-selected profile applies to the entire corpus, including nested bundles. Restart/reconnect after editing it; document graph rebuilds do not reload the profile. Add `--enable-hidden` for documents under directories such as `.opencode/`; it controls traversal, not profile activation. VCS internals remain skipped.

## 2. Create `.okf-profile.yaml`

Save this complete profile at your repository's scan root:

```yaml
name: my-repository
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
  - id: requirement-has-source
    description: Every requirement must link to at least one anchor.
    source_type: requirement
    relationship: derived-from
    direction: outgoing
    min: 1
    max: -1
    severity: error
```

Use exact, case-sensitive frontmatter types in allow-lists and selectors. Heading aliases are lowercased, trimmed, and whitespace-normalized; `Derived from` and ` DERIVED   FROM ` match alike. Relationship names are your vocabulary: hyphens and underscores are not interchangeable in queries. Concept aliases do not rewrite frontmatter or expand allow-lists.

For a minimum of one with no maximum, use integer values `min: 1`, `max: -1`. An omitted maximum defaults to zero. Strict CLI and MCP validation rejects `max: null`; the tolerant navigation loader treats it as zero. Include the invariant's `relationship`; descriptions do not override fields. Use `source_type: "*"` explicitly for all types; omission does not mean all. An incoming invariant uses the original forward relationship name, not the inverse shown in incoming query results. See the format reference for validation errors and additional constraints.

## 3. Create linked documents

Create `docs/anchor.md`:

```markdown
---
type: anchor
title: Example Anchor
description: The goal that motivates the example requirement.
tags: [example, goal]
---

# Example Anchor
```

Create `docs/requirement.md` alongside it:

```markdown
---
type: requirement
title: Example Requirement
description: A requirement derived from the example anchor.
tags: [example, requirement]
---

# Example Requirement

## Derived from

- [Example anchor](anchor.md)
```

The requirement has an outgoing `derived-from` edge to the anchor; the anchor's incoming view shows `derives`. Both files must be indexed: valid YAML frontmatter with non-empty `type`, and visible to the scanner. A concept declaration alone creates no document.

Classification uses the nearest preceding heading, not a matching ancestor. A `### Notes` before the link changes it to `untyped` unless that heading is mapped. Unrecognized headings and links before any heading are `untyped`; type allow-list checks skip them. A minimum-count invariant catches missing or misclassified required links.

`anchor.md` resolves relative to the source document; `/docs/anchor.md` resolves from the scan root. `anchor.md#section` resolves to the same file: query/fragment suffixes are stripped and URL-encoded path characters are decoded, without checking whether that section exists. Escaping paths, external URLs and fragment-only links are skipped, as are links inside code blocks/spans.

Under a declared relationship heading, targets must resolve to indexed concepts or are reported as dangling; existing resource files cannot satisfy an invariant. Under other headings, links to indexed concepts are `untyped`, while links to other existing local files, reserved documents or directories are ordinary navigation without graph edges. Missing local targets remain dangling. Counts are extracted concept links, not unique targets. See [Local link policy](/docs/ci-validation.md#scope-and-required-checks) for selection and resource-checking limits.

## 4. Verify through the harness

Connect the server (`opencode mcp list`, or `/mcps`) and inspect its profile-selection log. Ask your agent to call these tools; harnesses may prefix/group tool names differently:

| Tool | Arguments | Expected for this example |
|---|---|---|
| `get_index` | `{}` | Both documents are present. |
| `graph_relationships` | `{"file_path":"docs/requirement.md","direction":"outgoing","type":"derived-from"}` | One edge to `docs/anchor.md`. |
| `graph_relationships` | `{"file_path":"docs/anchor.md","direction":"incoming","type":"derives"}` | One edge from `docs/requirement.md`. |
| `graph_integrity` | `{"checks":["profile_violations"]}` | `profile_loaded: true`, no type/cardinality findings for the example. Other repository documents may produce findings. |

Removing the link should produce an `error` cardinality finding for the requirement. Changing the anchor's type should produce a target-type warning. Type violations do not remove edges; cardinality findings use the invariant's severity. The `profile_violations` filter includes both kinds of checks.

For `graph_integrity`, `profile_loaded: false` can mean no profile, invalid-discovery fallback, or a loaded profile with neither relationships nor invariants. Check stderr and the actual executable/root before treating zero findings as success. The strict `validate_doc` report instead marks any successfully validated profile as loaded, including one that only declares concept types.

**Document conformance and graph validation are distinct checks.** Current MCP `validate_doc` combines them by default with `type: all`; focused selections are `doc`, `profile` and `graph`, and `docs` remains a `doc` alias. The strict shared checker sets `isError` for blocking findings or incomplete execution. A loaded profile supplies canonical types; optional `known_types` further restricts explicit doc/docs validation for one file or the corpus. With an absent optional profile, all/graph adds a nonblocking `PROFILE_MISSING` warning pointing to `type: doc` for intentional document-only work. `graph_integrity` remains a separate graph-inspection tool. Inspect the installed tool schema before using newer parameters.

## 5. Require the checks locally and in CI

Check the installed executable's `--help`: it must advertise `--validate-docs`, `--validate-profile` and `--validate-graph` as well as `--validate`. Earlier binaries used `--validate` for indexed-document conformance only; their successful exit does not establish graph integrity. A source checkout containing this interface does not establish which release or executable a host uses.

With a binary supporting all four modes, run from the scan root:

```sh
okf-mcp --validate --path docs --profile .okf-profile.yaml --enable-hidden
```

`--validate` checks every applicable document and graph rule. The explicit profile in this example is required and supplies canonical types, endpoint restrictions and cardinality invariants. Without an explicit profile, a missing automatically discovered file permits document/inventory/dangling checks and discloses unavailable profile checks. Add `--require-profile` when absence must fail. Existing malformed profiles never trigger a successful fallback. Document warnings and required graph findings fail the command: exit `0` for complete applicable success, `1` for violations and `2` for inability to complete. JSON reports include profile state and executed/skipped checks.

For a narrower task, `--validate-docs` checks document/reserved-file conformance, `--validate-profile` requires and checks only the strict profile, and `--validate-graph` checks indexability and applicable relationships without requiring titles, descriptions or tags. Only an absent automatically discovered profile is optional in docs/all/graph modes; an explicit missing or existing malformed profile still fails. The modes are mutually exclusive.

CLI runs and MCP `validate_doc` use current input snapshots and strict profile loading. The other MCP graph tools retain their startup-selected navigation profile; restart after edits before comparing their results. See [CI Documentation Validation](/docs/ci-validation.md) for corpus boundaries, migration, pipeline examples and the distinction between structural checks and semantic correctness.
