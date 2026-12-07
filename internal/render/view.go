package render

import (
	"cmp"
	"context"
	"fmt"
	"hash/fnv"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nrkno/plattform-okf-mcp/internal/graph"
)

// Views describe a display projection, never a second graph interpretation.
// The canonical selected records keep their paths, directions and provenance.
type viewMetadata struct {
	Mode          string           `json:"mode"`
	Types         []string         `json:"types"`
	Relationships []string         `json:"relationships"`
	Focus         string           `json:"focus"`
	Depth         int              `json:"depth"`
	Original      viewCounts       `json:"original"`
	Included      viewCounts       `json:"included"`
	Excluded      viewCounts       `json:"excluded"`
	Groups        []viewGroup      `json:"groups"`
	Connections   []viewConnection `json:"connections"`
}

type viewCounts struct {
	Concepts      int `json:"concepts"`
	Relationships int `json:"relationships"`
	Dangling      int `json:"dangling"`
}

type viewGroup struct {
	ID       string   `json:"id"`
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Type     string   `json:"type"`
	Members  []string `json:"members"`
	Dangling int      `json:"dangling"`
}

type viewConnection struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Type   string `json:"type"`
	Count  int    `json:"count"`
}

// ValidateOptions rejects invalid presentation options before corpus capture.
// Vocabulary membership is checked later against the captured graph/profile.
func ValidateOptions(opts Options) error {
	if err := ValidateFormat(opts.Format); err != nil {
		return err
	}
	switch opts.View {
	case "", "full", "semantic", "overview", "bundles", "focused":
	default:
		return fmt.Errorf("unsupported render view %q (want full, semantic, overview, bundles or focused)", opts.View)
	}
	if opts.Focus != "" && opts.View != "" && opts.View != "focused" {
		return fmt.Errorf("--render-focus requires --render-view focused or no explicit view")
	}
	if opts.View == "focused" && opts.Focus == "" {
		return fmt.Errorf("--render-view focused requires --render-focus with a concept path")
	}
	if opts.Depth < 0 || opts.Depth > 20 {
		return fmt.Errorf("--render-depth must be between 0 and 20")
	}
	if opts.Depth != 0 && opts.Focus == "" {
		return fmt.Errorf("--render-depth requires --render-focus")
	}
	if opts.Focus != "" {
		focus := filepath.ToSlash(filepath.Clean(opts.Focus))
		if !filepath.IsLocal(opts.Focus) || focus == "." || focus == ".." || strings.HasPrefix(focus, "../") {
			return fmt.Errorf("--render-focus must be a concept path relative to the working-directory root")
		}
	}
	for _, list := range []struct {
		name   string
		values []string
	}{{"--render-type", opts.Types}, {"--render-relationship", opts.Relationships}} {
		for _, value := range list.values {
			if value == "" {
				return fmt.Errorf("%s cannot contain an empty selector", list.name)
			}
		}
		if err := validStrings(list.values...); err != nil {
			return err
		}
	}
	return validStrings(opts.Focus)
}

func selectView(ctx context.Context, g *graph.Graph, d document, opts Options) (document, error) {
	mode := opts.View
	if mode == "" {
		switch {
		case opts.Focus != "":
			mode = "focused"
		case opts.Format == "html":
			mode = "overview"
		default:
			mode = "full"
		}
	}
	if mode == "full" && len(opts.Types) == 0 && len(opts.Relationships) == 0 && opts.Format != "html" {
		return d, nil // Preserve the complete schema-1 export byte for byte.
	}
	if mode == "semantic" && !opts.ProfileLoaded {
		return d, fmt.Errorf("--render-view semantic requires a loaded profile; use full or overview for untyped relationships")
	}
	types, relationships := stringSet(opts.Types), stringSet(opts.Relationships)
	if mode == "semantic" && relationships["untyped"] {
		return d, fmt.Errorf("--render-view semantic excludes untyped relationships; remove untyped from --render-relationship")
	}
	if err := validateVocabulary(ctx, g, d, opts); err != nil {
		return d, err
	}
	v := &viewMetadata{
		Mode: mode, Types: sortedUnique(opts.Types), Relationships: sortedUnique(opts.Relationships),
		Focus: opts.Focus, Depth: opts.Depth,
		Original: counts(d), Groups: []viewGroup{}, Connections: []viewConnection{},
	}
	if opts.Focus != "" {
		var err error
		v.Focus, err = resolveFocus(ctx, d.Nodes, opts.Focus)
		if err != nil {
			return d, err
		}
	}
	allowed := make(map[string]bool, len(d.Nodes))
	for _, n := range d.Nodes {
		if err := ctx.Err(); err != nil {
			return d, err
		}
		allowed[n.FilePath] = len(types) == 0 || types[n.Type]
	}
	allowRelation := func(kind string) bool {
		return (mode != "semantic" || kind != "untyped") && (len(relationships) == 0 || relationships[kind])
	}
	edges := make([]edge, 0, len(d.Edges))
	for _, e := range d.Edges {
		if err := ctx.Err(); err != nil {
			return d, err
		}
		if allowed[e.Source] && allowed[e.Target] && allowRelation(e.Type) {
			edges = append(edges, e)
		}
	}
	if mode == "focused" {
		if !allowed[v.Focus] {
			return d, fmt.Errorf("--render-focus concept %q is excluded by --render-type", v.Focus)
		}
		var err error
		allowed, err = neighborhood(ctx, edges, v.Focus, v.Depth)
		if err != nil {
			return d, err
		}
	}
	selected := d
	selected.SchemaVersion, selected.View = 2, v
	selected.Nodes, selected.Edges, selected.Dangling = []node{}, []edge{}, []dangling{}
	selectedDocuments := make(map[string]bool, len(allowed))
	for _, n := range d.Nodes {
		if err := ctx.Err(); err != nil {
			return d, err
		}
		if allowed[n.FilePath] {
			selected.Nodes = append(selected.Nodes, n)
			selectedDocuments[filepath.ToSlash(n.FilePath)] = true
		}
	}
	selected.ExternalRefs = nil
	for _, ref := range d.ExternalRefs {
		if err := ctx.Err(); err != nil {
			return d, err
		}
		if selectedDocuments[ref.Document] {
			selected.ExternalRefs = append(selected.ExternalRefs, ref)
		}
	}
	for _, e := range edges {
		if err := ctx.Err(); err != nil {
			return d, err
		}
		if allowed[e.Source] && allowed[e.Target] {
			selected.Edges = append(selected.Edges, e)
		}
	}
	for _, ref := range d.Dangling {
		if err := ctx.Err(); err != nil {
			return d, err
		}
		if allowed[ref.Source] && allowRelation(ref.Relation) {
			selected.Dangling = append(selected.Dangling, ref)
		}
	}
	v.Included = counts(selected)
	v.Excluded = viewCounts{
		v.Original.Concepts - v.Included.Concepts,
		v.Original.Relationships - v.Included.Relationships,
		v.Original.Dangling - v.Included.Dangling,
	}
	if err := projectView(ctx, selected, v); err != nil {
		return d, err
	}
	return selected, ctx.Err()
}

// Normalize for matching only. Captured graph paths use the host's native
// separators; converting the result to slash form would lose Windows identity.
// Fixture or caller paths may already use slashes, so preserve the unique
// captured key rather than treating any normalized spelling as a new identity.
func resolveFocus(ctx context.Context, nodes []node, requested string) (string, error) {
	want, found := filepath.Clean(requested), ""
	for _, n := range nodes {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if filepath.Clean(n.FilePath) != want {
			continue
		}
		if found != "" {
			return "", fmt.Errorf("--render-focus concept %q is ambiguous between captured paths %q and %q", requested, found, n.FilePath)
		}
		found = n.FilePath
	}
	if found == "" {
		return "", fmt.Errorf("--render-focus concept %q is not indexed in the selected corpus", requested)
	}
	return found, nil
}

func validateVocabulary(ctx context.Context, g *graph.Graph, d document, opts Options) error {
	types, relationships := map[string]bool{}, map[string]bool{"untyped": true}
	for _, n := range d.Nodes {
		if err := ctx.Err(); err != nil {
			return err
		}
		types[n.Type] = true
	}
	for _, e := range d.Edges {
		if err := ctx.Err(); err != nil {
			return err
		}
		relationships[e.Type] = true
	}
	if g.Profile != nil {
		for _, t := range g.Profile.ConceptTypes {
			types[t.Name] = true
		}
		for _, r := range g.Profile.Relationships {
			relationships[r.Name] = true
		}
	}
	for _, list := range []struct {
		flag   string
		values []string
		known  map[string]bool
	}{{"--render-type", opts.Types, types}, {"--render-relationship", opts.Relationships, relationships}} {
		for _, value := range list.values {
			if !list.known[value] {
				return fmt.Errorf("unknown %s selector %q; use an exact type/name present in the captured corpus or declared profile", list.flag, value)
			}
		}
	}
	return nil
}

// Traversal is undirected for neighborhood membership only. Exported edges keep
// their authored source/target, including incoming paths, duplicates and cycles.
func neighborhood(ctx context.Context, edges []edge, focus string, depth int) (map[string]bool, error) {
	adjacent := make(map[string][]string)
	for _, e := range edges {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		adjacent[e.Source] = append(adjacent[e.Source], e.Target)
		adjacent[e.Target] = append(adjacent[e.Target], e.Source)
	}
	seen, frontier := map[string]bool{focus: true}, []string{focus}
	for level := 0; level < depth && len(frontier) > 0; level++ {
		next := []string{}
		for _, source := range frontier {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			for _, target := range adjacent[source] {
				if !seen[target] {
					seen[target] = true
					next = append(next, target)
				}
			}
		}
		frontier = next
	}
	return seen, ctx.Err()
}

func projectView(ctx context.Context, d document, v *viewMetadata) error {
	groups := map[string]*viewGroup{}
	pathKey := make(map[string]string, len(d.Nodes))
	for _, n := range d.Nodes {
		if err := ctx.Err(); err != nil {
			return err
		}
		key, label, kind := n.FilePath, n.Title, n.Type
		if label == "" {
			label = n.FilePath
		}
		switch v.Mode {
		case "overview":
			key, label = n.Type, n.Type
		case "bundles":
			key, label, kind = n.Bundle, n.Bundle, n.Bundle
			if label == "" {
				label = "(unbundled)"
			}
		}
		if groups[key] == nil {
			groups[key] = &viewGroup{Key: key, Label: label, Type: kind, Members: []string{}}
		}
		groups[key].Members = append(groups[key].Members, n.FilePath)
		pathKey[n.FilePath] = key
	}
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, ref := range d.Dangling {
		if err := ctx.Err(); err != nil {
			return err
		}
		groups[pathKey[ref.Source]].Dangling++
	}
	for i, key := range keys {
		groups[key].ID = "g" + strconv.Itoa(i)
		v.Groups = append(v.Groups, *groups[key])
	}
	type connectionKey struct{ source, target, kind string }
	connections := make(map[connectionKey]int)
	for _, e := range d.Edges {
		if err := ctx.Err(); err != nil {
			return err
		}
		source, target := groups[pathKey[e.Source]].ID, groups[pathKey[e.Target]].ID
		connections[connectionKey{source, target, e.Type}]++
	}
	for key, count := range connections {
		v.Connections = append(v.Connections, viewConnection{key.source, key.target, key.kind, count})
	}
	slices.SortFunc(v.Connections, func(a, b viewConnection) int {
		return cmp.Or(strings.Compare(a.Source, b.Source), strings.Compare(a.Target, b.Target), strings.Compare(a.Type, b.Type))
	})
	return ctx.Err()
}

func counts(d document) viewCounts {
	return viewCounts{len(d.Nodes), len(d.Edges), len(d.Dangling)}
}

func stringSet(values []string) map[string]bool {
	set := make(map[string]bool, len(values))
	for _, value := range values {
		set[value] = true
	}
	return set
}

func sortedUnique(values []string) []string {
	result := append([]string{}, values...)
	slices.Sort(result)
	return slices.Compact(result)
}

// A fixed palette indexed by a stable hash keeps a type's color independent of
// other visible types. Type labels remain present: color is supplementary.
func typeColor(kind string) string {
	palette := [...]string{"#dbeafe", "#dcfce7", "#fef3c7", "#fce7f3", "#ede9fe", "#cffafe", "#ffedd5", "#e0e7ff"}
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(kind))
	return palette[hash.Sum32()%uint32(len(palette))]
}

func viewSummary(v *viewMetadata) string {
	return fmt.Sprintf("view=%s; included %d/%d concepts, %d/%d authored relationships, %d/%d dangling references; excluded %d concepts, %d relationships, %d dangling references",
		v.Mode, v.Included.Concepts, v.Original.Concepts, v.Included.Relationships, v.Original.Relationships,
		v.Included.Dangling, v.Original.Dangling, v.Excluded.Concepts, v.Excluded.Relationships, v.Excluded.Dangling)
}

func renderViewText(ctx context.Context, d document) ([]byte, error) {
	var out strings.Builder
	fmt.Fprintln(&out, "OKF document graph")
	fmt.Fprintf(&out, "Scope: %q\nProfile loaded: %t\nProfile path: %q\nInput SHA-256: %q\n", d.Scope, d.ProfileLoaded, d.ProfilePath, d.InputSHA256)
	fmt.Fprintln(&out, viewSummary(d.View))
	fmt.Fprintln(&out, "Export only; use --validate to check document conformance and graph rules.")
	fmt.Fprintln(&out, "Connections count authored occurrences; groups are presentation, not concepts.")
	labels := make(map[string]string, len(d.View.Groups))
	for _, group := range d.View.Groups {
		labels[group.ID] = group.Label
	}
	for _, group := range d.View.Groups {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		fmt.Fprintf(&out, "\n%s %q [type=%q, concepts=%d, dangling=%d]\n", group.ID, group.Label, group.Type, len(group.Members), group.Dangling)
		for _, path := range group.Members {
			fmt.Fprintf(&out, "  member %q\n", path)
		}
		for _, connection := range d.View.Connections {
			if connection.Source == group.ID {
				fmt.Fprintf(&out, "  -- %q x%d --> %s %q\n", connection.Type, connection.Count, connection.Target, labels[connection.Target])
			}
		}
	}
	if err := writeViewDiagnostics(ctx, &out, d, ""); err != nil {
		return nil, err
	}
	return []byte(out.String()), nil
}

func renderViewDiagram(ctx context.Context, d document, mermaid bool) ([]byte, error) {
	var out strings.Builder
	comment, quote := "  // ", dotQuote
	if mermaid {
		fmt.Fprintln(&out, "flowchart TD")
		comment, quote = "  %% ", mermaidQuote
	} else {
		fmt.Fprintln(&out, "digraph okf {\n  rankdir=TB;")
	}
	fmt.Fprintf(&out, "%sExport only; use --validate to check document conformance and graph rules.\n", comment)
	fmt.Fprintf(&out, "%sscope=%s profile_loaded=%t profile_path=%s input_sha256=%s\n", comment, commentQuote(d.Scope), d.ProfileLoaded, commentQuote(d.ProfilePath), commentQuote(d.InputSHA256))
	fmt.Fprintf(&out, "%s%s\n", comment, viewSummary(d.View))
	fmt.Fprintf(&out, "%sConnections count authored occurrences; groups are presentation, not concepts.\n", comment)
	for _, group := range d.View.Groups {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		label := group.Type + " | " + group.Label
		if d.View.Mode == "overview" || d.View.Mode == "bundles" {
			label = fmt.Sprintf("%s | %d concepts", group.Label, len(group.Members))
		}
		stroke, width := "#475569", 1
		if group.Dangling > 0 {
			label += fmt.Sprintf(" | %d dangling", group.Dangling)
			stroke, width = "#b91c1c", 3
		}
		if mermaid {
			fmt.Fprintf(&out, "  %s[%s]\n", group.ID, quote(label))
			fmt.Fprintf(&out, "  style %s fill:%s,stroke:%s,stroke-width:%dpx,color:#0f172a\n", group.ID, typeColor(group.Type), stroke, width)
		} else {
			fmt.Fprintf(&out, "  %s [label=%s,style=filled,fillcolor=%s,color=%s,penwidth=%d];\n", group.ID, quote(label), quote(typeColor(group.Type)), quote(stroke), width)
		}
		for _, member := range group.Members {
			fmt.Fprintf(&out, "%s%s member=%s\n", comment, group.ID, commentQuote(member))
		}
	}
	for _, connection := range d.View.Connections {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		label := connection.Type
		if connection.Count > 1 {
			label += " x" + strconv.Itoa(connection.Count)
		}
		if mermaid {
			arrow := "-->"
			if connection.Type == "untyped" {
				arrow = "-.->"
			}
			fmt.Fprintf(&out, "  %s %s|%s| %s\n", connection.Source, arrow, quote(label), connection.Target)
		} else {
			style := "solid"
			if connection.Type == "untyped" {
				style = "dashed"
			}
			fmt.Fprintf(&out, "  %s -> %s [label=%s,style=%s];\n", connection.Source, connection.Target, quote(label), style)
		}
	}
	if err := writeViewDiagnostics(ctx, &out, d, comment); err != nil {
		return nil, err
	}
	if !mermaid {
		fmt.Fprintln(&out, "}")
	}
	return []byte(out.String()), nil
}

func writeViewDiagnostics(ctx context.Context, out *strings.Builder, d document, prefix string) error {
	if d.IgnoreFile != "" {
		fmt.Fprintf(out, "%signore_file=%s\n", prefix, commentQuote(d.IgnoreFile))
	}
	for _, ref := range d.Dangling {
		if err := ctx.Err(); err != nil {
			return err
		}
		fmt.Fprintf(out, "%sdangling source=%s target=%s heading=%s body_line=%d\n", prefix, commentQuote(ref.Source), commentQuote(ref.Target), commentQuote(ref.Heading), ref.Line)
	}
	for _, group := range []struct {
		name  string
		paths []string
	}{{"unindexed", d.UnindexedFiles}, {"reserved", d.ReservedFiles}, {"excluded_directory", d.ExcludedDirs}, {"ignored_file", d.IgnoredFiles}, {"ignored_directory", d.IgnoredDirs}} {
		for _, path := range group.paths {
			if err := ctx.Err(); err != nil {
				return err
			}
			fmt.Fprintf(out, "%s%s=%s\n", prefix, group.name, commentQuote(path))
		}
	}
	return nil
}
