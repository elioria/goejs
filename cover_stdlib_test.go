package goejs

import (
	"testing"
)

// covEq renders src with locals and asserts the output equals want.
func covEq(t *testing.T, src string, locals map[string]any, want string) {
	t.Helper()
	out, err := Render(src, locals)
	if err != nil {
		t.Fatalf("Render(%q) error: %v", src, err)
	}
	if out != want {
		t.Errorf("Render(%q) = %q, want %q", src, out, want)
	}
}

// covRtErr renders src expecting a *RuntimeError whose message contains kind.
func covRtErr(t *testing.T, src string, locals map[string]any, kind string) {
	t.Helper()
	_, err := Render(src, locals)
	if err == nil {
		t.Fatalf("Render(%q): expected error, got nil", src)
	}
	re, ok := err.(*RuntimeError)
	if !ok {
		t.Fatalf("Render(%q): expected *RuntimeError, got %T: %v", src, err, err)
	}
	if kind != "" && !covContains(re.Msg, kind) {
		t.Errorf("Render(%q): error %q does not contain %q", src, re.Msg, kind)
	}
}

func covContains(s, sub string) bool {
	if sub == "" {
		return true
	}
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// covArr is a convenience for injecting a JS array via locals.
func covArr(elems ...any) []any { return elems }

// ---------------------------------------------------------------------------
// array.go — arrayMember
// ---------------------------------------------------------------------------

func TestCovArrayMember(t *testing.T) {
	a := map[string]any{"a": covArr(float64(10), float64(20), float64(30))}
	covEq(t, "<%= a.length %>", a, "3")              // length
	covEq(t, "<%= a[1] %>", a, "20")                 // numeric index in range
	covEq(t, "<%= a[9] %>", a, "")                   // numeric index out of range -> undefined
	covEq(t, "<%= typeof a[9] %>", a, "undefined")   // confirm undefined
	covEq(t, "<%= typeof a.push %>", a, "function")  // method lookup
	covEq(t, "<%= typeof a.nope %>", a, "undefined") // unknown key -> undefined
	// extra (non-index) own property assigned then read
	covEq(t, "<% a.tag = 'x' %><%= a.tag %>", a, "x")
}

// ---------------------------------------------------------------------------
// array.go — mutating methods
// ---------------------------------------------------------------------------

func TestCovArrayMutators(t *testing.T) {
	covEq(t, "<% var a=[1] %><%= a.push(2,3) %>:<%= a.join() %>", nil, "3:1,2,3")
	covEq(t, "<% var a=[1,2] %><%= a.pop() %>:<%= a.join() %>", nil, "2:1")
	covEq(t, "<% var a=[] %>[<%= a.pop() %>]", nil, "[]")   // empty pop -> undefined
	covEq(t, "<% var a=[1,2] %><%= a.shift() %>:<%= a.join() %>", nil, "1:2")
	covEq(t, "<% var a=[] %>[<%= a.shift() %>]", nil, "[]") // empty shift -> undefined
	covEq(t, "<% var a=[1] %><%= a.unshift(0) %>:<%= a.join() %>", nil, "2:0,1")
	covEq(t, "<% var a=[1,2,3] %><%= a.reverse().join() %>", nil, "3,2,1")
}

func TestCovArraySliceConcatJoin(t *testing.T) {
	covEq(t, "<%= [1,2,3].slice(-2).join() %>", nil, "2,3")            // negative start
	covEq(t, "<%= [1,2,3,4].slice(1,3).join() %>", nil, "2,3")         // start,end
	covEq(t, "<%= [1,2,3].slice(2,1).join() %>", nil, "")              // start>end -> empty
	covEq(t, "<%= [1,2].concat([3,4], 5).join() %>", nil, "1,2,3,4,5") // array + non-array args
	covEq(t, "<%= [1,2,3].join() %>", nil, "1,2,3")                    // default sep
	covEq(t, "<%= [1,2,3].join('-') %>", nil, "1-2-3")                 // custom sep
	covEq(t, "<%= [undefined,1,null].join('-') %>", nil, "-1-")        // undefined/null elems -> empty
}

func TestCovArraySplice(t *testing.T) {
	// insert without delete
	covEq(t, "<% var a=[1,2,3] %><% a.splice(1,0,9) %><%= a.join() %>", nil, "1,9,2,3")
	// delete returns removed; mutation observed
	covEq(t, "<% var a=[1,2,3,4] %><%= a.splice(1,2).join() %>:<%= a.join() %>", nil, "2,3:1,4")
	// negative start, no delCount -> deletes to end
	covEq(t, "<% var a=[1,2,3] %><% a.splice(-1) %><%= a.join() %>", nil, "1,2")
	// delCount clamped to remaining
	covEq(t, "<% var a=[1,2,3] %><% a.splice(0,99) %><%= a.length %>", nil, "0")
	// negative delCount -> 0
	covEq(t, "<% var a=[1,2,3] %><% a.splice(1,-5) %><%= a.join() %>", nil, "1,2,3")
	// no args -> start defaults to 0, delCount = n-start
	covEq(t, "<% var a=[1,2,3] %><%= a.splice().join() %>", nil, "1,2,3")
	// replace: delete some, insert more
	covEq(t, "<% var a=[1,2,3] %><% a.splice(1,1,'a','b') %><%= a.join() %>", nil, "1,a,b,3")
}

func TestCovArrayIndexOf(t *testing.T) {
	a := map[string]any{"a": covArr("x", "y", "z", "y")}
	covEq(t, "<%= a.indexOf('y') %>", a, "1")
	covEq(t, "<%= a.indexOf('q') %>", a, "-1")
	covEq(t, "<%= a.indexOf('y', 2) %>", a, "3")   // fromIndex positive
	covEq(t, "<%= a.indexOf('x', -2) %>", a, "-1") // negative fromIndex (-> index 2)
	covEq(t, "<%= a.indexOf('x', -99) %>", a, "0") // negative beyond start clamps to 0
	covEq(t, "<%= a.lastIndexOf('y') %>", a, "3")
	covEq(t, "<%= a.lastIndexOf('q') %>", a, "-1")
	covEq(t, "<%= a.includes('z') %>", a, "true")
	covEq(t, "<%= a.includes('q') %>", a, "false")
}

func TestCovArrayFill(t *testing.T) {
	covEq(t, "<% var a=[1,2,3,4] %><% a.fill(0,1,3) %><%= a.join() %>", nil, "1,0,0,4") // range
	covEq(t, "<% var a=[1,2,3] %><% a.fill(9) %><%= a.join() %>", nil, "9,9,9")         // no range
}

func TestCovArrayFlat(t *testing.T) {
	covEq(t, "<%= [1,[2,[3]]].flat().join() %>", nil, "1,2,3")  // default depth 1
	covEq(t, "<%= [1,[2,[3]]].flat(2).join() %>", nil, "1,2,3") // depth 2 flattens fully
	covEq(t, "<%= [1,[2,[3,[4]]]].flat(1).length %>", nil, "3") // depth 1 keeps nested
}

func TestCovArrayCallbacks(t *testing.T) {
	covEq(t, "<%= [1,2,3].map(function(x){return x*2}).join() %>", nil, "2,4,6")
	covEq(t, "<%= [1,2,3].filter(function(x){return x>1}).join() %>", nil, "2,3")
	covEq(t, "<% var s=0 %><% var fe=[1,2,3] %><% fe.forEach(function(x){ s+=x }) %><%= s %>", nil, "6")
	covEq(t, "<%= [1,2,3].find(function(x){return x>1}) %>", nil, "2")
	covEq(t, "<%= typeof [1,2,3].find(function(x){return x>9}) %>", nil, "undefined")
	covEq(t, "<%= [1,2,3].findIndex(function(x){return x>1}) %>", nil, "1")
	covEq(t, "<%= [1,2,3].findIndex(function(x){return x>9}) %>", nil, "-1")
	covEq(t, "<%= [1,2,3].some(function(x){return x>2}) %>", nil, "true")
	covEq(t, "<%= [1,2,3].some(function(x){return x>9}) %>", nil, "false")
	covEq(t, "<%= [1,2,3].every(function(x){return x>0}) %>", nil, "true")
	covEq(t, "<%= [1,2,3].every(function(x){return x>1}) %>", nil, "false")
	covEq(t, "<%= [[1],[2,3]].flatMap(function(x){return x}).join() %>", nil, "1,2,3")
	covEq(t, "<%= [1,2].flatMap(function(x){return x}).join() %>", nil, "1,2") // non-array result
}

func TestCovArrayCallbackNotFunction(t *testing.T) {
	// arrayCallback: first arg not a function -> TypeError
	covRtErr(t, "<%= [1,2,3].map(5) %>", nil, "TypeError")
	covRtErr(t, "<%= [1,2,3].filter('x') %>", nil, "TypeError")
}

func TestCovArrayCallbackPropagatesError(t *testing.T) {
	// callback throwing propagates out as RuntimeError
	covRtErr(t, "<%= [1,2,3].map(function(x){ return nope.y }) %>", nil, "ReferenceError")
	covRtErr(t, "<% var fe=[1] %><% fe.forEach(function(x){ return nope.y }) %>", nil, "ReferenceError")
	covRtErr(t, "<%= [1].filter(function(x){ return nope.y }) %>", nil, "ReferenceError")
	covRtErr(t, "<%= [1].find(function(x){ return nope.y }) %>", nil, "ReferenceError")
	covRtErr(t, "<%= [1].findIndex(function(x){ return nope.y }) %>", nil, "ReferenceError")
	covRtErr(t, "<%= [1].some(function(x){ return nope.y }) %>", nil, "ReferenceError")
	covRtErr(t, "<%= [1].every(function(x){ return nope.y }) %>", nil, "ReferenceError")
	covRtErr(t, "<%= [1].flatMap(function(x){ return nope.y }) %>", nil, "ReferenceError")
}

func TestCovArrayReduce(t *testing.T) {
	covEq(t, "<%= [1,2,3].reduce(function(a,b){return a+b}) %>", nil, "6")           // no init
	covEq(t, "<%= [1,2,3].reduce(function(a,b){return a+b}, 10) %>", nil, "16")      // with init
	covEq(t, "<%= [1,2,3].reduceRight(function(a,b){return ''+a+b}) %>", nil, "321") // no init
	covEq(t, "<%= [1,2,3].reduceRight(function(a,b){return a+b}, 10) %>", nil, "16") // with init
	// empty array, no init -> TypeError
	covRtErr(t, "<%= [].reduce(function(a,b){return a}) %>", nil, "TypeError")
	covRtErr(t, "<%= [].reduceRight(function(a,b){return a}) %>", nil, "TypeError")
	// non-function callback -> TypeError
	covRtErr(t, "<%= [1].reduce(5) %>", nil, "TypeError")
	covRtErr(t, "<%= [1].reduceRight(5) %>", nil, "TypeError")
	// callback errors propagate
	covRtErr(t, "<%= [1,2].reduce(function(a,b){ return nope.y }) %>", nil, "ReferenceError")
	covRtErr(t, "<%= [1,2].reduceRight(function(a,b){ return nope.y }) %>", nil, "ReferenceError")
}

func TestCovArraySort(t *testing.T) {
	covEq(t, "<%= [3,1,2].sort().join() %>", nil, "1,2,3")       // default lexical
	covEq(t, "<%= [10,9,100].sort().join() %>", nil, "10,100,9") // lexical ordering
	covEq(t, "<% var a=[3,1,2] %><% a.sort(function(x,y){return x-y}) %><%= a.join() %>", nil, "1,2,3") // numeric comparator
	// undefined sorts to the end
	covEq(t, "<% var a=[3,undefined,1,2] %><%= a.sort().join('|') %>", nil, "1|2|3|")
	// comparator that throws propagates
	covRtErr(t, "<% var sa=[1,2,3] %><% sa.sort(function(a,b){ return nope.y }) %>", nil, "ReferenceError")
}

func TestCovArrayKeysToString(t *testing.T) {
	covEq(t, "<%= [9,8,7].keys().join() %>", nil, "0,1,2")
	covEq(t, "<%= [1,2,3].toString() %>", nil, "1,2,3")
}

// ---------------------------------------------------------------------------
// array.go — internal helper reached via direct call
// ---------------------------------------------------------------------------

func TestCovNormIndexBounds(t *testing.T) {
	// normIndex in-range, >n -> n, negative -> wrap, negative-beyond -> 0
	if got := normIndex(2, 5); got != 2 {
		t.Errorf("normIndex(2,5)=%d want 2", got)
	}
	if got := normIndex(9, 5); got != 5 {
		t.Errorf("normIndex(9,5)=%d want 5", got)
	}
	if got := normIndex(-2, 5); got != 3 {
		t.Errorf("normIndex(-2,5)=%d want 3", got)
	}
	if got := normIndex(-99, 5); got != 0 {
		t.Errorf("normIndex(-99,5)=%d want 0", got)
	}
}

// ---------------------------------------------------------------------------
// string.go — stringMember
// ---------------------------------------------------------------------------

func TestCovStringMember(t *testing.T) {
	s := map[string]any{"s": "café"}
	covEq(t, "<%= s.length %>", s, "4")                    // unicode length (4 runes)
	covEq(t, "<%= s[0] %>", s, "c")                        // index in range
	covEq(t, "<%= s[3] %>", s, "é")                        // unicode index
	covEq(t, "<%= typeof s[9] %>", s, "undefined")         // index out of range
	covEq(t, "<%= typeof s.toUpperCase %>", s, "function") // method
	covEq(t, "<%= typeof s.bogus %>", s, "undefined")      // unknown
}

func TestCovStringCaseAndTrim(t *testing.T) {
	covEq(t, "<%= 'aB'.toUpperCase() %>", nil, "AB")
	covEq(t, "<%= 'aB'.toLowerCase() %>", nil, "ab")
	covEq(t, "<%= ('  x  '.trim()) %>", nil, "x")
	covEq(t, "<%= ('  x  '.trimStart()) + '|' %>", nil, "x  |")
	covEq(t, "<%= '|' + ('  x  '.trimEnd()) %>", nil, "|  x")
}

func TestCovStringCharAccess(t *testing.T) {
	covEq(t, "<%= 'ab'.charAt(0) %>", nil, "a")
	covEq(t, "[<%= 'ab'.charAt(9) %>]", nil, "[]") // out of range -> ""
	covEq(t, "<%= 'ab'.charCodeAt(0) %>", nil, "97")
	covEq(t, "<%= 'ab'.charCodeAt(9) %>", nil, "NaN") // out of range -> NaN
	covEq(t, "<%= 'ab'.codePointAt(0) %>", nil, "97")
	covEq(t, "<%= typeof 'ab'.codePointAt(9) %>", nil, "undefined") // out of range -> undefined
}

func TestCovStringIndexOf(t *testing.T) {
	covEq(t, "<%= 'abcabc'.indexOf('b') %>", nil, "1")
	covEq(t, "<%= 'abc'.indexOf('z') %>", nil, "-1")
	covEq(t, "<%= 'abcabc'.indexOf('b', 3) %>", nil, "4") // fromIndex
	covEq(t, "<%= 'abc'.indexOf('a', -5) %>", nil, "0")   // negative -> 0
	covEq(t, "<%= 'abc'.indexOf('a', 99) %>", nil, "-1")  // from clamped past end
	covEq(t, "<%= 'café x'.indexOf('x') %>", nil, "5")    // unicode: rune index
	covEq(t, "<%= 'abcabc'.lastIndexOf('b') %>", nil, "4")
	covEq(t, "<%= 'abc'.lastIndexOf('z') %>", nil, "-1") // runeIndex(-1)
}

func TestCovStringIncludesStartsEnds(t *testing.T) {
	covEq(t, "<%= 'hello'.includes('ell') %>", nil, "true")
	covEq(t, "<%= 'hello'.includes('ell', 2) %>", nil, "false") // from past match
	covEq(t, "<%= 'hello'.startsWith('he') %>", nil, "true")
	covEq(t, "<%= 'hello'.startsWith('ell', 1) %>", nil, "true") // from
	covEq(t, "<%= 'hello'.endsWith('lo') %>", nil, "true")
	covEq(t, "<%= 'hello'.endsWith('ell', 4) %>", nil, "true") // end position
}

func TestCovStringSliceSubstr(t *testing.T) {
	covEq(t, "<%= 'hello'.slice(1,3) %>", nil, "el")
	covEq(t, "<%= 'hello'.slice(-2) %>", nil, "lo")
	covEq(t, "<%= 'hello'.substring(3,1) %>", nil, "el") // swapped args
	covEq(t, "<%= 'hello'.substring(2) %>", nil, "llo")
	covEq(t, "<%= 'hello'.substr(2) %>", nil, "llo")
	covEq(t, "<%= 'hello'.substr(-3, 2) %>", nil, "ll") // negative start, length
	covEq(t, "<%= 'hello'.substr(3, 99) %>", nil, "lo") // start+length past end -> clamp
	covEq(t, "[<%= 'hi'.substr(0, -1) %>]", nil, "[]")  // negative length -> 0
}

func TestCovStringSplit(t *testing.T) {
	covEq(t, "<%= 'a,b,c'.split(',').join('|') %>", nil, "a|b|c")   // by string
	covEq(t, "<%= 'abc'.split('').join('|') %>", nil, "a|b|c")      // empty sep -> chars
	covEq(t, "<%= 'a1b2c'.split(/\\d/).join('|') %>", nil, "a|b|c") // by regex
	covEq(t, "<%= 'abc'.split().length %>", nil, "1")               // undefined sep -> whole
	covEq(t, "<%= 'a,b,c'.split(',', 2).join('|') %>", nil, "a|b")  // limit
	covEq(t, "<%= 'abc'.split('', 2).join('|') %>", nil, "a|b")     // limit on char split
	covEq(t, "<%= 'a1b'.split(/\\d/, 1).join('|') %>", nil, "a")    // limit on regex split
	covEq(t, "<%= 'a,b,c'.split(',', -2).length %>", nil, "0")      // negative limit -> 0
}

func TestCovStringTestStub(t *testing.T) {
	// strings have no `test` method: the stub `case "test": return nil` falls
	// through to undefined.
	covEq(t, "<%= typeof 'x'.test %>", nil, "undefined")
}

func TestCovStringReplace(t *testing.T) {
	covEq(t, "<%= 'a-b-c'.replace('-', '_') %>", nil, "a_b-c")    // string pattern, first only
	covEq(t, "<%= 'a-b-c'.replaceAll('-', '_') %>", nil, "a_b_c") // all
	covEq(t, "<%= 'a-b'.replace('-', '$$') %>", nil, "a$b")       // $$ in string repl
	covEq(t, "<%= 'a1b2'.replace(/\\d/, 'X') %>", nil, "aXb2")    // regex, first
	covEq(t, "<%= 'a1b2'.replace(/\\d/g, 'X') %>", nil, "aXbX")   // regex global
	covEq(t, "<%= 'AbC'.replace(/b/i, 'X') %>", nil, "AXC")       // ignorecase flag
	covEq(t, "<%= 'foo bar'.replace(/(\\w+) (\\w+)/, '$2 $1') %>", nil, "bar foo") // $1 groups
	covEq(t, "<%= 'abc'.replace(/b/, '[$&]') %>", nil, "a[b]c")  // $& whole match
	covEq(t, "<%= 'abc'.replace(/b/, '$`') %>", nil, "aac")      // $` prefix
	covEq(t, "<%= 'abc'.replace(/b/, \"$'\") %>", nil, "acc")     // $' suffix
	covEq(t, "<%= 'abc'.replace(/b/, '$$') %>", nil, "a$c")      // $$ in regex repl
	covEq(t, "<%= 'abc'.replace(/b/, '$9') %>", nil, "a$9c")     // invalid group number
	covEq(t, "<%= 'abc'.replace(/b/, '$0') %>", nil, "a$0c")     // $0 invalid
	covEq(t, "<%= 'abc'.replace(/b/, '$x') %>", nil, "a$xc")     // $ + non-special
	covEq(t, "<%= 'abc'.replace(/b/, '$') %>", nil, "a$c")       // trailing $
	covEq(t, "<%= 'ac'.replace(/a(b)?c/, '[$1]') %>", nil, "[]") // unmatched optional group -> empty
	// two-digit groups: $12 valid with 12 groups
	covEq(t, "<%= 'abcdefghijkl'.replace(/(a)(b)(c)(d)(e)(f)(g)(h)(i)(j)(k)(l)/, '$12') %>", nil, "l")
	// two-digit fallback: $15 with 1 group -> group 1 then literal '5'
	covEq(t, "<%= 'abc'.replace(/(b)/, '$15') %>", nil, "ab5c")
	// no match returns original (regex)
	covEq(t, "<%= 'abc'.replace(/z/, 'X') %>", nil, "abc")
}

func TestCovStringReplaceFunction(t *testing.T) {
	// regex pattern, function replacement: (match, ...groups, index, str)
	covEq(t, "<%= 'foo'.replace(/o/g, function(m,i){ return m + i }) %>", nil, "fo1o2")
	covEq(t, "<%- 'a1b'.replace(/(\\d)/, function(m,g1){ return '<'+g1+'>' }) %>", nil, "a<1>b")
	// string pattern, function replacement, first only
	covEq(t, "<%= 'a-b'.replace('-', function(m){ return '['+m+']' }) %>", nil, "a[-]b")
	// string pattern, function, no match -> original
	covEq(t, "<%= 'a-b'.replace('x', function(m){ return 'Z' }) %>", nil, "a-b")
	// string pattern, function, replaceAll
	covEq(t, "<%= 'a-b-c'.replaceAll('-', function(m,i){ return i }) %>", nil, "a1b3c")
	// function replacement that throws propagates (regex + string paths)
	covRtErr(t, "<%= 'ab'.replace(/a/, function(){ return nope.y }) %>", nil, "ReferenceError")
	covRtErr(t, "<%= 'ab'.replace('a', function(){ return nope.y }) %>", nil, "ReferenceError")
	covRtErr(t, "<%= 'aa'.replaceAll('a', function(){ return nope.y }) %>", nil, "ReferenceError")
}

func TestCovStringRepeatPad(t *testing.T) {
	covEq(t, "<%= 'ab'.repeat(3) %>", nil, "ababab")
	covRtErr(t, "<%= 'ab'.repeat(-1) %>", nil, "RangeError") // negative -> RangeError
	covEq(t, "<%= '5'.padStart(3, '0') %>", nil, "005")
	covEq(t, "<%= '5'.padEnd(3) %>", nil, "5  ")           // default space
	covEq(t, "<%= 'ab'.padStart(1) %>", nil, "ab")         // target<=cur -> unchanged
	covEq(t, "<%= 'ab'.padStart(5, '') %>", nil, "ab")     // empty padStr -> unchanged
	covEq(t, "<%= 'x'.padStart(5, 'ab') %>", nil, "ababx") // multi-char padStr truncated
	covEq(t, "<%= 'x'.padEnd(4, 'ab') %>", nil, "xaba")
}

func TestCovStringConcat(t *testing.T) {
	covEq(t, "<%= 'a'.concat('b', 'c') %>", nil, "abc")
	covEq(t, "<%= 'n='.concat(5) %>", nil, "n=5") // coerces non-string arg
}

func TestCovStringMatch(t *testing.T) {
	covEq(t, "<%= 'a1b2c3'.match(/\\d/g).join() %>", nil, "1,2,3") // global -> all matches
	covEq(t, "<%= 'a1b'.match(/(\\d)/)[1] %>", nil, "1")           // non-global -> submatch array
	covEq(t, "<%= ('abc'.match(/\\d/) === null) %>", nil, "true")  // no match -> null
	covEq(t, "<%= ('abc'.match(/\\d/g) === null) %>", nil, "true") // global no match -> null
	covEq(t, "<%= ('abc'.match('x') === null) %>", nil, "true")    // non-regex pattern -> null
}

func TestCovStringToStringValueOf(t *testing.T) {
	covEq(t, "<%= 'hi'.toString() %>", nil, "hi")
	covEq(t, "<%= 'hi'.valueOf() %>", nil, "hi")
}

// ---------------------------------------------------------------------------
// string.go — number members
// ---------------------------------------------------------------------------

func TestCovNumberMember(t *testing.T) {
	covEq(t, "<%= (3.14159).toFixed(2) %>", nil, "3.14")
	covEq(t, "<%= (3.14159).toFixed() %>", nil, "3")          // no arg -> 0 digits
	covEq(t, "<%= (255).toString(16) %>", nil, "ff")          // radix
	covEq(t, "<%= (255).toString() %>", nil, "255")           // no radix
	covEq(t, "<%= (3.5).toString(2) %>", nil, "3.5")          // non-integer with radix -> falls back
	covEq(t, "<%= (123.456).toPrecision(4) %>", nil, "123.5") // with arg
	covEq(t, "<%= (123).toPrecision() %>", nil, "123")        // without arg
	covEq(t, "<%= (1.5).valueOf() %>", nil, "1.5")
	covEq(t, "<%= typeof (5).bogus %>", nil, "undefined") // default -> undefined
}

// ---------------------------------------------------------------------------
// string.go — clampIndex / runeIndex / nan direct coverage
// ---------------------------------------------------------------------------

func TestCovStringInternalHelpers(t *testing.T) {
	if got := clampIndex(-3, 5); got != 0 {
		t.Errorf("clampIndex(-3,5)=%d want 0", got)
	}
	if got := clampIndex(9, 5); got != 5 {
		t.Errorf("clampIndex(9,5)=%d want 5", got)
	}
	if got := clampIndex(3, 5); got != 3 {
		t.Errorf("clampIndex(3,5)=%d want 3", got)
	}
	if got := runeIndex("abc", -1); got != -1 {
		t.Errorf("runeIndex(-1)=%d want -1", got)
	}
	if got := runeIndex("café!", 5); got != 4 { // bytes 0..4 = "café" = 4 runes
		t.Errorf("runeIndex(café!,5)=%d want 4", got)
	}
	if v, ok := nan().(float64); !ok || v == v { // NaN != NaN
		t.Errorf("nan() = %v, want NaN", nan())
	}
}

// ---------------------------------------------------------------------------
// members.go — getMember dispatch
// ---------------------------------------------------------------------------

func TestCovGetMemberDispatch(t *testing.T) {
	// string, number, array, object, function all dispatch correctly
	covEq(t, "<%= 'hi'.length %>", nil, "2")                // string
	covEq(t, "<%= (5).toFixed(1) %>", nil, "5.0")           // number
	covEq(t, "<%= [1,2].length %>", nil, "2")               // array
	covEq(t, "<% var o={x:1} %><%= o.x %>", nil, "1")       // object
	covEq(t, "<% function f(){} %><%= f.name %>", nil, "f") // function
	// bool -> undefined for any member
	covEq(t, "<%= typeof true.foo %>", nil, "undefined")
	// undefined / null -> TypeError
	covRtErr(t, "<%= notdef.x %>", nil, "ReferenceError") // reading undeclared ident first
	covRtErr(t, "<% var u %><%= u.x %>", nil, "TypeError")
	covRtErr(t, "<% var n=null %><%= n.x %>", nil, "TypeError")
}

// ---------------------------------------------------------------------------
// members.go — setMember
// ---------------------------------------------------------------------------

func TestCovSetMember(t *testing.T) {
	// object
	covEq(t, "<% var o={} %><% o.x=5 %><%= o.x %>", nil, "5")
	// array numeric index growing the array (holes become undefined)
	covEq(t, "<% var a=[1] %><% a[3]=9 %><%= a.join('|') %>", nil, "1|||9")
	// array length set shrinking
	covEq(t, "<% var a=[1,2,3,4] %><% a.length=2 %><%= a.join() %>", nil, "1,2")
	// array length set growing
	covEq(t, "<% var a=[1,2] %><% a.length=4 %><%= a.join('|') %>", nil, "1|2||")
	// array length negative -> 0
	covEq(t, "<% var a=[1,2] %><% a.length=-1 %><%= a.length %>", nil, "0")
	// array extra (non-index, non-length) property
	covEq(t, "<% var a=[1] %><% a.tag='x' %><%= a.tag %>", nil, "x")
	// primitive target silently ignores write
	covEq(t, "<% var s='hi' %><% s.x=5 %><%= s %>", nil, "hi")
	covEq(t, "<% var n=5 %><% n.x=1 %><%= n %>", nil, "5")
	// undefined / null target -> TypeError
	covRtErr(t, "<% var u %><% u.x=5 %>", nil, "TypeError")
	covRtErr(t, "<% var z=null %><% z.x=5 %>", nil, "TypeError")
}

// ---------------------------------------------------------------------------
// members.go — objectMember
// ---------------------------------------------------------------------------

func TestCovObjectMember(t *testing.T) {
	// own property
	covEq(t, "<% var o={a:1,b:2} %><%= o.b %>", nil, "2")
	// hasOwnProperty true / false / no arg
	covEq(t, "<% var o={a:1} %><%= o.hasOwnProperty('a') %>", nil, "true")
	covEq(t, "<% var o={a:1} %><%= o.hasOwnProperty('z') %>", nil, "false")
	covEq(t, "<% var o={a:1} %><%= o.hasOwnProperty() %>", nil, "false")
	// toString
	covEq(t, "<% var o={} %><%= o.toString() %>", nil, "[object Object]")
	// missing -> undefined
	covEq(t, "<% var o={a:1} %><%= typeof o.zzz %>", nil, "undefined")
	// RegExp method dispatch via objectMember class check
	covEq(t, "<%= /\\d+/.test('a1') %>", nil, "true")
	covEq(t, "<%= /(\\d)/.exec('a1')[1] %>", nil, "1")
}

func TestCovObjectMemberProtoChain(t *testing.T) {
	// proto is never assigned through Render, so cover the proto-chain lookup
	// branch in objectMember with a direct white-box call.
	ip := &interp{}
	parent := newObject()
	parent.set("inherited", "yes")
	child := newObject()
	child.proto = parent
	// own miss, falls through to proto
	v, err := ip.objectMember(child, "inherited")
	if err != nil {
		t.Fatalf("objectMember proto lookup error: %v", err)
	}
	if v != "yes" {
		t.Errorf("proto lookup = %v, want yes", v)
	}
	// missing through the whole chain -> undefined
	v2, err := ip.objectMember(child, "missing")
	if err != nil {
		t.Fatalf("objectMember missing error: %v", err)
	}
	if !isUndefined(v2) {
		t.Errorf("missing chain lookup = %v, want undefined", v2)
	}
}

// ---------------------------------------------------------------------------
// members.go — functionMember
// ---------------------------------------------------------------------------

func TestCovFunctionMember(t *testing.T) {
	// name
	covEq(t, "<% function f(){} %><%= f.name %>", nil, "f")
	// call with this and args
	covEq(t, "<% function g(p){ return p + this.n } %><%= g.call({n:5}, 10) %>", nil, "15")
	// call without extra args
	covEq(t, "<% function h(){ return this.n } %><%= h.call({n:7}) %>", nil, "7")
	// apply with array
	covEq(t, "<% function add(a,b){ return a+b } %><%= add.apply(null, [3,4]) %>", nil, "7")
	// apply without args array
	covEq(t, "<% function k(){ return 'k' } %><%= k.apply(null) %>", nil, "k")
	// bind then invoke
	covEq(t, "<% function b(){ return this.x } var fn=b.bind({x:9}) %><%= fn() %>", nil, "9")
	// toString
	covEq(t, "<% function f(){} %><%= f.toString() %>", nil, "function f() { [native code] }")
	// staticProps: Array.isArray resolves through staticProps; Array.name via name
	covEq(t, "<%= Array.isArray([1]) %>", nil, "true")
	covEq(t, "<%= Array.name %>", nil, "Array")
	// missing member -> undefined
	covEq(t, "<% function f(){} %><%= typeof f.bogus %>", nil, "undefined")
}

// ---------------------------------------------------------------------------
// members.go — nativeFn / arg
// ---------------------------------------------------------------------------

func TestCovNativeFnAndArg(t *testing.T) {
	if arg([]value{"a", "b"}, 1) != "b" {
		t.Error("arg in range failed")
	}
	if !isUndefined(arg([]value{"a"}, 5)) {
		t.Error("arg out of range should be undefined")
	}
	fn := nativeFn("noop", func(_ value, args []value) (value, error) { return arg(args, 0), nil })
	if fn.name != "noop" || fn.native == nil {
		t.Error("nativeFn did not wire name/native")
	}
}

// ---------------------------------------------------------------------------
// White-box error branches that Render cannot reach.
//
// A RegExp literal is validated eagerly at construction (makeRegex), so a
// pattern that survives parsing always recompiles cleanly. The recompile-error
// paths in split/match/stringReplace, and getMember's final type-switch
// fallthrough, are therefore only reachable by constructing values directly.
// ---------------------------------------------------------------------------

func TestCovUnreachableErrorBranches(t *testing.T) {
	ip := &interp{}

	// A RegExp object with a pattern Go's RE2 rejects (lookahead), bypassing the
	// eager makeRegex validation by building the *object by hand.
	bad := newObject()
	bad.class = "RegExp"
	bad.set("source", "(?=x)")
	bad.set("flags", "")

	// split: compiledRegex error path
	split := ip.stringMethod("abc", "split").(*function)
	if _, err := split.native(undefined, []value{bad}); err == nil {
		t.Error("split with bad regex should error")
	}

	// match: compiledRegex error path
	match := ip.stringMethod("abc", "match").(*function)
	if _, err := match.native(undefined, []value{bad}); err == nil {
		t.Error("match with bad regex should error")
	}

	// stringReplace: compiledRegex error path
	if _, err := ip.stringReplace("abc", bad, "x", false); err == nil {
		t.Error("replace with bad regex should error")
	}

	// getMember final fallthrough: a value type outside the type switch
	// (a thrown{} value is never the receiver in real code) -> undefined.
	v, err := ip.getMember(thrown{val: undefined}, "anything")
	if err != nil {
		t.Errorf("getMember fallthrough err: %v", err)
	}
	if !isUndefined(v) {
		t.Errorf("getMember fallthrough = %v, want undefined", v)
	}
}
