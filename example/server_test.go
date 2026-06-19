package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// post issues a request against the demo mux and returns status + body.
func do(t *testing.T, method, path, body string) (int, string) {
	t.Helper()
	var r *http.Request
	if body != "" {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	w := httptest.NewRecorder()
	NewServeMux().ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

func TestIndex(t *testing.T) {
	code, body := do(t, "GET", "/", "")
	if code != 200 || !strings.Contains(body, "goejs demo") {
		t.Fatalf("index: code=%d body=%q", code, body)
	}
}

func TestEscaped(t *testing.T) {
	code, body := do(t, "POST", "/render/escaped", `{"message":"<b>hi</b> & bye"}`)
	if code != 200 {
		t.Fatalf("code=%d", code)
	}
	if !strings.Contains(body, "&lt;b&gt;hi&lt;/b&gt; &amp; bye") {
		t.Errorf("escaped body=%q", body)
	}
}

func TestRaw(t *testing.T) {
	_, body := do(t, "POST", "/render/raw", `{"html":"<em>x</em>"}`)
	if !strings.Contains(body, "<em>x</em>") {
		t.Errorf("raw body=%q", body)
	}
}

func TestEval(t *testing.T) {
	_, body := do(t, "POST", "/render/eval", `{"n":3}`)
	if !strings.Contains(body, "item 1") || !strings.Contains(body, "item 3") {
		t.Errorf("eval body=%q", body)
	}
}

func TestComment(t *testing.T) {
	_, body := do(t, "GET", "/render/comment", "")
	if body != "beforeafter" {
		t.Errorf("comment body=%q", body)
	}
}

func TestLiteral(t *testing.T) {
	_, body := do(t, "GET", "/render/literal", "")
	if !strings.Contains(body, "<%= value %>") {
		t.Errorf("literal body=%q", body)
	}
}

func TestTrim(t *testing.T) {
	_, body := do(t, "POST", "/render/trim", `{"items":["x","y"]}`)
	if body != "- x\n- y\ndone" {
		t.Errorf("trim body=%q", body)
	}
}

func TestSlurp(t *testing.T) {
	_, body := do(t, "GET", "/render/slurp", "")
	if body != "LEFTRIGHT" {
		t.Errorf("slurp body=%q", body)
	}
}

func TestCustomDelim(t *testing.T) {
	_, body := do(t, "POST", "/render/custom-delim", `{"name":"Zoe","count":7}`)
	if body != "Hello Zoe, you have 7 messages." {
		t.Errorf("custom-delim body=%q", body)
	}
}

func TestStrict(t *testing.T) {
	_, body := do(t, "POST", "/render/strict", `{"greeting":"Hey","who":"world"}`)
	if body != "Hey, world!" {
		t.Errorf("strict body=%q", body)
	}
}

func TestInclude(t *testing.T) {
	_, body := do(t, "POST", "/render/include", `{"status":"green"}`)
	if !strings.Contains(body, `<span class="badge">green</span>`) {
		t.Errorf("include body=%q", body)
	}
}

func TestNestedInclude(t *testing.T) {
	_, body := do(t, "POST", "/render/nested-include", "")
	if !strings.Contains(body, "Alice") || !strings.Contains(body, "Cara") {
		t.Errorf("nested-include body=%q", body)
	}
}

func TestRealJS(t *testing.T) {
	_, body := do(t, "POST", "/render/js", "")
	for _, want := range []string{"count=5", "sum=15", "evens=2,4", "max=5", "upper=EJS", "reversed=sje", "parity=odd"} {
		if !strings.Contains(body, want) {
			t.Errorf("js body missing %q in %q", want, body)
		}
	}
}

func TestBadSyntax(t *testing.T) {
	code, body := do(t, "GET", "/render/bad-syntax", "")
	if code != http.StatusBadRequest {
		t.Fatalf("bad-syntax code=%d body=%q", code, body)
	}
	var e map[string]string
	_ = json.Unmarshal([]byte(body), &e)
	if e["error"] != "syntax_error" {
		t.Errorf("expected syntax_error, got %v", e)
	}
}

func TestBadRuntime(t *testing.T) {
	code, body := do(t, "GET", "/render/bad-runtime", "")
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("bad-runtime code=%d body=%q", code, body)
	}
}

func TestUnknownPath404(t *testing.T) {
	// Any path other than "/" handled by the root handler must 404.
	code, _ := do(t, "GET", "/no-such-route", "")
	if code != http.StatusNotFound {
		t.Fatalf("unknown path: code=%d, want 404", code)
	}
}

func TestResolveAddr(t *testing.T) {
	t.Setenv("ADDR", "")
	if got := resolveAddr(); got != ":8080" {
		t.Errorf("default addr: got %q want :8080", got)
	}
	if err := os.Setenv("ADDR", ":9999"); err != nil {
		t.Fatal(err)
	}
	if got := resolveAddr(); got != ":9999" {
		t.Errorf("env addr: got %q want :9999", got)
	}
	_ = os.Unsetenv("ADDR")
}

func TestMain_(t *testing.T) {
	// Swap the blocking serve call for a no-op so main() runs to completion.
	orig := serve
	defer func() { serve = orig }()
	var gotAddr string
	serve = func(addr string, h http.Handler) error {
		gotAddr = addr
		return nil
	}
	t.Setenv("ADDR", ":12345")
	main()
	if gotAddr != ":12345" {
		t.Errorf("main used addr %q want :12345", gotAddr)
	}
}

func TestDashboard(t *testing.T) {
	_, body := do(t, "POST", "/dashboard", `{"title":"My Board"}`)
	for _, want := range []string{"My Board", "Alice", "Average score:", "Top scorer: Alice", "<%= delimiters %>"} {
		if !strings.Contains(body, want) {
			t.Errorf("dashboard missing %q", want)
		}
	}
	if strings.Contains(body, "Bob <x>") {
		t.Errorf("dashboard should have escaped Bob's name")
	}
}
