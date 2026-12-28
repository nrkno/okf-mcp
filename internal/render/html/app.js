(() => {
  "use strict";
  const payload = JSON.parse(document.getElementById("okf-data").textContent);
  const data = payload.graph, danglingTypes = payload.dangling_types;
  const $ = id => document.getElementById(id), ns = "http://www.w3.org/2000/svg";
  const text = OKFGraph.visible, compare = OKFGraph.compareText;
  const nodeByPath = new Map(data.nodes.map(n => [n.file_path, n]));
  const types = Array.from(new Set(data.nodes.map(n => n.type))).sort(compare);
  const relations = Array.from(new Set([...data.edges.map(e => e.type), ...danglingTypes])).sort(compare);
  const modeNames = {overview: "Overview by type", bundles: "Overview by bundle", semantic: "Semantic relationships", focused: "Focused neighborhood", full: "Full graph"};
  const initial = {mode: data.view ? data.view.mode : "overview", focus: data.view ? data.view.focus : "", depth: data.view && data.view.focus ? data.view.depth : 1};
  const state = {mode: initial.mode, focus: initial.focus, depth: initial.depth, query: "", types: [...types], relationships: [...relations], members: null};
  let projection, selected = initial.focus, selectedGroup = null, layout = new Map();
  let camera = {x: 0, y: 0, scale: 1}, drag = null;
  const svg = $("graph");

  function el(tag, content, className) {
    const element = document.createElement(tag);
    if (content != null) element.textContent = text(content);
    if (className) element.className = className;
    return element;
  }
  function sv(tag, attrs = {}, content) {
    const element = document.createElementNS(ns, tag);
    for (const [name, value] of Object.entries(attrs)) element.setAttribute(name, String(value));
    if (content != null) element.textContent = text(content);
    return element;
  }
  function button(label, handler, className) {
    const b = el("button", label, className); b.type = "button"; b.addEventListener("click", handler); return b;
  }
  function shorten(value, length) {
    const chars = Array.from(text(value)); return chars.length > length ? chars.slice(0, length - 1).join("") + "…" : chars.join("");
  }
  function options(container, values, stateKey, colored) {
    $(container).replaceChildren();
    for (const [i, value] of values.entries()) {
      const label = el("label", null, "check-row"), input = document.createElement("input");
      input.type = "checkbox"; input.checked = true; input.id = container + "-" + i; input.value = value;
      input.addEventListener("change", () => {
        state[stateKey] = Array.from($(container).querySelectorAll("input:checked")).map(c => c.value); update();
      });
      label.append(input);
      if (colored) { const dot = el("span", null, "swatch"); dot.style.backgroundColor = OKFGraph.color(value); label.append(dot); }
      label.append(el("span", value || "(empty)")); $(container).append(label);
    }
    for (const action of ["all", "none"]) $(container + "-" + action).addEventListener("click", () => {
      state[stateKey] = action === "all" ? [...values] : []; syncControls(); update();
    });
  }
  function syncControls() {
    $("view").value = state.mode; $("search").value = state.query;
    $("focus").value = state.focus; $("depth").value = state.depth;
    for (const [container, key] of [["types", "types"], ["relationships", "relationships"]]) {
      const active = new Set(state[key]);
      for (const input of $(container).querySelectorAll("input")) input.checked = active.has(input.value);
    }
  }
  function reset() {
    Object.assign(state, initial, {query: "", types: [...types], relationships: [...relations], members: null});
    selected = initial.focus; selectedGroup = null; syncControls(); update();
  }
  function focusOn(path) {
    selected = path; selectedGroup = null;
    Object.assign(state, {mode: "focused", focus: path, depth: Math.max(1, state.depth), query: "", types: [...types], members: null});
    syncControls(); update();
  }
  function selectConcept(path) {
    selected = path; selectedGroup = null; syncListSelection(); renderDetails(); highlight();
  }
  function drill(group) {
    Object.assign(state, {mode: "full", focus: "", query: "", members: [...group.members]});
    selectedGroup = null; selected = ""; syncControls(); update();
  }
  function update() {
    projection = OKFGraph.project(data, state, danglingTypes);
    // Projection IDs are positional and can be reassigned when filters change.
    // Reconcile semantic selection before either the graph or details use it.
    if (selectedGroup && !currentGroup()) selectedGroup = null;
    $("focus-controls").hidden = state.mode !== "focused";
    $("expand").disabled = !state.focus || state.depth >= 20;
    $("view-title").textContent = modeNames[state.mode];
    const hints = {
      overview: "Start with the shape of the documentation. Select a group, then explore its concepts.",
      bundles: "Bundles group documents using the captured index hierarchy. Select a group to drill into it.",
      semantic: "Only profile-classified relationships. Classification does not establish validity or semantic satisfaction.",
      focused: "Neighbors in both directions; arrows retain the authored direction. Filters constrain traversal.",
      full: "All concepts selected by the filters. For a dense graph, choose an overview or focus on one concept."
    };
    $("view-hint").replaceChildren(el("span", hints[state.mode]));
    if (state.members) $("view-hint").append(el("span", " Showing a drilled-down group. "), button("Clear group", () => {state.members = null; update();}));
    $("type-count").textContent = state.types.length + "/" + types.length;
    $("relationship-count").textContent = state.relationships.length + "/" + relations.length;
    $("metrics").replaceChildren();
    for (const [key, label] of [["concepts", "visible concepts"], ["relationships", "authored relationships"], ["dangling", "dangling references"]]) {
      const m = el("div", null, "metric"); m.append(el("strong", String(projection.included[key])), el("span", label)); $("metrics").append(m);
    }
    const excluded = projection.excluded, original = projection.original;
    $("exclusions").textContent = `Captured ${original.concepts} concepts, ${original.relationships} authored relationships and ${original.dangling} dangling references. This view excludes ${excluded.concepts} concepts, ${excluded.relationships} relationships and ${excluded.dangling} dangling references. CLI-excluded records are not embedded and cannot be restored here.`;
    $("empty").hidden = projection.nodes.length > 0;
    $("empty-reason").textContent = state.mode === "focused" && !state.focus ? "Choose a focus concept in the sidebar or use a concept's Focus here button." : "No concepts match these filters. Change the search, type selection or focus, or reset the view.";
    renderList(); renderGraph(); renderDetails(); renderDangling(); fit();
  }
  function renderList() {
    $("concept-count").textContent = String(projection.nodes.length); $("concepts").replaceChildren();
    for (const n of projection.nodes) {
      const b = button("", () => selectConcept(n.file_path), "concept-button" + (selected === n.file_path ? " selected" : ""));
      b.dataset.path = n.file_path;
      b.setAttribute("aria-pressed", String(selected === n.file_path));
      b.append(el("strong", n.title || n.file_path), el("span", n.type + " · " + n.file_path));
      $("concepts").append(b);
    }
    if (!projection.nodes.length) $("concepts").append(el("p", "No concepts match the current view.", "hint"));
  }
  function syncListSelection() {
    // Selection changes no membership; keep buttons intact for keyboard focus.
    for (const b of $("concepts").querySelectorAll(".concept-button")) {
      const active = b.dataset.path === selected;
      b.classList.toggle("selected", active); b.setAttribute("aria-pressed", String(active));
    }
  }
  function currentGroup() {
    return selectedGroup && selectedGroup.mode === projection.mode
      ? projection.groups.find(g => g.key === selectedGroup.key) : null;
  }
  function positions() {
    const groups = projection.groups, map = new Map();
    if (state.mode === "overview" || state.mode === "bundles") {
      const columns = Math.max(1, Math.min(4, Math.ceil(Math.sqrt(groups.length))));
      groups.forEach((g, i) => {
        const row = Math.floor(i / columns), inRow = Math.min(columns, groups.length - row * columns);
        map.set(g.id, {x: ((i % columns) - (inRow - 1) / 2) * 285, y: row * 145, w: 222, h: 79});
      });
    } else if (state.mode === "focused") {
      const layers = new Map();
      for (const g of groups) {
        const distance = projection.distances.get(g.members[0]) || 0;
        if (!layers.has(distance)) layers.set(distance, []); layers.get(distance).push(g);
      }
      let y = 0;
      for (const distance of Array.from(layers.keys()).sort((a, b) => a - b)) {
        const layer = layers.get(distance), columns = Math.min(4, layer.length);
        layer.forEach((g, i) => map.set(g.id, {x: ((i % columns) - (columns - 1) / 2) * 255, y: y + Math.floor(i / columns) * 125, w: 216, h: 74}));
        y += Math.ceil(layer.length / columns) * 125 + 60;
      }
    } else {
      const columns = Math.max(1, Math.ceil(Math.sqrt(groups.length)));
      groups.forEach((g, i) => map.set(g.id, {x: (i % columns) * 260, y: Math.floor(i / columns) * 138, w: 216, h: 74}));
    }
    return map;
  }
  function clipped(p, toward) {
    const dx = toward.x - p.x, dy = toward.y - p.y;
    if (!dx && !dy) return {x: p.x + p.w / 2, y: p.y};
    const factor = Math.min((p.w / 2 + 5) / Math.max(Math.abs(dx), 0.001), (p.h / 2 + 5) / Math.max(Math.abs(dy), 0.001));
    return {x: p.x + dx * factor, y: p.y + dy * factor};
  }
  function renderGraph() {
    layout = positions(); $("edges").replaceChildren(); $("nodes").replaceChildren();
    // One visual curve per ordered pair reduces crossings. Its title lists
    // every relationship and authored multiplicity; details retain each record.
    const pairs = new Map();
    for (const c of projection.connections) {
      const key = JSON.stringify([c.source, c.target]);
      if (!pairs.has(key)) pairs.set(key, {source: c.source, target: c.target, count: 0, relations: []});
      const p = pairs.get(key); p.count += c.count; p.relations.push(c);
    }
    for (const pair of pairs.values()) {
      const a = layout.get(pair.source), b = layout.get(pair.target), same = pair.source === pair.target;
      const group = sv("g", {class: "graph-edge" + (pair.relations.every(r => r.type === "untyped") ? " untyped" : ""), "data-source": pair.source, "data-target": pair.target});
      let d, lx, ly;
      if (same) {
        d = `M ${a.x + a.w / 2 - 28} ${a.y - a.h / 2} C ${a.x + a.w / 2 + 80} ${a.y - a.h / 2 - 75}, ${a.x + a.w / 2 + 80} ${a.y + a.h / 2 + 50}, ${a.x + a.w / 2 + 4} ${a.y + 9}`;
        lx = a.x + a.w / 2 + 48; ly = a.y - a.h / 2 - 10;
      } else {
        const dx = b.x - a.x, dy = b.y - a.y, length = Math.max(1, Math.hypot(dx, dy));
        const bend = pairs.has(JSON.stringify([pair.target, pair.source])) ? 35 : 12;
        const control = {x: (a.x + b.x) / 2 - dy / length * bend, y: (a.y + b.y) / 2 + dx / length * bend};
        const from = clipped(a, control), to = clipped(b, control);
        d = `M ${from.x} ${from.y} Q ${control.x} ${control.y} ${to.x} ${to.y}`;
        lx = (from.x + 2 * control.x + to.x) / 4; ly = (from.y + 2 * control.y + to.y) / 4 - 5;
      }
      group.append(sv("title", {}, pair.relations.map(r => r.type + " × " + r.count).join("\n")), sv("path", {d, "marker-end": "url(#arrow)"}));
      if (state.mode === "overview" || state.mode === "bundles" || pair.count > 1) group.append(sv("text", {x: lx, y: ly, "text-anchor": "middle"}, String(pair.count)));
      $("edges").append(group);
    }
    for (const g of projection.groups) {
      const p = layout.get(g.id), aggregated = state.mode === "overview" || state.mode === "bundles";
      const group = sv("g", {class: "graph-node", transform: `translate(${p.x - p.w / 2},${p.y - p.h / 2})`, tabindex: "0", role: "button", "data-group": g.id, "data-key": g.key, "aria-label": text(g.label + (aggregated ? ", " + g.members.length + " concepts" : ", " + g.members[0]))});
      const activate = () => {
        if (aggregated) { selectedGroup = {mode: projection.mode, key: g.key}; selected = ""; syncListSelection(); renderDetails(); highlight(); }
        else selectConcept(g.members[0]);
      };
      group.addEventListener("click", activate);
      group.addEventListener("keydown", event => {if (event.key === "Enter" || event.key === " ") {event.preventDefault(); activate();}});
      group.append(sv("title", {}, g.label + "\n" + g.members.join("\n")), sv("rect", {width: p.w, height: p.h, rx: 9}), sv("rect", {class: "node-band", x: 0, y: 12, width: 5, height: p.h - 24, rx: 2, style: "fill:" + OKFGraph.color(g.type)}));
      group.append(sv("text", {x: 15, y: 26}, shorten(g.label, 29)));
      group.append(sv("text", {class: "node-subtitle", x: 15, y: 46}, aggregated ? g.members.length + (g.members.length === 1 ? " concept" : " concepts") : shorten(g.type + " · " + g.members[0], 32)));
      if (g.dangling) group.append(sv("text", {class: "node-warning", x: 15, y: 64}, "! " + g.dangling + " dangling reference" + (g.dangling === 1 ? "" : "s")));
      $("nodes").append(group);
    }
    $("display-counts").textContent = `${projection.groups.length} display ${state.mode === "overview" || state.mode === "bundles" ? "groups" : "nodes"} · ${pairs.size} connection curves · counts include repeated authored links`;
    highlight();
  }
  function highlight() {
    const active = new Set(), group = currentGroup();
    for (const g of projection.groups) if ((selected && g.members.includes(selected)) || g === group) active.add(g.id);
    for (const g of $("nodes").children) g.classList.toggle("selected", active.has(g.dataset.group));
    for (const e of $("edges").children) {
      const related = active.has(e.dataset.source) || active.has(e.dataset.target);
      e.classList.toggle("related", related); e.classList.toggle("muted", active.size > 0 && !related);
    }
  }
  function renderDetails() {
    const target = $("details"), restoreFocus = target.contains(document.activeElement);
    target.replaceChildren(); populateDetails(target);
    // Following a details link replaces its button. Continue at the new
    // inspection action, or at the concept list after drilling into a group.
    if (restoreFocus) (target.querySelector("button") || $("concepts").querySelector(".concept-button") || $("view")).focus();
  }
  function populateDetails(target) {
    const group = currentGroup();
    if (group) {
      target.append(el("h3", group.label, "detail-title"), el("p", `${group.members.length} concepts in this display group. This is an aggregate, not an additional OKF concept.`, "hint"));
      const actions = el("div", null, "detail-actions"); actions.append(button("Show these concepts", () => drill(group), "primary")); target.append(actions);
      const list = el("ul", null, "record-list");
      for (const path of group.members) {
        const n = nodeByPath.get(path), item = el("li", null, "record");
        item.append(button(n.title || path, () => selectConcept(path)), el("span", path, "provenance")); list.append(item);
      }
      target.append(list); return;
    }
    const n = nodeByPath.get(selected);
    if (!n) {target.append(el("p", "Choose a group or concept to see its documents, relationships and source locations.", "hint")); return;}
    target.append(el("h3", n.title || n.file_path, "detail-title"), el("p", n.file_path, "path"));
    const pills = el("div", null, "pills");
    for (const value of [n.type, "Bundle: " + (n.bundle || "(unbundled)"), ...n.tags]) pills.append(el("span", value, "pill")); target.append(pills);
    if (n.description) target.append(el("p", n.description, "description"));
    const actions = el("div", null, "detail-actions"); actions.append(button("Focus here", () => focusOn(n.file_path), "primary")); target.append(actions);
    if (!projection.nodes.some(v => v.file_path === n.file_path)) target.append(el("p", "This concept is outside the current display filters but is present in the exported data.", "hint"));
    const documentPath = n.file_path.split(payload.path_separator).join("/");
    const refs = (data.external_refs || []).filter(ref => ref.document === documentPath);
    if (refs.length) {
      target.append(el("h3", "Declared external references (" + refs.length + ")"));
      const targets = el("ul", null, "record-list");
      for (const ref of refs) {
        const item = el("li", null, "record");
        item.append(el("span", ref.relation, "direction"), el("span", ref.path, "path"));
        if (ref.symbol) item.append(el("code", ref.symbol));
        targets.append(item);
      }
      target.append(targets);
    }
    const records = data.edges.filter(e => e.source === n.file_path || e.target === n.file_path);
    target.append(el("h3", "Authored relationships (" + records.length + ")"), el("p", "All incident records in the exported data, including repeated links.", "hint"));
    const list = el("ul", null, "record-list");
    for (const e of records) {
      const outgoing = e.source === n.file_path, other = outgoing ? e.target : e.source;
      const item = el("li", null, "record");
      item.append(el("span", (outgoing ? "Outgoing → " : "Incoming ← ") + e.type, "direction"), button(other, () => selectConcept(other)), el("span", e.source + " · " + linkLocation(e), "provenance")); list.append(item);
    }
    if (!records.length) list.append(el("li", "No incident relationships in the exported data.", "hint")); target.append(list);
  }
  function linkLocation(link) {
    if (link.relationship_key) return "relationships." + link.relationship_key + " · file line " + link.file_line;
    return "heading: " + (link.heading || "(none)") + " · body line " + link.line;
  }
  function renderDangling() {
    $("dangling-count").textContent = String(projection.dangling.length); $("dangling").replaceChildren();
    if (!projection.dangling.length) $("dangling").append(el("p", "No dangling references in the current view.", "hint"));
    const list = el("div", null, "record-list");
    for (const r of projection.dangling) {
      const item = el("div", null, "diagnostic");
      item.append(button(r.source, () => selectConcept(r.source)), el("p", "→ " + r.target, "path"), el("span", linkLocation(r), "hint")); list.append(item);
    }
    $("dangling").append(list);
  }
  function applyCamera() {
    $("viewport").setAttribute("transform", `translate(${camera.x},${camera.y}) scale(${camera.scale})`);
    $("zoom-level").textContent = Math.round(camera.scale * 100) + "%";
  }
  function fit() {
    const width = svg.clientWidth || 800, height = svg.clientHeight || 500;
    svg.setAttribute("viewBox", `0 0 ${width} ${height}`);
    if (!layout.size) {camera = {x: width / 2, y: height / 2, scale: 1}; applyCamera(); return;}
    const p = Array.from(layout.values());
    const left = Math.min(...p.map(v => v.x - v.w / 2)) - 20, right = Math.max(...p.map(v => v.x + v.w / 2)) + 70;
    const top = Math.min(...p.map(v => v.y - v.h / 2)) - 50, bottom = Math.max(...p.map(v => v.y + v.h / 2)) + 40;
    const scale = Math.max(0.03, Math.min(1.2, (width - 50) / Math.max(1, right - left), (height - 100) / Math.max(1, bottom - top)));
    camera = {scale, x: width / 2 - (left + right) / 2 * scale, y: height / 2 + 5 - (top + bottom) / 2 * scale}; applyCamera();
  }
  function zoom(factor, x = svg.clientWidth / 2, y = svg.clientHeight / 2) {
    const next = Math.max(0.03, Math.min(8, camera.scale * factor));
    camera.x = x - (x - camera.x) * next / camera.scale; camera.y = y - (y - camera.y) * next / camera.scale; camera.scale = next; applyCamera();
  }
  svg.addEventListener("wheel", event => {event.preventDefault(); const box = svg.getBoundingClientRect(); zoom(Math.exp(-Math.max(-100, Math.min(100, event.deltaY)) * 0.003), event.clientX - box.left, event.clientY - box.top);}, {passive: false});
  svg.addEventListener("pointerdown", event => {
    if (event.button !== 0 || event.target.closest(".graph-node")) return;
    drag = {id: event.pointerId, x: event.clientX, y: event.clientY, originX: camera.x, originY: camera.y}; svg.setPointerCapture(event.pointerId); svg.classList.add("dragging");
  });
  svg.addEventListener("pointermove", event => {if (drag && drag.id === event.pointerId) {camera.x = drag.originX + event.clientX - drag.x; camera.y = drag.originY + event.clientY - drag.y; applyCamera();}});
  for (const name of ["pointerup", "pointercancel"]) svg.addEventListener(name, () => {drag = null; svg.classList.remove("dragging");});

  $("scope").textContent = "Scope: " + text(data.scope) + " · " + (data.profile_loaded ? "Profile loaded" : "No profile · relationships are untyped");
  if (!data.profile_loaded) $("view").querySelector('[value="semantic"]').disabled = true;
  options("types", types, "types", true); options("relationships", relations, "relationships", false);
  for (const n of data.nodes) { const o = el("option", (n.title || n.file_path) + " · " + n.file_path); o.value = n.file_path; $("focus").append(o); }
  for (const id of ["reset", "empty-reset"]) $(id).addEventListener("click", reset);
  $("view").addEventListener("change", () => {state.mode = $("view").value; selectedGroup = null; if (state.mode === "focused" && selected) state.focus = selected; syncControls(); update();});
  $("search").addEventListener("input", () => {state.query = $("search").value; update();});
  $("focus").addEventListener("change", () => {state.focus = $("focus").value; selected = state.focus; selectedGroup = null; update();});
  $("depth").addEventListener("change", () => {state.depth = Math.max(0, Math.min(20, Math.trunc(Number($("depth").value) || 0))); syncControls(); update();});
  $("expand").addEventListener("click", () => {state.depth = Math.min(20, state.depth + 1); syncControls(); update();});
  $("zoom-in").addEventListener("click", () => zoom(1.25)); $("zoom-out").addEventListener("click", () => zoom(0.8)); $("fit").addEventListener("click", fit);
  const capture = [["Profile", data.profile_loaded ? data.profile_path : "No profile loaded"], ["Input SHA-256", data.input_sha256], ["Embedded concepts", String(data.nodes.length)], ["CLI view", data.view ? data.view.mode : "full"], ["CLI type filters", data.view && data.view.types.length ? data.view.types.join(", ") : "All"], ["CLI relationship filters", data.view && data.view.relationships.length ? data.view.relationships.join(", ") : "All"], ["Reserved Markdown (not concepts)", data.reserved_files.join(", ") || "None"], ["Unindexed Markdown", data.unindexed_files.join(", ") || "None"], ["Excluded directories (not scanned)", (data.excluded_directories || []).join(", ") || "None"], ["Ignore file", data.ignore_file || "None"], ["Ignored files (not validated)", (data.ignored_files || []).join(", ") || "None"], ["Ignored directories (not scanned)", (data.ignored_directories || []).join(", ") || "None"]];
  for (const [label, value] of capture) {const p = el("p", null, "capture-row"); p.append(el("strong", label), el("span", value)); $("capture").append(p);}
  $("capture").append(el("p", "UI filters only change the view. All embedded metadata remains readable in this file; they are not a redaction or access control mechanism.", "hint"));
  syncControls(); update();
  new ResizeObserver(fit).observe(svg);
})();
