package main

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/nrkno/plattform-okf-mcp/internal/checker"
	"github.com/nrkno/plattform-okf-mcp/internal/parser"
)

var externalReferencesTool = mcp.NewTool("external_references",
	mcp.WithDescription("List authored external references to repository files, symbols, or tests. All supplied filters are exact and combined. Declarations are not verification results."),
	mcp.WithString("expected_root", mcp.Description("Optional absolute path to the checkout. A different server working directory rejects the query.")),
	mcp.WithString("document", mcp.Description("Use the exact indexed source path from get_index, converting Windows separators to forward slashes. Unknown documents return a tool error.")),
	mcp.WithString("relation", mcp.Description("Authored relation, for example implemented_by or verified_by")),
	mcp.WithString("path", mcp.Description("Target file path relative to the repository root (inverse lookup)")),
	mcp.WithString("symbol", mcp.Description("Exact target symbol name")),
)

func externalReferencesHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	filters := make(map[string]string, len(args))
	for key, value := range args {
		switch key {
		case "document", "relation", "path", "symbol", "expected_root":
		default:
			return mcp.NewToolResultError(fmt.Sprintf("unknown external reference filter %q", key)), nil
		}
		s, ok := value.(string)
		if !ok || s == "" {
			return mcp.NewToolResultError(fmt.Sprintf("%s must be a non-empty string", key)), nil
		}
		filters[key] = s
	}
	if expected, ok := filters["expected_root"]; ok {
		if !filepath.IsAbs(expected) || expected != filepath.Clean(expected) {
			return mcp.NewToolResultError("expected_root must be a canonical absolute path"), nil
		}
		if expected != filepath.Clean(idx.Dir()) {
			return mcp.NewToolResultError("expected_root differs from the OKF server working directory"), nil
		}
	}
	scan := idx.ScanOptions()
	snapshot, err := checker.CaptureGraph(ctx, checker.Options{
		Root: idx.Dir(), Profile: validationProfilePath, EnableHidden: scan.EnableHidden, ExcludeDirs: scan.ExcludeDirs,
	})
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if source := filters["document"]; source != "" {
		path := filepath.FromSlash(source)
		if _, ok := snapshot.Graph.Concept(path); !ok || filepath.ToSlash(path) != source {
			return mcp.NewToolResultError(fmt.Sprintf("concept not found: %q (use the indexed repository-relative document path from get_index)", source)), nil
		}
	}
	refs := []parser.ExternalReference{}
	for _, ref := range snapshot.Graph.ExternalRefs {
		if err := ctx.Err(); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if (filters["document"] == "" || filters["document"] == ref.Document) &&
			(filters["relation"] == "" || filters["relation"] == ref.Relation) &&
			(filters["path"] == "" || filters["path"] == ref.Path) &&
			(filters["symbol"] == "" || filters["symbol"] == ref.Symbol) {
			refs = append(refs, ref)
		}
	}
	payload := map[string]any{"input_sha256": snapshot.InputSHA256, "references": refs}
	data, err := json.Marshal(payload)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return mcp.NewToolResultStructured(payload, string(data)), nil
}
