package goejs

import (
	"math"
	"testing"
)

// rEq renders src with no locals and asserts the output equals want.
func rEq(t *testing.T, src, want string) {
	t.Helper()
	got, err := Render(src, nil)
	if err != nil {
		t.Errorf("Render(%q) error: %v", src, err)
		return
	}
	if got != want {
		t.Errorf("Render(%q) = %q, want %q", src, got, want)
	}
}

// rErr asserts that rendering src fails.
func rErr(t *testing.T, src string) {
	t.Helper()
	if _, err := Render(src, nil); err == nil {
		t.Errorf("Render(%q): expected error, got nil", src)
	}
}

// =====================  builtins.go  =====================

// --- installGlobals closure bodies (isNaN/isFinite/encodeURIComponent) ---

func TestGlobalNumberPredicates(t *testing.T) {
	rEq(t, `<%= isNaN(NaN) %>`, "true")
	rEq(t, `<%= isNaN(3) %>`, "false")
	rEq(t, `<%= isFinite(3) %>`, "true")
	rEq(t, `<%= isFinite(Infinity) %>`, "false")
	rEq(t, `<%= isFinite(NaN) %>`, "false")
}

func TestGlobalEncodeURIComponentJS(t *testing.T) {
	rEq(t, `<%= encodeURIComponent('a b/c') %>`, "a%20b%2Fc")
}

func TestGlobalConstants(t *testing.T) {
	rEq(t, `<%= Infinity %>`, "Infinity")
	rEq(t, `<%= undefined %>`, "")
}

// --- Math object ---

func TestMathConstants(t *testing.T) {
	m := mathObject()
	for _, k := range []string{"PI", "E", "LN2", "LN10", "SQRT2"} {
		if _, ok := m.get(k); !ok {
			t.Errorf("Math.%s missing", k)
		}
	}
	if pi, _ := m.get("PI"); pi.(float64) != math.Pi {
		t.Errorf("Math.PI = %v", pi)
	}
}

func TestMathUnaryFns(t *testing.T) {
	rEq(t, `<%= Math.abs(-3) %>`, "3")
	rEq(t, `<%= Math.floor(3.9) %>`, "3")
	rEq(t, `<%= Math.ceil(3.1) %>`, "4")
	rEq(t, `<%= Math.trunc(3.9) %>`, "3")
	rEq(t, `<%= Math.sqrt(16) %>`, "4")
	rEq(t, `<%= Math.cbrt(27) %>`, "3")
	rEq(t, `<%= Math.sin(0) %>`, "0")
	rEq(t, `<%= Math.cos(0) %>`, "1")
	rEq(t, `<%= Math.tan(0) %>`, "0")
	rEq(t, `<%= Math.asin(0) %>`, "0")
	rEq(t, `<%= Math.acos(1) %>`, "0")
	rEq(t, `<%= Math.atan(0) %>`, "0")
	rEq(t, `<%= Math.log(1) %>`, "0")
	rEq(t, `<%= Math.log2(8) %>`, "3")
	rEq(t, `<%= Math.log10(1000) %>`, "3")
	rEq(t, `<%= Math.exp(0) %>`, "1")
}

func TestMathSign(t *testing.T) {
	rEq(t, `<%= Math.sign(5) %>`, "1")
	rEq(t, `<%= Math.sign(-5) %>`, "-1")
	rEq(t, `<%= Math.sign(0) %>`, "0")
	rEq(t, `<%= Math.sign(NaN) %>`, "NaN")
}

func TestMathRoundPowAtan2(t *testing.T) {
	rEq(t, `<%= Math.round(2.5) %>`, "3")
	rEq(t, `<%= Math.round(2.4) %>`, "2")
	rEq(t, `<%= Math.pow(2, 10) %>`, "1024")
	rEq(t, `<%= Math.atan2(1, 1).toFixed(4) %>`, "0.7854")
}

func TestMathHypot(t *testing.T) {
	rEq(t, `<%= Math.hypot(3, 4) %>`, "5")
	rEq(t, `<%= Math.hypot() %>`, "0")
}

func TestMathMaxMin(t *testing.T) {
	rEq(t, `<%= Math.max(1, 7, 3) %>`, "7")
	rEq(t, `<%= Math.min(1, 7, 3) %>`, "1")
	// no-arg edge cases
	rEq(t, `<%= Math.max() %>`, "-Infinity")
	rEq(t, `<%= Math.min() %>`, "Infinity")
	// NaN propagation
	rEq(t, `<%= Math.max(1, NaN) %>`, "NaN")
	rEq(t, `<%= Math.min(1, NaN) %>`, "NaN")
}

// --- JSON ---

func TestJSONStringifyIndentCB(t *testing.T) {
	// numeric indent argument
	rEq(t, `<%- JSON.stringify({a:1}, null, 2) %>`, "{\n  \"a\": 1\n}")
	// string indent argument
	rEq(t, "<%- JSON.stringify({a:1}, null, '\\t') %>", "{\n\t\"a\": 1\n}")
}

func TestJSONStringifyUnserializable(t *testing.T) {
	// A bare function stringifies to undefined -> appends nothing.
	rEq(t, `<%= JSON.stringify(function(){}) %>`, "")
}

func TestJSONParse(t *testing.T) {
	rEq(t, `<%= JSON.parse('{"a":5}').a %>`, "5")
}

// --- Object constructor ---

func TestObjectCallable(t *testing.T) {
	rEq(t, `<%= Object({a:1}).a %>`, "1")
	rEq(t, `<% var o = Object(); o.x = 9; %><%= o.x %>`, "9")
}

func TestObjectStaticsCB(t *testing.T) {
	rEq(t, `<%= Object.keys({a:1,b:2}).join(',') %>`, "a,b")
	rEq(t, `<%= Object.values({a:1,b:2}).join(',') %>`, "1,2")
	rEq(t, `<%= Object.entries({a:1}).map(e => e.join('=')).join(',') %>`, "a=1")
	rEq(t, `<%= Object.assign({a:1}, {b:2}, {c:3}).c %>`, "3")
	rEq(t, `<%= Object.freeze({a:7}).a %>`, "7")
	rEq(t, `<%= Object.fromEntries([['a',1],['b',2]]).b %>`, "2")
}

func TestObjectAssignEdges(t *testing.T) {
	// no args -> empty object
	rEq(t, `<%= Object.keys(Object.assign()).length %>`, "0")
	// non-object target falls back to a fresh object
	rEq(t, `<%= Object.assign(5, {a:1}).a %>`, "1")
	// non-object source is skipped
	rEq(t, `<%= Object.keys(Object.assign({}, 5)).length %>`, "0")
}

func TestObjectFromEntriesEdges(t *testing.T) {
	// non-array argument -> empty object
	rEq(t, `<%= Object.keys(Object.fromEntries(5)).length %>`, "0")
	// entries that are not 2-element pairs are skipped
	rEq(t, `<%= Object.keys(Object.fromEntries([5, ['a', 1]])).join(',') %>`, "a")
}

// --- Array constructor ---

func TestArrayConstructorForms(t *testing.T) {
	rEq(t, `<%= new Array(3).length %>`, "3")
	rEq(t, `<%= Array(1, 2, 3).join(',') %>`, "1,2,3")
	// single non-number arg is treated as a one-element array
	rEq(t, `<%= Array('x').join(',') %>`, "x")
}

func TestArrayStatics(t *testing.T) {
	rEq(t, `<%= Array.isArray([1]) %>`, "true")
	rEq(t, `<%= Array.isArray(5) %>`, "false")
	rEq(t, `<%= Array.from([1,2,3]).join(',') %>`, "1,2,3")
	rEq(t, `<%= Array.from([1,2,3], x => x * 10).join(',') %>`, "10,20,30")
	rEq(t, `<%= Array.from('ab').join('-') %>`, "a-b")
	rEq(t, `<%= Array.of(9, 8).join(',') %>`, "9,8")
}

func TestArrayFromNonIterable(t *testing.T) {
	// non-iterable -> empty array (error branch in `from`)
	rEq(t, `<%= Array.from(123).length %>`, "0")
}

func TestArrayFromMapError(t *testing.T) {
	// map fn that throws should surface the error
	rErr(t, `<%= Array.from([1,2], function(){ throw new Error('x'); }).length %>`)
}

// --- Number constructor ---

func TestNumberCallable(t *testing.T) {
	rEq(t, `<%= Number() %>`, "0")
	rEq(t, `<%= Number('42') %>`, "42")
}

func TestNumberStatics(t *testing.T) {
	rEq(t, `<%= Number.isInteger(5) %>`, "true")
	rEq(t, `<%= Number.isInteger(5.5) %>`, "false")
	rEq(t, `<%= Number.isInteger('5') %>`, "false")
	rEq(t, `<%= Number.isInteger(Infinity) %>`, "false")
	rEq(t, `<%= Number.isFinite(5) %>`, "true")
	rEq(t, `<%= Number.isFinite('5') %>`, "false")
	rEq(t, `<%= Number.isFinite(Infinity) %>`, "false")
	rEq(t, `<%= Number.isNaN(NaN) %>`, "true")
	rEq(t, `<%= Number.isNaN(5) %>`, "false")
	rEq(t, `<%= Number.isNaN('x') %>`, "false")
	rEq(t, `<%= Number.parseFloat('3.5') %>`, "3.5")
	rEq(t, `<%= Number.parseInt('10', 2) %>`, "2")
}

func TestNumberConstants(t *testing.T) {
	rEq(t, `<%= Number.MAX_SAFE_INTEGER %>`, "9007199254740991")
	rEq(t, `<%= Number.MIN_SAFE_INTEGER %>`, "-9007199254740991")
	rEq(t, `<%= Number.POSITIVE_INFINITY %>`, "Infinity")
	rEq(t, `<%= Number.NEGATIVE_INFINITY %>`, "-Infinity")
	rEq(t, `<%= Number.isNaN(Number.NaN) %>`, "true")
	rEq(t, `<%= Number.MAX_VALUE > 0 %>`, "true")
	rEq(t, `<%= Number.EPSILON > 0 %>`, "true")
}

// --- String constructor ---

func TestStringCallable(t *testing.T) {
	rEq(t, `<%= String() %>`, "")
	rEq(t, `<%= String(123) %>`, "123")
}

func TestStringFromCharCode(t *testing.T) {
	rEq(t, `<%= String.fromCharCode(72, 105) %>`, "Hi")
	rEq(t, `<%= String.fromCharCode() %>`, "")
}

// --- Boolean constructor ---

func TestBooleanCallable(t *testing.T) {
	rEq(t, `<%= Boolean(1) %>`, "true")
	rEq(t, `<%= Boolean(0) %>`, "false")
	rEq(t, `<%= Boolean() %>`, "false")
}

// --- console object ---

func TestConsoleNoop(t *testing.T) {
	// All console methods exist and are silent no-ops returning undefined.
	rEq(t, `<% console.log('a'); console.error('b'); console.warn('c'); console.info('d'); console.debug('e'); %>ok`, "ok")
}

// --- parseInt (direct) ---

func TestBuiltinParseIntDirect(t *testing.T) {
	cases := []struct {
		args []value
		want float64
	}{
		{[]value{"42"}, 42},
		{[]value{"  -7  "}, -7},
		{[]value{"+9"}, 9},
		{[]value{"0xFF"}, 255},
		{[]value{"0Xff"}, 255},
		{[]value{"ff", float64(16)}, 255},
		{[]value{"11", float64(2)}, 3},
		{[]value{"z9"}, math.NaN()},      // no leading valid digit -> NaN
		{[]value{"100abc"}, 100},         // longest valid prefix
		{[]value{"7", float64(0)}, 7},    // radix 0 falls back to 10
		{[]value{"0x1g"}, 1},             // hex prefix, g invalid -> stops
		{[]value{undefined}, math.NaN()}, // "undefined" -> NaN
		{[]value{"10", undefined}, 10},   // undefined radix -> default 10
	}
	for _, c := range cases {
		got, err := builtinParseInt(undefined, c.args)
		if err != nil {
			t.Errorf("builtinParseInt(%v) error: %v", c.args, err)
			continue
		}
		f := got.(float64)
		if math.IsNaN(c.want) {
			if !math.IsNaN(f) {
				t.Errorf("builtinParseInt(%v) = %v, want NaN", c.args, f)
			}
		} else if f != c.want {
			t.Errorf("builtinParseInt(%v) = %v, want %v", c.args, f, c.want)
		}
	}
}

func TestBuiltinParseIntOverflow(t *testing.T) {
	// Out-of-range int triggers strconv.ParseInt error -> NaN.
	got, _ := builtinParseInt(undefined, []value{"99999999999999999999999999"})
	if f := got.(float64); !math.IsNaN(f) {
		t.Errorf("overflow parseInt = %v, want NaN", f)
	}
}

// --- parseFloat (direct) ---

func TestBuiltinParseFloatDirect(t *testing.T) {
	cases := []struct {
		in   string
		want float64
	}{
		{"3.14", 3.14},
		{"1.5e3", 1500},
		{"1.5E3", 1500},
		{"2e-2", 0.02},
		{"-4.5", -4.5},
		{"+4.5", 4.5},
		{"  6.0px ", 6},
		{".5", 0.5},
		{"1.2.3", 1.2}, // second dot stops parse
		{"xyz", math.NaN()},
	}
	for _, c := range cases {
		got, _ := builtinParseFloat(undefined, []value{c.in})
		f := got.(float64)
		if math.IsNaN(c.want) {
			if !math.IsNaN(f) {
				t.Errorf("parseFloat(%q) = %v, want NaN", c.in, f)
			}
		} else if f != c.want {
			t.Errorf("parseFloat(%q) = %v, want %v", c.in, f, c.want)
		}
	}
}

func TestBuiltinParseFloatInfinity(t *testing.T) {
	pos, _ := builtinParseFloat(undefined, []value{"Infinity"})
	if !math.IsInf(pos.(float64), 1) {
		t.Errorf("parseFloat(Infinity) = %v, want +Inf", pos)
	}
	posPlus, _ := builtinParseFloat(undefined, []value{"+Infinity"})
	if !math.IsInf(posPlus.(float64), 1) {
		t.Errorf("parseFloat(+Infinity) = %v, want +Inf", posPlus)
	}
	neg, _ := builtinParseFloat(undefined, []value{"-Infinity"})
	if !math.IsInf(neg.(float64), -1) {
		t.Errorf("parseFloat(-Infinity) = %v, want -Inf", neg)
	}
}

func TestBuiltinParseFloatBadExp(t *testing.T) {
	// "1e+" leaves a dangling exponent that strconv rejects -> NaN.
	got, _ := builtinParseFloat(undefined, []value{"1e+"})
	if f := got.(float64); !math.IsNaN(f) {
		t.Errorf("parseFloat(1e+) = %v, want NaN", f)
	}
}

// --- isRadixDigit ---

func TestIsRadixDigit(t *testing.T) {
	cases := []struct {
		c     byte
		radix int
		want  bool
	}{
		{'5', 10, true},
		{'9', 10, true},
		{'a', 16, true},
		{'F', 16, true},
		{'g', 16, false},
		{'G', 16, false},
		{'2', 2, false}, // 2 is not a valid binary digit
		{'1', 2, true},
		{'!', 10, false}, // non-alphanumeric
		{'z', 36, true},
		{'Z', 36, true},
	}
	for _, c := range cases {
		if got := isRadixDigit(c.c, c.radix); got != c.want {
			t.Errorf("isRadixDigit(%q, %d) = %v, want %v", c.c, c.radix, got, c.want)
		}
	}
}

// --- newBuiltin: errors, Map, Set, Date, Array, Object ---

func TestNewBuiltinArrayObject(t *testing.T) {
	rEq(t, `<%= (new Array(2)).length %>`, "2")
	rEq(t, `<% var o = new Object(); o.k = 1; %><%= o.k %>`, "1")
}

func TestNewBuiltinErrors(t *testing.T) {
	rEq(t, `<%= new Error('boom').message %>`, "boom")
	rEq(t, `<%= new Error('boom').name %>`, "Error")
	rEq(t, `<%= new Error('boom').stack %>`, "Error: boom")
	rEq(t, `<%= new TypeError('t').name %>`, "TypeError")
	rEq(t, `<%= new RangeError('r').name %>`, "RangeError")
	rEq(t, `<%= new SyntaxError('s').name %>`, "SyntaxError")
	rEq(t, `<%= new ReferenceError('r').name %>`, "ReferenceError")
	// no-arg error -> empty message
	rEq(t, `<%= new Error().message %>`, "")
}

func TestNewBuiltinDate(t *testing.T) {
	rEq(t, `<%= new Date().getTime() %>`, "0")
	rEq(t, `<%= new Date().toISOString() %>`, "1970-01-01T00:00:00.000Z")
}

func TestNewBuiltinDirect(t *testing.T) {
	ip := &interp{}
	// unknown name -> not handled
	if v, handled, err := ip.newBuiltin("Nope", nil); handled || v != nil || err != nil {
		t.Errorf("newBuiltin(Nope) = %v, %v, %v", v, handled, err)
	}
	// Map / Set return handled objects
	if _, handled, _ := ip.newBuiltin("Map", nil); !handled {
		t.Errorf("newBuiltin(Map) not handled")
	}
	if _, handled, _ := ip.newBuiltin("Set", []value{newArray(float64(1))}); !handled {
		t.Errorf("newBuiltin(Set) not handled")
	}
}

// --- newMap ---

func TestNewMapJS(t *testing.T) {
	src := `<%
  var m = new Map();
  m.set('a', 1);
  m.set('b', 2);
  m.set('a', 9);
-%><%= m.get('a') %>,<%= m.has('b') %>,<%= m.has('z') %>,<%= m.get('z') %>,<%= m.size %>,<%= m.delete('a') %>,<%= m.size %>`
	rEq(t, src, "9,true,false,,2,true,1")
}

func TestNewMapDirect(t *testing.T) {
	m := newMap()
	if m.class != "Map" {
		t.Errorf("class = %q", m.class)
	}
	if sz, _ := m.get("size"); sz.(float64) != 0 {
		t.Errorf("initial size = %v", sz)
	}
}

// --- newSet (add / has / delete / values / dedup / size) ---

func TestNewSetJS(t *testing.T) {
	rEq(t, `<%= new Set([1, 1, 2, 3, 3]).size %>`, "3")
	src := `<%
  var s = new Set([1, 2]);
  s.add(2);
  s.add(4);
-%><%= s.size %>,<%= s.has(1) %>,<%= s.has(4) %>,<%= s.has(99) %>`
	rEq(t, src, "3,true,true,false")
}

func TestNewSetDeleteAndValues(t *testing.T) {
	src := `<%
  var s = new Set([1, 2, 3]);
-%><%= s.delete(2) %>,<%= s.delete(99) %>,<%= s.size %>,<%= s.has(2) %>,<%= s.values().join('-') %>`
	rEq(t, src, "true,false,2,false,1-3")
}

func TestNewSetIterable(t *testing.T) {
	// Set is iterable via Array.from and spread (reads @@items).
	rEq(t, `<%= Array.from(new Set([1,2,2,3])).join(',') %>`, "1,2,3")
	rEq(t, `<%= [...new Set([5,5,6])].join(',') %>`, "5,6")
}

func TestNewSetDirect(t *testing.T) {
	// non-iterable constructor argument is ignored (no initial items)
	s := newSet([]value{float64(5)})
	if sz, _ := s.get("size"); sz.(float64) != 0 {
		t.Errorf("size with non-iterable arg = %v, want 0", sz)
	}
	// empty args
	s2 := newSet(nil)
	if s2.class != "Set" {
		t.Errorf("class = %q", s2.class)
	}
}

// --- encodeURIComponent (direct) ---

func TestEncodeURIComponentDirect(t *testing.T) {
	cases := []struct{ in, want string }{
		{"a b/c", "a%20b%2Fc"},
		{"AZaz09", "AZaz09"},
		{"-_.!~*'()", "-_.!~*'()"},
		{"é", "%C3%A9"}, // multibyte UTF-8
		{"&=?", "%26%3D%3F"},
	}
	for _, c := range cases {
		if got := encodeURIComponent(c.in); got != c.want {
			t.Errorf("encodeURIComponent(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// =====================  regex.go  =====================

func TestMakeRegexValid(t *testing.T) {
	v, err := makeRegex("ab+c", "gi")
	if err != nil {
		t.Fatalf("makeRegex error: %v", err)
	}
	o := v.(*object)
	if o.class != "RegExp" {
		t.Errorf("class = %q", o.class)
	}
	if src, _ := o.get("source"); src.(string) != "ab+c" {
		t.Errorf("source = %v", src)
	}
	if g, _ := o.get("global"); g.(bool) != true {
		t.Errorf("global = %v", g)
	}
	if ic, _ := o.get("ignoreCase"); ic.(bool) != true {
		t.Errorf("ignoreCase = %v", ic)
	}
	if ml, _ := o.get("multiline"); ml.(bool) != false {
		t.Errorf("multiline = %v", ml)
	}
}

func TestMakeRegexInvalid(t *testing.T) {
	if _, err := makeRegex("a(b", ""); err == nil {
		t.Fatal("makeRegex(invalid): expected error")
	}
	// Lookahead is unsupported by RE2 -> SyntaxError at construction.
	if _, err := makeRegex("(?=x)", ""); err == nil {
		t.Fatal("makeRegex(lookahead): expected error")
	}
}

func TestMakeRegexInvalidJS(t *testing.T) {
	rErr(t, `<%= /a(b/.test('x') %>`)
}

func TestFlagsOf(t *testing.T) {
	v, _ := makeRegex("x", "im")
	o := v.(*object)
	if got := flagsOf(o); got != "im" {
		t.Errorf("flagsOf = %q", got)
	}
	// object without a flags property -> ""
	bare := newObject()
	if got := flagsOf(bare); got != "" {
		t.Errorf("flagsOf(bare) = %q", got)
	}
}

func TestCompiledRegexDirect(t *testing.T) {
	v, _ := makeRegex("a.c", "")
	rx, err := compiledRegex(v.(*object))
	if err != nil {
		t.Fatalf("compiledRegex error: %v", err)
	}
	if !rx.MatchString("abc") {
		t.Errorf("expected match")
	}
	// object with an invalid source -> error
	bad := newObject()
	bad.class = "RegExp"
	bad.set("source", "a(b")
	bad.set("flags", "")
	if _, err := compiledRegex(bad); err == nil {
		t.Errorf("compiledRegex(invalid): expected error")
	}
	// object with no source -> compiles empty pattern, matches anything
	noSrc := newObject()
	noSrc.class = "RegExp"
	rx2, err := compiledRegex(noSrc)
	if err != nil {
		t.Fatalf("compiledRegex(no source) error: %v", err)
	}
	if !rx2.MatchString("whatever") {
		t.Errorf("empty pattern should match")
	}
}

func TestCompileGoRegexFlags(t *testing.T) {
	// every inline-flag branch i / m / s together, plus g (ignored inline)
	if _, err := compileGoRegex("abc", "imsg"); err != nil {
		t.Fatalf("compileGoRegex(imsg) error: %v", err)
	}
	// no inline flags branch (flags without ims)
	rx, err := compileGoRegex("abc", "g")
	if err != nil {
		t.Fatalf("compileGoRegex(g) error: %v", err)
	}
	if !rx.MatchString("abc") {
		t.Errorf("expected match")
	}
	// 'i' makes it case-insensitive
	ri, _ := compileGoRegex("abc", "i")
	if !ri.MatchString("ABC") {
		t.Errorf("expected case-insensitive match")
	}
	// 's' makes dot match newline
	rs, _ := compileGoRegex("a.b", "s")
	if !rs.MatchString("a\nb") {
		t.Errorf("expected dotall match")
	}
	// 'm' multiline anchors
	rm, _ := compileGoRegex("^b", "m")
	if !rm.MatchString("a\nb") {
		t.Errorf("expected multiline match")
	}
	// invalid pattern -> error
	if _, err := compileGoRegex("a(b", "i"); err == nil {
		t.Errorf("compileGoRegex(invalid) expected error")
	}
}

func TestRegexMethodTestExecToString(t *testing.T) {
	// test
	rEq(t, `<%= /^\d+$/.test('123') %>`, "true")
	rEq(t, `<%= /^\d+$/.test('12a') %>`, "false")
	// exec with capture groups
	rEq(t, `<%= /(\d)(\d)/.exec('ab42')[2] %>`, "2")
	rEq(t, `<%= /(\d)(\d)/.exec('ab42')[0] %>`, "42")
	// exec no match -> null
	rEq(t, `<%= /xyz/.exec('abc') === null ? 'none' : 'some' %>`, "none")
	// toString
	rEq(t, `<%= /ab+c/gi.toString() %>`, "/ab+c/gi")
	// unknown property -> nil (falls through to generic object handling)
	rEq(t, `<%= /x/.nope === undefined ? 'u' : 'd' %>`, "u")
}

func TestRegexMethodDirect(t *testing.T) {
	ip := &interp{}
	v, _ := makeRegex("x", "")
	o := v.(*object)
	if m := ip.regexMethod(o, "unknownKey"); m != nil {
		t.Errorf("regexMethod(unknownKey) = %v, want nil", m)
	}
	if m := ip.regexMethod(o, "test"); m == nil {
		t.Errorf("regexMethod(test) = nil")
	}
}

func TestRegexTestExecCompileErrorPaths(t *testing.T) {
	ip := &interp{}
	// A RegExp object whose source is invalid: test/exec must surface the error.
	bad := newObject()
	bad.class = "RegExp"
	bad.set("source", "a(b")
	bad.set("flags", "")
	testFn := ip.regexMethod(bad, "test").(*function)
	if _, err := testFn.native(undefined, []value{"x"}); err == nil {
		t.Errorf("test on bad regex: expected error")
	}
	execFn := ip.regexMethod(bad, "exec").(*function)
	if _, err := execFn.native(undefined, []value{"x"}); err == nil {
		t.Errorf("exec on bad regex: expected error")
	}
}

func TestRegexViaSplitAndMatch(t *testing.T) {
	rEq(t, `<%= 'A,B,C'.split(/,/).join('-') %>`, "A-B-C")
	rEq(t, `<%= 'aXbXc'.split(/x/i).join('-') %>`, "a-b-c")
	rEq(t, `<%= 'a1b2'.match(/\d/)[0] %>`, "1")
}

// --- zeroDivNaN ---

func TestZeroDivNaN(t *testing.T) {
	if v := zeroDivNaN(); !math.IsNaN(v.(float64)) {
		t.Errorf("zeroDivNaN() = %v, want NaN", v)
	}
	// Reachable from JS via out-of-range charCodeAt -> NaN.
	rEq(t, `<%= isNaN('x'.charCodeAt(9)) %>`, "true")
}
