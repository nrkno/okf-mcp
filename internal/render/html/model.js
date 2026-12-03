/* Pure display projection. No graph facts or validation results are invented. */
const OKFGraph = (() => {
  "use strict";
  function compareText(a, b) {
    const left = Array.from(a), right = Array.from(b);
    for (let i = 0; i < Math.min(left.length, right.length); i++) {
      const diff = left[i].codePointAt(0) - right[i].codePointAt(0);
      if (diff) return diff;
    }
    return left.length - right.length;
  }
  function visible(value) {
    return String(value).replace(/[\p{Cc}\p{Cf}\p{Zl}\p{Zp}]/gu, ch => {
      if (ch === "\n") return "\\n";
      if (ch === "\r") return "\\r";
      if (ch === "\t") return "\\t";
      const n = ch.codePointAt(0);
      return n <= 0xffff ? "\\u" + n.toString(16).padStart(4, "0") : "\\U" + n.toString(16).padStart(8, "0");
    });
  }
  function color(kind) {
    const palette = ["#dbeafe", "#dcfce7", "#fef3c7", "#fce7f3", "#ede9fe", "#cffafe", "#ffedd5", "#e0e7ff"];
    let hash = 2166136261;
    for (const b of new TextEncoder().encode(kind)) hash = Math.imul(hash ^ b, 16777619) >>> 0;
    return palette[hash % palette.length];
  }
  const count = graph => ({concepts: graph.nodes.length, relationships: graph.edges.length, dangling: graph.dangling.length});
  function project(graph, state, danglingTypes = []) {
    const mode = state.mode || "overview";
    const types = state.types == null ? null : new Set(state.types);
    const relationships = state.relationships == null ? null : new Set(state.relationships);
    const members = state.members == null ? null : new Set(state.members);
    const query = (state.query || "").toLowerCase();
    const allowRelation = type => (mode !== "semantic" || type !== "untyped") && (!relationships || relationships.has(type));
    let nodes = graph.nodes.filter(n => (!types || types.has(n.type)) && (!members || members.has(n.file_path)) && (!query ||
      [n.file_path, n.title, n.description, n.type, n.bundle, ...n.tags].some(value => value.toLowerCase().includes(query))));
    let allowed = new Set(nodes.map(n => n.file_path));
    let edges = graph.edges.filter(e => allowed.has(e.source) && allowed.has(e.target) && allowRelation(e.type));
    const distances = new Map();
    if (mode === "focused") {
      const adjacent = new Map();
      for (const e of edges) {
        if (!adjacent.has(e.source)) adjacent.set(e.source, []);
        if (!adjacent.has(e.target)) adjacent.set(e.target, []);
        adjacent.get(e.source).push(e.target);
        adjacent.get(e.target).push(e.source);
      }
      let frontier = [];
      if (allowed.has(state.focus)) {
        distances.set(state.focus, 0);
        frontier = [state.focus];
      }
      const depth = Math.max(0, Math.min(20, Math.trunc(Number(state.depth) || 0)));
      for (let level = 1; level <= depth && frontier.length; level++) {
        const next = [];
        for (const path of frontier) for (const neighbor of adjacent.get(path) || []) {
          if (!distances.has(neighbor)) { distances.set(neighbor, level); next.push(neighbor); }
        }
        frontier = next;
      }
      allowed = new Set(distances.keys());
      nodes = nodes.filter(n => allowed.has(n.file_path));
      edges = edges.filter(e => allowed.has(e.source) && allowed.has(e.target));
    }
    const dangling = graph.dangling.filter((r, i) => allowed.has(r.source) && allowRelation(danglingTypes[i] || "untyped"));
    const grouped = new Map(), membership = new Map();
    for (const n of nodes) {
      let key = n.file_path, label = n.title || n.file_path, type = n.type;
      if (mode === "overview") { key = n.type; label = n.type; }
      if (mode === "bundles") { key = n.bundle; label = n.bundle || "(unbundled)"; type = n.bundle; }
      if (!grouped.has(key)) grouped.set(key, {id: "", key, label, type, members: [], dangling: 0});
      grouped.get(key).members.push(n.file_path);
      membership.set(n.file_path, key);
    }
    for (const r of dangling) grouped.get(membership.get(r.source)).dangling++;
    const groups = Array.from(grouped.values()).sort((a, b) => compareText(a.key, b.key));
    groups.forEach((g, i) => { g.id = "g" + i; g.members.sort(compareText); });
    const totals = new Map();
    for (const e of edges) {
      const source = grouped.get(membership.get(e.source)).id, target = grouped.get(membership.get(e.target)).id;
      const key = JSON.stringify([source, target, e.type]);
      if (!totals.has(key)) totals.set(key, {source, target, type: e.type, count: 0});
      totals.get(key).count++;
    }
    const connections = Array.from(totals.values()).sort((a, b) => compareText(a.source, b.source) || compareText(a.target, b.target) || compareText(a.type, b.type));
    const original = graph.view ? graph.view.original : count(graph);
    const included = count({nodes, edges, dangling});
    const excluded = {concepts: original.concepts - included.concepts, relationships: original.relationships - included.relationships, dangling: original.dangling - included.dangling};
    return {mode, nodes, edges, dangling, groups, connections, original, included, excluded, distances};
  }
  return Object.freeze({project, compareText, visible, color});
})();

// Node's built-in test runner can exercise exactly the browser's pure model.
if (typeof module !== "undefined" && module.exports) module.exports = OKFGraph;
