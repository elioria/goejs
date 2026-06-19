package goejs

import (
	"math"
	"strings"
	"testing"
)

// TestGoFuncVariadic covers the func(...any) any fast path: a host helper
// injected via locals and called from a template, including the value->Go and
// Go->value conversions on each side.
func TestGoFuncVariadic(t *testing.T) {
	locals := map[string]any{
		"join": func(args ...any) any {
			parts := make([]string, len(args))
			for i, a := range args {
				parts[i] = ToString(a)
			}
			return strings.Join(parts, "-")
		},
	}
	out, err := Render("<%- join('a', 'b', 'c') %>", locals)
	if err != nil {
		t.Fatal(err)
	}
	if out != "a-b-c" {
		t.Errorf("variadic: got %q", out)
	}
}

// TestGoFuncReflect covers reflectFunc/coerceTo/reflectResults across parameter
// kinds and return shapes.
func TestGoFuncReflect(t *testing.T) {
	locals := map[string]any{
		"str":   func(s string) string { return "<" + s + ">" },
		"add":   func(a, b int) int { return a + b },
		"half":  func(f float64) float64 { return f / 2 },
		"neg":   func(b bool) bool { return !b },
		"usum":  func(a, b uint8) uint { return uint(a) + uint(b) },
		"first": func(xs []any) any { return xs[0] },
		"okErr": func(s string) (string, error) { return s + "!", nil },
		"sum": func(nums ...float64) float64 {
			t := 0.0
			for _, n := range nums {
				t += n
			}
			return t
		},
	}
	cases := []struct{ src, want string }{
		{"<%- str('x') %>", "<x>"},
		{"<%= add(2, 3) %>", "5"},
		{"<%= half(10) %>", "5"},
		{"<%= neg(false) %>", "true"},
		{"<%= usum(200, 50) %>", "250"},
		{"<%= first([7, 8]) %>", "7"},
		{"<%- okErr('hi') %>", "hi!"},
		{"<%= sum(1, 2, 3, 4) %>", "10"},
	}
	for _, c := range cases {
		out, err := Render(c.src, locals)
		if err != nil {
			t.Fatalf("%s: %v", c.src, err)
		}
		if out != c.want {
			t.Errorf("%s: got %q want %q", c.src, out, c.want)
		}
	}
}

// TestGoFuncErrorReturn covers the trailing-error path of reflectResults.
func TestGoFuncErrorReturn(t *testing.T) {
	locals := map[string]any{
		"boom": func() (string, error) { return "", errSentinel{} },
	}
	_, err := Render("<%= boom() %>", locals)
	if err == nil {
		t.Fatal("expected thrown error from Go func")
	}
	re, ok := err.(*RuntimeError)
	if !ok || !strings.Contains(re.Msg, "kaboom") {
		t.Errorf("error: %T %v", err, err)
	}
}

type errSentinel struct{}

func (errSentinel) Error() string { return "kaboom" }

// TestGoFuncNoReturn covers reflectResults with zero return values.
func TestGoFuncNoReturn(t *testing.T) {
	called := false
	locals := map[string]any{"run": func() { called = true }}
	out, err := Render("<% run() %>ok", locals)
	if err != nil {
		t.Fatal(err)
	}
	if out != "ok" || !called {
		t.Errorf("no-return fn: out=%q called=%v", out, called)
	}
}

// TestGoFuncInterfaceAndStructArgs covers coerceTo's interface branch and the
// struct/zero fallbacks.
func TestGoFuncInterfaceAndStructArgs(t *testing.T) {
	locals := map[string]any{
		"typeName": func(v any) string {
			if v == nil {
				return "nil"
			}
			switch v.(type) {
			case string:
				return "string"
			case float64:
				return "number"
			default:
				return "other"
			}
		},
	}
	for src, want := range map[string]string{
		"<%= typeName('s') %>": "string",
		"<%= typeName(42) %>":  "number",
		"<%= typeName(null) %>": "nil",
	} {
		out, err := Render(src, locals)
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		if out != want {
			t.Errorf("%s: got %q want %q", src, out, want)
		}
	}
}

// TestGoFuncArgEdgeCases covers coerceTo's non-string-kind branches and
// reflectFunc's missing-argument zero-fill.
func TestGoFuncArgEdgeCases(t *testing.T) {
	locals := map[string]any{
		// two fixed params, called with one arg -> second is zero-filled (0).
		"pair": func(a, b int) int { return a*10 + b },
		// named-interface param: a non-assignable value coerces to the zero (nil) interface.
		"errName": func(e error) string {
			if e == nil {
				return "nil"
			}
			return e.Error()
		},
		// slice param: null -> zero slice; non-slice -> zero slice.
		"slen": func(xs []string) int { return len(xs) },
	}
	cases := []struct{ src, want string }{
		{"<%= pair(5) %>", "50"},          // missing arg zero-filled
		{"<%= errName('x') %>", "nil"},    // string not assignable to error -> nil
		{"<%= slen(null) %>", "0"},        // nil -> zero slice
		{"<%= slen(42) %>", "0"},          // non-slice -> zero slice
	}
	for _, c := range cases {
		out, err := Render(c.src, locals)
		if err != nil {
			t.Fatalf("%s: %v", c.src, err)
		}
		if out != c.want {
			t.Errorf("%s: got %q want %q", c.src, out, c.want)
		}
	}
}

// TestPublicCoercions covers ToString / ToBoolean / ToNumber.
func TestPublicCoercions(t *testing.T) {
	if ToString(42.0) != "42" {
		t.Errorf("ToString num: %q", ToString(42.0))
	}
	if ToString(nil) != "null" {
		t.Errorf("ToString nil: %q", ToString(nil))
	}
	if ToString([]any{1.0, 2.0}) != "1,2" {
		t.Errorf("ToString arr: %q", ToString([]any{1.0, 2.0}))
	}
	if ToBoolean("") || !ToBoolean("x") || ToBoolean(0.0) || !ToBoolean(1.0) {
		t.Error("ToBoolean wrong")
	}
	if ToNumber("3.5") != 3.5 {
		t.Errorf("ToNumber: %v", ToNumber("3.5"))
	}
	if !math.IsNaN(ToNumber("nope")) {
		t.Error("ToNumber NaN expected")
	}
}

// TestIncludeInheritsParentLocals covers the include-merges-parent-locals path:
// a partial that references a value present only in the parent's locals (never
// re-passed via the include data argument) still resolves it.
func TestIncludeInheritsParentLocals(t *testing.T) {
	loader := NewMapLoader(map[string]string{
		"child.ejs": "<%= shared %>/<%= extra %>",
	})
	// `shared` comes from the parent locals; `extra` is passed via include data.
	out, err := Render(
		"<%- include('child', { extra: 'E' }) %>",
		map[string]any{"shared": "S"},
		WithLoader(loader),
	)
	if err != nil {
		t.Fatal(err)
	}
	if out != "S/E" {
		t.Errorf("include inheritance: got %q want %q", out, "S/E")
	}
}
