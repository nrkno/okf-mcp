package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/nrkno/plattform-okf-mcp/internal/checker"
)

// The configured path is immutable while serving. Validation reloads that
// source instead of relying on the tolerant navigation index's cached profile.
var validationProfilePath string

// Retain the existing tool name and docs default for callers. Every validation
// type uses the same engine and failure policy as its CLI equivalent.
var validateDocTool = mcp.NewTool("validate_doc",
	mcp.WithDescription("Validate OKF documents, profile or graph. Returns status and structured findings; isError is true for violations or incomplete validation. Defaults to docs. Without a profile, all runs every applicable check and reports skipped profile checks."),
	mcp.WithReadOnlyHintAnnotation(true),
	mcp.WithString("type", mcp.Enum("docs", "profile", "graph", "all"),
		mcp.Description("Validation type: docs (default), profile, graph, or all.")),
	mcp.WithString("file_path", mcp.Description("Optional single Markdown file inside the scan root; docs type only. Includes index.md and log.md rules.")),
	mcp.WithString("path", mcp.Description("Optional corpus directory inside the scan root, default '.'. Cannot be combined with file_path.")),
	mcp.WithString("profile", mcp.Description("Optional profile path inside the scan root. Otherwise uses the server-selected profile or discovers .okf-profile.yaml. An explicit missing or invalid profile fails.")),
	mcp.WithBoolean("require_profile", mcp.Description("Require a valid profile instead of skipping unavailable profile-dependent checks. Default false; profile type always requires one.")),
	mcp.WithBoolean("enable_hidden", mcp.Description("Include hidden directories except VCS internals. Defaults to the server's scan setting.")),
	mcp.WithString("timeout", mcp.Description("Positive validation deadline, default 30s; for example 10s or 2m.")),
	mcp.WithArray("known_types", mcp.WithStringItems(),
		mcp.Description("Optional extra docs vocabulary restriction, applied to single files and bulk validation. Cannot widen the loaded profile's canonical vocabulary.")),
)

type mcpValidationReport struct {
	Type string `json:"type"`
	checker.Report
}

func validationToolResult(validationType string, report checker.Report) (*mcp.CallToolResult, error) {
	payload := mcpValidationReport{Type: validationType, Report: report}
	data, err := json.Marshal(payload)
	if err != nil {
		return mcp.NewToolResultError("cannot encode validation report: " + err.Error()), nil
	}
	result := mcp.NewToolResultStructured(payload, string(data))
	result.IsError = report.ExitCode() != 0
	return result, nil
}

func validationString(args map[string]any, key, fallback string) (string, error) {
	value, present := args[key]
	if !present {
		return fallback, nil
	}
	s, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("%s must be a string", key)
	}
	return s, nil
}

func validationBool(args map[string]any, key string, fallback bool) (bool, error) {
	value, present := args[key]
	if !present {
		return fallback, nil
	}
	b, ok := value.(bool)
	if !ok {
		return false, fmt.Errorf("%s must be a boolean", key)
	}
	return b, nil
}

// Profile paths supplied by tool callers must stay in the repository. The
// operator's startup --profile remains trusted configuration and may be external.
func validationProfileArgument(root, path string) error {
	full := path
	if !filepath.IsAbs(full) {
		full = filepath.Join(root, full)
	}
	rel, err := filepath.Rel(root, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("profile must be inside the scan root")
	}
	current := root
	parts := strings.Split(rel, string(filepath.Separator))
	for _, part := range parts[:len(parts)-1] {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err != nil {
			return fmt.Errorf("profile directory is unavailable: %w", err)
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("profile path must contain only real directories")
		}
	}
	return nil
}

func validateDocHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	opts := checker.Options{Mode: checker.Documents, Path: ".", Profile: validationProfilePath}
	validationType := "docs"
	failed := func(err error) (*mcp.CallToolResult, error) {
		return validationToolResult(validationType, checker.Incomplete(opts, err))
	}
	if idx == nil {
		return failed(fmt.Errorf("validation root is unavailable"))
	}
	opts.Root = idx.Dir()
	opts.EnableHidden = idx.ScanOptions().EnableHidden
	if req.Params.Arguments != nil {
		if _, ok := req.Params.Arguments.(map[string]any); !ok {
			return failed(fmt.Errorf("validation arguments must be an object"))
		}
	}
	args := req.GetArguments()
	keys := make([]string, 0, len(args))
	for key := range args {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if _, ok := validateDocTool.InputSchema.Properties[key]; !ok {
			return failed(fmt.Errorf("unsupported validation argument %q", key))
		}
	}
	var err error
	validationType, err = validationString(args, "type", "docs")
	if err != nil {
		return failed(err)
	}
	switch validationType {
	case "docs":
		opts.Mode = checker.Documents
	case "profile":
		opts.Mode = checker.Profile
	case "graph":
		opts.Mode = checker.Graph
	case "all":
		opts.Mode = checker.All
	default:
		return failed(fmt.Errorf("type must be docs, profile, graph or all"))
	}
	for _, field := range []struct {
		key string
		dst *string
	}{{"path", &opts.Path}, {"file_path", &opts.FilePath}} {
		*field.dst, err = validationString(args, field.key, *field.dst)
		if err != nil {
			return failed(err)
		}
	}
	if opts.FilePath != "" {
		if _, present := args["path"]; present {
			return failed(fmt.Errorf("file_path and path cannot be combined"))
		}
	}
	profileOverride, err := validationString(args, "profile", "")
	if err != nil {
		return failed(err)
	}
	if profileOverride != "" {
		if err := validationProfileArgument(opts.Root, profileOverride); err != nil {
			return failed(err)
		}
		opts.Profile = profileOverride
	}
	opts.RequireProfile, err = validationBool(args, "require_profile", false)
	if err != nil {
		return failed(err)
	}
	opts.EnableHidden, err = validationBool(args, "enable_hidden", opts.EnableHidden)
	if err != nil {
		return failed(err)
	}
	if value, present := args["known_types"]; present {
		items, ok := value.([]any)
		if !ok {
			return failed(fmt.Errorf("known_types must be an array of strings"))
		}
		for _, item := range items {
			name, ok := item.(string)
			if !ok || strings.TrimSpace(name) == "" {
				return failed(fmt.Errorf("known_types entries must be nonempty strings"))
			}
			opts.KnownTypes = append(opts.KnownTypes, name)
		}
	}
	timeoutText, err := validationString(args, "timeout", "30s")
	if err != nil {
		return failed(err)
	}
	timeout, err := time.ParseDuration(timeoutText)
	if err != nil || timeout <= 0 {
		return failed(fmt.Errorf("timeout must be a positive duration such as 30s"))
	}
	return validationToolResult(validationType, checkWithTimeout(ctx, opts, timeout))
}
