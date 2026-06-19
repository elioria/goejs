package goejs

import (
	"strings"
	"testing"
)

// evalJS renders a bare expression via <%= ... %> and returns the string output.
func evalJS(t *testing.T, expr string, locals map[string]any) string {
	t.Helper()
	return render(t, "<%= "+expr+" %>", locals)
}

// raw renders an expression unescaped via <%- ... %>.
func rawJS(t *testing.T, expr string, locals map[string]any) string {
	t.Helper()
	return render(t, "<%- "+expr+" %>", locals)
}

// caseT is a table row: a JS expression and its expected string output.
type caseT struct {
	expr string
	want string
}

func runCases(t *testing.T, cases []caseT) {
	t.Helper()
	for _, c := range cases {
		got := rawJS(t, c.expr, nil)
		if got != c.want {
			t.Errorf("expr %q: got %q want %q", c.expr, got, c.want)
		}
	}
}

// --- operator semantics ---

func TestOperatorCoercion(t *testing.T) {
	runCases(t, []caseT{
		{`"a" + 1`, "a1"},
		{`1 + "a"`, "1a"},
		{`1 + 2 + "x"`, "3x"},
		{`"x" + 1 + 2`, "x12"},
		{`"" + null`, "null"},
		{`"" + undefined`, "undefined"},
		{`"" + true`, "true"},
		{`1 + 2`, "3"},
		{`3 - 1`, "2"},
		{`"5" - 1`, "4"},
		{`"5" * "2"`, "10"},
		{`10 / 4`, "2.5"},
		{`-"3"`, "-3"},
		{`+true`, "1"},
		{`+"  12 "`, "12"},
		{`"3" + 4 - 1`, "33"}, // "34" -> number 34 -> 33
	})
}

func TestModuloWithNegatives(t *testing.T) {
	runCases(t, []caseT{
		{`5 % 3`, "2"},
		{`-5 % 3`, "-2"},
		{`5 % -3`, "2"},
		{`-5 % -3`, "-2"},
		{`5.5 % 2`, "1.5"},
	})
}

func TestExponentRightAssoc(t *testing.T) {
	runCases(t, []caseT{
		{`2 ** 3`, "8"},
		{`2 ** 3 ** 2`, "512"}, // right-assoc: 2**(3**2)=2**9=512
		{`(2 ** 3) ** 2`, "64"},
		{`4 ** 0.5`, "2"},
	})
}

func TestBitwiseOps(t *testing.T) {
	runCases(t, []caseT{
		{`5 & 3`, "1"},
		{`5 | 2`, "7"},
		{`5 ^ 1`, "4"},
		{`~5`, "-6"},
		{`1 << 4`, "16"},
		{`256 >> 2`, "64"},
		{`-1 >>> 28`, "15"},
	})
}

func TestTypeof(t *testing.T) {
	runCases(t, []caseT{
		{`typeof 1`, "number"},
		{`typeof "x"`, "string"},
		{`typeof true`, "boolean"},
		{`typeof undefined`, "undefined"},
		{`typeof null`, "object"},
		{`typeof {}`, "object"},
		{`typeof []`, "object"},
		{`typeof function(){}`, "function"},
		{`typeof (() => 1)`, "function"},
		{`typeof notDeclaredAtAll`, "undefined"},
		{`typeof NaN`, "number"},
	})
}

func TestEqualitySemantics(t *testing.T) {
	runCases(t, []caseT{
		{`null == undefined`, "true"},
		{`null === undefined`, "false"},
		{`0 == ""`, "true"},
		{`0 === ""`, "false"},
		{`"1" == 1`, "true"},
		{`"1" === 1`, "false"},
		{`NaN === NaN`, "false"},
		{`NaN == NaN`, "false"},
		{`NaN != NaN`, "true"},
		{`false == 0`, "true"},
		{`true == 1`, "true"},
		{`true == 2`, "false"},
		{`null == 0`, "false"},
		{`undefined == 0`, "false"},
		{`"" == 0`, "true"},
		{`[] == ""`, "true"},  // [] -> "" -> ""
		{`[] == 0`, "true"},   // [] -> "" -> 0
		{`[1] == 1`, "true"},  // [1] -> "1" -> 1
		{`null == null`, "true"},
	})
}

// --- truthiness ---

func TestTruthiness(t *testing.T) {
	runCases(t, []caseT{
		{`"" ? "T" : "F"`, "F"},
		{`"x" ? "T" : "F"`, "T"},
		{`0 ? "T" : "F"`, "F"},
		{`1 ? "T" : "F"`, "T"},
		{`NaN ? "T" : "F"`, "F"},
		{`null ? "T" : "F"`, "F"},
		{`undefined ? "T" : "F"`, "F"},
		{`[] ? "T" : "F"`, "T"},   // empty array is truthy
		{`({}) ? "T" : "F"`, "T"}, // empty object is truthy
		{`"" || "fallback"`, "fallback"},
		{`"set" || "fallback"`, "set"},
		{`0 && "x"`, "0"},
		{`1 && "x"`, "x"},
		{`null ?? "d"`, "d"},
		{`0 ?? "d"`, "0"},     // 0 is not nullish
		{`"" ?? "d"`, ""},     // "" is not nullish
		{`undefined ?? "d"`, "d"},
	})
}

// --- array methods ---

func TestArrayMapFilterReduce(t *testing.T) {
	runCases(t, []caseT{
		{`[1,2,3].map(x => x * 2).join(",")`, "2,4,6"},
		{`[1,2,3,4].filter(x => x % 2 === 0).join(",")`, "2,4"},
		{`[1,2,3,4].reduce((a,b) => a + b, 0)`, "10"},
		{`[1,2,3,4].reduce((a,b) => a + b)`, "10"}, // no initial
		{`["a","b","c"].reduceRight((a,b) => a + b)`, "cba"},
		{`["a","b","c"].reduceRight((a,b) => a + b, "z")`, "zcba"},
		{`[1,2,3].map((x,i) => x + i).join(",")`, "1,3,5"},
	})
}

func TestArrayNonMutating(t *testing.T) {
	src := `<% var a = [3,1,2]; var b = a.map(x => x); var c = a.filter(x => true); var d = a.slice(1); var e = a.concat([4]); %><%= a.join(",") %>`
	if got := render(t, src, nil); got != "3,1,2" {
		t.Errorf("non-mutating methods altered source: got %q", got)
	}
}

func TestArraySliceSplice(t *testing.T) {
	runCases(t, []caseT{
		{`[1,2,3,4,5].slice(1,3).join(",")`, "2,3"},
		{`[1,2,3,4,5].slice(-2).join(",")`, "4,5"},
		{`[1,2,3,4,5].slice(-3,-1).join(",")`, "3,4"},
	})
	// splice mutates and returns removed
	src := `<% var a = [1,2,3,4,5]; var removed = a.splice(1,2,"x","y","z"); %><%= removed.join(",") %>|<%= a.join(",") %>`
	if got := render(t, src, nil); got != "2,3|1,x,y,z,4,5" {
		t.Errorf("splice: got %q", got)
	}
}

func TestArrayFindSomeEvery(t *testing.T) {
	runCases(t, []caseT{
		{`[1,2,3,4].find(x => x > 2)`, "3"},
		{`[1,2,3,4].findIndex(x => x > 2)`, "2"},
		{`[1,2,3,4].findIndex(x => x > 9)`, "-1"},
		{`[1,2,3].some(x => x > 2)`, "true"},
		{`[1,2,3].some(x => x > 9)`, "false"},
		{`[1,2,3].every(x => x > 0)`, "true"},
		{`[1,2,3].every(x => x > 1)`, "false"},
		{`[1,2,3].includes(2)`, "true"},
		{`[1,2,3].includes(9)`, "false"},
		{`[1,2,3].indexOf(2)`, "1"},
		{`[1,2,3].indexOf(9)`, "-1"},
	})
}

func TestArrayFlat(t *testing.T) {
	runCases(t, []caseT{
		{`[1,[2,[3,[4]]]].flat().join(",")`, "1,2,3,4"},      // depth 1
		{`[1,[2,[3,[4]]]].flat(2).join(",")`, "1,2,3,4"},     // depth 2 still nested? actually [1,2,3,[4]]
		{`[1,[2,3]].flatMap(x => Array.isArray(x) ? x : [x]).join(",")`, "1,2,3"},
		{`[1,2,3].flatMap(x => [x, x*10]).join(",")`, "1,10,2,20,3,30"},
	})
}

func TestArraySort(t *testing.T) {
	runCases(t, []caseT{
		{`[3,1,2].sort().join(",")`, "1,2,3"},
		{`[10,9,1,20].sort().join(",")`, "1,10,20,9"}, // default lexicographic
		{`[10,9,1,20].sort((a,b) => a - b).join(",")`, "1,9,10,20"},
		{`[10,9,1,20].sort((a,b) => b - a).join(",")`, "20,10,9,1"},
		{`["banana","apple","cherry"].sort().join(",")`, "apple,banana,cherry"},
	})
}

func TestArrayPushPopShiftUnshift(t *testing.T) {
	src := `<%
	  var a = [2,3];
	  var pushed = a.push(4);
	  var unshifted = a.unshift(1);
	  var popped = a.pop();
	  var shifted = a.shift();
	-%><%= pushed %>|<%= unshifted %>|<%= popped %>|<%= shifted %>|<%= a.join(",") %>`
	if got := render(t, src, nil); got != "3|4|4|1|2,3" {
		t.Errorf("push/pop/shift/unshift: got %q", got)
	}
}

func TestArrayJoinCustomSep(t *testing.T) {
	runCases(t, []caseT{
		{`[1,2,3].join(" - ")`, "1 - 2 - 3"},
		{`[1,2,3].join("")`, "123"},
		{`[1,null,3].join(",")`, "1,,3"},        // null becomes empty
		{`[1,undefined,3].join(",")`, "1,,3"},   // undefined becomes empty
	})
}

// --- string methods ---

func TestStringSlicing(t *testing.T) {
	runCases(t, []caseT{
		{`"hello".slice(1,3)`, "el"},
		{`"hello".slice(-2)`, "lo"},
		{`"hello".slice(-3,-1)`, "ll"},
		{`"hello".substring(1,3)`, "el"},
		{`"hello".substring(3,1)`, "el"},   // substring swaps
		{`"hello".substring(-5,3)`, "hel"}, // negative clamps to 0
		{`"hello".substr(1,3)`, "ell"},
		{`"hello".substr(-2)`, "lo"},
		{`"hello".charAt(1)`, "e"},
		{`"hello".charCodeAt(0)`, "104"},
	})
}

func TestStringSplit(t *testing.T) {
	runCases(t, []caseT{
		{`"a,b,c".split(",").join("|")`, "a|b|c"},
		{`"abc".split("").join("-")`, "a-b-c"},
		{`"a1b2c3".split(/\d/).join("|")`, "a|b|c|"},
		{`"hello".split("").length`, "5"},
	})
}

func TestStringReplace(t *testing.T) {
	runCases(t, []caseT{
		{`"a-b-c".replace("-", "_")`, "a_b-c"}, // replace replaces only the first match
		{`"a-b-c".replaceAll("-", "_")`, "a_b_c"},
		{`"hello world".replace(/o/g, "0")`, "hell0 w0rld"},
		{`"hello world".replace(/o/, "0")`, "hell0 world"},
		{`"a1b2".replace(/\d/g, "#")`, "a#b#"},
	})
}

func TestStringPadRepeat(t *testing.T) {
	runCases(t, []caseT{
		{`"5".padStart(3, "0")`, "005"},
		{`"5".padEnd(3, "0")`, "500"},
		{`"5".padStart(3)`, "  5"},
		{`"ab".repeat(3)`, "ababab"},
		{`"x".repeat(0)`, ""},
		{`"abc".padStart(2)`, "abc"}, // already longer
	})
}

func TestStringPredicates(t *testing.T) {
	runCases(t, []caseT{
		{`"hello".includes("ell")`, "true"},
		{`"hello".startsWith("he")`, "true"},
		{`"hello".endsWith("lo")`, "true"},
		{`"hello".indexOf("l")`, "2"},
		{`"hello".lastIndexOf("l")`, "3"},
		{`"hello".indexOf("z")`, "-1"},
	})
}

func TestStringUnicode(t *testing.T) {
	runCases(t, []caseT{
		{`"héllo".length`, "5"},
		{`"héllo".charAt(1)`, "é"},
		{`"héllo".indexOf("l")`, "2"}, // rune index, not byte (h=0 é=1 l=2)
		{`"café".slice(-1)`, "é"},
	})
}

// --- closures, recursion, params ---

func TestRecursionFactorial(t *testing.T) {
	src := `<%
	  function fact(n) { return n <= 1 ? 1 : n * fact(n - 1); }
	-%><%= fact(5) %>`
	if got := render(t, src, nil); got != "120" {
		t.Errorf("factorial: got %q", got)
	}
}

func TestClosureSeesUpdates(t *testing.T) {
	src := `<%
	  var x = 1;
	  function get() { return x; }
	  x = 42;
	-%><%= get() %>`
	if got := render(t, src, nil); got != "42" {
		t.Errorf("closure update: got %q", got)
	}
}

func TestDefaultParams(t *testing.T) {
	src := `<%
	  function greet(name, greeting) { greeting = greeting === undefined ? "Hi" : greeting; return greeting + " " + name; }
	  function greet2(name, g = "Hey") { return g + " " + name; }
	-%><%= greet("A") %>|<%= greet("B","Yo") %>|<%= greet2("C") %>|<%= greet2("D","Sup") %>`
	if got := render(t, src, nil); got != "Hi A|Yo B|Hey C|Sup D" {
		t.Errorf("default params: got %q", got)
	}
}

func TestRestParams(t *testing.T) {
	src := `<%
	  function sum(...nums) { return nums.reduce((a,b) => a + b, 0); }
	  function tag(first, ...rest) { return first + ":" + rest.join(","); }
	-%><%= sum(1,2,3,4) %>|<%= tag("x",1,2,3) %>`
	if got := render(t, src, nil); got != "10|x:1,2,3" {
		t.Errorf("rest params: got %q", got)
	}
}

func TestArrowThisLexical(t *testing.T) {
	// arrow functions do not bind their own `this`; they capture the enclosing one
	src := `<%
	  var obj = {
	    val: 10,
	    getArrow: function() { var inner = () => this.val; return inner(); }
	  };
	-%><%= obj.getArrow() %>`
	if got := render(t, src, nil); got != "10" {
		t.Errorf("arrow this: got %q", got)
	}
}

// --- objects ---

func TestObjectLiterals(t *testing.T) {
	src := `<%
	  var k = "dynamic";
	  var x = 5;
	  var o = { [k]: 1, x, y: 2, ["a" + "b"]: 3 };
	-%><%= o.dynamic %>|<%= o.x %>|<%= o.y %>|<%= o.ab %>`
	if got := render(t, src, nil); got != "1|5|2|3" {
		t.Errorf("object literal: got %q", got)
	}
}

func TestObjectSpread(t *testing.T) {
	src := `<%
	  var a = { x: 1, y: 2 };
	  var b = { ...a, y: 3, z: 4 };
	-%><%= b.x %>|<%= b.y %>|<%= b.z %>`
	if got := render(t, src, nil); got != "1|3|4" {
		t.Errorf("object spread: got %q", got)
	}
}

func TestObjectStatics(t *testing.T) {
	src := `<%
	  var o = { a: 1, b: 2 };
	  var entries = Object.entries(o);
	  var fromE = Object.fromEntries([["x",10],["y",20]]);
	  var assigned = Object.assign({}, o, { c: 3 });
	-%><%= Object.keys(o).join(",") %>|<%= Object.values(o).join(",") %>|<%= entries.length %>|<%= entries[0].join("=") %>|<%= fromE.x %>|<%= assigned.c %>`
	want := "a,b|1,2|2|a=1|10|3"
	if got := render(t, src, nil); got != want {
		t.Errorf("object statics: got %q want %q", got, want)
	}
}

func TestNestedObjectAccess(t *testing.T) {
	src := `<%
	  var o = { a: { b: { c: [10,20,30] } } };
	-%><%= o.a.b.c[1] %>`
	if got := render(t, src, nil); got != "20" {
		t.Errorf("nested access: got %q", got)
	}
}

// --- template literals ---

func TestTemplateLiteralNested(t *testing.T) {
	src := "<%= `${[1,2,3].map(n => n * 2).join('-')} and ${'x'.toUpperCase()}` %>"
	if got := render(t, src, nil); got != "2-4-6 and X" {
		t.Errorf("nested template literal: got %q", got)
	}
}

// --- number formatting ---

func TestNumberFormatting2(t *testing.T) {
	runCases(t, []caseT{
		{`(3.14159).toFixed(2)`, "3.14"},
		{`(3).toFixed(2)`, "3.00"},
		{`(255).toString(16)`, "ff"},
		{`(255).toString(2)`, "11111111"},
		{`(8).toString(8)`, "10"},
		{`parseInt("42px")`, "42"},
		{`parseInt("0xff")`, "255"},
		{`parseInt("100", 2)`, "4"},
		{`parseInt("ff", 16)`, "255"},
		{`parseInt("z")`, "NaN"},
		{`parseFloat("3.14abc")`, "3.14"},
		{`parseFloat("  -2.5e2 ")`, "-250"},
		{`Number.isInteger(5)`, "true"},
		{`Number.isInteger(5.5)`, "false"},
		{`Number.isInteger("5")`, "false"},
	})
}

// --- control flow ---

func TestNestedLoopsBreakContinue(t *testing.T) {
	src := `<% for (var i = 0; i < 3; i++) { for (var j = 0; j < 3; j++) { if (j === 1) continue; if (i === 2) break; %><%= i %><%= j %>;<% } } %>`
	// i=0: j=0(out 00), j=1(continue), j=2(out 02); i=1: 10, 12; i=2: break immediately
	if got := render(t, src, nil); got != "00;02;10;12;" {
		t.Errorf("nested loops: got %q", got)
	}
}

func TestForOfString(t *testing.T) {
	src := `<% var out = ""; for (var ch of "abc") { out += ch + "."; } %><%= out %>`
	if got := render(t, src, nil); got != "a.b.c." {
		t.Errorf("for-of string: got %q", got)
	}
}

func TestDoWhile(t *testing.T) {
	src := `<% var i = 0; var out = ""; do { out += i; i++; } while (i < 3); %><%= out %>`
	if got := render(t, src, nil); got != "012" {
		t.Errorf("do-while: got %q", got)
	}
}

// NOTE: switch statements are not part of the supported subset; skipping.

// --- JSON ---

func TestJSONStringifyIndent(t *testing.T) {
	src := "<%- JSON.stringify({ a: 1, b: [2, 3], c: { d: 4 } }, null, 2) %>"
	want := "{\n  \"a\": 1,\n  \"b\": [\n    2,\n    3\n  ],\n  \"c\": {\n    \"d\": 4\n  }\n}"
	if got := render(t, src, nil); got != want {
		t.Errorf("JSON.stringify indent:\ngot  %q\nwant %q", got, want)
	}
}

func TestJSONRoundTrip(t *testing.T) {
	src := `<% var o = JSON.parse('{"name":"Sam","age":5,"tags":["a","b"],"ok":true,"n":null}'); %><%= o.name %>|<%= o.age %>|<%= o.tags.join(",") %>|<%= o.ok %>|<%- JSON.stringify(o) %>`
	want := `Sam|5|a,b|true|{"name":"Sam","age":5,"tags":["a","b"],"ok":true,"n":null}`
	if got := render(t, src, nil); got != want {
		t.Errorf("JSON round-trip:\ngot  %q\nwant %q", got, want)
	}
}

func TestJSONStringifyNoIndent(t *testing.T) {
	runCases(t, []caseT{
		{`JSON.stringify([1,2,3])`, "[1,2,3]"},
		{`JSON.stringify({a:1})`, `{"a":1}`},
		{`JSON.stringify("hi")`, `"hi"`},
		{`JSON.stringify(42)`, "42"},
		{`JSON.stringify(null)`, "null"},
		{`JSON.stringify(true)`, "true"},
	})
}

// --- errors / throw ---

func TestThrowNewError(t *testing.T) {
	_, err := Render("<% throw new Error('boom') %>", nil)
	if err == nil {
		t.Fatal("expected error")
	}
	re, ok := err.(*RuntimeError)
	if !ok {
		t.Fatalf("expected *RuntimeError, got %T", err)
	}
	if !strings.Contains(re.Msg, "boom") {
		t.Errorf("error msg: got %q", re.Msg)
	}
}

func TestThrowLiteral(t *testing.T) {
	_, err := Render("<% throw 'just a string' %>", nil)
	if err == nil {
		t.Fatal("expected error")
	}
	re, ok := err.(*RuntimeError)
	if !ok {
		t.Fatalf("expected *RuntimeError, got %T", err)
	}
	if !strings.Contains(re.Msg, "just a string") {
		t.Errorf("error msg: got %q", re.Msg)
	}
}

func TestThrowTypeErrorOnUndefinedProp(t *testing.T) {
	_, err := Render("<%= x.y.z %>", map[string]any{"x": map[string]any{}})
	if err == nil {
		t.Fatal("expected TypeError reading property of undefined")
	}
	if _, ok := err.(*RuntimeError); !ok {
		t.Errorf("expected *RuntimeError, got %T", err)
	}
}

// --- misc real-JS quirks ---

func TestStringNumberConcatChain(t *testing.T) {
	runCases(t, []caseT{
		{`1 + 2 + 3 + "!"`, "6!"},
		{`"!" + 1 + 2 + 3`, "!123"},
	})
}

func TestArrayFromAndIsArray(t *testing.T) {
	runCases(t, []caseT{
		{`Array.isArray([1,2])`, "true"},
		{`Array.isArray("ab")`, "false"},
		{`Array.from("abc").join(",")`, "a,b,c"},
		{`Array.from([1,2,3], x => x * 2).join(",")`, "2,4,6"},
	})
}

func TestMathMethods(t *testing.T) {
	runCases(t, []caseT{
		{`Math.max(1,5,3)`, "5"},
		{`Math.min(1,5,3)`, "1"},
		{`Math.abs(-7)`, "7"},
		{`Math.floor(3.7)`, "3"},
		{`Math.ceil(3.1)`, "4"},
		{`Math.round(2.5)`, "3"},
		{`Math.round(2.4)`, "2"},
		{`Math.round(-2.5)`, "-2"}, // JS rounds half toward +Infinity
		{`Math.sqrt(16)`, "4"},
		{`Math.pow(2,10)`, "1024"},
		{`Math.sign(-3)`, "-1"},
		{`Math.trunc(-3.7)`, "-3"},
		{`Math.max(...[3,1,4,1,5,9,2,6])`, "9"},
	})
}

// --- regression tests for engine bugs fixed during hardening ---

// String/Array indexOf must honor the second fromIndex argument.
func TestIndexOfFromIndex(t *testing.T) {
	runCases(t, []caseT{
		{`"abcabc".indexOf("a", 1)`, "3"},
		{`"abcabc".indexOf("a", 4)`, "-1"},
		{`"abcabc".indexOf("c")`, "2"},
		{`[1,2,1,2].indexOf(2, 2)`, "3"},
		{`[1,2,1,2].indexOf(1, 1)`, "2"},
		{`[1,2,3].indexOf(2, -2)`, "1"}, // negative fromIndex counts from end
	})
}

// String.replace/replaceAll must support a function as the replacement.
func TestReplaceWithFunction(t *testing.T) {
	runCases(t, []caseT{
		{`"abc".replace(/b/, m => m.toUpperCase())`, "aBc"},
		{`"a1b2c3".replace(/\d/g, d => "(" + d + ")")`, "a(1)b(2)c(3)"},
		{`"hello".replace("l", function(m){ return m + m; })`, "helllo"},
		{`"a-b-c".replaceAll("-", function(){ return "+"; })`, "a+b+c"},
	})
}

// String.replace must expand $&, $$, and $1..$N group references.
func TestReplaceDollarPatterns(t *testing.T) {
	runCases(t, []caseT{
		{`"John Smith".replace(/(\w+) (\w+)/, "$2 $1")`, "Smith John"},
		{`"abc".replace(/(b)/, "[$1]")`, "a[b]c"},
		{`"abc".replace(/b/, "<$&>")`, "a<b>c"},
		{`"abc".replace("b", "$$")`, "a$c"},
		{`"x".replace(/x/, "$1")`, "$1"}, // no group 1 -> literal $1
	})
}

// Own-property key enumeration must place canonical array-index keys first,
// in ascending order, ahead of insertion-order string keys (JS spec rule).
func TestOwnKeyOrdering(t *testing.T) {
	runCases(t, []caseT{
		{`Object.keys({b:1, a:2, "2":3, "1":4}).join(",")`, "1,2,b,a"},
		{`Object.values({b:1, a:2, "2":3, "1":4}).join(",")`, "4,3,1,2"},
		{`Object.keys({"10":1, "2":2, "1":3}).join(",")`, "1,2,10"},
		{`Object.keys({"01":1, b:2, "0":3}).join(",")`, "0,01,b"}, // "01" stays a string key
	})
	got := render(t, `<% var o = {b:1,"2":2,a:3,"1":4}; var out=""; for (var k in o){ out += k; } %><%= out %>`, nil)
	if got != "12ba" {
		t.Errorf("for-in ordering: got %q want 12ba", got)
	}
}

// Numeric literals: hex/binary/octal prefixes and ES2021 numeric separators.
func TestNumericLiterals(t *testing.T) {
	runCases(t, []caseT{
		{`0xff`, "255"},
		{`0b101`, "5"},
		{`0o17`, "15"},
		{`1_000`, "1000"},
		{`1_000_000`, "1000000"},
		{`0xFF_FF`, "65535"},
		{`1.5e-2`, "0.015"},
	})
}

// Object shorthand method definitions { greet() { ... } }.
func TestShorthandMethods(t *testing.T) {
	src := `<% var o = { x: 2, double() { return this.x * 2; } }; %><%= o.double() %>`
	if got := render(t, src, nil); got != "4" {
		t.Errorf("shorthand method: got %q", got)
	}
}

// String.split must honor an optional limit argument.
func TestSplitLimit(t *testing.T) {
	runCases(t, []caseT{
		{`"a,b,c,d".split(",", 2).join("|")`, "a|b"},
		{`"a,b,c,d".split(",", 0).length`, "0"},
		{`"abcd".split("", 2).join("|")`, "a|b"},
		{`"a,b,c".split(",", 10).join("|")`, "a|b|c"},
	})
}

// parseFloat must recognize Infinity / -Infinity.
func TestParseFloatInfinity(t *testing.T) {
	runCases(t, []caseT{
		{`parseFloat("Infinity")`, "Infinity"},
		{`parseFloat("-Infinity")`, "-Infinity"},
		{`parseFloat("3.14")`, "3.14"},
	})
}

// Set must be iterable via for-of, spread, and Array.from.
func TestSetIterable(t *testing.T) {
	runCases(t, []caseT{
		{`Array.from(new Set([1,1,2,3,3])).join(",")`, "1,2,3"},
		{`[...new Set([1,2,2,3])].join("-")`, "1-2-3"},
		{`new Set([1,2,3]).has(2)`, "true"},
		{`new Set([1,2,3]).size`, "3"},
	})
	got := render(t, `<% var out=""; for (var x of new Set([5,6,7])){ out += x; } %><%= out %>`, nil)
	if got != "567" {
		t.Errorf("set for-of: got %q", got)
	}
}

// toString(radix) must render the sign for negative integers.
func TestToStringRadixNegative(t *testing.T) {
	runCases(t, []caseT{
		{`(-255).toString(16)`, "-ff"},
		{`(-8).toString(2)`, "-1000"},
	})
}
