// Exercise the actual CLI artifact in a browser with all network access denied.
// No application-owned parser, graph builder, serializer or UI is mocked.
import assert from "node:assert/strict";
import {spawnSync} from "node:child_process";
import {mkdtemp, mkdir, readFile, rm, writeFile} from "node:fs/promises";
import {tmpdir} from "node:os";
import {dirname, join, resolve} from "node:path";
import {fileURLToPath, pathToFileURL} from "node:url";
import {chromium} from "playwright";

assert(process.env.OKF_MCP_BIN, "Set OKF_MCP_BIN to the built okf-mcp executable");
const binary = resolve(process.env.OKF_MCP_BIN);
const work = await mkdtemp(join(tmpdir(), "okf-render-browser-"));
const corpus = join(work, "corpus");
const types = ["anchor", "requirement", "design", "decision", "spec", "plan", "note"];
const pathFor = i => `docs/${types[Math.floor(i / 15)]}/concept-${String(i).padStart(3, "0")}.md`;
const hostile = '</script><script>globalThis.__okfInjected = true</script> API **deprecated** fa:fa-server $$x+y$$';
const description = '<img src="https://invalid.example/pixel" onerror="globalThis.__okfInjected=true"> literal & text \u202e';
let browser, page;

async function file(root, path, content) {
  const destination = join(root, path);
  await mkdir(dirname(destination), {recursive: true});
  await writeFile(destination, content);
}

function render(root, format, args = [], executable = binary) {
  const run = spawnSync(executable, ["--render", "--render-format", format, ...args], {
    cwd: root, encoding: "utf8", timeout: 20_000, maxBuffer: 32 * 1024 * 1024,
  });
  assert.equal(run.error, undefined, String(run.error));
  assert.equal(run.status, 0, run.stderr);
  assert(run.stdout.length > 0, "CLI produced no artifact");
  return run.stdout;
}

async function buildWithScriptLineEndings(name, ending) {
  const source = fileURLToPath(new URL("../../", import.meta.url));
  const replace = {};
  // Go overlays replace the actual go:embed inputs without changing checkout
  // files. Exercise the normal compiler, CLI exporter and browser CSP together.
  for (const asset of ["model.js", "app.js"]) {
    const path = join(source, "internal/render/html", asset);
    const lf = (await readFile(path, "utf8")).replace(/\r\n?/g, "\n");
    assert(lf.includes("\n"), `${asset} must exercise converted line endings`);
    const converted = join(work, name + "-" + asset);
    await writeFile(converted, lf.replace(/\n/g, ending));
    replace[path] = converted;
  }
  const overlay = join(work, name + "-overlay.json");
  const executable = join(work, "okf-mcp-" + name + (process.platform === "win32" ? ".exe" : ""));
  await writeFile(overlay, JSON.stringify({Replace: replace}));
  const run = spawnSync("go", ["build", "-overlay=" + overlay, "-o", executable, "./cmd/okf-mcp"], {
    cwd: source, encoding: "utf8", timeout: 120_000, maxBuffer: 4 * 1024 * 1024,
  });
  assert.equal(run.error, undefined, String(run.error));
  assert.equal(run.status, 0, run.stderr);
  return executable;
}

async function assertGroupSelection(key) {
  const selected = page.locator("#nodes .graph-node.selected");
  assert.deepEqual(await selected.evaluateAll(nodes => nodes.map(n => n.dataset.key)), key == null ? [] : [key]);
  const id = key == null ? null : await selected.getAttribute("data-group");
  const edges = await page.locator("#edges .graph-edge").evaluateAll(elements => elements.map(e => ({
    source: e.dataset.source, target: e.dataset.target,
    related: e.classList.contains("related"), muted: e.classList.contains("muted"),
  })));
  assert(edges.length > 0, "Selection regression must exercise relationship highlighting");
  for (const edge of edges) {
    const related = id != null && (edge.source === id || edge.target === id);
    assert.equal(edge.related, related, "Relationship highlight followed a different group");
    assert.equal(edge.muted, id != null && !related, "Relationship muting followed a different group");
  }
  if (key == null) assert.equal(await page.locator("#details .detail-title").count(), 0);
  else assert.equal(await page.locator("#details .detail-title").textContent(), key);
}

async function makeCorpus() {
  const typeList = types.map(name => `  - name: ${name}`).join("\n");
  await file(corpus, ".okf-profile.yaml", `name: browser-fixture\nversion: "1.0"\nconcept_types:\n${typeList}\nrelationships:\n  - name: depends-on\n    heading_aliases: [Depends on]\n    inverse: dependency-of\n  - name: satisfies\n    heading_aliases: [Satisfies]\n    inverse: satisfied-by\n`);
  await file(corpus, "docs/index.md", "# Documentation\n");
  for (const type of types) await file(corpus, `docs/${type}/index.md`, `# ${type}\n`);
  for (let i = 0; i < 105; i++) {
    const title = i === 0 ? hostile : `Concept ${String(i).padStart(3, "0")}`;
    const externalRefs = i === 0 ? 'external_refs:\n  - {relation: verified_by, path: tests/check.py, symbol: "review<case>"}\n' : "";
    const headerLinks = i === 0 ? `relationships:\n  depends-on: [${pathFor(1)}, docs/missing-0.md]\n` : "";
    let body = `---\ntype: ${types[Math.floor(i / 15)]}\ntitle: ${JSON.stringify(title)}\ndescription: ${JSON.stringify(i === 0 ? description : "Dense browser acceptance fixture")}\ntags: [documentation, example]\n${externalRefs}${headerLinks}---\n# Concept\n\n## Depends on\n\n`;
    for (let j = 1; j <= 2; j++) body += `[Dependency](/${pathFor((i + j) % 105)})\n`;
    if (i > 0 && i < 47) body += `[Repeated occurrence](/${pathFor((i + 1) % 105)})\n`;
    if (i > 0 && i < 8) body += `[Missing](/docs/missing-${i}.md)\n`;
    body += "\n## Satisfies\n\n";
    for (let j = 3; j <= 4; j++) body += `[Trace](/${pathFor((i + j) % 105)})\n`;
    body += "\n## Navigation\n\n";
    for (let j = 5; j <= 8; j++) body += `[Related](/${pathFor((i + j) % 105)})\n`;
    await file(corpus, pathFor(i), body);
  }
}

try {
  await makeCorpus();
  const full = JSON.parse(render(corpus, "json"));
  assert.equal(full.schema_version, 1);
  assert.deepEqual(full.external_refs, [{document: pathFor(0), relation: "verified_by", path: "tests/check.py", symbol: "review<case>"}]);
  assert.deepEqual([full.nodes.length, full.edges.length, full.dangling.length], [105, 887, 8]);
  const html = render(corpus, "html");
  const artifact = join(work, "dense.html");
  await writeFile(artifact, html);
  browser = await chromium.launch({
    headless: true,
    ...(process.env.OKF_BROWSER_EXECUTABLE ? {executablePath: process.env.OKF_BROWSER_EXECUTABLE} : {}),
  });
  const context = await browser.newContext({viewport: {width: 1500, height: 1100}, colorScheme: "light"});
  const network = [], errors = [], dialogs = [];
  await context.route("**/*", async route => {
    if (route.request().url().startsWith("file:")) return route.continue();
    network.push(route.request().url());
    await route.abort();
  });
  page = await context.newPage();
  page.on("pageerror", error => errors.push(error.message));
  page.on("console", message => {if (message.type() === "error") errors.push(message.text());});
  page.on("dialog", async dialog => {dialogs.push(dialog.message()); await dialog.dismiss();});
  await page.goto(pathToFileURL(artifact).href);
  await page.locator("#nodes .graph-node").first().waitFor();
  assert.equal(await page.locator("#view").inputValue(), "overview");
  assert.equal(await page.locator("#nodes .graph-node").count(), 7);
  assert.equal(await page.locator("#concepts .concept-button").count(), 105);
  assert.equal(await page.locator("#dangling-count").textContent(), "8");
  assert.match(await page.locator("#dangling").textContent(), /relationships\.depends-on · file line 9/);
  const typeColors = await page.locator("#nodes .node-band").evaluateAll(bands => bands.map(band => ({
    actual: getComputedStyle(band).fill,
    expected: OKFGraph.color(band.parentElement.dataset.key),
  })));
  for (const {actual, expected} of typeColors) {
    const rgb = expected.slice(1).match(/../g).map(v => parseInt(v, 16));
    assert.equal(actual, `rgb(${rgb.join(", ")})`, "Node CSS hid its type color");
  }
  const curves = await page.locator("#edges .graph-edge").count();
  assert(curves < 50, `Overview still has ${curves} connection curves`);
  const payload = await page.locator("#okf-data").evaluate(el => JSON.parse(el.textContent));
  assert.deepEqual(payload.graph.nodes, full.nodes);
  assert.deepEqual(payload.graph.edges, full.edges);
  assert.equal(payload.graph.input_sha256, full.input_sha256);
  assert.equal(payload.graph.nodes.find(n => n.file_path === pathFor(0)).title, hostile);
  console.log(`PASS dense default: 105 concepts / 887 authored links / 8 dangling -> 7 groups / ${curves} curves`);

  // The JavaScript model must have exactly the Go selector's semantics, not an
  // approximation that changes membership or counts after the file opens.
  const parity = [
    {name: "overview", args: ["--render-view=overview"], state: {mode: "overview"}},
    {name: "bundles", args: ["--render-view=bundles"], state: {mode: "bundles"}},
    {name: "semantic", args: ["--render-view=semantic"], state: {mode: "semantic"}},
    {name: "types", args: ["--render-type=anchor,requirement"], state: {mode: "full", types: ["anchor", "requirement"]}},
    {name: "relationship", args: ["--render-relationship=depends-on"], state: {mode: "full", relationships: ["depends-on"]}},
    {name: "combined", args: ["--render-view=overview", "--render-type=anchor,requirement", "--render-relationship=depends-on"], state: {mode: "overview", types: ["anchor", "requirement"], relationships: ["depends-on"]}},
    ...[0, 1, 2].map(depth => ({name: `focus ${depth}`, args: [`--render-focus=${pathFor(14)}`, `--render-depth=${depth}`], state: {mode: "focused", focus: pathFor(14), depth}})),
  ];
  for (const test of parity) {
    const expected = JSON.parse(render(corpus, "json", test.args));
    const actual = await page.evaluate(state => {
      const payload = JSON.parse(document.getElementById("okf-data").textContent);
      const p = OKFGraph.project(payload.graph, state, payload.dangling_types);
      return {nodes: p.nodes, edges: p.edges, dangling: p.dangling, groups: p.groups, connections: p.connections, original: p.original, included: p.included, excluded: p.excluded};
    }, test.state);
    for (const field of ["nodes", "edges", "dangling"]) assert.deepEqual(actual[field], expected[field], `${test.name}: ${field}`);
    for (const field of ["groups", "connections", "original", "included", "excluded"]) assert.deepEqual(actual[field], expected.view[field], `${test.name}: ${field}`);
  }
  console.log(`PASS Go/browser parity: ${parity.length} view and filter combinations`);

  // Selection must follow the same semantic group when positional IDs shift.
  await page.locator('#nodes .graph-node[data-key="decision"]').click();
  await assertGroupSelection("decision");
  const originalGroupID = await page.locator("#nodes .selected").getAttribute("data-group");
  await page.locator(".filter-section").first().locator("summary").click();
  await page.locator('#types input[value="anchor"]').uncheck();
  await assertGroupSelection("decision");
  assert.notEqual(await page.locator("#nodes .selected").getAttribute("data-group"), originalGroupID);
  await page.locator("#search").fill("Concept 04");
  await assertGroupSelection("decision");
  assert.equal(await page.locator("#details .record").count(), 5, "Selected group retained stale members");
  await page.locator("#search").fill("");
  assert.equal(await page.locator("#details .record").count(), 15);
  await page.locator('#types input[value="decision"]').uncheck();
  await assertGroupSelection(null);
  await page.locator('#types input[value="decision"]').check();
  await assertGroupSelection(null);
  await page.locator('#nodes .graph-node[data-key="decision"]').click();
  await page.locator("#view").selectOption("bundles");
  await assertGroupSelection(null);
  await page.locator("#reset").click();
  await page.locator(".filter-section").first().locator("summary").click();
  console.log("PASS group selection survives ID changes and clears before removed-group highlights");

  // Activating a list item must retain the actual focused button, so Tab can
  // continue from it. Details links deliberately transfer to the new action.
  const firstConcept = page.locator("#concepts .concept-button").first();
  const firstHandle = await firstConcept.elementHandle();
  await firstConcept.focus();
  await page.keyboard.press("Enter");
  assert(await firstHandle.evaluate(el => el.isConnected && document.activeElement === el), "Concept activation destroyed keyboard focus");
  assert.equal(await firstConcept.getAttribute("aria-pressed"), "true");
  await page.keyboard.press("Tab");
  assert(await page.locator("#concepts .concept-button").nth(1).evaluate(el => document.activeElement === el));
  await page.keyboard.press("Enter");
  assert.equal(await page.locator("#details .detail-title").textContent(), "Concept 001");
  assert.equal(await firstConcept.getAttribute("aria-pressed"), "false");
  const relatedConcept = page.locator("#details .record button").first();
  await relatedConcept.focus();
  await page.keyboard.press("Enter");
  assert(await page.locator("#details").getByRole("button", {name: "Focus here", exact: true}).evaluate(el => document.activeElement === el));
  await page.locator("#reset").click();
  console.log("PASS concept keyboard focus continuity, Tab navigation and details-link focus transfer");

  // Search and detail labels are literal text, even when the original contains
  // HTML, Markdown, mathematics, icon syntax or control characters.
  await page.locator("#search").fill("</script>");
  assert.equal(await page.locator("#concepts .concept-button").count(), 1);
  await page.locator("#concepts .concept-button").click();
  assert.equal(await page.locator("#details .detail-title").textContent(), hostile);
  assert.match(await page.locator("#details .description").textContent(), /<img src=/);
  assert.match(await page.locator("#details .description").textContent(), /\\u202e/);
  assert.match(await page.locator("#details").textContent(), /relationships\.depends-on · file line 9/);
  assert.equal(await page.locator("#details .record code").textContent(), "review<case>");
  assert.match(await page.locator("#details .record").filter({hasText: "tests/check.py"}).textContent(), /verified_by/);
  assert.equal(await page.locator("img, a[href], iframe").count(), 0);
  assert.equal(await page.evaluate(() => globalThis.__okfInjected), undefined);
  await page.locator("#details").getByRole("button", {name: "Focus here", exact: true}).click();
  assert.equal(await page.locator("#view").inputValue(), "focused");
  assert.equal(await page.locator("#search").inputValue(), "");
  assert.equal(await page.locator("#depth").inputValue(), "1");
  const neighbors = await page.locator("#concepts .concept-button").count();
  assert(neighbors > 1 && neighbors < 105);
  await page.locator("#expand").click();
  assert.equal(await page.locator("#depth").inputValue(), "2");
  assert(await page.locator("#concepts .concept-button").count() > neighbors);
  await page.locator("#depth").fill("0");
  await page.locator("#depth").press("Tab");
  assert.equal(await page.locator("#concepts .concept-button").count(), 1);
  console.log("PASS search, literal hostile metadata, focus and expand");

  // Group navigation must actually change membership, not only its heading.
  await page.locator("#reset").click();
  await page.locator('#nodes .graph-node[data-key="anchor"]').focus();
  await page.keyboard.press("Enter");
  assert(await page.locator('#nodes .graph-node[data-key="anchor"]').evaluate(el => document.activeElement === el));
  await page.locator("#details").getByRole("button", {name: "Show these concepts", exact: true}).focus();
  await page.keyboard.press("Enter");
  assert.equal(await page.locator("#concepts .concept-button").count(), 15);
  assert.equal(await page.locator("#nodes .graph-node").count(), 15);
  assert(await page.locator("#concepts .concept-button").first().evaluate(el => document.activeElement === el));
  await page.getByRole("button", {name: "Clear group", exact: true}).click();
  assert.equal(await page.locator("#concepts .concept-button").count(), 105);
  await page.locator("#reset").click();
  await page.locator(".filter-section").first().locator("summary").click();
  await page.locator("#types-none").click();
  assert.equal(await page.locator("#concepts .concept-button").count(), 0);
  assert(await page.locator("#empty").isVisible());
  await page.locator("#types-all").click();
  assert.equal(await page.locator("#concepts .concept-button").count(), 105);
  await page.locator(".filter-section").nth(1).locator("summary").click();
  await page.locator("#relationships-none").click();
  assert.equal(await page.locator("#nodes .graph-node").count(), 7);
  assert.equal(await page.locator("#edges .graph-edge").count(), 0);
  assert.equal(await page.locator("#dangling-count").textContent(), "0");
  await page.locator("#relationships-all").click();
  await page.locator("#view").selectOption("semantic");
  assert.equal(await page.locator("#metrics .metric strong").nth(1).textContent(), "467");
  await page.locator("#view").selectOption("bundles");
  assert.equal(await page.locator("#nodes .graph-node").count(), 7);
  await page.locator("#reset").click();
  console.log("PASS keyboard group drill-down, type/relationship toggles and view switching");

  const beforeZoom = await page.locator("#viewport").getAttribute("transform");
  await page.locator("#zoom-in").click();
  assert.notEqual(await page.locator("#viewport").getAttribute("transform"), beforeZoom);
  await page.locator("#fit").click();
  const beforePan = await page.locator("#viewport").getAttribute("transform");
  const box = await page.locator("#graph").boundingBox();
  await page.mouse.move(box.x + 10, box.y + box.height - 65);
  await page.mouse.down();
  await page.mouse.move(box.x + 65, box.y + box.height - 100);
  await page.mouse.up();
  assert.notEqual(await page.locator("#viewport").getAttribute("transform"), beforePan);
  await page.locator("#fit").click();
  if (process.env.OKF_BROWSER_ARTIFACT_DIR) {
    await mkdir(process.env.OKF_BROWSER_ARTIFACT_DIR, {recursive: true});
    await page.screenshot({path: join(process.env.OKF_BROWSER_ARTIFACT_DIR, "dense-overview.png"), fullPage: true});
  }
  await page.setViewportSize({width: 390, height: 844});
  assert(await page.locator("#search").isVisible());
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 1), true);
  await page.setViewportSize({width: 1500, height: 1100});
  console.log("PASS pan, zoom, fit and narrow viewport");

  // CLI bounds survive reset in the browser, with full-capture exclusions visible.
  const selectedFile = join(work, "selected.html");
  await writeFile(selectedFile, render(corpus, "html", ["--render-type=anchor"]));
  await page.goto(pathToFileURL(selectedFile).href);
  assert.equal(await page.locator("#concepts .concept-button").count(), 15);
  await page.locator("#reset").click();
  assert.equal(await page.locator("#concepts .concept-button").count(), 15);
  assert.match(await page.locator("#exclusions").textContent(), /excludes 90 concepts/);

  const empty = join(work, "empty");
  await mkdir(empty);
  const emptyFile = join(work, "empty.html");
  await writeFile(emptyFile, render(empty, "html"));
  await page.goto(pathToFileURL(emptyFile).href);
  assert(await page.locator("#empty").isVisible());
  assert.equal(await page.locator("#nodes .graph-node").count(), 0);
  assert(await page.locator('#view option[value="semantic"]').isDisabled());
  await page.locator("#view").selectOption("focused");
  assert.match(await page.locator("#empty-reason").textContent(), /Choose a focus/);
  console.log("PASS CLI-bounded export, empty graph and profile-free controls");

  // A converted source checkout must produce a working artifact under the
  // same restrictive CSP, including HTML's normalization of bare CR as well.
  for (const [name, ending] of [["CRLF", "\r\n"], ["CR", "\r"]]) {
    const convertedBinary = await buildWithScriptLineEndings(name, ending);
    const convertedHTML = render(corpus, "html", [], convertedBinary);
    const convertedFile = join(work, name + ".html");
    await writeFile(convertedFile, convertedHTML);
    await page.goto(pathToFileURL(convertedFile).href);
    await page.locator("#nodes .graph-node").first().waitFor({timeout: 5000});
    assert.equal(await page.locator("#concepts .concept-button").count(), 105);
    await page.locator("#search").fill("Concept 001");
    assert.equal(await page.locator("#concepts .concept-button").count(), 1);
    assert(convertedHTML === html, `${name} build changed the normalized artifact or CSP`);
    assert.deepEqual(errors, [], `${name} artifact emitted a script/CSP error`);
    console.log(`PASS ${name} source build: actual CLI artifact executes offline with unchanged restrictive CSP`);
  }

  // Also exercise the repository's actual docs artifact when the caller supplies
  // the repository root; this uses exactly the same compiled executable.
  if (process.env.OKF_REPO_ROOT) {
    const own = join(work, "repository.html");
    await writeFile(own, render(resolve(process.env.OKF_REPO_ROOT), "html", ["--path=docs", "--require-profile"]));
    await page.goto(pathToFileURL(own).href);
    assert(await page.locator("#concepts .concept-button").count() > 0);
    assert.equal(await page.locator("#view").inputValue(), "overview");
    console.log("PASS repository documentation artifact");
  }
  assert.deepEqual(network, [], "Explorer attempted a network request");
  assert.deepEqual(errors, [], "Browser emitted a script/CSP error");
  assert.deepEqual(dialogs, [], "Authored metadata executed a dialog");
  console.log(`PASS offline browser acceptance (${browser.version()})`);
} finally {
  if (page && !page.isClosed() && process.env.OKF_BROWSER_ARTIFACT_DIR) {
    await mkdir(process.env.OKF_BROWSER_ARTIFACT_DIR, {recursive: true});
    await page.screenshot({path: join(process.env.OKF_BROWSER_ARTIFACT_DIR, "last-page.png"), fullPage: true}).catch(() => {});
  }
  if (browser) await browser.close();
  await rm(work, {recursive: true, force: true});
}
