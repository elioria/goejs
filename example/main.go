// Command example is a dependency-free net/http server that renders EJS
// templates through the goejs package. Each route exercises a distinct EJS
// capability; /dashboard combines them into one large template.
//
// Run it:
//
//	go run ./example
//	curl -s localhost:8080/render/escaped -d '{"message":"<b>hi</b> & bye"}'
//
// Unlike the ejs4go example (which uses Gin), this server uses only the Go
// standard library, preserving goejs's zero-dependency promise end to end.
package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"

	"github.com/elioria/goejs"
)

// loader backs all include() calls with the in-memory partials map.
var loader = goejs.NewMapLoader(partials)

// route describes one endpoint: the template to render, default locals, and any
// per-route options.
type route struct {
	src      string
	defaults map[string]any
	opts     []goejs.Option
}

// renderText renders src with locals and writes text/html, or a JSON error with
// a status that reflects the failure class.
func renderText(w http.ResponseWriter, src string, locals map[string]any, opts ...goejs.Option) {
	opts = append(opts, goejs.WithLoader(loader))
	out, err := goejs.Render(src, locals, opts...)
	if err != nil {
		status := http.StatusInternalServerError
		kind := "runtime_error"
		switch err.(type) {
		case *goejs.SyntaxError:
			status, kind = http.StatusBadRequest, "syntax_error"
		case *goejs.RuntimeError:
			status, kind = http.StatusUnprocessableEntity, "runtime_error"
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": kind, "detail": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, out)
}

// bindLocals reads a JSON object body into a locals map, seeding defaults for
// keys the caller omitted.
func bindLocals(r *http.Request, defaults map[string]any) map[string]any {
	locals := map[string]any{}
	if r.Body != nil {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if len(body) > 0 {
			_ = json.Unmarshal(body, &locals)
		}
	}
	for k, v := range defaults {
		if _, ok := locals[k]; !ok {
			locals[k] = v
		}
	}
	return locals
}

// NewServeMux builds the router with every route registered. Exposed so the
// integration tests can drive it via httptest without binding a port.
func NewServeMux() *http.ServeMux {
	mux := http.NewServeMux()

	handle := func(path string, rt route) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			locals := bindLocals(r, rt.defaults)
			renderText(w, rt.src, locals, rt.opts...)
		})
	}

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		renderText(w, tmplText, nil)
	})

	handle("/render/escaped", route{src: tmplEscaped, defaults: map[string]any{"message": "hello & welcome"}})
	handle("/render/raw", route{src: tmplRaw, defaults: map[string]any{"html": "<em>raw</em>"}})
	handle("/render/eval", route{src: tmplEval, defaults: map[string]any{"n": 3}})
	handle("/render/comment", route{src: tmplComment})
	handle("/render/literal", route{src: tmplLiteral})
	handle("/render/trim", route{src: tmplTrim, defaults: map[string]any{"items": []any{"a", "b", "c"}}})
	handle("/render/slurp", route{src: tmplSlurp})
	handle("/render/rmwhitespace", route{src: tmplRmWhitespace, opts: []goejs.Option{goejs.WithRmWhitespace(true)}})
	handle("/render/custom-delim", route{
		src:      tmplCustomDelim,
		defaults: map[string]any{"name": "Sam", "count": 5},
		opts:     []goejs.Option{goejs.WithOpenDelimiter("["), goejs.WithCloseDelimiter("]")},
	})
	handle("/render/strict", route{
		src:      tmplStrict,
		defaults: map[string]any{"greeting": "Hi", "who": "there"},
		opts:     []goejs.Option{goejs.WithStrict(true)},
	})
	handle("/render/include", route{src: tmplInclude, defaults: map[string]any{"status": "online"}})
	handle("/render/nested-include", route{src: tmplNestedInclude, defaults: map[string]any{"users": demoUsers()}})
	handle("/render/js", route{src: tmplRealJS, defaults: map[string]any{
		"data": map[string]any{"numbers": []any{1, 2, 3, 4, 5}, "word": "ejs"},
	}})
	handle("/render/bad-syntax", route{src: tmplBadSyntax})
	handle("/render/bad-runtime", route{src: tmplBadRuntime})

	handle("/dashboard", route{src: tmplDashboard, defaults: map[string]any{
		"title": "GOEJS Dashboard",
		"owner": "ops-team",
		"year":  2026,
		"note":  "<b>be careful</b>",
		"users": demoUsers(),
	}})

	return mux
}

// demoUsers is the default dataset for table/dashboard endpoints.
func demoUsers() []any {
	return []any{
		map[string]any{"name": "Alice", "score": 92, "active": true},
		map[string]any{"name": "Bob <x>", "score": 47, "active": false},
		map[string]any{"name": "Cara", "score": 73, "active": true},
	}
}

// resolveAddr returns the listen address, honoring the ADDR env var and falling
// back to ":8080". Extracted from main so it is unit-testable.
func resolveAddr() string {
	if addr := os.Getenv("ADDR"); addr != "" {
		return addr
	}
	return ":8080"
}

// serve is indirected through a variable so main is testable without binding a
// real port (tests swap in a no-op).
// nosemgrep: listen on all interfaces is intentional for a local demo.
var serve = http.ListenAndServe

func main() {
	_ = serve(resolveAddr(), NewServeMux())
}
