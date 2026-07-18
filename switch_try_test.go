package goejs

import "testing"

func renderOrFail(t *testing.T, src string, locals map[string]any) string {
	t.Helper()
	out, err := Render(src, locals)
	if err != nil {
		t.Fatalf("render error: %v", err)
	}
	return out
}

func TestSwitchStatement(t *testing.T) {
	src := `<% switch (x) {
  case 'a': %>A<% break;
  case 'b':
  case 'c': %>BC<% break;
  default: %>D<% } %>`
	cases := map[string]string{"a": "A", "b": "BC", "c": "BC", "z": "D"}
	for in, want := range cases {
		if got := renderOrFail(t, src, map[string]any{"x": in}); got != want {
			t.Errorf("switch(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSwitchFallthroughAndStrictMatch(t *testing.T) {
	// no break: falls through; 1 must not match '1'
	out := renderOrFail(t, `<% switch (n) { case 1: %>one<% case 2: %>two<% break; default: %>other<% } %>`,
		map[string]any{"n": 1})
	if out != "onetwo" {
		t.Errorf("fallthrough = %q, want %q", out, "onetwo")
	}
	out = renderOrFail(t, `<% switch (n) { case '1': %>str<% break; default: %>other<% } %>`,
		map[string]any{"n": 1})
	if out != "other" {
		t.Errorf("strict match = %q, want %q", out, "other")
	}
}

func TestTryCatchFinally(t *testing.T) {
	out := renderOrFail(t, `<% try { throw new Error('boom') } catch (e) { %><%= e.message %><% } finally { %>!<% } %>`, nil)
	if out != "boom!" {
		t.Errorf("try/catch/finally = %q, want %q", out, "boom!")
	}
	// runtime errors are catchable too
	out = renderOrFail(t, `<% try { nope.deref() } catch (e) { %>caught<% } %>`, nil)
	if out != "caught" {
		t.Errorf("catch runtime error = %q, want %q", out, "caught")
	}
	// no throw: catch skipped, finally runs
	out = renderOrFail(t, `<% try { %>ok<% } catch (e) { %>bad<% } finally { %>fin<% } %>`, nil)
	if out != "okfin" {
		t.Errorf("no-throw = %q, want %q", out, "okfin")
	}
}

// EJS reference behavior (verified against ejs 3.x): <%_ strips only
// spaces/tabs before the tag; _%> strips spaces/tabs plus at most one newline
// after it.
func TestWhitespaceSlurpMatchesEJS(t *testing.T) {
	tests := []struct{ src, want string }{
		{"AAA <% if(1){ %>\nBBB <%_ let x=1; _%>\n  CCC\n<% } %>\n", "AAA \nBBB  CCC\n\n"},
		{"X\n   <%_ let y=1 _%>   \n\nY\n", "X\n\nY\n"},
		{"P\n\n  <%_ let z=1; _%>\nQ<%- \"R\" -%>\nS\n", "P\n\nQRS\n"},
	}
	for _, tc := range tests {
		if got := renderOrFail(t, tc.src, nil); got != tc.want {
			t.Errorf("render(%q) = %q, want %q", tc.src, got, tc.want)
		}
	}
}
