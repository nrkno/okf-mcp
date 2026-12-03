package render_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/nrkno/plattform-okf-mcp/internal/render"
)

func htmlPayload(t *testing.T, data []byte) (map[string]any, []string) {
	t.Helper()
	const open = `<script id="okf-data" type="application/json">`
	_, after, found := strings.Cut(string(data), open)
	if !found {
		t.Fatal("HTML does not contain its graph data element")
	}
	raw, _, found := strings.Cut(after, "</script>")
	if !found {
		t.Fatal("HTML graph data element is not closed")
	}
	var payload struct {
		Graph         map[string]any `json:"graph"`
		DanglingTypes []string       `json:"dangling_types"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatalf("invalid embedded JSON: %v", err)
	}
	return payload.Graph, payload.DanglingTypes
}

func TestHTMLPreservesLiteralMetadataAndConfinesExecution(t *testing.T) {
	t.Parallel()
	const hostile = "</script><script>window.compromised=true</script><img src=https://invalid.example onerror=alert(1)>\n`**text**` $$math$$ fa:fa-server \" & \u202e Ω 😀 @@SCRIPT@@"
	g := viewFixture(t)
	g.Nodes["docs/a.md"].Title = hostile
	g.Nodes["docs/a.md"].Description = hostile
	g.Dangling[0].Target = hostile
	data, err := render.Render(t.Context(), g, render.Options{Format: "html", ProfileLoaded: true, Scope: hostile})
	if err != nil {
		t.Fatal(err)
	}
	got, types := htmlPayload(t, data)
	n := got["nodes"].([]any)[0].(map[string]any)
	if n["title"] != hostile || n["description"] != hostile || got["scope"] != hostile {
		t.Fatal("HTML payload changed authored metadata")
	}
	if got["dangling"].([]any)[0].(map[string]any)["target"] != hostile || !reflect.DeepEqual(types, []string{"derived-from"}) {
		t.Fatal("HTML changed a dangling target or lost its profile classification")
	}
	if bytes.Count(data, []byte("<script")) != 2 || bytes.Count(data, []byte("</script>")) != 2 {
		t.Fatal("authored metadata introduced an active script element")
	}
	for _, forbidden := range []string{"<img src=", "<script src=", "<link ", "window.compromised=true</script>", ".innerHTML", "eval(", "fetch("} {
		if bytes.Contains(data, []byte(forbidden)) {
			t.Fatalf("HTML includes unsafe executable or external content: %q", forbidden)
		}
	}
	for _, required := range []string{"default-src 'none'", "connect-src 'none'", "form-action 'none'", "base-uri 'none'"} {
		if !bytes.Contains(data, []byte(required)) {
			t.Fatalf("missing restrictive CSP: %s", required)
		}
	}
}

func TestHTMLScriptCSPUsesBrowserLineEndings(t *testing.T) {
	t.Parallel()
	data, err := render.Render(t.Context(), viewFixture(t), render.Options{Format: "html", ProfileLoaded: true})
	if err != nil {
		t.Fatal(err)
	}
	_, script, found := strings.Cut(string(data), "<script>")
	if !found {
		t.Fatal("missing explorer program")
	}
	script, _, found = strings.Cut(script, "</script>")
	if !found {
		t.Fatal("explorer program is not closed")
	}
	// Browsers normalize line endings before checking inline-script hashes.
	// This also exercises CRLF assets when built from a converted checkout.
	parsedScript := strings.ReplaceAll(strings.ReplaceAll(script, "\r\n", "\n"), "\r", "\n")
	hash := sha256.Sum256([]byte(parsedScript))
	policyHash := "script-src 'sha256-" + base64.StdEncoding.EncodeToString(hash[:]) + "'"
	if !bytes.Contains(data, []byte(policyHash)) {
		t.Fatal("CSP does not authorize the script after HTML line-ending normalization")
	}
	if strings.ContainsRune(script, '\r') {
		t.Fatal("exported executable script contains unnormalized carriage returns")
	}
}

func TestHTMLUsesSelectedCanonicalDataset(t *testing.T) {
	t.Parallel()
	g := viewFixture(t)
	opts := render.Options{Format: "html", ProfileLoaded: true, Types: []string{"requirement"}, Relationships: []string{"related", "derived-from"}}
	html, err := render.Render(t.Context(), g, opts)
	if err != nil {
		t.Fatal(err)
	}
	got, types := htmlPayload(t, html)
	opts.Format, opts.View = "json", "overview"
	canonical, err := render.Render(t.Context(), g, opts)
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]any
	if err := json.Unmarshal(canonical, &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatal("HTML embedded facts disagree with the same selected JSON export")
	}
	if len(got["nodes"].([]any)) != 1 || len(got["edges"].([]any)) != 1 || !reflect.DeepEqual(types, []string{"derived-from"}) {
		t.Fatal("CLI-excluded graph records leaked into the HTML dataset")
	}
	view := got["view"].(map[string]any)
	if view["original"].(map[string]any)["concepts"] != float64(3) || view["excluded"].(map[string]any)["concepts"] != float64(2) {
		t.Fatal("HTML lost original/excluded totals")
	}
}

func TestHTMLDeterministicAndCancellation(t *testing.T) {
	t.Parallel()
	g := viewFixture(t)
	opts := render.Options{Format: "html", ProfileLoaded: true}
	first, err := render.Render(t.Context(), g, opts)
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		next, err := render.Render(t.Context(), g, opts)
		if err != nil || !bytes.Equal(first, next) {
			t.Fatalf("HTML export is not deterministic: %v", err)
		}
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if data, err := render.Render(cancelled, g, opts); !errors.Is(err, context.Canceled) || data != nil {
		t.Fatalf("cancelled export returned %d bytes, error %v", len(data), err)
	}
}
