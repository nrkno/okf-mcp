package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/nrkno/plattform-okf-mcp/internal/checker"
	"github.com/nrkno/plattform-okf-mcp/internal/graph"
	"github.com/nrkno/plattform-okf-mcp/internal/index"
	"github.com/nrkno/plattform-okf-mcp/internal/logparser"
	"github.com/nrkno/plattform-okf-mcp/internal/matcher"
	"github.com/nrkno/plattform-okf-mcp/internal/parser"
	"github.com/nrkno/plattform-okf-mcp/internal/profile"
	"github.com/nrkno/plattform-okf-mcp/internal/scanner"
	"github.com/nrkno/plattform-okf-mcp/internal/validator"
)

// idx is the shared index. Wave 5 tests reassign and restore this variable
// directly to achieve test isolation.
// Tests using newFixtureServer must NOT call t.Parallel() — the global mutation is sequential-only.
var idx *index.Index

// Tool definitions — package-level so main_test.go uses the exact same schema.
// NEVER reconstruct mcp.NewTool inline inside main() — always use these vars.
var (
	listTagsTool = mcp.NewTool("list_tags",
		mcp.WithDescription("List all tags across all indexed documents"),
	)
	listDocsTool = mcp.NewTool("list_docs",
		mcp.WithDescription("List all indexed documents with their metadata (no content)"),
	)
	getDocTool = mcp.NewTool("get_doc",
		mcp.WithDescription("Retrieve a document by topic and optional tag filter"),
		mcp.WithString("topic",
			mcp.Required(),
			mcp.Description("Topic or title to search for"),
		),
		mcp.WithArray("tags",
			mcp.Description("Optional tag filter"),
		),
		mcp.WithString("match",
			mcp.Description(`Tag filter mode: "and" (all tags must match, default) or "or" (any tag matches)`),
		),
	)
)

// validateDocTool validates document conformance.
var validateDocTool = mcp.NewTool("validate_doc",
	mcp.WithDescription("Validate document conformance and report errors, warnings, and notifications"),
	mcp.WithString("file_path",
		mcp.Description("Optional: relative path of a single file to validate. If omitted, validates entire bundle."),
	),
	mcp.WithArray("known_types",
		mcp.Description("Optional: list of known type values for W3 warnings"),
	),
)

// getIndexTool returns the bundle tree structure.
var getIndexTool = mcp.NewTool("get_index",
	mcp.WithDescription("Return the bundle tree showing all documents and their directory structure"),
	mcp.WithString("path",
		mcp.Description("Optional: relative path to a subtree root. If omitted, returns full tree."),
	),
)

// getLogTool returns structured log entries from the documentation change log.
var getLogTool = mcp.NewTool("get_log",
	mcp.WithDescription("Return structured log entries from the documentation change log"),
	mcp.WithString("since",
		mcp.Description("Optional: only return entries on or after this date (YYYY-MM-DD)"),
	),
	mcp.WithString("action",
		mcp.Description("Optional: filter by action type (e.g. 'Creation', 'Update')"),
	),
	mcp.WithNumber("limit",
		mcp.Description("Optional: maximum number of entries to return (default: all)"),
	),
)

// graphConceptTool returns metadata and edge counts for a single concept.
var graphConceptTool = mcp.NewTool("graph_concept",
	mcp.WithDescription("Return metadata and edge counts for a single concept"),
	mcp.WithString("file_path",
		mcp.Required(),
		mcp.Description("Relative path of the concept document"),
	),
)

// graphRelationshipsTool returns outgoing and incoming relationships for a concept.
var graphRelationshipsTool = mcp.NewTool("graph_relationships",
	mcp.WithDescription("Return direct one-hop incoming/outgoing edges for a known concept. Use graph_trace for transitive traversal."),
	mcp.WithString("file_path",
		mcp.Required(),
		mcp.Description("Relative path of the concept document"),
	),
	mcp.WithString("direction",
		mcp.Description(`Relationship direction: "outgoing", "incoming", or "both" (default)`),
	),
	mcp.WithString("type",
		mcp.Description("Filter by relationship type"),
	),
)

// graphTraceTool traces upstream or downstream relationships from a concept.
var graphTraceTool = mcp.NewTool("graph_trace",
	mcp.WithDescription("Follow relationships transitively upstream/downstream from a known concept."),
	mcp.WithString("file_path",
		mcp.Required(),
		mcp.Description("Relative path of the starting concept"),
	),
	mcp.WithString("direction",
		mcp.Required(),
		mcp.Description(`Traversal direction: "upstream" or "downstream"`),
	),
	mcp.WithString("type",
		mcp.Description("Filter by relationship type"),
	),
	mcp.WithNumber("max_depth",
		mcp.Description("Maximum traversal depth, clamped to 1-20 (default 5)"),
	),
)

// graphSearchTool searches for concepts by text query.
var graphSearchTool = mcp.NewTool("graph_search",
	mcp.WithDescription("Find graph concepts by topic/type/tags. Use this when you don't yet know the file path."),
	mcp.WithString("query",
		mcp.Description("Search query"),
	),
	mcp.WithString("type",
		mcp.Description("Exact-match concept type filter"),
	),
	mcp.WithArray("tags",
		mcp.Description("Tag filter (OR semantics)"),
	),
	mcp.WithNumber("limit",
		mcp.Description("Maximum results, clamped to 1-100 (default 20)"),
	),
)

// graphIntegrityTool checks the structural integrity of the graph.
var graphIntegrityTool = mcp.NewTool("graph_integrity",
	mcp.WithDescription("Audit graph structure for dangling links, orphans, profile violations and superseded dependencies."),
	mcp.WithArray("checks",
		mcp.Description(`Optional subset of checks: "dangling", "orphans", "profile_violations", "superseded_deps". Defaults to all.`),
	),
)

// graphCoverageTool reports how many source-type concepts are covered by
// target-type concepts through a relationship.
var graphCoverageTool = mcp.NewTool("graph_coverage",
	mcp.WithDescription("Test whether concepts of one type have a relationship path to another type."),
	mcp.WithString("source_type",
		mcp.Required(),
		mcp.Description("Concept type of source nodes"),
	),
	mcp.WithString("target_type",
		mcp.Required(),
		mcp.Description("Concept type of target nodes"),
	),
	mcp.WithString("relationship",
		mcp.Description("Relationship type to follow (default: any)"),
	),
)

// graphContextTool returns a bounded neighborhood around a concept.
var graphContextTool = mcp.NewTool("graph_context",
	mcp.WithDescription("Return a bounded neighborhood intended for reasoning context when loading the entire graph would be excessive."),
	mcp.WithString("file_path",
		mcp.Required(),
		mcp.Description("Relative path of the center concept"),
	),
	mcp.WithNumber("depth",
		mcp.Description("Neighborhood depth: 1 or 2 (default 1)"),
	),
	mcp.WithNumber("max_results",
		mcp.Description("Maximum neighbors to return, clamped to 1-1000 (default 100)"),
	),
)

// listTagsHandler rebuilds the index and returns all tags as a JSON array.
func listTagsHandler(_ context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := idx.Rebuild(); err != nil {
		fmt.Fprintf(os.Stderr, "okf-mcp: ERROR: rebuild failed: %v\n", err)
		return mcp.NewToolResultError(err.Error()), nil
	}
	out, err := json.Marshal(idx.Tags())
	if err != nil {
		return mcp.NewToolResultError("failed to marshal tags: " + err.Error()), nil
	}
	return mcp.NewToolResultText(string(out)), nil
}

// listDocsHandler rebuilds the index and returns all document metadata as a JSON array.
func listDocsHandler(_ context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := idx.Rebuild(); err != nil {
		fmt.Fprintf(os.Stderr, "okf-mcp: ERROR: rebuild failed: %v\n", err)
		return mcp.NewToolResultError(err.Error()), nil
	}
	docs := idx.Docs()
	entries := make([]map[string]any, len(docs))
	for i, doc := range docs {
		entries[i] = map[string]any{
			"title":       doc.Title,
			"description": doc.Description,
			"tags":        doc.Tags,
			"file_path":   doc.FilePath,
			"bundle":      doc.Bundle,
		}
	}
	out, err := json.Marshal(entries)
	if err != nil {
		return mcp.NewToolResultError("failed to marshal docs: " + err.Error()), nil
	}
	return mcp.NewToolResultText(string(out)), nil
}

// getDocHandler finds the best-matching document by topic and optional tag filter,
// then returns its full content and metadata as JSON.
func getDocHandler(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()

	// Extract and validate topic.
	topic, _ := args["topic"].(string)
	if topic == "" {
		return mcp.NewToolResultError("topic is required"), nil
	}

	// Extract and default match mode.
	matchMode, _ := args["match"].(string)
	if matchMode == "" {
		matchMode = "and"
	}

	// Validate match mode before hitting the index.
	if matchMode != "and" && matchMode != "or" {
		return mcp.NewToolResultError(
			fmt.Sprintf("invalid match value %q: must be \"and\" or \"or\"", matchMode),
		), nil
	}

	// Extract optional tag filter; reject scalar values explicitly.
	var filterTags []string
	if rawTags, exists := args["tags"]; exists && rawTags != nil {
		switch v := rawTags.(type) {
		case []interface{}:
			for _, t := range v {
				if s, ok := t.(string); ok {
					filterTags = append(filterTags, s)
				}
			}
		default:
			return mcp.NewToolResultError(`"tags" must be an array of strings, not a scalar value`), nil
		}
	}

	if err := idx.Rebuild(); err != nil {
		fmt.Fprintf(os.Stderr, "okf-mcp: ERROR: rebuild failed: %v\n", err)
		return mcp.NewToolResultError(err.Error()), nil
	}

	doc, found := matcher.FindBest(topic, filterTags, matchMode, idx.Docs())
	if !found {
		if len(idx.Docs()) == 0 {
			return mcp.NewToolResultError(
				"index is empty: no markdown documents found in cwd",
			), nil
		}
		return mcp.NewToolResultError(
			fmt.Sprintf("no document matched topic %q with tags %v", topic, filterTags),
		), nil
	}

	// I-2: live read from disk. filepath.Join(idx.Dir(), doc.FilePath) resolves
	// correctly regardless of the process cwd at call time.
	absPath := filepath.Join(idx.Dir(), doc.FilePath)
	content, err := os.ReadFile(absPath)
	if err != nil {
		return mcp.NewToolResultError(
			"document found but file no longer exists: " + doc.FilePath,
		), nil
	}

	// Strip frontmatter: content already has title/description/tags as structured
	// fields — transmitting raw YAML in the body too is purely redundant.
	// doc.BodyOffset is the byte offset of the first character after "---\n".
	body := content
	if doc.BodyOffset <= len(content) {
		body = content[doc.BodyOffset:]
	}

	// I-1: file_path in the response is the relative path, not the joined absolute path.
	payload := map[string]any{
		"content":     string(body),
		"file_path":   doc.FilePath,
		"tags":        doc.Tags,
		"title":       doc.Title,
		"description": doc.Description,
		"bundle":      doc.Bundle,
	}
	out, err := json.Marshal(payload)
	if err != nil {
		return mcp.NewToolResultError("failed to marshal doc response: " + err.Error()), nil
	}
	return mcp.NewToolResultText(string(out)), nil
}

// severityLabel maps a validator severity to a human-readable string.
func severityLabel(s validator.Severity) string {
	switch s {
	case validator.SeverityError:
		return "error"
	case validator.SeverityWarning:
		return "warning"
	case validator.SeverityNotification:
		return "notification"
	default:
		return "unknown"
	}
}

// validateDocHandler validates a single file or the entire bundle.
func validateDocHandler(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	filePath, _ := args["file_path"].(string)

	if err := idx.Rebuild(); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	var result validator.Result
	if filePath == "" {
		result = validator.ValidateBundle(idx)
	} else {
		absPath := filepath.Join(idx.Dir(), filePath)
		knownTypes := defaultKnownTypes()
		if rawKT, ok := args["known_types"]; ok && rawKT != nil {
			if arr, ok := rawKT.([]interface{}); ok {
				knownTypes = make([]string, 0, len(arr))
				for _, v := range arr {
					if s, ok := v.(string); ok {
						knownTypes = append(knownTypes, s)
					}
				}
			}
		}
		if reservedBasename(filepath.Base(filePath)) {
			fs, err := validator.ValidateReserved(absPath, filePath)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			result = validator.Result{Findings: fs, Summary: buildSummary(fs, 1)}
		} else {
			fs, err := validator.ValidateDoc(absPath, knownTypes)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			result = validator.Result{Findings: fs, Summary: buildSummary(fs, 1)}
		}
	}

	type findingJSON struct {
		Code     string `json:"code"`
		Severity string `json:"severity"`
		File     string `json:"file"`
		Line     int    `json:"line,omitempty"`
		Message  string `json:"message"`
	}
	type validateResponse struct {
		Summary  validator.Summary `json:"summary"`
		Findings []findingJSON     `json:"findings"`
	}

	findings := make([]findingJSON, len(result.Findings))
	for i, f := range result.Findings {
		findings[i] = findingJSON{
			Code:     f.Code,
			Severity: severityLabel(f.Severity),
			File:     f.File,
			Line:     f.Line,
			Message:  f.Message,
		}
	}
	out, err := json.Marshal(validateResponse{Summary: result.Summary, Findings: findings})
	if err != nil {
		return mcp.NewToolResultError("failed to marshal validation result: " + err.Error()), nil
	}
	return mcp.NewToolResultText(string(out)), nil
}

// buildSummary computes a Summary from a finding slice.
func buildSummary(findings []validator.Finding, files int) validator.Summary {
	s := validator.Summary{Files: files}
	for _, f := range findings {
		switch f.Severity {
		case validator.SeverityError:
			s.Errors++
		case validator.SeverityWarning:
			s.Warnings++
		case validator.SeverityNotification:
			s.Notifications++
		}
	}
	return s
}

// reservedBasename reports whether the basename marks a reserved file.
func reservedBasename(name string) bool {
	return name == "index.md" || name == "log.md"
}

// defaultKnownTypes returns the standard OKF type vocabulary.
func defaultKnownTypes() []string {
	return []string{"Architecture", "Playbook", "Configuration", "API Reference", "Metrics Reference", "Log"}
}

// getIndexHandler returns the bundle tree or a subtree.
func getIndexHandler(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	subPath, _ := args["path"].(string)

	if err := idx.Rebuild(); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	tree := idx.Tree()
	if subPath != "" {
		sub := findSubtree(&tree, subPath)
		if sub == nil {
			return mcp.NewToolResultError(
				fmt.Sprintf("path %q not found in bundle tree", subPath),
			), nil
		}
		tree = *sub
	}

	out, err := json.Marshal(tree)
	if err != nil {
		return mcp.NewToolResultError("failed to marshal tree: " + err.Error()), nil
	}
	return mcp.NewToolResultText(string(out)), nil
}

// findSubtree walks the tree to find the node whose Name matches the given
// relative path. Returns nil if no match is found.
func findSubtree(root *index.TreeNode, path string) *index.TreeNode {
	if path == "" || path == "." {
		return root
	}
	segments := strings.Split(path, string(filepath.Separator))
	current := root
	for _, seg := range segments {
		if current == nil || current.Type != "directory" {
			return nil
		}
		found := false
		for i := range current.Children {
			if current.Children[i].Name == seg {
				current = &current.Children[i]
				found = true
				break
			}
		}
		if !found {
			return nil
		}
	}
	return current
}

// getLogHandler returns parsed log.md entries from ALL log.md files in the
// index, merged in reverse-chronological order. Each entry is tagged with the
// relative path of its source log.md. Filters (since, action, limit) apply to
// the merged list. See design §4 and invariant I-12.
func getLogHandler(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	since, _ := args["since"].(string)
	action, _ := args["action"].(string)
	var limit int
	if v, ok := args["limit"]; ok {
		if n, ok := v.(float64); ok {
			limit = int(n)
		}
	}

	if err := idx.Rebuild(); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	// Collect all log.md files from reserved list (one per bundle).
	var logFiles []string
	for _, r := range idx.Reserved() {
		if filepath.Base(r.FilePath) == "log.md" {
			logFiles = append(logFiles, r.FilePath)
		}
	}
	if len(logFiles) == 0 {
		return marshalLogResult(nil, "no log.md found")
	}

	// I-2: live read each log.md from disk. Strip frontmatter, parse, and
	// tag every entry with its source log.md's relative path.
	var entries []logEntryJSON
	note := ""
	for _, rel := range logFiles {
		absPath := filepath.Join(idx.Dir(), rel)
		data, err := os.ReadFile(absPath)
		if err != nil {
			return marshalLogResult(nil, fmt.Sprintf("failed to read %s: %v", rel, err))
		}
		content := string(data)
		fmInfo := parser.DetectFrontmatter(content)
		body := content
		if fmInfo.HasFrontmatter {
			body = content[fmInfo.BodyOffset:]
		}
		parsed := logparser.Parse(body)
		if parsed == nil && len(strings.TrimSpace(body)) > 0 {
			note = "log.md has malformed entries"
		}
		for _, e := range parsed {
			entries = append(entries, logEntryJSON{
				Date:   e.Date,
				Action: e.Action,
				Target: e.Target,
				Detail: e.Detail,
				Source: rel,
			})
		}
	}

	// Multi-key sort: date desc (newest first), source asc as tiebreak.
	// SliceStable preserves document order for entries sharing both keys.
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].Date != entries[j].Date {
			return entries[i].Date > entries[j].Date
		}
		return entries[i].Source < entries[j].Source
	})

	// Apply filters.
	if since != "" {
		filtered := entries[:0]
		for _, e := range entries {
			if e.Date >= since {
				filtered = append(filtered, e)
			}
		}
		entries = filtered
	}
	if action != "" {
		filtered := entries[:0]
		for _, e := range entries {
			if e.Action == action {
				filtered = append(filtered, e)
			}
		}
		entries = filtered
	}
	if limit > 0 && len(entries) > limit {
		entries = entries[:limit]
	}

	if entries == nil {
		entries = []logEntryJSON{}
	}

	return marshalLogResult(entries, note)
}

// logEntryJSON is one entry in the get_log response. Source is the relative
// path of the log.md file the entry came from (multi-bundle aggregation).
type logEntryJSON struct {
	Date   string `json:"date"`
	Action string `json:"action"`
	Target string `json:"target"`
	Detail string `json:"detail,omitempty"`
	Source string `json:"source"`
}

// logResult is the JSON response for get_log. Top-level Source is removed —
// the per-entry Source field is the source of truth in multi-bundle repos.
type logResult struct {
	Entries []logEntryJSON `json:"entries"`
	Note    string         `json:"note,omitempty"`
}

// marshalLogResult builds the get_log JSON response.
func marshalLogResult(entries []logEntryJSON, note string) (*mcp.CallToolResult, error) {
	if entries == nil {
		entries = []logEntryJSON{}
	}
	resp := logResult{Entries: entries, Note: note}
	out, err := json.Marshal(resp)
	if err != nil {
		return mcp.NewToolResultError("failed to marshal log result: " + err.Error()), nil
	}
	return mcp.NewToolResultText(string(out)), nil
}

// graphConceptHandler returns metadata and edge counts for a single concept.
func graphConceptHandler(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	filePath, _ := args["file_path"].(string)
	if filePath == "" {
		return mcp.NewToolResultError("file_path is required"), nil
	}

	if err := idx.Rebuild(); err != nil {
		fmt.Fprintf(os.Stderr, "okf-mcp: ERROR: rebuild failed: %v\n", err)
		return mcp.NewToolResultError(err.Error()), nil
	}

	g := idx.Graph()
	node, ok := g.Concept(filePath)
	if !ok {
		return mcp.NewToolResultError(fmt.Sprintf("concept not found: %q", filePath)), nil
	}

	outgoing := g.Outgoing(filePath, "")
	incoming := g.Incoming(filePath, "")
	payload := map[string]any{
		"file_path":      node.FilePath,
		"type":           node.Type,
		"title":          node.Title,
		"description":    node.Description,
		"tags":           node.Tags,
		"bundle":         node.Bundle,
		"outgoing_count": len(outgoing),
		"incoming_count": len(incoming),
		"outgoing_types": uniqueEdgeTypes(outgoing),
		"incoming_types": uniqueEdgeTypes(incoming),
	}
	out, err := json.Marshal(payload)
	if err != nil {
		return mcp.NewToolResultError("failed to marshal concept: " + err.Error()), nil
	}
	return mcp.NewToolResultText(string(out)), nil
}

// graphRelationshipsHandler returns outgoing and incoming relationships for a concept.
func graphRelationshipsHandler(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	filePath, _ := args["file_path"].(string)
	if filePath == "" {
		return mcp.NewToolResultError("file_path is required"), nil
	}

	direction, _ := args["direction"].(string)
	if direction == "" {
		direction = "both"
	}
	if direction != "outgoing" && direction != "incoming" && direction != "both" {
		return mcp.NewToolResultError(
			fmt.Sprintf("invalid direction %q: must be \"outgoing\", \"incoming\", or \"both\"", direction),
		), nil
	}

	relType, _ := args["type"].(string)

	if err := idx.Rebuild(); err != nil {
		fmt.Fprintf(os.Stderr, "okf-mcp: ERROR: rebuild failed: %v\n", err)
		return mcp.NewToolResultError(err.Error()), nil
	}

	g := idx.Graph()
	var outgoing, incoming []relationshipEdgeJSON
	if direction == "outgoing" || direction == "both" {
		for _, e := range g.Outgoing(filePath, relType) {
			outgoing = append(outgoing, relationshipEdgeJSON{
				Target:  e.Target,
				Type:    e.Type,
				Heading: e.Heading,
				Line:    e.Line,
			})
		}
	}
	if direction == "incoming" || direction == "both" {
		for _, e := range g.Incoming(filePath, relType) {
			incoming = append(incoming, relationshipEdgeJSON{
				Source:  e.Source,
				Type:    e.Type,
				Heading: e.Heading,
				Line:    e.Line,
			})
		}
	}

	payload := map[string]any{
		"outgoing": outgoing,
		"incoming": incoming,
	}
	out, err := json.Marshal(payload)
	if err != nil {
		return mcp.NewToolResultError("failed to marshal relationships: " + err.Error()), nil
	}
	return mcp.NewToolResultText(string(out)), nil
}

// graphTraceHandler traces upstream or downstream relationships from a concept.
func graphTraceHandler(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	filePath, _ := args["file_path"].(string)
	if filePath == "" {
		return mcp.NewToolResultError("file_path is required"), nil
	}

	direction, _ := args["direction"].(string)
	if direction != "upstream" && direction != "downstream" {
		return mcp.NewToolResultError(
			fmt.Sprintf("invalid direction %q: must be \"upstream\" or \"downstream\"", direction),
		), nil
	}

	relType, _ := args["type"].(string)
	maxDepth := argInt(args, "max_depth", 5)
	if maxDepth < 1 {
		maxDepth = 1
	}
	if maxDepth > 20 {
		maxDepth = 20
	}

	if err := idx.Rebuild(); err != nil {
		fmt.Fprintf(os.Stderr, "okf-mcp: ERROR: rebuild failed: %v\n", err)
		return mcp.NewToolResultError(err.Error()), nil
	}

	g := idx.Graph()
	steps := g.Trace(filePath, direction, relType, maxDepth)
	stepJSON := make([]map[string]any, len(steps))
	for i, s := range steps {
		stepJSON[i] = map[string]any{
			"node":     s.Node,
			"depth":    s.Depth,
			"via_type": s.ViaType,
			"path":     s.Path,
		}
	}

	payload := map[string]any{
		"start":           filePath,
		"direction":       direction,
		"steps":           stepJSON,
		"total_reachable": len(steps),
	}
	out, err := json.Marshal(payload)
	if err != nil {
		return mcp.NewToolResultError("failed to marshal trace: " + err.Error()), nil
	}
	return mcp.NewToolResultText(string(out)), nil
}

// graphSearchHandler searches for concepts by text query.
func graphSearchHandler(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	query, _ := args["query"].(string)
	typeFilter, _ := args["type"].(string)
	tags := argStringSlice(args, "tags")
	limit := argInt(args, "limit", 20)
	if limit < 1 {
		limit = 1
	}
	if limit > 100 {
		limit = 100
	}

	if err := idx.Rebuild(); err != nil {
		fmt.Fprintf(os.Stderr, "okf-mcp: ERROR: rebuild failed: %v\n", err)
		return mcp.NewToolResultError(err.Error()), nil
	}

	g := idx.Graph()
	results := g.Search(query, typeFilter, tags)
	if limit > len(results) {
		limit = len(results)
	}

	concepts := make([]map[string]any, limit)
	for i, r := range results[:limit] {
		concepts[i] = map[string]any{
			"file_path":   r.Node.FilePath,
			"type":        r.Node.Type,
			"title":       r.Node.Title,
			"description": r.Node.Description,
			"tags":        r.Node.Tags,
			"bundle":      r.Node.Bundle,
			"score":       r.Score,
		}
	}

	payload := map[string]any{
		"concepts": concepts,
		"total":    len(results),
	}
	out, err := json.Marshal(payload)
	if err != nil {
		return mcp.NewToolResultError("failed to marshal search results: " + err.Error()), nil
	}
	return mcp.NewToolResultText(string(out)), nil
}

// graphIntegrityHandler checks the structural integrity of the graph.
func graphIntegrityHandler(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	checks := argStringSlice(args, "checks")

	if err := idx.Rebuild(); err != nil {
		fmt.Fprintf(os.Stderr, "okf-mcp: ERROR: rebuild failed: %v\n", err)
		return mcp.NewToolResultError(err.Error()), nil
	}

	g := idx.Graph()
	result := g.Integrity()

	// Default to all checks when none are requested.
	allowed := map[string]bool{
		"dangling": true, "orphans": true,
		"profile_violations": true, "superseded_deps": true,
	}
	filtered := result.Findings
	if len(checks) > 0 {
		selected := make(map[string]bool, len(checks))
		for _, c := range checks {
			if !allowed[c] {
				return mcp.NewToolResultError(
					fmt.Sprintf("invalid check %q: must be one of dangling, orphans, profile_violations, superseded_deps", c),
				), nil
			}
			selected[c] = true
		}
		filtered = make([]graph.IntegrityFinding, 0, len(result.Findings))
		for _, f := range result.Findings {
			if matchesIntegrityCheck(f, selected) {
				filtered = append(filtered, f)
			}
		}
	}

	summary := summarizeIntegrityFindings(filtered)
	findings := make([]map[string]any, len(filtered))
	for i, f := range filtered {
		findings[i] = map[string]any{
			"check":    f.Check,
			"severity": f.Severity,
			"source":   f.Source,
			"target":   f.Target,
			"heading":  f.Heading,
			"message":  f.Message,
		}
	}

	payload := map[string]any{
		"summary": map[string]any{
			"dangling_refs":      summary.DanglingRefs,
			"orphan_concepts":    summary.OrphanConcepts,
			"profile_violations": summary.ProfileViolations,
			"superseded_deps":    summary.SupersededDeps,
			"total_findings":     summary.TotalFindings,
		},
		"findings":       findings,
		"profile_loaded": result.ProfileLoaded,
	}
	out, err := json.Marshal(payload)
	if err != nil {
		return mcp.NewToolResultError("failed to marshal integrity result: " + err.Error()), nil
	}
	return mcp.NewToolResultText(string(out)), nil
}

// matchesIntegrityCheck reports whether a finding matches a selected user-facing
// check name. Cardinality violations are grouped under profile_violations.
func matchesIntegrityCheck(f graph.IntegrityFinding, selected map[string]bool) bool {
	switch f.Check {
	case "dangling":
		return selected["dangling"]
	case "orphans":
		return selected["orphans"]
	case "superseded_deps":
		return selected["superseded_deps"]
	case "profile_violations", "cardinality_violation":
		return selected["profile_violations"]
	}
	return false
}

// summarizeIntegrityFindings aggregates finding counts by user-facing check.
func summarizeIntegrityFindings(findings []graph.IntegrityFinding) graph.IntegritySummary {
	s := graph.IntegritySummary{TotalFindings: len(findings)}
	for _, f := range findings {
		switch f.Check {
		case "dangling":
			s.DanglingRefs++
		case "orphans":
			s.OrphanConcepts++
		case "profile_violations", "cardinality_violation":
			s.ProfileViolations++
		case "superseded_deps":
			s.SupersededDeps++
		}
	}
	return s
}

// graphCoverageHandler reports how many source-type concepts are covered by
// target-type concepts through a relationship.
func graphCoverageHandler(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	sourceType, _ := args["source_type"].(string)
	if sourceType == "" {
		return mcp.NewToolResultError("source_type is required"), nil
	}
	targetType, _ := args["target_type"].(string)
	if targetType == "" {
		return mcp.NewToolResultError("target_type is required"), nil
	}
	relType, _ := args["relationship"].(string)

	if err := idx.Rebuild(); err != nil {
		fmt.Fprintf(os.Stderr, "okf-mcp: ERROR: rebuild failed: %v\n", err)
		return mcp.NewToolResultError(err.Error()), nil
	}

	g := idx.Graph()
	result := g.Coverage(sourceType, targetType, relType)

	uncovered := make([]map[string]any, len(result.UncoveredItems))
	for i, item := range result.UncoveredItems {
		uncovered[i] = map[string]any{
			"file_path":       item.FilePath,
			"title":           item.Title,
			"nearest_targets": item.NearestTargets,
		}
	}
	payload := map[string]any{
		"source_type":     result.SourceType,
		"target_type":     result.TargetType,
		"relationship":    result.Relationship,
		"total_sources":   result.TotalSources,
		"covered":         result.Covered,
		"uncovered":       result.Uncovered,
		"coverage_ratio":  result.CoverageRatio,
		"uncovered_items": uncovered,
	}
	out, err := json.Marshal(payload)
	if err != nil {
		return mcp.NewToolResultError("failed to marshal coverage result: " + err.Error()), nil
	}
	return mcp.NewToolResultText(string(out)), nil
}

// graphContextHandler returns a bounded neighborhood around a concept.
func graphContextHandler(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	filePath, _ := args["file_path"].(string)
	if filePath == "" {
		return mcp.NewToolResultError("file_path is required"), nil
	}
	depth := argInt(args, "depth", 1)
	if depth < 1 {
		depth = 1
	}
	if depth > 2 {
		depth = 2
	}
	maxResults := argInt(args, "max_results", 100)
	if maxResults < 1 {
		maxResults = 1
	}
	if maxResults > 1000 {
		maxResults = 1000
	}

	if err := idx.Rebuild(); err != nil {
		fmt.Fprintf(os.Stderr, "okf-mcp: ERROR: rebuild failed: %v\n", err)
		return mcp.NewToolResultError(err.Error()), nil
	}

	g := idx.Graph()
	ctx := g.Context(filePath, depth, maxResults)
	if ctx.Center == nil {
		return mcp.NewToolResultError(fmt.Sprintf("concept not found: %q", filePath)), nil
	}

	// Copy the center node so the response is independent of the graph's internals.
	center := *ctx.Center
	center.Tags = make([]string, len(ctx.Center.Tags))
	copy(center.Tags, ctx.Center.Tags)

	payload := map[string]any{
		"center": map[string]any{
			"file_path":   center.FilePath,
			"type":        center.Type,
			"title":       center.Title,
			"description": center.Description,
			"tags":        center.Tags,
			"bundle":      center.Bundle,
		},
		"neighbors": map[string]any{
			"upstream":   contextNeighborsToJSON(ctx.Neighbors.Upstream),
			"downstream": contextNeighborsToJSON(ctx.Neighbors.Downstream),
		},
		"depth":           ctx.Depth,
		"total_neighbors": ctx.TotalNeighbors,
		"max_results":     ctx.MaxResults,
		"truncated":       ctx.Truncated,
	}
	out, err := json.Marshal(payload)
	if err != nil {
		return mcp.NewToolResultError("failed to marshal context result: " + err.Error()), nil
	}
	return mcp.NewToolResultText(string(out)), nil
}

// contextNeighborsToJSON converts ContextNeighbor slices to JSON maps.
func contextNeighborsToJSON(neighbors []graph.ContextNeighbor) []map[string]any {
	out := make([]map[string]any, len(neighbors))
	for i, n := range neighbors {
		out[i] = map[string]any{
			"file_path": n.FilePath,
			"type":      n.Type,
			"via":       n.Via,
		}
	}
	return out
}

// relationshipEdgeJSON is one edge in a graph_relationships response.
type relationshipEdgeJSON struct {
	Target  string `json:"target,omitempty"`
	Source  string `json:"source,omitempty"`
	Type    string `json:"type"`
	Heading string `json:"heading"`
	Line    int    `json:"line"`
}

// uniqueEdgeTypes returns the sorted unique relationship types in edges.
func uniqueEdgeTypes(edges []graph.Edge) []string {
	seen := make(map[string]struct{})
	for _, e := range edges {
		seen[e.Type] = struct{}{}
	}
	types := make([]string, 0, len(seen))
	for t := range seen {
		types = append(types, t)
	}
	sort.Strings(types)
	return types
}

// argInt extracts an integer argument from args, defaulting to defaultVal.
// MCP encodes numbers as float64.
func argInt(args map[string]any, key string, defaultVal int) int {
	if v, ok := args[key]; ok {
		if f, ok := v.(float64); ok {
			return int(f)
		}
	}
	return defaultVal
}

// argStringSlice extracts a string-array argument from args.
func argStringSlice(args map[string]any, key string) []string {
	if raw, ok := args[key]; ok && raw != nil {
		if arr, ok := raw.([]interface{}); ok {
			out := make([]string, 0, len(arr))
			for _, item := range arr {
				if s, ok := item.(string); ok {
					out = append(out, s)
				}
			}
			return out
		}
	}
	return nil
}

// profileSource describes how a profile was selected.
type profileSource struct {
	Kind string // "explicit", "discovered", or "default"
	Path string // non-empty for explicit/discovered
}

// loadProfile selects a profile using the resolution order:
//  1. explicit path from --profile (error if invalid)
//  2. .okf-profile.yaml in scanRoot (warning if invalid, then fall through)
//  3. profile.Default()
func loadProfile(scanRoot, explicitPath string) (*profile.Profile, profileSource, error) {
	if explicitPath != "" {
		prof, err := profile.Load(explicitPath)
		if err != nil {
			return nil, profileSource{}, fmt.Errorf("load profile %q: %w", explicitPath, err)
		}
		return prof, profileSource{Kind: "explicit", Path: explicitPath}, nil
	}

	discovered := filepath.Join(scanRoot, ".okf-profile.yaml")
	if _, err := os.Stat(discovered); err == nil {
		prof, err := profile.Load(discovered)
		if err != nil {
			fmt.Fprintf(os.Stderr, "okf-mcp: WARN: discovered profile %q is invalid: %v; using default profile\n", discovered, err)
			return profile.Default(), profileSource{Kind: "default"}, nil
		}
		return prof, profileSource{Kind: "discovered", Path: discovered}, nil
	}

	return profile.Default(), profileSource{Kind: "default"}, nil
}

// logProfileLoaded writes profile-selection diagnostics to stderr
// (Amendment 6 security visibility).
func logProfileLoaded(prof *profile.Profile, src profileSource) {
	switch src.Kind {
	case "explicit":
		fmt.Fprintf(os.Stderr, "okf-mcp: loaded profile %q from %s\n", prof.Name, src.Path)
	case "discovered":
		fmt.Fprintf(os.Stderr, "okf-mcp: loaded discovered profile %q from %s\n", prof.Name, src.Path)
	default:
		fmt.Fprintf(os.Stderr, "okf-mcp: using default profile\n")
	}
}

func main() {
	validateFlag := flag.Bool("validate", false, "Validate documents, profile and graph, then exit (no MCP server)")
	validateDocs := flag.Bool("validate-docs", false, "Validate document conformance only, using profile types when available")
	validateProfile := flag.Bool("validate-profile", false, "Validate profile schema and rule references only")
	validateGraph := flag.Bool("validate-graph", false, "Validate graph integrity and its profile/indexability prerequisites only")
	validatePath := flag.String("path", ".", "Validation corpus directory within cwd (graph links remain relative to cwd)")
	enableHidden := flag.Bool("enable-hidden", false, "Traverse hidden directories (except .git, .hg, .svn)")
	profileFlag := flag.String("profile", "", "Path to an OKF relationship profile YAML file")
	format := flag.String("format", "text", "Validation report format: text (stderr) or json (stdout)")
	timeout := flag.Duration("timeout", 30*time.Second, "Maximum validation duration (positive duration)")
	flag.Parse()

	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "okf-mcp: failed to get working directory: %v\n", err)
		os.Exit(2)
	}

	modes := []struct {
		selected bool
		mode     checker.Mode
	}{
		{*validateFlag, checker.All}, {*validateDocs, checker.Documents},
		{*validateProfile, checker.Profile}, {*validateGraph, checker.Graph},
	}
	count := 0
	opts := checker.Options{Root: cwd, Path: *validatePath, Profile: *profileFlag, EnableHidden: *enableHidden}
	for _, mode := range modes {
		if mode.selected {
			count++
			opts.Mode = mode.mode
		}
	}
	if count > 1 || flag.NArg() != 0 {
		r := checker.Incomplete(opts, fmt.Errorf("select exactly one validation mode and no positional arguments"))
		os.Exit(writeValidationReport(r, *format, os.Stdout, os.Stderr))
	}
	if count == 1 {
		os.Exit(runValidation(opts, *format, *timeout, os.Stdout, os.Stderr))
	}
	var validationOption bool
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "path" || f.Name == "format" || f.Name == "timeout" {
			validationOption = true
		}
	})
	if validationOption {
		fmt.Fprintln(os.Stderr, "okf-mcp: --path, --format and --timeout require a validation mode")
		os.Exit(2)
	}

	// Profile loading order: explicit flag → auto-discovered .okf-profile.yaml
	// in scan root → default profile. An explicit but invalid path is a startup
	// failure (exit code 2, consistent with I-13). An invalid discovered file
	// logs a warning and falls through to the default so the server still starts.
	prof, profileSource, err := loadProfile(cwd, *profileFlag)
	if err != nil {
		fmt.Fprintf(os.Stderr, "okf-mcp: ERROR: %v\n", err)
		os.Exit(2)
	}
	logProfileLoaded(prof, profileSource)

	fmt.Fprintf(os.Stderr, "okf-mcp: serving %s\n", cwd)

	idx = index.New(cwd, scanner.ScanOptions{EnableHidden: *enableHidden}, prof)

	s := server.NewMCPServer("okf-mcp", "1.0.0",
		server.WithInstructions(
			"This server is the primary way to find documentation, code definitions, architecture design, decision records, and reports in this repository — use it before reading files directly. "+
				"Start with `get_index` to see the tree and the OKF bundles in scope. "+
				"Each indexed document carries a `bundle` field naming its OKF bundle. "+
				"Then use `list_docs` (each entry tagged with `bundle`), `list_tags` to discover topics, `get_doc(topic, tags?)` to retrieve a document (scored by title/tag/description match), "+
				"`validate_doc` to check conformance, `get_log` for change log entries (each tagged with its source `log.md` path). "+
				"For graph work, use `graph_search` to discover concept paths by topic, `graph_concept` to inspect a known concept and its relationship types, `graph_relationships` for direct one-hop edges, `graph_trace` for transitive upstream/downstream chains, and `graph_context` to retrieve a bounded neighborhood for reasoning without loading the whole corpus. Use `graph_integrity` to find structural graph defects and `graph_coverage` to check whether concepts of one type reach concepts of another. Relationship types come from the active profile; if the vocabulary is unfamiliar, inspect `graph_concept` or `graph_relationships` rather than guessing type names. "+
				"The server is launched with `--enable-hidden` to include dot-directories like `.opencode/`; VCS internals (`.git`, `.hg`, `.svn`) are always skipped.",
		),
	)
	s.AddTool(listTagsTool, listTagsHandler)
	s.AddTool(listDocsTool, listDocsHandler)
	s.AddTool(getDocTool, getDocHandler)
	s.AddTool(validateDocTool, validateDocHandler)
	s.AddTool(getIndexTool, getIndexHandler)
	s.AddTool(getLogTool, getLogHandler)
	s.AddTool(graphConceptTool, graphConceptHandler)
	s.AddTool(graphRelationshipsTool, graphRelationshipsHandler)
	s.AddTool(graphTraceTool, graphTraceHandler)
	s.AddTool(graphSearchTool, graphSearchHandler)
	s.AddTool(graphIntegrityTool, graphIntegrityHandler)
	s.AddTool(graphCoverageTool, graphCoverageHandler)
	s.AddTool(graphContextTool, graphContextHandler)

	if err := server.ServeStdio(s); err != nil {
		fmt.Fprintf(os.Stderr, "okf-mcp: %v\n", err)
		os.Exit(1)
	}
}
