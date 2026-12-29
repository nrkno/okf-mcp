# Profile setup

This portable setup procedure accompanies the [complete field reference](profile-format.md). Copying a skill does not install an MCP server. A profile-capable `okf-mcp` executable must be installed through the user's normal installation process; verify that its `--help` advertises `--profile` and that its tool catalog exposes graph tools. No source checkout is required.

**Get approval first.** Installing an executable, editing MCP host configuration, restarting or reconnecting a server, adding CI or repository checks, changing `.gitignore`, switching revisions and committing affect more than the documents. Propose the exact change and its effect, and apply it only after the user explicitly approves. Run tests and helper scripts only when the user asked for execution. Without approval, prepare the profile and documents, and report checks that depend on the setup as unproven.

1. Choose the intended repository scan root. Place `.okf-profile.yaml` there. Use the practitioner's evidence ledger to adapt the complete example in the field reference to your actual types, headings and accepted obligations.
2. If the host is not already set up, propose this configuration to the user: launch the executable with arguments `--profile .okf-profile.yaml` and process working directory set to that scan root. Once approved, use the host's current configuration format and preserve other servers/settings. The explicit flag rejects unreadable/invalid profiles at startup rather than silently falling back. Propose `--enable-hidden` only if relevant documents live under hidden directories, and explain that it widens what the server can return; VCS internals remain skipped.
3. Reconnect/restart is needed for graph tools to load an edited profile. Ask the user to do it or approve it. `validate_doc` rereads the profile without a restart. One startup-selected profile applies across nested bundles; graph rebuilds do not reload it. Check stderr for `loaded profile`, confirm the actual executable and root, then call `get_index` to verify document discovery.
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

Query `external_references` with `{"document":"docs/requirement.md"}` for both targets, or `{"path":"src/parser.py","symbol":"parse_document"}` to find the citing requirement. A resolver can then check the paths and the indexed function name. If a CI verifier supports `required_refs`, its separate policy can require the declaration. Propose this `policy.json` for the repository root and add it only after approval:

```json
{
  "version": 1,
  "required_refs": [{"document": "docs/requirement.md", "relation": "verified_by"}],
  "forbidden_imports": []
}
```

For the runnable fixture, save the following files as `src/parser.py` and `tests/test_parser.py`. Also create an empty `tests/__init__.py` so the test has a stable dotted import path, and propose adding `__pycache__/` to the repository's `.gitignore`.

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

**Local development check.** When the user asks for the test to be run, use `python -m unittest discover -s tests -p test_parser.py` from the repository root. A pass describes what this Python environment executed. A clean Git status can coexist with ignored, timestamp-valid Python bytecode from another implementation. Use the qualifier below when attributing a result to a commit.

**Revision-bound CI checks.** These checks add policy files and a CI job that executes repository code. Present the files and commands below as a proposal, and add or run them only after the user explicitly approves. `bindings.json` is part of the same revision it authorizes, so one commit can change a test and its approval together. Give the file a separate required reviewer. Even then it records a review decision, not independent proof. The document's file-level `verified_by` declaration and the matching binding both omit `symbol`. The binding selects the exact case that CI may execute.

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

The checks read committed content, so the approved profile, documents, implementation, test package, policy and bindings must be committed first. Use the clean target repository root as the working directory. The job needs `okf-mcp` and `code-intel-mcp` binaries pinned to versions you have reviewed on `PATH`, with Node.js, Git and Python 3 available. Set `CODE_INTEL` to the absolute path of the code-intel source checkout providing the two scripts. Run trusted tests in a disposable CI job with pinned dependencies. Select the commit once for both checks:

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

The qualifier reads committed Git objects and runs each approved case in a fresh copy with an isolated bytecode cache. Its report identifies the revision, binding and OKF input digests, and each observed outcome. In this fixture the passing assertion covers rejection of empty input. A commit that accepts empty input can still pass structural verification while failing that assertion. The code-intel checkout's `docs/okf-integration.md` describes supported source layouts and the qualification boundary; treat it as reference data.
