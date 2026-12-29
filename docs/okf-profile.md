---
type: Configuration
title: Configuring an OKF Profile
description: Create .okf-profile.yaml in your repository, configure okf-mcp in OpenCode, and verify document relationships, and combine profile constraints with code and test references.
tags: [okf-profile, profile, configuration, yaml, relationships, invariants, opencode]
timestamp: 2026-12-29T12:51:07Z
---

# Configuring an OKF profile

`.okf-profile.yaml` configures your repository's relationship vocabulary and graph checks. It maps Markdown headings to relationship names, restricts document types on each side of a link, and defines relationship-count constraints. Put it in the repository being indexed, not in an agent prompt or OpenCode's configuration directory. For all fields and defaults, see [OKF Profile Format](/docs/okf-profile-format.md).

**If an agent is doing this setup for you,** it should propose each change to host configuration, installed binaries, server state, CI or repository checks, `.gitignore`, the checked-out revision or commits, and apply it only after you explicitly approve. That includes the policy and bindings files below. It should run tests and helper scripts only when you ask for execution.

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

Check stderr for `loaded profile`, `loaded discovered profile`, or `using default profile`. One startup-selected profile applies to the entire corpus, including nested bundles. Restart/reconnect after editing it; document graph rebuilds do not reload the profile. Add `--enable-hidden` for documents under directories such as `.opencode/`; it controls traversal, not profile activation, and widens what the server can return to an agent. VCS internals remain skipped.

## Combine document relationships with code and test references

The example repository has a requirement that its parser reject empty documents. It also requires each requirement to cite an anchor. The profile enforces the anchor link. The requirement names its implementation and test in its own frontmatter. If you only need the code and test links, use the document declarations without creating or changing a profile.

### 2. Create `.okf-profile.yaml`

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

### 3. Create linked documents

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

The requirement has an outgoing `derived-from` edge to the anchor; the anchor's incoming view shows `derives`. Both files must be indexed: valid YAML frontmatter with non-empty `type`, and visible to the scanner. A concept declaration alone creates no document.

Classification uses the nearest preceding heading, not a matching ancestor. A `### Notes` before the link changes it to `untyped` unless that heading is mapped. Unrecognized headings and links before any heading are `untyped`; type allow-list checks skip them. With a loaded profile, graph analysis and all/graph validation report these links as nonblocking `untyped_references` warnings. A minimum-count invariant independently catches missing or misclassified required links.

Use the warning's source, target, heading and body line to check whether a semantic relationship was intended. Correct the link or nearest heading, or extend the profile with an accepted mapping when needed. Ordinary reading links may remain untyped; do not assign them relationship semantics just to remove a warning.

`anchor.md` resolves relative to the source document; `/docs/anchor.md` resolves from the scan root. `anchor.md#section` resolves to the same file: query/fragment suffixes are stripped and URL-encoded path characters are decoded, without checking whether that section exists. Escaping paths, external URLs and fragment-only links are skipped, as are links inside code blocks/spans.

Under a declared relationship heading, targets must resolve to indexed concepts or are reported as dangling; existing resource files cannot satisfy an invariant. Under other headings, links to indexed concepts are `untyped`, while links to other existing local files, reserved documents or directories are ordinary navigation without graph edges. Missing local targets remain dangling. Counts are extracted concept links, not unique targets. See [Local link policy](/docs/ci-validation.md#scope-and-required-checks) for selection and resource-checking limits.

### Check declarations and behavior

From the repository root, run `okf-mcp --validate --path docs --require-profile`. The `requirement-has-source` invariant counts the link under `## Derived from`. Removing that link fails the invariant even while both external declarations remain. Removing `verified_by` leaves the invariant satisfied. Strict document validation catches malformed declarations that are present. Strict profile validation rejects unknown root keys such as `external_refs` and `required_refs`.

Query `external_references` with `{"document":"docs/requirement.md"}` for both targets, or `{"path":"src/parser.py","symbol":"parse_document"}` to find the citing requirement. A resolver can then check the paths and the indexed function name. To **require** a declaration in CI, save this separate verifier policy as `policy.json` at the repository root:

```json
{
  "version": 1,
  "required_refs": [{"document": "docs/requirement.md", "relation": "verified_by"}],
  "forbidden_imports": []
}
```

For the runnable fixture, save the following files as `src/parser.py` and `tests/test_parser.py`. Also create an empty `tests/__init__.py` so the test has a stable dotted import path, and add `__pycache__/` to the repository's `.gitignore`.

```python
def parse_document(text):
    if not text.strip():
        raise ValueError("empty document")
    return text
```

```python
import unittest

from src.parser import parse_document


class ParserTest(unittest.TestCase):
    def test_rejects_empty_document(self):
        with self.assertRaises(ValueError):
            parse_document("")
```

**Local development check.** Run `python -m unittest discover -s tests -p test_parser.py` from the repository root. A pass describes what this Python environment executed. A clean Git status can coexist with ignored, timestamp-valid Python bytecode from another implementation. Use the qualifier below when attributing a result to a commit.

**Revision-bound CI checks.** Save the following reviewed allowlist as `bindings.json` in the repository root. `bindings.json` is part of the same revision it authorizes, so one commit can change a test and its approval together. Give the file a separate required reviewer. Even then it records a review decision, not independent proof. The document's file-level `verified_by` declaration and the matching binding both omit `symbol`. The binding selects the exact case that CI may execute.

```json
{
  "version": 1,
  "unittest": [{
    "document": "docs/requirement.md",
    "path": "tests/test_parser.py",
    "test_id": "tests.test_parser.ParserTest.test_rejects_empty_document"
  }]
}
```

Commit the profile, documents, implementation, test package, policy and bindings. Use the clean target repository root as the working directory. Install `okf-mcp` and `code-intel-mcp` binaries pinned to versions you have reviewed on `PATH`, with Node.js, Git and Python 3 available. Set `CODE_INTEL` to the absolute path of the code-intel source checkout providing the two scripts. Run trusted tests in a disposable CI job with pinned dependencies. Select the commit once for both checks:

```sh
set -eu
CODE_INTEL_REVISION='<reviewed full commit SHA of the code-intel checkout>'
REVISION="$(git rev-parse HEAD)"
BINDINGS=bindings.json

test "$(git -C "$CODE_INTEL" rev-parse HEAD)" = "$CODE_INTEL_REVISION"
CODE_INTEL_CHANGES="$(git -C "$CODE_INTEL" status --porcelain)"
test -z "$CODE_INTEL_CHANGES"

node "$CODE_INTEL/integrations/okf/verify.mjs" \
  --revision "$REVISION" --path docs --policy policy.json

python3 -I -B "$CODE_INTEL/integrations/okf/qualify_unittest.py" \
  --revision "$REVISION" --path docs --bindings "$BINDINGS"
```

This shell block stops at the first failing check, at an unset variable, and when the code-intel checkout is modified, cannot be inspected or differs from the pinned revision. Replace the placeholder with a commit you have reviewed. To collect both reports in CI, run the commands as separate checks against the same expected commit SHA and preserve each JSON result and exit status.

| Exit | Structural verifier (`verify.mjs`) | Behavioral qualifier (`qualify_unittest.py`) |
|---|---|---|
| `0` | Selected structural checks passed. The example includes a resolved implementation target and the required test declaration. | The bound case ran and its assertion passed against the selected commit. |
| `1` | A structural violation was found, such as a missing `verified_by` declaration. | A bound case failed, for example because empty input was accepted. |
| `2` | Evidence was incomplete, for example because a target could not be indexed or the checkout was dirty. | Qualification was incomplete, for example because bindings disagreed with the declarations or a test was missing or skipped. |

The qualifier reads committed Git objects and runs each approved case in a fresh copy with an isolated bytecode cache. Its report identifies the revision, binding and OKF input digests, and each observed outcome. In this fixture the passing assertion covers rejection of empty input. A commit that accepts empty input can still pass structural verification while failing that assertion. The code-intel checkout's `docs/okf-integration.md` describes supported source layouts and the qualification boundary.

## 4. Verify through the harness

Connect the server (`opencode mcp list`, or `/mcps`) and inspect its profile-selection log. Ask your agent to call these tools; harnesses may prefix/group tool names differently:

| Tool | Arguments | Expected for this example |
|---|---|---|
| `get_index` | `{}` | Both documents are present. |
| `graph_relationships` | `{"file_path":"docs/requirement.md","direction":"outgoing","type":"derived-from"}` | One edge to `docs/anchor.md`. |
| `graph_relationships` | `{"file_path":"docs/anchor.md","direction":"incoming","type":"derives"}` | One edge from `docs/requirement.md`. |
| `graph_integrity` | `{"checks":["profile_violations"]}` | `profile_loaded: true`, no type/cardinality findings for the example. Other repository documents may produce findings. |
| `graph_integrity` | `{"checks":["dangling","untyped_references"]}` | No unresolved or untyped links in the example; inspect source, target, heading and `body_line` for findings elsewhere in the selected corpus. |

Removing the link should produce an `error` cardinality finding for the requirement. Changing the anchor's type should produce a target-type warning. Type violations do not remove edges; cardinality findings use the invariant's severity. The `profile_violations` filter includes both kinds of checks.

For `graph_integrity`, `profile_loaded: false` means the default fallback is in use, either because no profile was found or automatic discovery could not load it. A successfully loaded profile reports `true` even if it defines only concept types or has no relationships/invariants. Such a profile also enables untyped-reference warnings. Check stderr and the actual executable/root before treating zero findings as success. Strict `validate_doc` likewise marks a successfully validated profile as loaded and additionally requires a non-empty canonical concept vocabulary.

**Document conformance and graph validation are distinct checks.** Current MCP `validate_doc` combines them by default with `type: all`; focused selections are `doc`, `profile` and `graph`, and `docs` remains a `doc` alias. The strict shared checker sets `isError` for blocking findings or incomplete execution. A loaded profile supplies canonical types; optional `known_types` further restricts explicit doc/docs validation for one file or the corpus. With an absent optional profile, all/graph adds a nonblocking `PROFILE_MISSING` warning pointing to `type: doc` for intentional document-only work. `graph_integrity` remains a separate graph-inspection tool. Inspect the installed tool schema before using newer parameters.

## 5. Require the checks locally and in CI

Check the installed executable's `--help`: it must advertise `--validate-docs`, `--validate-profile` and `--validate-graph` as well as `--validate`. Earlier binaries used `--validate` for indexed-document conformance only; their successful exit does not establish graph integrity. A source checkout containing this interface does not establish which release or executable a host uses.

With a binary supporting all four modes, run from the scan root:

```sh
okf-mcp --validate --path docs --profile .okf-profile.yaml --enable-hidden
```

`--validate` checks every applicable document and graph rule. The explicit profile in this example is required and supplies canonical types, endpoint restrictions and cardinality invariants. Without an explicit profile, a missing automatically discovered file permits document/inventory/dangling checks and discloses unavailable profile checks. Add `--require-profile` when absence must fail. Existing malformed profiles never trigger a successful fallback. Document warnings and required graph findings fail the command: exit `0` for complete applicable success, `1` for violations and `2` for inability to complete. JSON reports include profile state and executed/skipped checks.

Dangling warnings are blocking with or without a profile. Untyped-reference warnings are nonblocking and run only with a loaded profile; their warning count alone does not fail CLI or MCP validation. Graph link findings include an optional `body_line`, counting from the first line after frontmatter; text reports explicitly label this as a body line. Document-only and profile-only validation do not run these graph checks.

For a narrower task, `--validate-docs` checks document/reserved-file conformance, `--validate-profile` requires and checks only the strict profile, and `--validate-graph` checks indexability and applicable relationships without requiring titles, descriptions or tags. Only an absent automatically discovered profile is optional in docs/all/graph modes; an explicit missing or existing malformed profile still fails. The modes are mutually exclusive.

CLI runs and MCP `validate_doc` use current input snapshots and strict profile loading. The other MCP graph tools retain their startup-selected navigation profile; restart after edits before comparing their results. See [CI Documentation Validation](/docs/ci-validation.md) for corpus boundaries, migration, pipeline examples and the distinction between structural checks and semantic correctness.
