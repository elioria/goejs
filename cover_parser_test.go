package goejs

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// This file drives statement coverage of the front-end and plumbing files to
// 100%: lexer.go, parser.go, token.go, template.go, template_parser.go,
// compiler.go, options.go, loader.go, errors.go, goejs.go.

// --- small helpers ---

// lexOK lexes src and fails if it errors.
func lexOK(t *testing.T, src string) []token {
	t.Helper()
	toks, err := lex(src)
	if err != nil {
		t.Fatalf("lex(%q) error: %v", src, err)
	}
	return toks
}

// parseExprOK parses a single JS expression source.
func parseExprOK(t *testing.T, src string) {
	t.Helper()
	if _, err := parseExpressionSource(src); err != nil {
		t.Fatalf("parseExpressionSource(%q) error: %v", src, err)
	}
}

// parseProgOK parses a JS program source.
func parseProgOK(t *testing.T, src string) {
	t.Helper()
	if _, err := parseProgram(src); err != nil {
		t.Fatalf("parseProgram(%q) error: %v", src, err)
	}
}

// expectSyntaxErr asserts that rendering src yields a *SyntaxError.
func expectSyntaxErr(t *testing.T, src string) {
	t.Helper()
	_, err := FromString(src)
	if err == nil {
		t.Fatalf("FromString(%q): expected error, got nil", src)
	}
	var se *SyntaxError
	if !errors.As(err, &se) {
		t.Fatalf("FromString(%q): expected *SyntaxError, got %T: %v", src, err, err)
	}
}

// =====================================================================
// token.go
// =====================================================================

func TestTokenString(t *testing.T) {
	if got := (token{typ: tEOF}).String(); got != "<eof>" {
		t.Errorf("EOF token String = %q, want <eof>", got)
	}
	if got := (token{typ: tIdent, val: "abc"}).String(); got != "abc" {
		t.Errorf("ident token String = %q, want abc", got)
	}
}

// =====================================================================
// lexer.go
// =====================================================================

func TestLexComments(t *testing.T) {
	// line comment (skipLineComment) and block comment (skipBlockComment).
	parseProgOK(t, "var a = 1; // trailing line comment\nvar b = 2;")
	parseProgOK(t, "var a /* block\ncomment */ = 1;")
	// block comment at very end of input (no newline after).
	parseProgOK(t, "var a = 1; // end")
}

func TestLexUnterminatedBlockComment(t *testing.T) {
	_, err := lex("var a = 1; /* never closed")
	var se *SyntaxError
	if !errors.As(err, &se) || !strings.Contains(se.Msg, "unterminated block comment") {
		t.Fatalf("expected unterminated block comment, got %v", err)
	}
}

func TestLexStringEscapes(t *testing.T) {
	// Cover every branch of decodeEscape via string literals.
	cases := map[string]string{
		`"\n"`:        "\n",
		`"\t"`:        "\t",
		`"\r"`:        "\r",
		`"\b"`:        "\b",
		`"\f"`:        "\f",
		`"\v"`:        "\v",
		`"\0"`:        "\x00",
		`"\x41"`:      "A",          // takeHex + parseHexRune ok (uppercase hex)
		`"\x1f"`:      "\x1f",       // takeHex + parseHexRune ok (lowercase hex)
		`"\xZZ"`:      "xZZ",        // invalid hex -> "x"+h (h=="")
		`"\u0041"`:    "A",          // \uNNNN ok
		`"\uZZZZ"`:    "uZZZZ",      // \uNNNN invalid -> "u"+h
		`"\u{1F600}"`: "\U0001F600", // \u{...} ok (uppercase)
		`"\u{1f4a9}"`: "\U0001F4A9", // \u{...} ok (lowercase hex)
		`"\u{ZZ}"`:    "",           // \u{...} invalid -> ""
		`"\q"`:        "q",          // default: arbitrary char
		"\"\\é\"":     "é",          // default: multibyte arbitrary char (é)
	}
	for src, want := range cases {
		toks := lexOK(t, src)
		if toks[0].typ != tString || toks[0].val != want {
			t.Errorf("lex(%q) = %q (typ %d), want %q", src, toks[0].val, toks[0].typ, want)
		}
	}
}

func TestLexStringTrailingBackslash(t *testing.T) {
	// Backslash as the final byte of input: decodeEscape is skipped (break).
	toks, err := lex(`"abc\`)
	// unterminated -> error
	if err == nil {
		_ = toks
		t.Fatalf("expected unterminated string error")
	}
}

func TestLexUnterminatedString(t *testing.T) {
	// newline inside string.
	if _, err := lex("\"abc\ndef\""); err == nil {
		t.Fatal("expected unterminated string (newline)")
	}
	// EOF inside string.
	if _, err := lex("\"abc"); err == nil {
		t.Fatal("expected unterminated string (eof)")
	}
}

func TestLexTemplateLiteral(t *testing.T) {
	// no interpolation -> emitted as tString (decodeTemplateNoInterp)
	toks := lexOK(t, "`hello\\nworld`")
	if toks[0].typ != tString || toks[0].val != "hello\nworld" {
		t.Errorf("plain template = %q typ %d", toks[0].val, toks[0].typ)
	}
	// no interpolation, no escapes -> decodeStringEscapes early return
	toks = lexOK(t, "`plain`")
	if toks[0].typ != tString || toks[0].val != "plain" {
		t.Errorf("plain template = %q", toks[0].val)
	}
	// with interpolation -> tTemplate
	toks = lexOK(t, "`a${1+1}b`")
	if toks[0].typ != tTemplate {
		t.Errorf("interp template typ = %d", toks[0].typ)
	}
	// escaped backtick / escaped char inside template, and backslash at end edge
	toks = lexOK(t, "`a\\`b`")
	if toks[0].typ != tString {
		t.Errorf("escaped-backtick template typ = %d", toks[0].typ)
	}
}

func TestLexUnterminatedTemplate(t *testing.T) {
	if _, err := lex("`never closed"); err == nil {
		t.Fatal("expected unterminated template literal")
	}
	// unterminated with a trailing backslash (escape at EOF branch)
	if _, err := lex("`abc\\"); err == nil {
		t.Fatal("expected unterminated template literal (escape eof)")
	}
}

func TestLexRegex(t *testing.T) {
	// regex with char class containing a slash, plus flags.
	toks := lexOK(t, "var re = /[a/b]x/gi;")
	found := false
	for _, tk := range toks {
		if tk.typ == tRegex {
			found = true
		}
	}
	if !found {
		t.Fatal("expected a regex token")
	}
	// escaped char inside regex
	parseProgOK(t, `var re = /a\/b/;`)
}

func TestLexRegexUnterminated(t *testing.T) {
	// regex broken by newline
	if _, err := lex("var re = /abc\n"); err == nil {
		t.Fatal("expected unterminated regex (newline)")
	}
	// regex broken by EOF
	if _, err := lex("var re = /abc"); err == nil {
		t.Fatal("expected unterminated regex (eof)")
	}
	// escaped backslash at EOF inside regex
	if _, err := lex("var re = /abc\\"); err == nil {
		t.Fatal("expected unterminated regex (escape eof)")
	}
}

func TestLexRegexAllowedContexts(t *testing.T) {
	// regex at start of input
	parseExprOK(t, "/abc/")
	// regex after keyword like return (program form)
	parseProgOK(t, "return /abc/;")
	// regex after an operator
	parseExprOK(t, "1 + /abc/.source.length")
	// regex after ( -> punct that allows regex
	parseExprOK(t, "(/abc/)")
	// division (NOT regex) after a number
	parseExprOK(t, "6 / 2")
	// division after identifier
	parseExprOK(t, "a / b")
	// division after ) -> regexAllowed false
	parseExprOK(t, "(a) / b")
	// after this/true/false/null/undefined -> division
	parseExprOK(t, "[true / 1, false / 1, null / 1, undefined / 1]")
}

func TestLexPunctuators(t *testing.T) {
	// Exercise long punctuators incl >>>= and ... and ?. etc.
	parseProgOK(t, "var a = 0; a >>>= 1;")
	parseExprOK(t, "[...arr]")
	parseExprOK(t, "a?.b")
	parseProgOK(t, "var a=1; a **= 2; a <<= 1; a >>= 1; a &&= 1; a ||= 1; a ??= 1;")
	parseExprOK(t, "a >>> b")
}

func TestLexUnexpectedChar(t *testing.T) {
	_, err := lex("var a = @;")
	var se *SyntaxError
	if !errors.As(err, &se) || !strings.Contains(se.Msg, "unexpected character") {
		t.Fatalf("expected unexpected character error, got %v", err)
	}
}

func TestLexPeekAtPastEnd(t *testing.T) {
	// A lone "0" at EOF makes lexNumber peekAt(1) read past the end (returns 0).
	toks := lexOK(t, "0")
	if toks[0].typ != tNumber {
		t.Fatalf("expected number, got typ %d", toks[0].typ)
	}
}

// =====================================================================
// parser.go
// =====================================================================

func TestParseStatements(t *testing.T) {
	progs := []string{
		";",                                  // empty statement
		"{ var a = 1; }",                     // block
		"var a = 1, b = 2;",                  // var with multiple decls
		"let a = 1; const b = 2;",            // let/const
		"if (a) b; else c;",                  // if/else
		"if (a) { b; }",                      // if no else
		"for (var i = 0; i < 10; i++) {}",    // classic for
		"for (;;) { break; }",                // empty classic for
		"for (var k in obj) {}",              // for-in with decl
		"for (var v of arr) {}",              // for-of with decl
		"for (k in obj) {}",                  // for-in no decl
		"for (v of arr) {}",                  // for-of no decl
		"while (a) { continue; }",            // while
		"do { a; } while (b);",               // do-while
		"function f(a, b) { return a + b; }", // function decl
		"return;",                            // bare return
		"return a;",                          // return value
		"throw new Error('x');",              // throw
		"break; continue;",                   // break/continue
		"a + b;",                             // expression statement
		"a;",                                 // simple expr stmt
	}
	for _, p := range progs {
		parseProgOK(t, p)
	}
}

func TestParseForClassicWithExprInit(t *testing.T) {
	parseProgOK(t, "for (i = 0; i < 3; i = i + 1) {}")
}

func TestParseExpressions(t *testing.T) {
	exprs := []string{
		"a = b",                   // assign
		"a += 1",                  // compound assign
		"a ? b : c",               // conditional
		"a || b && c ?? d",        // logical
		"a | b ^ c & d",           // bitwise
		"a == b != c === d !== e", // equality
		"a < b > c <= d >= e",     // relational
		"a instanceof B",          // instanceof
		"k in obj",                // in
		"a << b >> c >>> d",       // shifts
		"a + b - c",               // additive
		"a * b / c % d",           // multiplicative
		"a ** b ** c",             // exponent (right assoc)
		"!a",                      // unary not
		"-a", "+a", "~a",          // unary arithmetic
		"++a", "--a", // prefix update
		"a++", "a--", // postfix update
		"typeof a", "void a", "delete a.b", // keyword unary
		"new Foo()",                // new with args
		"new Foo",                  // new without args
		"new ns.Foo(1)",            // new with member callee
		"obj.a.b.c",                // member chain
		"obj['key']",               // computed member
		"fn(1, 2, 3)",              // call
		"fn(...args)",              // spread call
		"a?.b",                     // optional member
		"a?.()",                    // optional call
		"a?.[0]",                   // optional computed member
		"(a, b, c)",                // sequence
		"`x${a}y${b}z`",            // template
		"/re/g",                    // regex literal
		"[1, 2, , 4]",              // array with elision
		"[...a, 1]",                // array with spread
		"x => x + 1",               // single ident arrow concise
		"(x) => { return x; }",     // paren arrow block
		"(a, b = 1, ...rest) => a", // arrow default + rest params
		"() => 42",                 // arrow no params
		"this",                     // this
		"true", "false", "null", "undefined",
		"function () { return 1; }",      // anonymous function expr
		"function named() { return 1; }", // named function expr
		"0xFF + 0b101 + 0o17 + 1.5e3",    // number literals
	}
	for _, e := range exprs {
		parseExprOK(t, e)
	}
}

func TestParseObjectLiterals(t *testing.T) {
	exprs := []string{
		"({ a: 1 })",              // string-ish ident key
		"({ 'str': 1 })",          // string key
		"({ 42: 1 })",             // number key
		"({ [k]: 1 })",            // computed key
		"({ x })",                 // shorthand
		"({ m() { return 1; } })", // method shorthand
		"({ ...spread })",         // spread
		"({ if: 1 })",             // keyword as key
		"({ a: 1, b: 2, })",       // trailing comma
	}
	for _, e := range exprs {
		parseExprOK(t, e)
	}
}

func TestParseArrowVariants(t *testing.T) {
	// not-an-arrow paren expr followed by something else (matchParenArrow false)
	parseExprOK(t, "(a + b)")
	// paren that looks like params but is not arrow -> treated as grouped expr
	parseExprOK(t, "(a)")
	// nested parens not followed by =>
	parseExprOK(t, "((a))")
}

func TestParseSyntaxErrors(t *testing.T) {
	bad := []string{
		"<% if (a { %>x<% } %>",  // expected ) -> err in expectPunct via parseIf
		"<% var = 1; %>",         // bad var name
		"<% function f(1) {} %>", // bad param name
		"<% do { } %>",           // do without while
		"<%= ( %>",               // unterminated paren expr
		"<%= [1, %>",             // unterminated array
		"<%= {a: %>",             // unterminated object value
		"<%= @ %>",               // lex error -> unexpected character
		"<%= 1 2 %>",             // unexpected token after expression
		"<% { %>",                // unterminated block
		"<%= a. %>",              // hmm member needs ident; still parses ident=""? keep
	}
	for _, b := range bad {
		expectSyntaxErr(t, b)
	}
}

func TestParseInvalidObjectKey(t *testing.T) {
	// punctuator where a key is expected -> "invalid object key"
	_, err := parseExpressionSource("({ + : 1 })")
	var se *SyntaxError
	if !errors.As(err, &se) {
		t.Fatalf("expected SyntaxError for invalid object key, got %v", err)
	}
}

func TestParseInvalidShorthand(t *testing.T) {
	// computed key with no value and no method -> invalid shorthand
	_, err := parseExpressionSource("({ [k] })")
	var se *SyntaxError
	if !errors.As(err, &se) || !strings.Contains(se.Msg, "invalid shorthand") {
		t.Fatalf("expected invalid shorthand, got %v", err)
	}
}

func TestParseUnexpectedPrimary(t *testing.T) {
	_, err := parseExpressionSource("]")
	var se *SyntaxError
	if !errors.As(err, &se) || !strings.Contains(se.Msg, "unexpected token") {
		t.Fatalf("expected unexpected token, got %v", err)
	}
}

func TestParseExpressionSourceTrailing(t *testing.T) {
	// trailing semicolons skipped, then EOF expected.
	parseExprOK(t, "1 + 1;;;")
	// trailing junk after expression -> error
	_, err := parseExpressionSource("1 + 1 foo")
	var se *SyntaxError
	if !errors.As(err, &se) || !strings.Contains(se.Msg, "after expression") {
		t.Fatalf("expected after-expression error, got %v", err)
	}
}

func TestParseTemplateUnterminatedInterp(t *testing.T) {
	// splitTemplate unterminated ${}
	_, _, err := splitTemplate("`a${b")
	if err == nil {
		t.Fatal("expected unterminated ${} error from splitTemplate")
	}
	// reaching it through the parser path
	_, err = parseExpressionSource("`a${b`")
	if err == nil {
		t.Fatal("expected error for unterminated interp through parser")
	}
}

func TestParseNumberLiteralForms(t *testing.T) {
	cases := map[string]float64{
		"0xFF":   255,
		"0b1010": 10,
		"0o17":   15,
		"1_000":  1000,
		"3.14":   3.14,
		"1e3":    1000,
		"0X1A":   26,
		"0B11":   3,
		"0O10":   8,
	}
	for s, want := range cases {
		if got := parseNumberLiteral(s).(float64); got != want {
			t.Errorf("parseNumberLiteral(%q) = %v, want %v", s, got, want)
		}
	}
}

func TestParsePeekPastEnd(t *testing.T) {
	// for-in / for-of lookahead drives peek(1)/peek(2); a header where peek runs
	// near the end exercises the EOF-clamp branch in peek().
	parseProgOK(t, "for (x of y) {}")
	parseProgOK(t, "a")
}

// =====================================================================
// compiler.go
// =====================================================================

func TestCompilerJSStringLiteral(t *testing.T) {
	cases := []struct{ in, want string }{
		{`a"b`, `"a\"b"`},
		{`a\b`, `"a\\b"`},
		{"a\nb", `"a\nb"`},
		{"a\rb", `"a\rb"`},
		{"a\tb", `"a\tb"`},
		{"a\x01b", `"a\u0001b"`}, // control char < 0x20
		{"plain", `"plain"`},
		{"caf\u00e9", "\"caf\u00e9\""}, // unicode rune passthrough
	}
	for _, c := range cases {
		if got := jsStringLiteral(c.in); got != c.want {
			t.Errorf("jsStringLiteral(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestCompilerStripTrailingSemi(t *testing.T) {
	if got := stripTrailingSemi("  foo ;  "); got != "foo" {
		t.Errorf("stripTrailingSemi = %q", got)
	}
	if got := stripTrailingSemi("foo"); got != "foo" {
		t.Errorf("stripTrailingSemi no-semi = %q", got)
	}
}

func TestCompilerAllSegModes(t *testing.T) {
	// text, escaped, raw, eval, comment, plus empty-text skip.
	src := "head <%= name %> mid <%- raw %> <% var x = 1; %><%# dropped %>tail"
	out, err := Render(src, map[string]any{"name": "A", "raw": "B"})
	if err != nil {
		t.Fatalf("render error: %v", err)
	}
	if !strings.Contains(out, "head ") || !strings.Contains(out, "tail") {
		t.Errorf("unexpected output: %q", out)
	}
	// Empty text segment skip: adjacent tags with empty literal between.
	if _, err := FromString("<% var a = 1; %><%= a %>"); err != nil {
		t.Fatalf("adjacent tags error: %v", err)
	}
}

// =====================================================================
// options.go
// =====================================================================

func TestOptionSetters(t *testing.T) {
	o := DefaultOptions()
	esc := func(s string) string { return s }
	ld := NewMapLoader(map[string]string{})
	opts := []Option{
		WithDelimiter("?"),
		WithOpenDelimiter("["),
		WithCloseDelimiter("]"),
		WithLocalsName("data"),
		WithWith(false),
		WithRmWhitespace(true),
		WithStrict(true),
		WithEscapeFunc(esc),
		WithLoader(ld),
		WithFilename("tmpl.ejs"),
	}
	for _, fn := range opts {
		fn(&o)
	}
	if o.Delimiter != "?" || o.OpenDelimiter != "[" || o.CloseDelimiter != "]" {
		t.Errorf("delimiter setters failed: %+v", o)
	}
	if o.LocalsName != "data" || o.With != false || !o.RmWhitespace || !o.Strict {
		t.Errorf("flag setters failed: %+v", o)
	}
	if o.EscapeFunc == nil || o.Loader == nil || o.Filename != "tmpl.ejs" {
		t.Errorf("func/loader/filename setters failed: %+v", o)
	}
}

func TestOptionsNormalizeDefaults(t *testing.T) {
	// Every empty field gets a default; Strict implies With=false.
	o := Options{Strict: true}
	o.normalize()
	if o.Delimiter != "%" || o.OpenDelimiter != "<" || o.CloseDelimiter != ">" {
		t.Errorf("normalize delimiters: %+v", o)
	}
	if o.LocalsName != "locals" {
		t.Errorf("normalize LocalsName: %q", o.LocalsName)
	}
	if o.EscapeFunc == nil {
		t.Error("normalize EscapeFunc nil")
	}
	if o.With != false {
		t.Error("Strict should imply With=false")
	}
}

func TestOptionsOpenClose(t *testing.T) {
	o := DefaultOptions()
	if o.open() != "<%" || o.close() != "%>" {
		t.Errorf("open/close = %q / %q", o.open(), o.close())
	}
}

func TestHTMLEscape(t *testing.T) {
	got := HTMLEscape(`<a href="x">&'`)
	want := `&lt;a href=&#34;x&#34;&gt;&amp;&#39;`
	if got != want {
		t.Errorf("HTMLEscape = %q, want %q", got, want)
	}
}

// =====================================================================
// template_parser.go
// =====================================================================

func TestTemplateParserWhitespaceControl(t *testing.T) {
	// <%_ slurp before, _%> slurp after
	out, err := Render("a   \n<%_ var x = 1; _%>   \nb", nil)
	if err != nil {
		t.Fatalf("slurp render error: %v", err)
	}
	_ = out
	// -%> trims one following newline (\n)
	out, err = Render("<% var x=1; -%>\nNEXT", nil)
	if err != nil {
		t.Fatalf("trim newline render error: %v", err)
	}
	if strings.HasPrefix(out, "\n") {
		t.Errorf("-%%> did not trim newline: %q", out)
	}
}

func TestTemplateParserTrimOneNewlineCRLF(t *testing.T) {
	// trimOneNewline with \r\n
	if got := trimOneNewline("\r\nrest"); got != "rest" {
		t.Errorf("trimOneNewline CRLF = %q", got)
	}
	// with \n
	if got := trimOneNewline("\nrest"); got != "rest" {
		t.Errorf("trimOneNewline LF = %q", got)
	}
	// neither -> unchanged
	if got := trimOneNewline("rest"); got != "rest" {
		t.Errorf("trimOneNewline none = %q", got)
	}
}

func TestTemplateParserRmWhitespace(t *testing.T) {
	out, err := Render("  line1  \n\t line2 \t\nlast", nil, WithRmWhitespace(true))
	if err != nil {
		t.Fatalf("rmWhitespace render error: %v", err)
	}
	if strings.Contains(out, "  ") {
		t.Errorf("rmWhitespace left double space: %q", out)
	}
}

func TestTemplateParserLiteralDelimiters(t *testing.T) {
	// <%% -> "<%" and %%> -> "%>"
	out, err := Render("a <%% b %%> c", nil)
	if err != nil {
		t.Fatalf("literal delim render error: %v", err)
	}
	if out != "a <% b %> c" {
		t.Errorf("literal delim = %q", out)
	}
}

func TestTemplateParserComment(t *testing.T) {
	out, err := Render("a<%# this is dropped %>b", nil)
	if err != nil {
		t.Fatalf("comment render error: %v", err)
	}
	if out != "ab" {
		t.Errorf("comment not dropped: %q", out)
	}
}

func TestTemplateParserCustomDelimiters(t *testing.T) {
	out, err := Render("[? var x = 'hi'; ?][?= x ?]", nil,
		WithOpenDelimiter("["), WithCloseDelimiter("]"), WithDelimiter("?"))
	if err != nil {
		t.Fatalf("custom delim render error: %v", err)
	}
	if out != "hi" {
		t.Errorf("custom delim = %q", out)
	}
}

func TestTemplateParserUnterminatedTag(t *testing.T) {
	_, err := FromString("a <% var x = 1 ")
	var se *SyntaxError
	if !errors.As(err, &se) || !strings.Contains(se.Msg, "matching close delimiter") {
		t.Fatalf("expected unterminated tag, got %v", err)
	}
}

func TestTemplateParserLitCloseInsideTag(t *testing.T) {
	// %%> inside an eval tag exercises the litClose branch within parseTagSegment.
	out, err := Render("<% var s = '%%>'; %><%= s %>", nil)
	if err != nil {
		t.Fatalf("litClose-in-tag render error: %v", err)
	}
	_ = out
}

// =====================================================================
// errors.go
// =====================================================================

func TestSyntaxErrorError(t *testing.T) {
	// with File + Line
	e := &SyntaxError{Msg: "boom", Line: 3, Col: 4, File: "a.ejs"}
	if got := e.Error(); !strings.Contains(got, "a.ejs:3:4") || !strings.Contains(got, "boom") {
		t.Errorf("with file+line: %q", got)
	}
	// without File but with Line
	e = &SyntaxError{Msg: "boom", Line: 3, Col: 4}
	if got := e.Error(); strings.Contains(got, ".ejs") || !strings.Contains(got, "3:4") {
		t.Errorf("with line no file: %q", got)
	}
	// without Line
	e = &SyntaxError{Msg: "boom"}
	if got := e.Error(); !strings.Contains(got, "syntax error: boom") {
		t.Errorf("no line: %q", got)
	}
}

func TestRuntimeErrorError(t *testing.T) {
	e := &RuntimeError{Msg: "bad", File: "x.ejs"}
	if got := e.Error(); !strings.Contains(got, "in x.ejs") || !strings.Contains(got, "bad") {
		t.Errorf("with file: %q", got)
	}
	e = &RuntimeError{Msg: "bad"}
	if got := e.Error(); strings.Contains(got, " in ") || !strings.Contains(got, "runtime error: bad") {
		t.Errorf("no file: %q", got)
	}
}

// =====================================================================
// loader.go
// =====================================================================

func TestMapLoaderLoad(t *testing.T) {
	ld := NewMapLoader(map[string]string{
		"plain":       "PLAIN",
		"withext.ejs": "WITHEXT",
		"dir/part":    "DIRPART",
		"dir/sib.ejs": "DIRSIB",
	})
	// candidate: name (plain, exact)
	if src, res, err := ld.Load("", "plain"); err != nil || src != "PLAIN" || res != "plain" {
		t.Errorf("plain: %q %q %v", src, res, err)
	}
	// candidate: name + .ejs
	if src, _, err := ld.Load("", "withext"); err != nil || src != "WITHEXT" {
		t.Errorf("withext: %q %v", src, err)
	}
	// candidate: join(base,name) where from sets base; ./ prefix strip
	if src, _, err := ld.Load("dir/index.ejs", "./part"); err != nil || src != "DIRPART" {
		t.Errorf("dir/part: %q %v", src, err)
	}
	// candidate: join(base,name)+.ejs
	if src, _, err := ld.Load("dir/index.ejs", "sib"); err != nil || src != "DIRSIB" {
		t.Errorf("dir/sib: %q %v", src, err)
	}
	// not found -> RuntimeError
	_, _, err := ld.Load("", "missing")
	var re *RuntimeError
	if !errors.As(err, &re) {
		t.Errorf("expected RuntimeError for missing, got %v", err)
	}
}

func TestFileLoaderLoad(t *testing.T) {
	dir := t.TempDir()
	// file in root, included by ext-append
	if err := os.WriteFile(filepath.Join(dir, "main.ejs"), []byte("MAIN"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "part.ejs"), []byte("PART"), 0o644); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "leaf.ejs"), []byte("LEAF"), 0o644); err != nil {
		t.Fatal(err)
	}

	ld := NewFileLoader(dir)

	// ext append, relative to root (from empty)
	if src, res, err := ld.Load("", "main"); err != nil || src != "MAIN" {
		t.Errorf("main: %q %q %v", src, res, err)
	}
	// relative to `from` directory
	from := filepath.Join(sub, "index.ejs")
	if src, _, err := ld.Load(from, "leaf"); err != nil || src != "LEAF" {
		t.Errorf("leaf relative to from: %q %v", src, err)
	}
	// retry-against-root fallback: from points to sub/, name resolves only at root
	if src, _, err := ld.Load(from, "part"); err != nil || src != "PART" {
		t.Errorf("part fallback to root: %q %v", src, err)
	}
	// absolute path
	abs := filepath.Join(dir, "main.ejs")
	if src, _, err := ld.Load("", abs); err != nil || src != "MAIN" {
		t.Errorf("absolute: %q %v", src, err)
	}
	// not found -> error
	if _, _, err := ld.Load("", "nope"); err == nil {
		t.Error("expected not-found error")
	}
}

func TestFileLoaderEmptyRootAndExt(t *testing.T) {
	// Root=="" and Ext=="" branches use defaults "." and ".ejs".
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "z.ejs"), []byte("Z"), 0o644); err != nil {
		t.Fatal(err)
	}
	ld := &FileLoader{} // empty Root and Ext
	abs := filepath.Join(dir, "z.ejs")
	if src, _, err := ld.Load("", abs); err != nil || src != "Z" {
		t.Errorf("empty-root loader abs: %q %v", src, err)
	}
}

// =====================================================================
// template.go
// =====================================================================

func TestTemplateSourceAndFromString(t *testing.T) {
	tmpl, err := FromString("Hello <%= name %>")
	if err != nil {
		t.Fatal(err)
	}
	if tmpl.Source() == "" {
		t.Error("Source() empty")
	}
}

func TestFromFileAndRenderFile(t *testing.T) {
	dir := t.TempDir()
	header := filepath.Join(dir, "header.ejs")
	page := filepath.Join(dir, "page.ejs")
	if err := os.WriteFile(header, []byte("[<%= title %>]"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(page, []byte("<%- include('header', { title: title }) %> body"), 0o644); err != nil {
		t.Fatal(err)
	}

	// FromFile + Execute, with an include of another file.
	tmpl, err := FromFile(page)
	if err != nil {
		t.Fatalf("FromFile error: %v", err)
	}
	out, err := tmpl.Execute(map[string]any{"title": "T"})
	if err != nil {
		t.Fatalf("Execute error: %v", err)
	}
	if !strings.Contains(out, "[T]") || !strings.Contains(out, "body") {
		t.Errorf("include output = %q", out)
	}

	// RenderFile success
	out, err = RenderFile(page, map[string]any{"title": "RF"})
	if err != nil {
		t.Fatalf("RenderFile error: %v", err)
	}
	if !strings.Contains(out, "[RF]") {
		t.Errorf("RenderFile out = %q", out)
	}

	// RenderFile error: missing file
	if _, err := RenderFile(filepath.Join(dir, "ghost.ejs"), nil); err == nil {
		t.Error("expected RenderFile error for missing file")
	}
	// FromFile error: missing file
	if _, err := FromFile(filepath.Join(dir, "ghost.ejs")); err == nil {
		t.Error("expected FromFile error for missing file")
	}
}

func TestTemplateWrapErrThrownValue(t *testing.T) {
	// A thrown JS Error -> RuntimeError with Value set.
	_, err := Render("<% throw new Error('boom'); %>", nil)
	var re *RuntimeError
	if !errors.As(err, &re) {
		t.Fatalf("expected RuntimeError, got %T %v", err, err)
	}
	if re.Value == nil {
		t.Error("expected thrown Value to be set")
	}
}

func TestTemplateWrapErrPlainGoError(t *testing.T) {
	// include load failure surfaces as a plain Go error wrapped to RuntimeError.
	ld := NewMapLoader(map[string]string{}) // empty -> include not found
	_, err := Render("<%- include('missing') %>", nil, WithLoader(ld))
	var re *RuntimeError
	if !errors.As(err, &re) {
		t.Fatalf("expected RuntimeError, got %T %v", err, err)
	}
}

func TestInstallRuntimeIncludeNoLoader(t *testing.T) {
	// include() with NO loader configured -> error path in renderInclude.
	_, err := Render("<%- include('x') %>", nil)
	var re *RuntimeError
	if !errors.As(err, &re) {
		t.Fatalf("expected RuntimeError (no loader), got %T %v", err, err)
	}
}

func TestInstallRuntimeIncludeWithData(t *testing.T) {
	ld := NewMapLoader(map[string]string{
		"greet": "Hi <%= who %>",
	})
	out, err := Render("<%- include('greet', { who: 'X' }) %>", nil, WithLoader(ld))
	if err != nil {
		t.Fatalf("include with data error: %v", err)
	}
	if out != "Hi X" {
		t.Errorf("include with data = %q", out)
	}
}

func TestRenderIncludeSubCompileError(t *testing.T) {
	// Sub-template has a syntax error -> renderInclude returns it.
	ld := NewMapLoader(map[string]string{
		"broken": "<%= ( %>",
	})
	_, err := Render("<%- include('broken') %>", nil, WithLoader(ld))
	if err == nil {
		t.Fatal("expected error from broken include")
	}
}

func TestRenderIncludeLoaderError(t *testing.T) {
	// Loader returns error for a present-but-unfound include.
	ld := NewMapLoader(map[string]string{"other": "x"})
	_, err := Render("<%- include('nope') %>", nil, WithLoader(ld))
	if err == nil {
		t.Fatal("expected error from missing include")
	}
}

func TestFromStringWithJSError(t *testing.T) {
	// JS-parse error after template parse, with Filename set -> File propagated.
	_, err := FromString("<%= 1 2 %>", WithFilename("f.ejs"))
	var se *SyntaxError
	if !errors.As(err, &se) {
		t.Fatalf("expected SyntaxError, got %v", err)
	}
	if se.File != "f.ejs" {
		t.Errorf("expected File=f.ejs, got %q", se.File)
	}
}

func TestFromStringWithTemplateParseError(t *testing.T) {
	// Template-parse error (unterminated tag), with Filename set.
	_, err := FromString("a <% unterminated", WithFilename("g.ejs"))
	var se *SyntaxError
	if !errors.As(err, &se) {
		t.Fatalf("expected SyntaxError, got %v", err)
	}
	if se.File != "g.ejs" {
		t.Errorf("expected File=g.ejs, got %q", se.File)
	}
}

// =====================================================================
// goejs.go
// =====================================================================

func TestRenderSuccessAndError(t *testing.T) {
	out, err := Render("Hi <%= n %>", map[string]any{"n": 1})
	if err != nil || out != "Hi 1" {
		t.Errorf("Render success: %q %v", out, err)
	}
	// FromString error path inside Render
	if _, err := Render("<%= ( %>", nil); err == nil {
		t.Error("expected Render error")
	}
}

// =====================================================================
// parser.go — error-propagation arms
// =====================================================================

// expectParseProgErr asserts parseProgram(src) errors (drives nested error arms).
func expectParseProgErr(t *testing.T, src string) {
	t.Helper()
	if _, err := parseProgram(src); err == nil {
		t.Errorf("parseProgram(%q): expected error, got nil", src)
	}
}

// expectParseExprErr asserts parseExpressionSource(src) errors.
func expectParseExprErr(t *testing.T, src string) {
	t.Helper()
	if _, err := parseExpressionSource(src); err == nil {
		t.Errorf("parseExpressionSource(%q): expected error, got nil", src)
	}
}

// TestParseErrorArms feeds malformed JS so the "if err != nil { return ... }"
// propagation arms and the explicit SyntaxError returns are all exercised. A
// trailing "@" is an unexpected character (lex error); "]" / EOF in expression
// position is an unexpected-primary error; both bubble up through whichever
// construct encloses them.
func TestParseErrorArms(t *testing.T) {
	// Each input lexes cleanly but fails at a specific parser arm. A bare ";",
	// "]", "}", ")" or truncation in expression position is an unexpected primary
	// token; placing one inside a construct makes that construct's nested parse
	// fail so the surrounding "if err != nil { return ... }" arm runs.
	progs := []string{
		"{ ] }",                 // parseBlock: inner stmt error (170)
		"var a = ;",             // parseVarDecls: init error (204)
		"if a",                  // parseIf: missing ( (219)
		"if (;) a;",             // parseIf: test error (223)
		"if (a b) c;",           // parseIf: missing ) (226)
		"if (a) ];",             // parseIf: cons error (230)
		"if (a) b; else ];",     // parseIf: alt error (237)
		"for a",                 // parseFor: missing ( (246)
		"for (var x of ;) {}",   // for-of: source error (259)
		"for (var x of y b) {}", // for-of: missing ) (262)
		"for (var x of y) ]",    // for-of: body error (266)
		"for (x of ;) {}",       // for-of no-decl: source error (275)
		"for (x of y b) {}",     // for-of no-decl: missing ) (278)
		"for (x of y) ]",        // for-of no-decl: body error (282)
		"for (var i = ;;) {}",   // classic for: var init error (294)
		"for (]; ;) {}",         // classic for: expr init error (300)
		"for (a b ;) {}",        // classic for: missing first ; (306)
		"for (; ]; ) {}",        // classic for: test error (313)
		"for (;a b) {}",         // classic for: missing second ; (317)
		"for (;; ]) {}",         // classic for: update error (324)
		"for (;;a b) {}",        // classic for: missing ) (328)
		"for (;;) ]",            // classic for: body error (332)
		"while a",               // parseWhile: missing ( (340)
		"while (;) a;",          // parseWhile: test error (344)
		"while (a b) c;",        // parseWhile: missing ) (347)
		"while (a) ];",          // parseWhile: body error (351)
		"do ] while (a);",       // parseDoWhile: body error (360)
		"do a; while b",         // parseDoWhile: missing ( (368)
		"do a; while (;);",      // parseDoWhile: test error (372)
		"do a; while (a b);",    // parseDoWhile: missing ) (375)
		"return ];",             // parseReturn: value error (388)
		"throw ];",              // parseThrow: value error (399)
		"function 1() {}",       // parseFuncDecl: missing name (409)
		"function f() x }",      // parseFuncRest: missing { (427)
		"function f() { ] }",    // parseFuncRest: body stmt error (433)
		"function f() { a",      // parseFuncRest: missing } (440)
		"function f x {}",       // parseParams: missing ( (448)
		"function f(a = ) {}",   // parseParams: default error (465)
		"function f(a b) {}",    // parseParams: missing ) (475)
		"a, ;",                  // parseExpression: sequence elem error (492)
		"a = ;",                 // parseAssign: RHS error (524)
		"a ? ] : b;",            // parseConditional: cons error (540)
		"a ? b c;",              // parseConditional: missing : (543)
		"a ? b : ];",            // parseConditional: alt error (547)
		"a + ;",                 // parseBinary: RHS error (597)
		"!;",                    // parseUnary: arg error (617)
		"++;",                   // parseUnary: update arg error (624)
		"typeof ;",              // parseUnary: keyword arg error (635)
		"new ;",                 // parseNew: callee error (649)
		"new Foo(]);",           // parseNew: args error (655)
		"new a[]();",            // parseMemberOnly: computed index error (680)
		"new a[b ();",           // parseMemberOnly: missing ] (683)
		"a?.[];",                // parseCallTail: optional computed error (732)
		"a?.[b ;",               // parseCallTail: optional computed missing ] (735)
		"a[];",                  // parseCallTail: computed error (747)
		"a[b ;",                 // parseCallTail: computed missing ] (750)
		"fn(]);",                // parseArgs: arg error (775)
		"[)];",                  // parseArrayLiteral: elem error (877)
		"[a b;",                 // parseArrayLiteral: missing ] (892)
		"({ a: ) });",           // parseObjectLiteral: value error (906)
		"({ [k]: ) });",         // parseObjectLiteral: computed value error (921)
		"({ [k b] });",          // parseObjectLiteral: computed key missing ] (924)
		"({ m() { ] } });",      // parseObjectLiteral: method body error (955)
		"({ a: 1 b );",          // parseObjectLiteral: missing } (972)
		"( );",                  // parseParenOrArrow: inner error (854)
		"(a b;",                 // parseParenOrArrow: missing ) (858)
	}
	for _, p := range progs {
		expectParseProgErr(t, p)
	}
}

// TestParseArrowErrorArms drives tryParseArrow / finishArrow / matchParenArrow.
func TestParseArrowErrorArms(t *testing.T) {
	// single-ident arrow with bad concise body (finishArrow expr error 1068)
	expectParseExprErr(t, "x => @")
	// single-ident arrow with bad block body (finishArrow block stmt error 1054)
	expectParseExprErr(t, "x => { @ }")
	// single-ident arrow block missing } (1061)
	expectParseExprErr(t, "x => { a ")
	// paren-arrow params parse error -> tryParseArrow restores pos, returns err (1000)
	expectParseExprErr(t, "(a = @) => a")
	// paren-arrow with rest param default attempt etc.
	parseExprOK(t, "(a, ...b) => a")
	// matchParenArrow that is NOT an arrow (followed by something else) -> false (1045)
	parseExprOK(t, "(a + b) * 2")
	// concise body arrow that parses fine (finishArrow expr ok 1068)
	parseExprOK(t, "x => y => x + y")
}

// TestParsePrimaryKeywordErr drives parseFuncRest reached from parsePrimary as a
// function expression with a malformed body.
func TestParsePrimaryFuncExprErr(t *testing.T) {
	expectParseExprErr(t, "function () { @ }")
	expectParseExprErr(t, "function () @ }")
}

// TestParseTemplateInterpError covers parseTemplate's inner-expression parse
// error arm (1082) and the splitTemplate error arm (1076).
func TestParseTemplateInterpError(t *testing.T) {
	// interpolated expression itself is malformed
	expectParseExprErr(t, "`a${@}b`")
	// unterminated ${ -> splitTemplate error wrapped (1076)
	expectParseExprErr(t, "`a${b`")
}

// TestSplitTemplateEscapeAtEnd covers splitTemplate's escape branch (1139) and
// nested-brace depth tracking (1152).
func TestSplitTemplateBranches(t *testing.T) {
	// escape inside quasi (1139)
	q, e, err := splitTemplate("`a\\nb${x}`")
	if err != nil {
		t.Fatalf("splitTemplate escape err: %v", err)
	}
	if len(q) != 2 || len(e) != 1 {
		t.Fatalf("splitTemplate escape shape: q=%v e=%v", q, e)
	}
	// nested braces in interpolation (1152 depth++ for '{')
	_, e2, err := splitTemplate("`${ {a:1}.a }`")
	if err != nil || len(e2) != 1 {
		t.Fatalf("splitTemplate nested brace: e=%v err=%v", e2, err)
	}
}

// TestParseRemainingArms covers the last reachable parser/lexer branches.
func TestParseRemainingArms(t *testing.T) {
	// peek() past end (parser.go:63): a truncated for-header forces peek(2) to
	// run beyond the token slice and return the clamped EOF token.
	expectParseProgErr(t, "for (var")

	// new with computed member then call: new a[0]() builds the computed
	// memberExpr at line 686 inside parseMemberOnly, then a call tail.
	parseExprOK(t, "new a[0]()")

	// optional call with bad args -> parseCallTail ?.( args error (725)
	expectParseExprErr(t, "a?.(])")

	// optional computed member ok: a?.[0] (already), plus chained
	parseExprOK(t, "a?.[0]?.[1]")

	// array spread element error (877)
	expectParseExprErr(t, "[...]")

	// call spread arg error -> parseArgs spread branch (775)
	expectParseExprErr(t, "fn(...])")

	// object spread value error (906)
	expectParseExprErr(t, "({ ... })")

	// object computed key parse error (921): "[" then bad key body
	expectParseExprErr(t, "({ [] : 1 })")

	// object computed key value error: key parses, value missing
	expectParseExprErr(t, "({ [k]: })")

	// tryParseArrow: params parse error after matchParenArrow matched (1000)
	expectParseExprErr(t, "(a, =) => a")

	// tryParseArrow: looks like (params) but NOT followed by => after reparse,
	// so falls back to grouped-expression path.
	parseExprOK(t, "(a, b)")

	// finishArrow block-body stmt error (1054) and concise-body error (1068)
	expectParseExprErr(t, "() => { ] }")
	expectParseExprErr(t, "() => ]")

	// parseTemplate inner-expr parse error (1082)
	expectParseExprErr(t, "`a${]}b`")
	// parseTemplate splitTemplate-error arm (1076): lexes as a template token but
	// the interpolation braces are unbalanced for splitTemplate.
	expectParseExprErr(t, "`${ {a:1 }`")
}

// TestDecodeStringEscapesTrailingBackslash directly exercises the break arm
// (lexer.go:463) where a lone backslash ends the input. This path is not
// reachable via the normal template flow (callers never pass a dangling
// backslash), so it is covered with a white-box call in-package.
func TestDecodeStringEscapesTrailingBackslash(t *testing.T) {
	if got := decodeStringEscapes("abc\\"); got != "abc" {
		t.Errorf("decodeStringEscapes trailing backslash = %q, want %q", got, "abc")
	}
	// also the no-backslash early-return path
	if got := decodeStringEscapes("plain"); got != "plain" {
		t.Errorf("decodeStringEscapes plain = %q", got)
	}
}

// =====================================================================
// template.go — remaining branches (white-box)
// =====================================================================

// TestFromFileWithOption drives the option loop in FromFile (line 52).
func TestFromFileWithOption(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "p.ejs")
	if err := os.WriteFile(f, []byte("hi <%= n %>"), 0o644); err != nil {
		t.Fatal(err)
	}
	tmpl, err := FromFile(f, WithLocalsName("ctx"))
	if err != nil {
		t.Fatalf("FromFile with option error: %v", err)
	}
	out, err := tmpl.Execute(map[string]any{"n": 1})
	if err != nil || !strings.Contains(out, "hi 1") {
		t.Errorf("FromFile-option execute: %q %v", out, err)
	}
}

// TestExecuteNilEscapeFunc covers the escapeFn==nil fallback in Execute (line
// 80). A Template constructed directly (bypassing normalize) has no EscapeFunc,
// so Execute installs HTMLEscape.
func TestExecuteNilEscapeFunc(t *testing.T) {
	prog, err := parseProgram(`__append(__escape("<b>"));`)
	if err != nil {
		t.Fatal(err)
	}
	// opts has a zero EscapeFunc on purpose.
	tmpl := &Template{opts: Options{LocalsName: "locals", With: true}, prog: prog}
	out, err := tmpl.Execute(nil)
	if err != nil {
		t.Fatalf("Execute nil-escape error: %v", err)
	}
	if out != "&lt;b&gt;" {
		t.Errorf("Execute nil-escape = %q, want escaped", out)
	}
}

// TestWrapErrPlainGoError covers wrapErr's non-thrown branch (line 117) with a
// direct in-package call: the runtime's defensive Go errors (unhandled
// statement/expression) take this path, which templates cannot reach normally.
func TestWrapErrPlainGoError(t *testing.T) {
	tmpl := &Template{name: "w.ejs"}
	err := tmpl.wrapErr(errPlain("boom"))
	var re *RuntimeError
	if !errors.As(err, &re) {
		t.Fatalf("expected RuntimeError, got %T", err)
	}
	if re.File != "w.ejs" || re.Msg != "boom" || re.Value != nil {
		t.Errorf("wrapErr plain = %+v", re)
	}
}

// errPlain is a minimal non-thrown error.
type errPlain string

func (e errPlain) Error() string { return string(e) }

// TestRuntimeAppendEscapeNoArgs covers __append / __escape called with zero
// arguments (template.go lines 123 and 133).
func TestRuntimeAppendEscapeNoArgs(t *testing.T) {
	// __append() with no args returns undefined and appends nothing.
	out, err := Render(`<% __append(); %>X`, nil)
	if err != nil || out != "X" {
		t.Errorf("__append() no-arg: %q %v", out, err)
	}
	// __escape() with no args returns "".
	out, err = Render(`<%= __escape() %>Y`, nil)
	if err != nil || out != "Y" {
		t.Errorf("__escape() no-arg: %q %v", out, err)
	}
}

// =====================================================================
// template_parser.go — remaining branch
// =====================================================================

// TestTagAtEOFDefaultMode covers the else-branch in parseTagSegment (line 112)
// where the open delimiter sits at the very end of input with no mode char
// after it. The tag is then unterminated, yielding a SyntaxError.
func TestTagAtEOFDefaultMode(t *testing.T) {
	_, err := FromString("abc<%")
	var se *SyntaxError
	if !errors.As(err, &se) {
		t.Fatalf("expected SyntaxError for tag at EOF, got %v", err)
	}
}

// =====================================================================
// parser.go — white-box coverage of defensive guards
// =====================================================================
//
// These three guards are not reachable through lex()-produced token streams
// (their callers always satisfy the precondition, and peek's EOF clamp can
// never trigger because EOF always occupies the final slot). They are covered
// by constructing a jsParser over a hand-built token slice in-package.

func TestPeekClampPastEnd(t *testing.T) {
	p := &jsParser{toks: []token{{typ: tIdent, val: "a"}, {typ: tEOF}}}
	got := p.peek(5) // index far past the end -> clamped EOF (parser.go:63)
	if got.typ != tEOF {
		t.Errorf("peek past end typ = %d, want tEOF", got.typ)
	}
}

func TestParseBlockMissingBrace(t *testing.T) {
	// Call parseBlock directly with a non-"{" current token (parser.go:164).
	p := &jsParser{toks: []token{{typ: tIdent, val: "a"}, {typ: tEOF}}}
	if _, err := p.parseBlock(); err == nil {
		t.Error("parseBlock without { expected error")
	}
}

func TestParseArgsMissingParen(t *testing.T) {
	// Call parseArgs directly with a non-"(" current token (parser.go:767).
	p := &jsParser{toks: []token{{typ: tIdent, val: "a"}, {typ: tEOF}}}
	if _, err := p.parseArgs(); err == nil {
		t.Error("parseArgs without ( expected error")
	}
}
