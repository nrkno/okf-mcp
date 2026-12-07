package render

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// The explorer is entirely local. Assets are compiled into the binary so an
// exported file needs neither a server nor network access to inspect its graph.
//
//go:embed html/shell.html
var htmlShell string

//go:embed html/style.css
var htmlStyle string

//go:embed html/model.js
var htmlModel string

//go:embed html/app.js
var htmlApp string

func renderHTML(ctx context.Context, d document) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Keep normal JSON HTML escaping enabled: a literal closing script tag in
	// a title must not terminate the inert application/json data element.
	types := make([]string, len(d.Dangling))
	for i, ref := range d.Dangling {
		types[i] = ref.Relation
	}
	payload, err := json.Marshal(struct {
		Graph         document `json:"graph"`
		DanglingTypes []string `json:"dangling_types"`
		PathSeparator string   `json:"path_separator"`
	}{d, types, string(filepath.Separator)})
	if err != nil {
		return nil, fmt.Errorf("encode HTML graph: %w", err)
	}
	// HTML normalizes CRLF and bare CR before evaluating inline scripts. Hash
	// and embed that same LF source even when checkout conversion changed it.
	lineEndings := strings.NewReplacer("\r\n", "\n", "\r", "\n")
	script := lineEndings.Replace(htmlModel) + "\n" + lineEndings.Replace(htmlApp)
	hash := sha256.Sum256([]byte(script))
	csp := "default-src 'none'; script-src 'sha256-" + base64.StdEncoding.EncodeToString(hash[:]) + "'; style-src 'unsafe-inline'; img-src 'none'; connect-src 'none'; base-uri 'none'; form-action 'none'; object-src 'none'"
	// Replacer never reprocesses replacement text. Authored data remains only
	// in JSON, never in HTML markup, style, event attributes or executable JS.
	output := strings.NewReplacer(
		"@@CSP@@", csp,
		"@@STYLE@@", htmlStyle,
		"@@DATA@@", string(payload),
		"@@SCRIPT@@", script,
	).Replace(htmlShell)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return []byte(output), nil
}
