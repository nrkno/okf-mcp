# Profile setup

This portable setup procedure accompanies the [complete field reference](profile-format.md). Copying a skill does not install an MCP server. Obtain a profile-capable `okf-mcp` executable through your normal installation process; verify that its `--help` advertises `--profile` and that its tool catalog exposes graph tools. No source checkout is required.

1. Choose the intended repository scan root. Place `.okf-profile.yaml` there. Use the practitioner's evidence ledger to adapt the complete example in the field reference to your actual types, headings and accepted obligations.
2. Configure your MCP host to launch the executable with arguments `--profile .okf-profile.yaml` and process working directory set to that scan root. Use your host's current configuration format; preserve other servers/settings. The explicit flag rejects unreadable/invalid profiles at startup rather than silently falling back. Add `--enable-hidden` only if relevant documents live under hidden directories; VCS internals remain skipped.
3. Reconnect/restart after editing the profile. One startup-selected profile applies across nested bundles; graph rebuilds do not reload it. Check stderr for `loaded profile`, confirm the actual executable and root, then call `get_index` to verify document discovery.
4. Query `graph_relationships` on one actual source with its forward relationship and on the target with the incoming inverse. Confirm endpoints and exact frontmatter types against the source link. Call `graph_integrity` with `checks: [profile_violations, dangling, untyped_references]`; inspect `profile_loaded` and findings. A loaded profile reports true even with neither relationships nor invariants; the default fallback reports false. Review source body lines, targets and nearest headings for dangling and untyped references. Fix missing targets; correct a heading or extend the profile mapping when an untyped link expresses an accepted semantic relationship. Ordinary reading links may remain untyped.
5. Check a missing required link and a wrong target type in an authorized disposable fixture. The first should trigger the accepted minimum; the second an endpoint finding even when the edge still counts toward that minimum. Inspect the MCP schema: current `validate_doc(type="all", path="docs", require_profile=true)` combines checks and sets `isError` on failure; older versions require separate document and graph calls. Check `--help` before using the matching `--validate --path docs --require-profile` CLI; add `--enable-hidden` when needed. MCP defaults to all; narrow modes select only their concern. Use explicit `type: doc` (or `docs`) for intentional document-only work, including single-file `file_path` or `known_types` arguments. An absent optional profile adds a nonblocking `PROFILE_MISSING` warning to MCP all/graph results, pointing to `type: doc`; explicit doc/docs selection omits this warning. Local `--validate` without the requirement flag can run applicable checks with no discovered profile, so inspect profile state, `checks_skipped`, `complete`, findings and exit/tool error status before claiming enforcement. Report unavailable or unexecuted checks as unproven.

Without explicit `--profile`, the server discovers `.okf-profile.yaml` at the scan root. For navigation, invalid discovered input warns and falls back to an untyped default; missing profiles also use the default. Current `validate_doc` rereads the selected profile strictly and fails on existing invalid input. Zero navigation findings after fallback do not establish enforcement. See the field reference for exact schema defaults, selectors and a complete directional example.

Complete/graph validation keeps dangling warnings blocking with or without a profile. With a profile, it also reports untyped concept links as nonblocking `untyped_references` warnings. Inspect the report's `blocking` field and outcome rather than treating every warning as a failed validation. Graph link locations use optional `body_line`, counted from 1 after frontmatter; document-validation `line` remains separate. Document-only and profile-only selections do not run graph diagnostics.

## Combine document relationships with code and test references

The example repository has a requirement that its parser reject empty documents. It also requires each requirement to cite an anchor. The profile enforces the anchor link. The requirement names its implementation and test in its own frontmatter. If you only need the code and test links, use the document declarations without creating or changing a profile.

Save this `.okf-profile.yaml` at the repository root:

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

Create `docs/requirement.md`:

```markdown
---
type: requirement
title: Example Requirement
description: The parser must reject empty documents.
tags: [example, requirement]
external_refs:
  - relation: implemented_by
    path: src/parser.py
    symbol: parse_document
  - relation: verified_by
    path: tests/test_parser.py
---

# Example Requirement

The parser must reject an empty document.

## Derived from

- [Example anchor](anchor.md)
```

### Check declarations and behavior

From the repository root, run `okf-mcp --validate --path docs --require-profile`. The `requirement-has-source` invariant counts the link under `## Derived from`. Removing that link fails the invariant even while both external declarations remain. Removing `verified_by` leaves the invariant satisfied. Strict document validation catches malformed declarations that are present. Strict profile validation rejects unknown root keys such as `external_refs` and `required_refs`.

Query `external_references` with `{"document":"docs/requirement.md"}` for both targets, or `{"path":"src/parser.py","symbol":"parse_document"}` to find the citing requirement. A resolver can then check the paths and the indexed function name. If a CI verifier supports `required_refs`, save its separate policy as `policy.json` at the repository root:

```json
{
  "version": 1,
  "required_refs": [{"document": "docs/requirement.md", "relation": "verified_by"}],
  "forbidden_imports": []
}
```

Resolve `src/parser.py` and `parse_document` in the same revision using an available code index or the source file. Run the project's approved test for the empty-input requirement separately and record its result. For a standard-library unittest in the cited file, run `python -m unittest discover -s tests -p test_parser.py` from the repository root. If the test is absent, skipped or fails, preserve that result alongside the declared reference.
