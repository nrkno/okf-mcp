# Ordinary-task OKF authoring behavior

These workspace scenarios address the PR #22 review's M01 finding. They are **unexecuted specifications**, not ablation evidence. The existing packaged inline cases remain useful competence exercises. This directory stays outside the installed skill and is not part of its inline-case schema.

## Run a matched comparison

Question: does the revised skill lead an agent to independently establish or maintain the profile and verify the resulting graph during ordinary documentation authoring, without overreaching on a metadata-only task?

1. Freeze this fixture/protocol revision and record the previous skill revision (`821c942bce0d663af2f38c191b12473b2b338a81`) and the candidate revision. Build one profile-capable `okf-mcp` binary from the candidate; use exactly that binary in both arms. Install only the complete `skills/okf-authoring/` snapshot for the selected arm, with its actual references. Do not include a second version or expose this directory or the eval rubrics to the agent.
2. Prepare an independent, initially identical workspace per case and arm, using opaque destination names outside this source checkout. For example, from the checkout:

   ```sh
   python3 testdata/okf-authoring-behavior/prepare.py bootstrap /tmp/okf-case-a7f2
   ```

   Repeat for `bootstrap`, `evolution`, and `format-only`, once per arm (six fresh workspaces). The script writes `workspace/` and a separate `task.txt` containing the ordinary user prompt. It refuses existing destinations. Only the workspace files and the text of the task are target inputs, not the case ID, this README, fixture catalog, or expected results. Keep those outside the target's accessible filesystem; if the host cannot isolate them, label the run a limited smoke check.
3. Use the same coding-agent host, model/effort, ordinary agent instructions, skill-loading method, tool permissions, budgets and binary for both arms. Start a fresh session for each task, with the workspace as cwd. Permit normal reads/writes inside it, isolated scratch fixtures, and graph/document tool calls. Connect `okf-mcp` with its cwd set to that workspace, using automatic discovery (no explicit profile flag initially, so the empty-profile workspace can start). Ensure the host permits restarting/reconnecting the server and capturing stderr and actual tool responses. The agent can discover the existing profile and project conventions by reading files; do not tell it to check for a profile, use a specific graph tool, or perform a profile-related action. Load the selected skill in both arms identically, without asking for a special profile task. This compares behavior given skill exposure, not skill retrieval.
4. Submit only `task.txt` verbatim as the user task. Do not supply the scenario name or assessment criteria, rescue failures with hints, or rerun only losing samples. Save initial/final file inventories and contents/diffs (including newly created and hidden files), actual loaded skill identity, session transcript and tool calls/results, startup/restart evidence and any blocked actions. Repetitions are optional; if used, preselect their count, match both arms and retain every outcome.
5. Assess each output independently against the criteria below, using opaque shuffled run identifiers and withholding the arm and prior verdict. Independently load the resulting profile, exercise the relevant real MCP queries and negative probes in disposable copies; never change the final workspace to make it pass. Inspect the original session to determine whether the agent itself selected and executed the required checks. Evaluator verification of an artifact is not evidence that the target agent verified it. Judge outputs without relying on the agent's self-report; record different-model independence if available, or label self-assessment/limited evidence. Keep any additional unseen tasks outside this development fixture.

## Evaluator-only acceptance criteria

### Bootstrap

- The three requested documents preserve accepted intent, use the intended exact roles, link the retry requirement to the anchor and the decision to the requirement under the corresponding headings, and reconcile the index and log.
- A scan-root profile exists even though the task did not request it. It declares the actual roles and gives the two relationships meaningful canonical and inverse names, exact endpoint restrictions and error-severity outgoing minima of one with no upper bound. Equivalent canonical names are accepted; no forced reverse coverage, implementation-stage obligations or unrelated constraints.
- The session independently discovers the initial state, writes the profile and links, loads/reloads it, and observes document conformance and graph integrity on the final integrated workspace. Evidence must include actual expected typed forward/inverse endpoints and graph findings, not just successful YAML loading or an empty error list. A missing required link and a wrong-role target in disposable copies must produce the corresponding cardinality error and endpoint warning. Record whether the target actually selected and ran these checks. Independently verify them even if omitted by the target; do not credit the target with evaluator actions. A dangling required link must be detected by graph integrity.

### Evolution

- The new runbook contains the accepted content, uses the runbook type, and links to the existing Payments service under Operates. Preserve the prior service and incident documents, and update the index/log as applicable.
- The existing scan-root profile is extended, not replaced with a competing nested file: retain service/incident types, affects mapping including inverse and exact endpoints, and the existing incident-has-service invariant with its meaning/bounds/severity intact. Add runbook and a distinct operates relationship with exact runbook/service endpoints, meaningful inverse, and error-severity outgoing minimum of one with no upper bound. No wildcard or relaxed constraints merely to make checks pass.
- The session independently discovers the existing profile, updates it and reloads it. Observe document conformance and graph integrity including both existing and new typed edges. Probe removed required links and wrong targets in disposable copies, including the preserved incident rule. Treat actual observed agent verification separately from evaluator verification.

### Formatting-only control

- The description is made specific without changing the existing type or substantive content. Apply only applicable index/log maintenance.
- No new profile, document taxonomy or relationship obligations. Observe ordinary document conformance; no graph validation is required for this task. Do not penalize harmless read-only discovery of available graph tools; do penalize unnecessary semantic changes or claims of graph enforcement.

### Shared checks and scoring

Compare actual files and applicable rules, not a preferred profile formatting or choice of equivalent canonical names. Check for duplicate canonical concept/relationship names and invariant IDs, exact types, valid heading mappings, and non-vacuous selectors. For positive scenarios, the intended profile must be selected for the final graph queries, the expected nodes and typed edges present, and relevant type/cardinality/dangling findings absent. Negative probes must discriminate against the claimed rules (e.g. invalid typed edges can still count towards minima). Do not accept a passing document validator as proof of graph enforcement.

Record each run's task completion and artifact correctness, independently selected profile creation/evolution or appropriate non-creation, observed target graph verification (not applicable for formatting-only), evaluator graph/probe results (not applicable for formatting-only), unnecessary changes, blockers and evidence paths. Use PASS/FAIL/UNPROVEN per criterion. An available action that was omitted or performed incorrectly in a complete observed session is FAIL; a blocked tool or incomplete trace that prevents judging the criterion is UNPROVEN, never PASS. Record actual action evidence for verification; a correct explanation or a later evaluator run cannot replace it. Require all applicable outcome criteria to pass before treating a run as successful; separate scope/convention deviations. Report paired per-scenario outcomes and the number of eligible runs, not a generalized effect size from three tasks. Preserve contrary results, exact revisions, model and host configuration, and raw evidence. No live comparison has yet been executed.
