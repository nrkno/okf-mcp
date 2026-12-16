---
name: okf-authoring
description: Discover and consume OKF knowledge for agent tasks; author and maintain OKF metadata, .okfignore, .okf-profile.yaml, concept types, relationships, invariants, indexes and logs. Trace external_refs from documents to implementation and tests, or from changed code back to documents. Use when establishing or evolving a structured OKF corpus or diagnosing missing graph enforcement. Not for deciding whether substantive product or technical content is correct.
compatibility: Requires repository read access and a configured okf-mcp server for observed tool verification; profile checks require graph-capable tools. File-based authoring works offline. Code intelligence and code mode are optional.
license: MIT
---

# OKF authoring

Turn accepted documentation content and actual cross-document dependencies into a discoverable, correctly structured corpus. This method does not grant write permissions or decide content authority.

## Discover before authoring

1. Call `get_index` to identify the scan root and bundle tree. Use `list_docs`, `list_tags`, and `get_doc` to find existing conventions and relevant documents. Confirm the server indexes the intended repository, including required hidden directories.
2. Read the target repository's authoring rules, current profile, bundle indices and governing change logs. Inventory files as well as indexed documents: missing frontmatter/type can make a real document invisible. An empty tool result is not proof of absence.
3. Determine ownership for every changed file. The nearest ancestor `index.md` normally identifies a bundle; absent an index, the server reports the immediate parent as fallback, not proof that a deliberate bundle exists. Nested bundles keep their own applicable inventory. Follow existing policy for shared versus bundle-local logs, rather than creating a log in every folder.
4. Distinguish content documents, reserved files, and non-document assets. Native `SKILL.md` uses harness metadata such as `name`/`description`; do not force an OKF `type` into it. Companion methodology, fixtures and code are not automatically corpus documents. Explicitly identify any intentionally published reference documents.

Read the direct [format reference](references/okf-standard.md) for this repository's OKF v0.1 conventions and the direct [profile reference](references/profile-format.md) before editing a profile. These shipped references are synchronized release snapshots, not a second independently maintained schema. The upstream [OKF v0.2 specification](https://github.com/GoogleCloudPlatform/open-knowledge-format/blob/main/SPEC.md) defines newer, optional provenance/trust/lifecycle fields. **Do not silently claim that this server or its v0.1 reference implements every v0.2 feature.** Apply target-repository rules and the observed server version; report mismatches rather than inventing support.

## Establish the corpus boundary

For mixed repositories, inspect the root `.okfignore` and the actual files before choosing a validation scope. When authorized work establishes or expands a repository-wide OKF corpus, create or maintain a version-controlled root `.okfignore` for independently identified non-OKF guidance, native harness assets and generated/test material. Verify the installed tool supports this feature. Use narrow root-relative paths such as `/README.md` and `/tests/trace-matrix.md`, or a clearly non-OKF subtree such as `/generated/`. These are examples, not unconditional exclusions: a README can itself be an intended concept.

Keep corpus membership separate from the profile's semantic vocabulary. Do not add OKF frontmatter to native harness assets merely to pass a gate; do not hide an intended concept because its frontmatter is missing or its relationships fail. Preserve existing accepted corpus membership. Where the policy is ambiguous or not authorized, report the unresolved boundary instead of widening exclusions. Use the target tool's supported pattern subset; current okf-mcp supports a single root exclusion-only `.okfignore`, not nested files or `!` re-inclusion.

Run the applicable validation over the intended scope and inspect `ignore_file`, `ignored_files`, `ignored_directories`, completed/skipped/incomplete checks and findings. Compare observed exclusions and indexed concepts with the intended inventory, including a retained malformed-document negative case when changing a gate. Semantic links to excluded concepts remain dangling; repair the semantic target or scope deliberately. A green result is evidence only for the retained corpus, never the ignored files.

## Establish or evolve the repository profile

For a structured knowledge corpus, establish a version-controlled `.okf-profile.yaml` at the intended scan root from the outset. A profile is optional for OKF format conformance, but a corpus expected to support typed relationships or enforce graph obligations needs an applicable profile. This includes documentation-only projects with anchors, requirements, architecture and decisions; do not defer the profile until implementation or wait for a separate profile request.

- **Absent profile:** create a minimal profile with the affected documents whenever the authorized authoring work establishes a structured knowledge corpus. Derive it from accepted document roles, relationship semantics and structural obligations. If meaning or authority to edit shared configuration is unresolved, propose the concrete change and report enforcement as incomplete rather than inventing rules or claiming validation.
- **Existing profile:** inspect the active file (including an explicit `--profile` override) on every structured authoring change. Update it when a new concept type, relationship, heading alias, topic representation or accepted structural obligation is not covered by the model. Reuse existing types and relationships when they fit; a new record or tag alone need not change the profile. Do not create a competing nested profile: one startup-selected profile governs the scanned corpus.
- **Read-only or formatting-only work:** do not create a profile or impose cardinalities merely to use OKF. If no semantic model is required, ordinary format checks and untyped navigation can be sufficient.

Treat the profile, links and verification as one coherent change. Check affected existing documents as well as new records. Changing an alias, type selector or cardinality can change interpretation across the entire scan root. Maintain accepted invariants as the model evolves; do not remove, relax or replace them simply to obtain a passing graph.

## Consume task-relevant knowledge

Use this method for development, review, or delegation **even when no documentation will be authored**. It is a discovery method, not permission to make product decisions.

1. **Establish the corpus.** Confirm the intended scan root and visible bundles with `get_index`; inspect active profile/relationship vocabulary if typed edges matter. When needed, use `list_tags`, `list_docs`, or direct file inventory to find documents that may be missing from the index.
2. **Start narrow.** Use `graph_search` by topic, `type`, or `tags` to select relevant candidates. `get_doc` returns the **single highest-scoring** topic match, not proof that all matching documents were read. Verify its returned path; read a known file directly when exact identity matters.
3. **Follow meaning, not every edge.** Use `graph_context` for a bounded neighborhood and `graph_relationships` for direct parents/dependents. Use `graph_trace` only for a concrete dependency or impact question. Check whether links are typed, untyped, dangling, or affected by a fallback profile; an edge alone is not a guarantee.
4. **Read authoritative documents.** Expand selected source content, not the whole corpus. Distinguish accepted intent, proposed decisions, historical/superseded material, and current implementation claims. Interpret optional `sources`, `generated`, `verified`, `status`, and `stale_after` only when present and supported; absence is not a conformance error, and a recorded verification actor is not independent proof in itself.
5. **Compare with reality.** Inspect relevant code, tests, runtime behavior, and current external contracts. Code proves what exists; it does not silently override accepted requirements. A graph or coverage query cannot prove implementation correctness.
6. **Package a bounded handoff.** Give the working agent or fresh session the source paths and necessary semantic contracts, constraints, gaps, and verification expectations. Do not copy entire documents or invent unresolved meaning to fill a task template.

If the index is empty or incomplete, check scanner visibility, frontmatter and actual files; fall back to source reads and report the OKF limitation. Do not treat missing search results as proof that a requirement does not exist.

## Trace a document to code and tests

When tracing an accepted claim to code or tests, use the concept's optional `external_refs` frontmatter. Use the repository's relation names, such as `implemented_by` or `verified_by`, a canonical repository-relative target path with forward slashes, and an exact `symbol` when the claim concerns a specific definition. When a resolver is available, inspect the definition in that file and use its indexed name. Omit the symbol for a file-level reference. The [format reference](references/okf-standard.md#external-references) shows both forms. For a requirement that must cite an anchor, define the document types and a heading-based relationship in `.okf-profile.yaml`. An outgoing invariant with `source_type: requirement`, the relationship name and `min: 1` can require that Markdown link. Put the code and test targets on the requirement itself. They remain discoverable without a profile. If CI must require a `verified_by` declaration or resolve its target, configure the separate code-aware check for that document. The [worked profile and frontmatter example](references/profile-setup.md#combine-document-relationships-with-code-and-test-references) shows the files and validation commands together.

**Choose the lookup by its scope.** Call `external_references` with `{"document":"docs/requirement.md"}` for declarations from one document. For a change to `parse_document`, fetch `{"path":"src/parser.py"}` and retain both exact `symbol: parse_document` rows and rows with no symbol. Other symbol names in the file do not match this change. Adding `"symbol":"parse_document"` to the filter returns only the exact declaration and drops file-level citations, including any architecture document that cites the whole file.

**Compose the two servers.** Check the host's tool catalog for OKF `external_references` and code-intel `get_graph` and `impact`. Point both servers at the same checkout. With `CODE_INTEL` set to the code-intel source checkout and `TARGET` to the absolute target repository root, select one command and submit its generated JavaScript to the host as a single Code Mode `execute` call.

```sh
node "$CODE_INTEL/integrations/okf/query.mjs" --root "$TARGET" --document docs/requirement.md
node "$CODE_INTEL/integrations/okf/query.mjs" --root "$TARGET" --path src/parser.py
node "$CODE_INTEL/integrations/okf/query.mjs" --root "$TARGET" \
  --changed-path src/parser.py --changed-symbol parse_document
```

Use `--okf-server` and `--code-server` for host aliases other than `okf_mcp` and `code_intel`. For document and path queries, the program reads OKF declarations once, collects distinct target paths, scans fresh `get_graph` pages for those files and joins results to every declaration. Report a file-level match or a unique exact indexed name as existence evidence. Preserve `ambiguous`, `unsupported_symbol`, `symbol_not_found` and `not_indexed` outcomes. A target marked `page_limit` remains unresolved within the page budget. If the returned root differs, correct the server configuration. If a page is stale or malformed, the epoch changes, or a cursor repeats, discard that scan and start again at the first fresh page. An OKF query error leaves the declaration inventory unknown.

For changed-symbol queries, the program fetches the OKF declarations and bounded caller `impact` together. It joins symbol and file-level references for the changed definition and observed callers. Interpret `traversal` and `capped` together:

| Changed-symbol result | Evidence to report |
|---|---|
| `bounded`, `capped: false` | Caller matches within the reported depth, node and language limits. |
| `incomplete`, `capped: true` | Direct authored references and the callers actually observed. Record the diagnostic and partial coverage. |
| `incomplete`, `capped: null` | Direct authored references only. Caller evidence was unavailable or unusable. Record the diagnostic. |

For a deletion or rename, preserve direct citations to the old path and name. To discover historical callers, run the query with both servers on the base revision and recheck the affected documents on the current revision. `candidate_tests` lists `verified_by` declarations on the returned documents. Test execution requires separate evidence. For the maintained query contract, read “Review a change in one Code Mode call” in `$CODE_INTEL/docs/okf-integration.md`.

**Manual fallback.** With ordinary MCP calls, send `expected_root` to OKF and `project_root` to code-intel. Apply the same path and symbol filters, pagination, freshness checks and traversal limits. Without code-intel, inspect cited files directly and report caller coverage as unknown. Without OKF, read frontmatter across the relevant corpus, preserve file-level declarations and record the scope searched.

**Qualify the claim.** Record OKF's `input_sha256` as the documentation capture. Check architecture rules against the selected imports or calls and report any gaps. A local `python -m unittest discover -s tests -p test_parser.py` pass is a development observation. A clean checkout can still load stale ignored bytecode. For revision-bound Python evidence, use the reviewed bindings and full commit SHA with the existing unittest qualifier in the [portable setup example](references/profile-setup.md#check-declarations-and-behavior). Record the executed case, revision and outcome. Skipped or missing cases yield incomplete evidence. A passing assertion supports only the behavior it exercised.

## Derive relationships from evidence

For each candidate relationship, record the source document, its actual link/statement, nearest heading, target document, and the meaning already established by the accepted content. Discover existing edges with `graph_search`, `graph_concept`, and `graph_relationships`; use bounded `graph_context` or `graph_trace` when surrounding dependencies matter. Inspect unknown relationship names rather than guessing vocabulary.

The **source contains the link**; the **target is the linked document**. If `requirement.md` links to `anchor.md` under `Derived from`, read `requirement → derived-from → anchor`: `allowed_source_types: [requirement]`, `allowed_target_types: [anchor]`, using those exact frontmatter `type` values. An incoming inverse query on the anchor does not swap these forward constraints. Separately, invariant `source_type` selects the node being checked even for `direction: incoming`; to count incoming derivations at anchors, select `anchor` and name the forward `derived-from` relationship. The direct profile reference provides the complete worked example.

Choose a small vocabulary that expresses genuine relationships, consolidating repeated patterns where useful. Distinguish reference, dependency, derivation, implementation and supersession only when the source material supports that distinction. Do not manufacture edges to satisfy a desired coverage number, infer a dependency merely from co-occurrence, or rewrite substantive meaning to make a graph green. If meaning is unresolved, identify the question and keep the affected classification explicit rather than deciding it in the profile.

## Realize the profile and documents

### Model concepts, topics and records

Start with the questions the corpus must answer. A concept type describes a reusable document role, not its subject, filename or individual identity. Derive roles from the inventory and accepted content model; declare each as `concept_types: [{name: ...}]` using exact frontmatter `type` values. Add a type when a distinct role matters for retrieval or relationships. Use tags for cross-cutting subjects; create a first-class topic document when it has its own durable knowledge and must be a graph endpoint. Individual records are nodes, not new types per record. The profile has no separate topic registry: model topics through documents, metadata and relationships rather than inventing a YAML field.

For example, an operations corpus may have a `service` concept for each service (a durable topic), an `incident` record for each incident, and a `decision` record for each decision. A `networking` tag can span all three. If accepted content and queries require these links:

| Question | Written link and heading | Relationship and allowed endpoints |
|---|---|---|
| Which service did an incident affect? | `incident` links to `service` under `Affected services` | `affects`, inverse `affected-by`, source `[incident]`, target `[service]` |
| Which incident did a decision address? | `decision` links to `incident` under `Addresses` | `addresses`, inverse `addressed-by`, source `[decision]`, target `[incident]` |

Declare `concept_types: [{name: service}, {name: incident}, {name: decision}]`. If every incident must identify one or more affected services, encode an invariant with a meaningful ID, `source_type: incident`, `relationship: affects`, `direction: outgoing`, `min: 1`, `max: -1`, `severity: error`. Do not require decisions for every incident unless that is a separate accepted obligation. See the complete profile below for the field structure.

**Declarations alone are not enforcement.** The tolerant navigation loader stores concept names without validating every document. Compare the inventory and exact types to the declared vocabulary. On supporting versions, use `--validate --require-profile` or `validate_doc(type="all", require_profile=true)` for canonical types and graph rules; inspect the installed executable/tool schema first. With explicit `type: doc` (or `docs`), the optional `known_types` vocabulary can restrict an active profile but cannot widen it. Endpoint and cardinality checks establish structure, not the truth of relationships.

### Worked corpus-to-profile walkthrough

Suppose discovery finds `docs/goal.md` (`anchor`), `docs/retry.md` (`requirement`), `docs/client.md` (`design`), and `docs/background.md` (`Architecture`). The inventory also contains `docs/draft.md` without metadata: inspect it before deciding whether it is a document to repair or an intentional asset; do not let its absence from `list_docs` decide membership.

Accepted content says retry derives from goal; client implements retry. The accepted vocabulary permits derivation only from requirements to anchors and implementation only from designs to requirements. Retry links to goal under `Derived from`; another requirement uses `Source goal` for the same meaning. Client links to retry under `Implements` and to background under `Further reading`. Client prose says it cannot operate without the protocol in background, but that statement is not yet a link under a dependency heading. The only accepted cardinality obligation is that every requirement cites at least one source goal.

Build a small evidence ledger before choosing fields:

| Source / heading / target | Established meaning | Representation decision |
|---|---|---|
| retry / Derived from / goal | Goal motivates requirement | `derived-from`; requirement → anchor |
| other requirement / Source goal / goal | Same derivation meaning | Add `Source goal` as an alias, not a new relationship |
| client / Implements / retry | Design realizes requirement | `implements`; design → requirement |
| client / Further reading / background | Reading reference | Leave `untyped`, or define unrestricted `references` if useful for navigation |
| client prose / background | Operational prerequisite | Preserve the statement; add an authorized link under `Depends on` if dependency navigation is wanted; do not relabel the reading link |

Choose `derived-from` and `implements` first: they answer the corpus's traceability questions. A separate `depends-on` is useful only if operational dependency queries are needed and the source actually represents that relationship. Keeping ordinary reading links untyped is valid; mapping them to `references` is also reasonable, but neither makes them dependencies. A single generic `related-to` would lose the accepted distinction between motivation and realization.

Use exact observed types for the two typed relationships. Do not restrict optional references to this four-file sample: no accepted closed type domain supports that restriction. Add only the outgoing requirement minimum (`relationship: derived-from`, `source_type: requirement`, `direction: outgoing`, `min: 1`, `max: -1`). Omit a maximum of one, mandatory implementation, anchor incoming coverage, and dependency acyclicity: none was required. Concept declarations describe vocabulary, not obligations.

Iterate against actual links: both derivation headings must produce the same forward type; client reading must not count as implementation or dependency. Inspect a link moved under `### Notes`: the nearest heading changes classification. Removing retry's source should fail the accepted minimum; removing optional reading should not. If that result is surprising, revisit the evidence ledger and aliases before changing substantive content or weakening an obligation. The [setup guide](references/profile-setup.md) supplies server connection steps; the direct [field reference](references/profile-format.md) includes complete linked documents for exercising direction and selectors.

For the minimal choice above (ordinary reading remains untyped), the profile is:

```yaml
name: traceability-example
version: "1.0"
concept_types:
  - name: anchor
  - name: requirement
  - name: design
  - name: Architecture
relationships:
  - name: derived-from
    heading_aliases: [Derived from, Source goal]
    inverse: derives
    allowed_source_types: [requirement]
    allowed_target_types: [anchor]
  - name: implements
    heading_aliases: [Implements]
    inverse: implemented-by
    allowed_source_types: [design]
    allowed_target_types: [requirement]
invariants:
  - id: requirement-has-goal
    source_type: requirement
    relationship: derived-from
    direction: outgoing
    min: 1
    max: -1
    severity: error
```

### Representation details

- Preserve the repository's vocabulary when it already fits. Map observed headings to relationships; select allow-lists from actual frontmatter types. Use unique canonical concept names, relationship names and invariant IDs within their respective collections, unique normalized heading aliases across relationships, and exact case-sensitive types/names. Check uniqueness after the loader's name trimming for relationships and invariant IDs. Consolidate equivalent relationships and compatible aliases into one definition; do not append a second definition with the same canonical name. The tolerant navigation loader rejects shared heading aliases but does not reject all duplicate identifiers: later relationship definitions can overwrite earlier name-based endpoint restrictions and inverse mappings. Strict CLI and MCP profile validation rejects duplicate canonical identifiers. Concept aliases do not rewrite types or expand allow-lists. Check that every named endpoint/selector and invariant relationship is consistent with the intended vocabulary; the tolerant navigation loader does not reject every misspelling or undeclared reference; strict CLI and MCP validation rejects unsupported fields and undeclared rule references.
- Derive cardinality constraints from accepted obligations, not aesthetic preferences. Include `relationship`, explicit node selector/direction, and intentional bounds. `max: -1` is unlimited; an omitted maximum is zero. Strict CLI and MCP validation rejects null/non-integer bounds; the tolerant navigation loader can treat null as zero. An incoming check names the original forward relationship, not its displayed inverse. Descriptions do not override fields. Counts are extracted edges, not distinct targets or necessarily valid endpoint types. Do not claim uniqueness, acyclicity, conditional rules or other constraints that the supported schema cannot express.
- Confirm startup selection with stderr and graph tools. Explicit `--profile` fails on invalid input; invalid automatic discovery can fall back to an untyped default. Restart after profile changes. Do not mistake `profile_loaded: false` or zero findings for proof of intended enforcement.
- Format ordinary documents with valid YAML and non-empty `type`; provide useful title, description, lowercase/hyphenated tags, and current timestamp where applicable. Use repository-appropriate headings and scan-root-relative cross-links. Check that the nearest heading really classifies each intended link. Unmapped headings produce `untyped` edges, not type violations.
- This repository's `index.md` files have **no frontmatter**. Maintain a plain Markdown link inventory of **all applicable documents owned by that bundle**, including its log when applicable; no self-link is needed. Check actual targets, missing documents, renamed paths, and duplicate/stale entries. Do not flatten unrelated nested bundles into the parent inventory. Upstream OKF v0.2 permits a special root-index version declaration; do not assume this server's current reserved-file validator accepts it.
- Write link labels in the words a reader would use to find the destination. Add a stable identifier after the subject when it helps someone look up the record. Keep the link target and any relationship-defining heading intact. Use task or topic headings in a long index. Point to the owning document for the answer and to the child index for a nested bundle.
- **In this repository**, `log.md` uses `type: Log` frontmatter; upstream OKF does not universally require that metadata. Preserve newest-first `## YYYY-MM-DD` entries and follow each target repository's log policy. For documentation changes, record affected documents in the applicable current-date log and update metadata required by that repository. A structurally valid but stale log is not current. OKF v0.2 favors `generated.at` for provenance, while legacy v0.1 `timestamp` remains readable; never fabricate producer or verification identity.

### Separate current rules from history

Lead with what readers can rely on and why. Fold accepted amendments into the section they change. Keep exceptions, evidence limits and unresolved questions that affect the next action alongside the rule. Preserve stable IDs, inbound anchors, typed links and their headings. Follow the repository's supersession rules for immutable records. If authority is unclear, flag the conflict.

Move superseded explanations to the bundle’s governing `log.md`. Summarize what changed and why, then link back to the current section. See the [example for this server’s log reader](references/okf-standard.md#logmd). Keep earlier entries intact. For older notes, retain the original date and source when known. Check that readers can still reach the supporting evidence before removing repeated text. Leave task progress and session notes in the work record.

## Coordinate parallel documentation updates

Documentation changes may be written alongside independent implementation tasks. Before dispatch, identify the **content owner** and the owner of any shared `index.md`, `log.md`, and `.okf-profile.yaml` edits.

- Prefer agents editing their own authoritative documents and using the same agreed relationship vocabulary. Do not let separate tasks invent conflicting document IDs, targets, or semantics.
- Do not concurrently overwrite shared indexes/logs/profile files. A coordinating or integrating agent may apply these shared updates after branches or task outputs converge, within the same overall change/integration unit.
- When paths change, reconcile all inbound links, index inventories, log entries and supersession references against the **integrated tree**, not just individually valid branches.
- Re-check document conformance, resolved typed edges and applicable graph integrity on the combined result. An individually passing subtask cannot establish integrated consistency.
- If two documents make conflicting semantic claims, report the substantive conflict to its owning authority; do not fix it by relabeling graph edges or manufacturing extra links.

## Compatibility and version limits

OKF is a **format**, not a mandate for a specific server profile or document hierarchy. The published v0.2 format keeps only `type` generally required; optional provenance, verification and lifecycle metadata are consumer signals, not additional rejection gates. `log.md` metadata requirements, index completeness, tag styling and graph cardinalities can be valid **repository rules** but must not be described as universal OKF conformance.

The upstream specification treats leading `/` links as **bundle-relative**, while this server's documented graph resolver treats them as **scan-root-relative**. Prefer verified link forms and inspect actual graph resolution when nested bundles are involved; do not silently translate one convention into the other. This skill does not change server behavior or certify upstream v0.2 support.

## Verify the distinct claims

1. Run `validate_doc` on the applicable corpus; current versions default to `type: all`. For intentional document-only work, select `type: doc` (`docs` remains an alias). Single-file calls such as `validate_doc(type="doc", file_path="docs/new-doc.md")` and any `known_types` restriction require this explicit selection. The shared captured-input checker validates any selected profile strictly and sets `isError` for blocking findings or incomplete execution. A loaded profile supplies canonical types; optional `known_types` further restricts single-file or bulk document validation. Without a profile or explicit vocabulary, format checks leave type membership unchecked. Neither proves substantive truth.
2. For structured authoring, use the [setup guide](references/profile-setup.md) to load/reload the intended profile. Confirm the scan root, expected node types and representative forward/inverse edges. On a supporting schema, run `validate_doc(type="all", require_profile=true)`; otherwise combine document validation with `graph_integrity` including `profile_violations` and `dangling`. Resolve endpoint warnings, invariant violations and dangling links without weakening accepted obligations. Check executable capabilities before using `--validate --require-profile`; older binaries used `--validate` for conformance only. Current local `--validate` can pass profile-independent checks when no profile is discovered. MCP all/graph also returns a nonblocking `PROFILE_MISSING` warning pointing to `type: doc` for intentional document-only work; explicit doc/docs selection omits that warning. Inspect `profile_loaded`, `checks_skipped`, `complete`, `blocking` and findings before claiming graph enforcement, and retain profile-backed all checks when the authoring task has graph obligations. Restart navigation tools after profile changes; validation calls reread the selected profile. Report unavailable proof explicitly.
3. Independently compare the actual bundle inventory with index links, and the changed-file list/current date with log entries. Implemented validation does not prove completeness of the hand-authored index links, log currency, tag style, timestamps, or correct bundle membership.
4. Keep validation scopes explicit. A native skill metadata file can be correct for its harness yet fail OKF document validation if wrongly included. Validate document corpora, not arbitrary repository Markdown; do not modify valid native metadata solely to silence the wrong validator.
5. For new or changed graph rules, exercise a representative valid relationship, a missing required link and a wrong target type in authorized disposable fixtures. Check expected rule IDs, severities and endpoints; do not weaken obligations to silence failures. For an unchanged model reuse applicable evidence and check affected links. Report observed results separately from proposed examples, unexecuted checks and unavailable tools. Without suitable executed CLI checks or MCP results, graph verification remains unproven, not passed.

Return changed paths, whether the profile was created, extended, reused or intentionally unnecessary (and why), bundle/index/log reconciliation, profile selection, observed conformance and graph results, and any unresolved boundary. Keep substantive correctness claims outside this skill's remit.
