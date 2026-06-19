package goejs

import (
	"strings"
	"testing"
)

func render(t *testing.T, src string, locals map[string]any, opts ...Option) string {
	t.Helper()
	out, err := Render(src, locals, opts...)
	if err != nil {
		t.Fatalf("Render(%q) error: %v\n--- generated source ---\n%s", src, err, mustSource(src, opts...))
	}
	return out
}

func mustSource(src string, opts ...Option) string {
	tmpl, err := FromString(src, opts...)
	if err != nil {
		return "(compile failed: " + err.Error() + ")"
	}
	return tmpl.Source()
}

// --- ported from ejs4go ---

func TestPlainText(t *testing.T) {
	if got := render(t, "hello world", nil); got != "hello world" {
		t.Errorf("got %q", got)
	}
}

func TestEscapedOutput(t *testing.T) {
	got := render(t, "<%= name %>", map[string]any{"name": "<b>x</b>"})
	want := "&lt;b&gt;x&lt;/b&gt;"
	if got != want {
		t.Errorf("escaped: got %q want %q", got, want)
	}
}

func TestRawOutput(t *testing.T) {
	got := render(t, "<%- name %>", map[string]any{"name": "<b>x</b>"})
	if got != "<b>x</b>" {
		t.Errorf("raw: got %q", got)
	}
}

func TestEvalControlFlow(t *testing.T) {
	src := "<% for (var i = 0; i < 3; i++) { %><%= i %><% } %>"
	if got := render(t, src, nil); got != "012" {
		t.Errorf("loop: got %q", got)
	}
}

func TestComment(t *testing.T) {
	if got := render(t, "a<%# this is ignored %>b", nil); got != "ab" {
		t.Errorf("comment: got %q", got)
	}
}

func TestLiteralDelimiter(t *testing.T) {
	if got := render(t, "<%%= raw %>", nil); got != "<%= raw %>" {
		t.Errorf("literal: got %q", got)
	}
}

func TestLiteralCloseInText(t *testing.T) {
	if got := render(t, "use <%%= x %%> here", nil); got != "use <%= x %> here" {
		t.Errorf("literal close: got %q", got)
	}
}

func TestRealJavaScript(t *testing.T) {
	src := "<%= [1,2,3].map(function(n){ return n*n; }).join('-') %>"
	if got := render(t, src, nil); got != "1-4-9" {
		t.Errorf("js: got %q", got)
	}
}

func TestArrowFunction(t *testing.T) {
	src := "<%= [1,2,3,4].filter(n => n % 2 === 0).join(',') %>"
	if got := render(t, src, nil); got != "2,4" {
		t.Errorf("arrow: got %q", got)
	}
}

func TestReduce(t *testing.T) {
	src := "<%= [1,2,3,4,5].reduce((a,b) => a + b, 0) %>"
	if got := render(t, src, nil); got != "15" {
		t.Errorf("reduce: got %q", got)
	}
}

func TestForEachClosure(t *testing.T) {
	src := "<ul><% items.forEach(function(it){ %><li><%= it %></li><% }) %></ul>"
	got := render(t, src, map[string]any{"items": []any{"a", "b", "c"}})
	if got != "<ul><li>a</li><li>b</li><li>c</li></ul>" {
		t.Errorf("forEach: got %q", got)
	}
}

func TestExpressionWithTrailingSemicolon(t *testing.T) {
	if got := render(t, "<%= 1 + 2; %>", nil); got != "3" {
		t.Errorf("semi: got %q", got)
	}
}

func TestUndefinedAppendsNothing(t *testing.T) {
	got := render(t, "[<%= maybe %>]", map[string]any{"maybe": nil})
	if got != "[]" {
		t.Errorf("undefined: got %q", got)
	}
}

func TestUndeclaredIdentifierThrows(t *testing.T) {
	_, err := Render("[<%= missing %>]", nil)
	if err == nil {
		t.Fatal("expected ReferenceError for undeclared identifier")
	}
}

func TestNewlineTrim(t *testing.T) {
	src := "<% var x = 1 -%>\nLINE"
	if got := render(t, src, nil); got != "LINE" {
		t.Errorf("trim newline: got %q", got)
	}
}

func TestWhitespaceSlurp(t *testing.T) {
	src := "A   <%_ var y = 1 _%>   B"
	if got := render(t, src, nil); got != "AB" {
		t.Errorf("slurp: got %q", got)
	}
}

func TestRmWhitespace(t *testing.T) {
	src := "  <% var z = 1 %>  \n  text  "
	got := render(t, src, nil, WithRmWhitespace(true))
	if strings.Contains(got, "  ") {
		t.Errorf("rmWhitespace left double spaces: got %q", got)
	}
}

func TestCustomDelimiter(t *testing.T) {
	src := "Hello [%= name %]!"
	got := render(t, src, map[string]any{"name": "Bob"},
		WithOpenDelimiter("["), WithCloseDelimiter("]"))
	if got != "Hello Bob!" {
		t.Errorf("custom delim: got %q", got)
	}
}

func TestStrictMode(t *testing.T) {
	src := "<%= locals.name %>"
	got := render(t, src, map[string]any{"name": "Z"}, WithStrict(true))
	if got != "Z" {
		t.Errorf("strict: got %q", got)
	}
}

func TestIncludeViaMapLoader(t *testing.T) {
	loader := NewMapLoader(map[string]string{
		"header.ejs": "<h1><%= title %></h1>",
	})
	src := "<%- include('header', { title: title }) %>!"
	got := render(t, src, map[string]any{"title": "Hi"}, WithLoader(loader))
	if got != "<h1>Hi</h1>!" {
		t.Errorf("include: got %q", got)
	}
}

func TestNestedInclude(t *testing.T) {
	loader := NewMapLoader(map[string]string{
		"outer.ejs": "[<%- include('inner', { v: v }) %>]",
		"inner.ejs": "<%= v * 2 %>",
	})
	out, err := Render("<%- include('outer', { v: 5 }) %>", map[string]any{}, WithLoader(loader))
	if err != nil {
		t.Fatal(err)
	}
	if out != "[10]" {
		t.Errorf("nested include: got %q", out)
	}
}

func TestRuntimeErrorSurfaces(t *testing.T) {
	_, err := Render("<%= notDefined.field %>", nil)
	if err == nil {
		t.Fatal("expected runtime error for property access on undefined")
	}
	if _, ok := err.(*RuntimeError); !ok {
		t.Errorf("expected *RuntimeError, got %T: %v", err, err)
	}
}

func TestSyntaxErrorUnterminated(t *testing.T) {
	_, err := FromString("<%= oops")
	if err == nil {
		t.Fatal("expected syntax error for unterminated tag")
	}
	if _, ok := err.(*SyntaxError); !ok {
		t.Errorf("expected *SyntaxError, got %T: %v", err, err)
	}
}

func TestReuseTemplate(t *testing.T) {
	tmpl, err := FromString("Hi <%= name %>")
	if err != nil {
		t.Fatal(err)
	}
	a, _ := tmpl.Execute(map[string]any{"name": "A"})
	b, _ := tmpl.Execute(map[string]any{"name": "B"})
	if a != "Hi A" || b != "Hi B" {
		t.Errorf("reuse: got %q, %q", a, b)
	}
}

// --- native interpreter coverage ---

func TestTemplateLiteral(t *testing.T) {
	src := "<%= `Hello ${name}, you are ${age * 2} in dog years` %>"
	got := render(t, src, map[string]any{"name": "Sam", "age": 5})
	if got != "Hello Sam, you are 10 in dog years" {
		t.Errorf("template literal: got %q", got)
	}
}

func TestTernaryAndLogical(t *testing.T) {
	src := "<%= n % 2 === 0 ? 'even' : 'odd' %>"
	if got := render(t, src, map[string]any{"n": 7}); got != "odd" {
		t.Errorf("ternary: got %q", got)
	}
}

func TestNullishAndOptionalChaining(t *testing.T) {
	src := "<%= user?.name ?? 'anon' %>"
	if got := render(t, src, map[string]any{"user": nil}); got != "anon" {
		t.Errorf("optional/nullish: got %q", got)
	}
	got := render(t, src, map[string]any{"user": map[string]any{"name": "Jo"}})
	if got != "Jo" {
		t.Errorf("optional/nullish present: got %q", got)
	}
}

func TestObjectLiteralAndKeys(t *testing.T) {
	src := "<% var o = { a: 1, b: 2, c: 3 } %><%= Object.keys(o).join(',') %>=<%= Object.values(o).join(',') %>"
	if got := render(t, src, nil); got != "a,b,c=1,2,3" {
		t.Errorf("object: got %q", got)
	}
}

func TestSpread(t *testing.T) {
	src := "<%= [...a, ...b].join('') %>"
	got := render(t, src, map[string]any{"a": []any{"1", "2"}, "b": []any{"3"}})
	if got != "123" {
		t.Errorf("spread: got %q", got)
	}
}

func TestMathAndJSON(t *testing.T) {
	src := `<%
  var nums = [1, 2, 3, 4, 5];
  var total = nums.reduce(function(a, b){ return a + b; }, 0);
-%>
sum=<%= total %>
max=<%= Math.max.apply(null, nums) %>
json=<%- JSON.stringify({ n: nums.length, total: total }) %>`
	got := render(t, src, nil)
	want := "sum=15\nmax=5\njson={\"n\":5,\"total\":15}"
	if got != want {
		t.Errorf("math/json: got %q want %q", got, want)
	}
}

func TestForOf(t *testing.T) {
	src := "<% for (var x of items) { %><%= x %>;<% } %>"
	got := render(t, src, map[string]any{"items": []any{"a", "b", "c"}})
	if got != "a;b;c;" {
		t.Errorf("for-of: got %q", got)
	}
}

func TestForIn(t *testing.T) {
	src := "<% for (var k in obj) { %><%= k %>=<%= obj[k] %>;<% } %>"
	got := render(t, src, map[string]any{"obj": map[string]any{"x": 1}})
	if got != "x=1;" {
		t.Errorf("for-in: got %q", got)
	}
}

func TestWhileAndBreak(t *testing.T) {
	src := "<% var i = 0; while (true) { if (i >= 3) break; %><%= i %><% i++; } %>"
	if got := render(t, src, nil); got != "012" {
		t.Errorf("while/break: got %q", got)
	}
}

func TestClosureCounter(t *testing.T) {
	src := `<%
  function makeCounter() {
    var n = 0;
    return function() { n = n + 1; return n; };
  }
  var c = makeCounter();
-%><%= c() %><%= c() %><%= c() %>`
	if got := render(t, src, nil); got != "123" {
		t.Errorf("closure: got %q", got)
	}
}

func TestStringMethods(t *testing.T) {
	src := "<%= '  Hello World  '.trim().toLowerCase().split(' ').join('-') %>"
	if got := render(t, src, nil); got != "hello-world" {
		t.Errorf("string methods: got %q", got)
	}
}

func TestRegexTest(t *testing.T) {
	src := "<%= /^\\d+$/.test(code) ? 'numeric' : 'mixed' %>"
	if got := render(t, src, map[string]any{"code": "12345"}); got != "numeric" {
		t.Errorf("regex: got %q", got)
	}
	if got := render(t, src, map[string]any{"code": "12a45"}); got != "mixed" {
		t.Errorf("regex mixed: got %q", got)
	}
}

func TestThrowSurfaces(t *testing.T) {
	_, err := Render("<% throw new Error('boom') %>", nil)
	if err == nil {
		t.Fatal("expected thrown error")
	}
	re, ok := err.(*RuntimeError)
	if !ok {
		t.Fatalf("expected *RuntimeError, got %T", err)
	}
	if !strings.Contains(re.Msg, "boom") {
		t.Errorf("error msg: got %q", re.Msg)
	}
}

func TestNumberFormatting(t *testing.T) {
	src := "<%= (3.14159).toFixed(2) %>|<%= (255).toString(16) %>|<%= parseInt('0xff') %>"
	if got := render(t, src, nil); got != "3.14|ff|255" {
		t.Errorf("number fmt: got %q", got)
	}
}

func TestStructLocals(t *testing.T) {
	type User struct {
		Name string `json:"name"`
		Age  int    `json:"age"`
	}
	src := "<%= user.name %> is <%= user.age %>"
	got := render(t, src, map[string]any{"user": User{Name: "Ada", Age: 36}})
	if got != "Ada is 36" {
		t.Errorf("struct locals: got %q", got)
	}
}
