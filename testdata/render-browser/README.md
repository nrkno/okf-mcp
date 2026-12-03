# HTML explorer acceptance

This test builds its fixture from real Markdown, invokes the actual `okf-mcp`
executable, and opens the resulting HTML in Chromium. Browser requests other
than the initial local file are blocked and recorded. Playwright is a pinned
test dependency; the shipped Go binary and exported HTML need no Node runtime,
package installation or network access.

From the repository root:

```sh
go build -o /tmp/okf-mcp ./cmd/okf-mcp
npm ci --ignore-scripts --prefix testdata/render-browser
cd testdata/render-browser
npx playwright install chromium
OKF_MCP_BIN=/tmp/okf-mcp npm test
```

Use `npx playwright install --with-deps chromium` when the test host also needs
browser system dependencies. `OKF_BROWSER_EXECUTABLE` optionally selects an
existing compatible Chromium executable. Keep the Go toolchain on `PATH`: the
suite also builds temporary variants with CRLF and bare-CR JavaScript assets
using Go build overlays, without modifying the checkout. `OKF_REPO_ROOT` adds a
smoke check of
the repository's own `docs/` artifact. `OKF_BROWSER_ARTIFACT_DIR` retains
screenshots for inspection; generated fixture files are otherwise removed even
after failure.

The synthetic corpus has 105 concepts, 887 authored relationship occurrences
and 8 dangling references. The assertions cover:

- A compact initial overview, explicit counts and preserved embedded records.
- Go/browser projection parity for views, filters and focus depths.
- Search, keyboard group drill-down, type and relationship checkboxes, focus,
  expansion, reset, pan, zoom, fit and a narrow viewport.
- Literal hostile metadata, type colors, no injected elements or dialogs,
  no script/CSP errors and no outbound requests.
- CLI selection boundaries, empty graphs and absent-profile controls.
- Stable group selection and relationship highlighting after earlier groups or
  the selected group are filtered out, plus current filtered membership.
- Focus continuity after Enter, continued Tab navigation, details navigation
  and keyboard group drill-down.
- Actual CLI artifacts compiled with CRLF and bare-CR embedded scripts execute
  under the unchanged restrictive CSP and match the LF artifact exactly.

The Test workflow executes this suite and retains screenshots for seven days.
It also runs focused native-path regressions on Windows. Neither suite is a
performance guarantee for arbitrarily large corpora or a qualification of every
browser, Mermaid viewer or Graphviz version.
