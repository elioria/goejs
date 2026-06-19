package goejs

import (
	"math"
	"reflect"
	"testing"
)

// cover_value_test.go drives statement coverage of value.go, json.go and
// convert.go to 100% by exercising every coercion / serialization / conversion
// branch directly. Assertions check the result Node.js would produce.

// --- small helpers ---

func eqStr(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func eqBool(t *testing.T, got, want bool) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func eqNum(t *testing.T, got, want float64) {
	t.Helper()
	if math.IsNaN(want) {
		if !math.IsNaN(got) {
			t.Fatalf("got %v, want NaN", got)
		}
		return
	}
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// ============================ value.go ============================

func TestCoverObjectDelete(t *testing.T) {
	o := newObject()
	o.set("a", float64(1))
	o.set("b", float64(2))
	o.set("c", float64(3))
	// delete a present key (middle) -> removed from props and keys
	o.delete("b")
	if _, ok := o.get("b"); ok {
		t.Fatal("b should be deleted")
	}
	if len(o.keys) != 2 || o.keys[0] != "a" || o.keys[1] != "c" {
		t.Fatalf("keys after delete = %v", o.keys)
	}
	// delete a key that does not exist -> no-op, no panic
	o.delete("missing")
	if len(o.keys) != 2 {
		t.Fatalf("keys after no-op delete = %v", o.keys)
	}
}

func TestCoverCallName(t *testing.T) {
	named := &function{name: "foo"}
	eqStr(t, named.callName(), "foo")
	anon := &function{}
	eqStr(t, anon.callName(), "anonymous")
}

func TestCoverToBool(t *testing.T) {
	eqBool(t, toBool(undefined), false)
	eqBool(t, toBool(null), false)
	eqBool(t, toBool(true), true)
	eqBool(t, toBool(false), false)
	eqBool(t, toBool(float64(0)), false)
	eqBool(t, toBool(math.NaN()), false)
	eqBool(t, toBool(float64(3)), true)
	eqBool(t, toBool(""), false)
	eqBool(t, toBool("x"), true)
	eqBool(t, toBool(newObject()), true)
	eqBool(t, toBool(newArray()), true)
	eqBool(t, toBool(&function{}), true)
}

func TestCoverStrictEquals(t *testing.T) {
	eqBool(t, strictEquals(undefined, undefined), true)
	eqBool(t, strictEquals(undefined, null), false)
	eqBool(t, strictEquals(null, null), true)
	eqBool(t, strictEquals(null, undefined), false)
	eqBool(t, strictEquals(true, true), true)
	eqBool(t, strictEquals(true, float64(1)), false)
	eqBool(t, strictEquals(float64(1), float64(1)), true)
	eqBool(t, strictEquals(math.NaN(), math.NaN()), false) // NaN !== NaN
	eqBool(t, strictEquals(float64(1), "1"), false)
	eqBool(t, strictEquals("a", "a"), true)
	eqBool(t, strictEquals("a", float64(1)), false)
	o := newObject()
	eqBool(t, strictEquals(o, o), true)        // reference identity
	eqBool(t, strictEquals(o, newObject()), false)
}

func TestCoverLooseEquals(t *testing.T) {
	// strict short-circuit
	eqBool(t, looseEquals(float64(1), float64(1)), true)
	// null == undefined
	eqBool(t, looseEquals(null, undefined), true)
	eqBool(t, looseEquals(undefined, null), true)
	// nullish vs non-nullish -> false
	eqBool(t, looseEquals(null, float64(0)), false)
	eqBool(t, looseEquals(float64(0), undefined), false)
	// number == string
	eqBool(t, looseEquals(float64(1), "1"), true)
	eqBool(t, looseEquals("1", float64(1)), true)
	eqBool(t, looseEquals(float64(1), "2"), false)
	// boolean coerces to number
	eqBool(t, looseEquals(true, float64(1)), true)
	eqBool(t, looseEquals(false, float64(0)), true)
	eqBool(t, looseEquals(float64(1), true), true)
	eqBool(t, looseEquals(float64(0), false), true)
	// object vs primitive: a is object-like, b is number/string
	arr := newArray(float64(5))
	eqBool(t, looseEquals(arr, float64(5)), true)  // [5] == 5
	eqBool(t, looseEquals(arr, "5"), true)         // [5] == "5"
	// object vs primitive: b is object-like, a is number/string
	arr2 := newArray(float64(7))
	eqBool(t, looseEquals(float64(7), arr2), true) // 7 == [7]
	eqBool(t, looseEquals("7", arr2), true)        // "7" == [7]
	// two plain objects, not strictly equal, no coercion path -> false
	eqBool(t, looseEquals(newObject(), newObject()), false)
	// object compared to boolean still reaches the final false (after bool coercion)
	eqBool(t, looseEquals(newObject(), true), false)
}

func TestCoverBoolToNum(t *testing.T) {
	eqNum(t, boolToNum(true), 1)
	eqNum(t, boolToNum(false), 0)
}

func TestCoverIsObjectLike(t *testing.T) {
	eqBool(t, isObjectLike(newObject()), true)
	eqBool(t, isObjectLike(newArray()), true)
	eqBool(t, isObjectLike(&function{}), true)
	eqBool(t, isObjectLike(float64(1)), false)
	eqBool(t, isObjectLike("x"), false)
	eqBool(t, isObjectLike(null), false)
}

func TestCoverToNumber(t *testing.T) {
	eqNum(t, toNumber(""), 0)
	eqNum(t, toNumber("   "), 0) // whitespace trimmed to empty
	eqNum(t, toNumber("Infinity"), math.Inf(1))
	eqNum(t, toNumber("+Infinity"), math.Inf(1))
	eqNum(t, toNumber("-Infinity"), math.Inf(-1))
	eqNum(t, toNumber("0xFF"), 255)   // hex success
	eqNum(t, toNumber("0X10"), 16)    // upper-case prefix
	eqNum(t, toNumber("0xZZ"), math.NaN()) // hex parse fails, falls through, ParseFloat fails too
	eqNum(t, toNumber("  42  "), 42)  // trimmed numeric
	eqNum(t, toNumber("3.14"), 3.14)
	eqNum(t, toNumber("abc"), math.NaN())
}

func TestCoverValueToNumber(t *testing.T) {
	eqNum(t, valueToNumber(undefined), math.NaN())
	eqNum(t, valueToNumber(null), 0)
	eqNum(t, valueToNumber(true), 1)
	eqNum(t, valueToNumber(false), 0)
	eqNum(t, valueToNumber(float64(2.5)), 2.5)
	eqNum(t, valueToNumber("5"), 5)
	eqNum(t, valueToNumber(newArray()), 0)                       // [] -> 0
	eqNum(t, valueToNumber(newArray(float64(9))), 9)             // [9] -> 9
	eqNum(t, valueToNumber(newArray(float64(1), float64(2))), math.NaN()) // [1,2] -> NaN
	eqNum(t, valueToNumber(newObject()), math.NaN())             // object -> NaN (default)
	eqNum(t, valueToNumber(&function{}), math.NaN())
}

func TestCoverToPrimitive(t *testing.T) {
	eqStr(t, toStr(toPrimitive(newArray(float64(1), float64(2)))), "1,2")
	eqStr(t, toStr(toPrimitive(newObject())), "[object Object]")
	fn := &function{name: "f"}
	eqStr(t, toStr(toPrimitive(fn)), "function f() { [native code] }")
	// default branch: a primitive passes through unchanged
	if got := toPrimitive(float64(3)); got != float64(3) {
		t.Fatalf("toPrimitive(3) = %v", got)
	}
}

func TestCoverToStr(t *testing.T) {
	eqStr(t, toStr(undefined), "undefined")
	eqStr(t, toStr(null), "null")
	eqStr(t, toStr(true), "true")
	eqStr(t, toStr(false), "false")
	eqStr(t, toStr(float64(42)), "42")
	eqStr(t, toStr("hi"), "hi")
	eqStr(t, toStr(newArray(float64(1), null, float64(3))), "1,,3")

	// RegExp object
	re := newObject()
	re.class = "RegExp"
	re.set("source", "ab+c")
	re.set("flags", "gi")
	eqStr(t, toStr(re), "/ab+c/gi")

	// RegExp object missing source -> falls through to [object Object]
	re2 := newObject()
	re2.class = "RegExp"
	eqStr(t, toStr(re2), "[object Object]")

	// Error with name + message
	e := newObject()
	e.class = "Error"
	e.set("name", "TypeError")
	e.set("message", "boom")
	eqStr(t, toStr(e), "TypeError: boom")

	// Error with default name (no name prop) and empty message -> just "Error"
	e2 := newObject()
	e2.class = "Error"
	eqStr(t, toStr(e2), "Error")

	// Error with name present but empty message -> name only
	e3 := newObject()
	e3.class = "Error"
	e3.set("name", "RangeError")
	e3.set("message", "")
	eqStr(t, toStr(e3), "RangeError")

	// plain object
	eqStr(t, toStr(newObject()), "[object Object]")

	// function
	eqStr(t, toStr(&function{name: "g"}), "function g() { [native code] }")
	eqStr(t, toStr(&function{}), "function anonymous() { [native code] }")

	// default branch: a value type not in the switch (raw Go int)
	eqStr(t, toStr(value(123)), "123")
}

func TestCoverNumberToString(t *testing.T) {
	eqStr(t, numberToString(math.NaN()), "NaN")
	eqStr(t, numberToString(math.Inf(1)), "Infinity")
	eqStr(t, numberToString(math.Inf(-1)), "-Infinity")
	eqStr(t, numberToString(0), "0")
	eqStr(t, numberToString(-7), "-7")
	eqStr(t, numberToString(1000), "1000")
	eqStr(t, numberToString(3.14), "3.14")            // non-integer float path
	eqStr(t, numberToString(1e21), "1e+21")           // >= 1e21 takes float path
}

func TestCoverTypeOf(t *testing.T) {
	eqStr(t, typeOf(undefined), "undefined")
	eqStr(t, typeOf(null), "object")
	eqStr(t, typeOf(true), "boolean")
	eqStr(t, typeOf(float64(1)), "number")
	eqStr(t, typeOf("x"), "string")
	eqStr(t, typeOf(&function{}), "function")
	eqStr(t, typeOf(newObject()), "object")
	eqStr(t, typeOf(newArray()), "object")
}

func TestCoverArrayJoin(t *testing.T) {
	eqStr(t, arrayJoin(newArray(), ","), "")
	eqStr(t, arrayJoin(newArray(float64(1), float64(2), float64(3)), "-"), "1-2-3")
	eqStr(t, arrayJoin(newArray(undefined, null, float64(5)), ","), ",,5")
}

func TestCoverOwnKeys(t *testing.T) {
	// object: insertion order, ordered by orderOwnKeys (index keys first)
	o := newObject()
	o.set("b", float64(1))
	o.set("2", float64(2))
	o.set("a", float64(3))
	o.set("0", float64(4))
	keys := ownKeys(o)
	want := []string{"0", "2", "b", "a"}
	if !reflect.DeepEqual(keys, want) {
		t.Fatalf("object ownKeys = %v, want %v", keys, want)
	}

	// array: numeric indices then extra own props
	a := newArray(float64(10), float64(20))
	a.extra = newObject()
	a.extra.set("name", "x")
	akeys := ownKeys(a)
	awant := []string{"0", "1", "name"}
	if !reflect.DeepEqual(akeys, awant) {
		t.Fatalf("array ownKeys = %v, want %v", akeys, awant)
	}

	// array without extra
	a2 := newArray(float64(1))
	if !reflect.DeepEqual(ownKeys(a2), []string{"0"}) {
		t.Fatalf("array ownKeys (no extra) = %v", ownKeys(a2))
	}

	// non-object/array -> nil
	if ownKeys(float64(1)) != nil {
		t.Fatal("ownKeys(number) should be nil")
	}
}

func TestCoverOrderOwnKeys(t *testing.T) {
	// mix of index and string keys
	keys := []string{"foo", "10", "2", "bar"}
	orderOwnKeys(keys)
	want := []string{"2", "10", "foo", "bar"}
	if !reflect.DeepEqual(keys, want) {
		t.Fatalf("orderOwnKeys = %v, want %v", keys, want)
	}
	// all string keys -> early return, order unchanged
	strs := []string{"c", "a", "b"}
	orderOwnKeys(strs)
	if !reflect.DeepEqual(strs, []string{"c", "a", "b"}) {
		t.Fatalf("orderOwnKeys all-string = %v", strs)
	}
}

func TestCoverIsArrayIndexKey(t *testing.T) {
	eqBool(t, isArrayIndexKey("0"), true)
	eqBool(t, isArrayIndexKey("123"), true)
	eqBool(t, isArrayIndexKey(""), false)
	eqBool(t, isArrayIndexKey("01"), false) // leading zero -> string key
	eqBool(t, isArrayIndexKey("00"), false)
	eqBool(t, isArrayIndexKey("abc"), false)         // not a number
	eqBool(t, isArrayIndexKey("4294967295"), false)  // == 2^32-1, not < cap
	eqBool(t, isArrayIndexKey("4294967294"), true)   // < cap
}

func TestCoverSortObjectKeys(t *testing.T) {
	keys := []string{"b", "2", "10", "a", "1"}
	sortObjectKeys(keys)
	// integer-like ascending first, then string keys in original order
	want := []string{"1", "2", "10", "b", "a"}
	if !reflect.DeepEqual(keys, want) {
		t.Fatalf("sortObjectKeys = %v, want %v", keys, want)
	}
}

// ============================ json.go ============================

func TestCoverJSONStringifyPrimitives(t *testing.T) {
	s, ok := jsonStringify(undefined, "", "")
	eqBool(t, ok, false)
	eqStr(t, s, "")

	s, ok = jsonStringify(&function{}, "", "")
	eqBool(t, ok, false)
	eqStr(t, s, "")

	s, ok = jsonStringify(null, "", "")
	eqBool(t, ok, true)
	eqStr(t, s, "null")

	s, _ = jsonStringify(true, "", "")
	eqStr(t, s, "true")
	s, _ = jsonStringify(false, "", "")
	eqStr(t, s, "false")
	s, _ = jsonStringify(float64(3.5), "", "")
	eqStr(t, s, "3.5")
	s, _ = jsonStringify("a\"b", "", "")
	eqStr(t, s, `"a\"b"`)

	// fallthrough: a value type not in the switch serializes as "null"
	s, ok = jsonStringify(value(99), "", "")
	eqBool(t, ok, true)
	eqStr(t, s, "null")
}

func TestCoverJSONArray(t *testing.T) {
	// empty array
	s, _ := jsonStringify(newArray(), "", "")
	eqStr(t, s, "[]")

	// compact array with undefined -> null inside arrays
	a := newArray(float64(1), undefined, &function{}, "x")
	s, _ = jsonStringify(a, "", "")
	eqStr(t, s, `[1,null,null,"x"]`)

	// indented array
	a2 := newArray(float64(1), float64(2))
	s, _ = jsonStringify(a2, "  ", "")
	eqStr(t, s, "[\n  1,\n  2\n]")
}

func TestCoverJSONObject(t *testing.T) {
	// empty object
	s, _ := jsonStringify(newObject(), "", "")
	eqStr(t, s, "{}")

	// object that becomes empty because all values are skipped (undefined/function)
	skip := newObject()
	skip.set("a", undefined)
	skip.set("b", &function{})
	s, _ = jsonStringify(skip, "", "")
	eqStr(t, s, "{}")

	// compact object, one undefined value is skipped
	o := newObject()
	o.set("x", float64(1))
	o.set("skip", undefined)
	o.set("y", "z")
	s, _ = jsonStringify(o, "", "")
	eqStr(t, s, `{"x":1,"y":"z"}`)

	// indented object (colon gets a space)
	o2 := newObject()
	o2.set("a", float64(1))
	o2.set("b", float64(2))
	s, _ = jsonStringify(o2, "  ", "")
	eqStr(t, s, "{\n  \"a\": 1,\n  \"b\": 2\n}")

	// nested object+array with indent
	nested := newObject()
	inner := newArray(float64(1), newObject())
	nested.set("list", inner)
	s, _ = jsonStringify(nested, " ", "")
	eqStr(t, s, "{\n \"list\": [\n  1,\n  {}\n ]\n}")
}

func TestCoverJSONQuote(t *testing.T) {
	// every explicit escape plus a control char and a normal rune
	in := "\"\\\n\r\t\b\f\x01A"
	got := jsonQuote(in)
	want := "\"\\\"\\\\\\n\\r\\t\\b\\f\\u0001A\""
	eqStr(t, got, want)
	// plain string, no escapes
	eqStr(t, jsonQuote("hello"), `"hello"`)
}

func TestCoverJSONParseValues(t *testing.T) {
	// each token type
	v, err := jsonParse("true")
	if err != nil || v != value(true) {
		t.Fatalf("true: %v %v", v, err)
	}
	v, _ = jsonParse("false")
	if v != value(false) {
		t.Fatalf("false: %v", v)
	}
	v, _ = jsonParse("null")
	if !isNull(v) {
		t.Fatalf("null: %v", v)
	}
	v, _ = jsonParse("  -12.5e2  ") // leading/trailing ws + signed exponent number
	eqNum(t, v.(float64), -1250)
	v, _ = jsonParse(`"hi\u0041"`) // unicode escape \u0041 == "A", with trailing content
	eqStr(t, v.(string), "hiA")

	// nested array + object with all escape kinds in a string
	v, err = jsonParse(`[1, 2, "a\"b\\c\/d\ne\tf\rg\bh\fi"]`)
	if err != nil {
		t.Fatalf("nested parse err: %v", err)
	}
	arr := v.(*arrayObject)
	if len(arr.elems) != 3 {
		t.Fatalf("len = %d", len(arr.elems))
	}
	eqStr(t, arr.elems[2].(string), "a\"b\\c/d\ne\tf\rg\bh\fi")

	v, _ = jsonParse(`{"k": [true, null], "n": 1}`)
	obj := v.(*object)
	if _, ok := obj.get("k"); !ok {
		t.Fatal("missing key k")
	}

	// empty array / empty object
	v, _ = jsonParse("[]")
	if len(v.(*arrayObject).elems) != 0 {
		t.Fatal("expected empty array")
	}
	v, _ = jsonParse("{}")
	if len(v.(*object).keys) != 0 {
		t.Fatal("expected empty object")
	}
}

func TestCoverJSONParseErrors(t *testing.T) {
	cases := []string{
		"",                  // unexpected end of JSON input (parseValue empty)
		"   ",               // ws then empty -> unexpected end
		"@",                 // unexpected token
		"tru",               // invalid literal
		"nul",               // invalid literal
		"-",                 // invalid number (ParseFloat("-") fails)
		`"unterminated`,     // unterminated string
		"[@]",               // parseValue error propagates out of array element
		"[1, 2",             // unterminated array (EOF after element)
		"[1 2]",             // expected , or ]
		"{",                 // unterminated object (expected string key past end)
		"{1: 2}",            // expected string key (not a quoted key)
		`{"a" 1}`,           // expected :
		`{"a": @}`,          // parseValue error propagates out of object value
		`{"a": 1`,           // unterminated object (EOF after value)
		`{"a": 1 "b": 2}`,   // expected , or }
		"true false",        // trailing token after a valid value
	}
	for _, c := range cases {
		if _, err := jsonParse(c); err == nil {
			t.Fatalf("expected error for %q", c)
		}
	}
}

func TestCoverJSONParseStringEdges(t *testing.T) {
	// valid \u escape with following content (the +4 < len bound)
	v, err := jsonParse(`"\u0041!"`) // valid \u escape (parseHexRune succeeds) + trailing content
	if err != nil {
		t.Fatalf("valid unicode err: %v", err)
	}
	eqStr(t, v.(string), "A!")

	// invalid hex after \u: parseHexRune fails (ok == false) -> rune skipped,
	// pos still advances past the escape; the 4 hex chars are then read as text.
	v, _ = jsonParse(`"\uZZZZ"`)
	eqStr(t, v.(string), "ZZZZ") // 'u' consumed; the 4 invalid hex chars read back as literal text

	// truncated \u at end of input: p.pos+4 < len is false -> escape ignored,
	// then trailing p.pos++ and loop hits unterminated string.
	if _, err := jsonParse(`"\u00`); err == nil {
		t.Fatal("truncated unicode should error (unterminated)")
	}

	// backslash immediately at end of input: p.pos >= len after backslash -> break
	if _, err := jsonParse(`"\`); err == nil {
		t.Fatal("trailing backslash should error (unterminated)")
	}

	// object whose KEY string is unterminated: parseString error propagates
	if _, err := jsonParse(`{"a`); err == nil {
		t.Fatal("unterminated object key should error")
	}
}

func TestCoverJSONErrType(t *testing.T) {
	e := errJSON("boom")
	eqStr(t, e.Error(), "boom")
}

// ============================ convert.go ============================

func TestCoverGoToValuePrimitives(t *testing.T) {
	if !isNull(goToValue(nil)) {
		t.Fatal("nil -> null")
	}
	// already-goejs types pass through
	if _, ok := goToValue(undefinedT{}).(undefinedT); !ok {
		t.Fatal("undefinedT passthrough")
	}
	if _, ok := goToValue(nullT{}).(nullT); !ok {
		t.Fatal("nullT passthrough")
	}
	o := newObject()
	if goToValue(o) != value(o) {
		t.Fatal("*object passthrough")
	}
	a := newArray()
	if goToValue(a) != value(a) {
		t.Fatal("*arrayObject passthrough")
	}
	fn := &function{}
	if goToValue(fn) != value(fn) {
		t.Fatal("*function passthrough")
	}

	eqBool(t, goToValue(true).(bool), true)
	eqStr(t, goToValue("s").(string), "s")
	eqNum(t, goToValue(float64(1.5)).(float64), 1.5)
	eqNum(t, goToValue(float32(2.5)).(float64), 2.5)
	eqNum(t, goToValue(int(1)).(float64), 1)
	eqNum(t, goToValue(int8(2)).(float64), 2)
	eqNum(t, goToValue(int16(3)).(float64), 3)
	eqNum(t, goToValue(int32(4)).(float64), 4)
	eqNum(t, goToValue(int64(5)).(float64), 5)
	eqNum(t, goToValue(uint(6)).(float64), 6)
	eqNum(t, goToValue(uint8(7)).(float64), 7)
	eqNum(t, goToValue(uint16(8)).(float64), 8)
	eqNum(t, goToValue(uint32(9)).(float64), 9)
	eqNum(t, goToValue(uint64(10)).(float64), 10)
}

func TestCoverGoToValueComposites(t *testing.T) {
	// map[string]any -> object (sorted keys)
	m := map[string]any{"b": 2, "a": 1}
	mo := goToValue(m).(*object)
	if !reflect.DeepEqual(mo.keys, []string{"a", "b"}) {
		t.Fatalf("map keys = %v", mo.keys)
	}

	// []any -> array
	sl := goToValue([]any{1, "two", true}).(*arrayObject)
	if len(sl.elems) != 3 {
		t.Fatalf("slice len = %d", len(sl.elems))
	}
	eqNum(t, sl.elems[0].(float64), 1)
	eqStr(t, sl.elems[1].(string), "two")

	// fallthrough to reflectToValue: a named slice type
	type myInts []int
	rv := goToValue(myInts{1, 2, 3}).(*arrayObject)
	if len(rv.elems) != 3 {
		t.Fatalf("named slice len = %d", len(rv.elems))
	}
}

func TestCoverReflectToValue(t *testing.T) {
	// invalid value -> undefined
	if !isUndefined(reflectToValue(reflect.Value{})) {
		t.Fatal("invalid -> undefined")
	}

	// nil pointer -> null
	var np *int
	if !isNull(reflectToValue(reflect.ValueOf(np))) {
		t.Fatal("nil ptr -> null")
	}
	// non-nil pointer -> deref
	n := 7
	if got := reflectToValue(reflect.ValueOf(&n)); got.(float64) != 7 {
		t.Fatalf("ptr deref = %v", got)
	}
	// nil interface inside a struct field exercises the interface nil branch
	type withIface struct{ V any }
	wi := reflectToValue(reflect.ValueOf(withIface{V: nil})).(*object)
	if v, _ := wi.get("V"); !isNull(v) {
		t.Fatalf("nil interface field = %v", v)
	}
	// non-nil interface
	wi2 := reflectToValue(reflect.ValueOf(withIface{V: "hi"})).(*object)
	if v, _ := wi2.get("V"); v.(string) != "hi" {
		t.Fatalf("interface field = %v", v)
	}

	// scalar kinds via reflect
	eqBool(t, reflectToValue(reflect.ValueOf(true)).(bool), true)
	eqStr(t, reflectToValue(reflect.ValueOf("s")).(string), "s")
	eqNum(t, reflectToValue(reflect.ValueOf(int64(-3))).(float64), -3)
	eqNum(t, reflectToValue(reflect.ValueOf(uint64(4))).(float64), 4)
	eqNum(t, reflectToValue(reflect.ValueOf(float32(1.25))).(float64), 1.25)

	// array kind (not slice)
	arr := reflectToValue(reflect.ValueOf([2]int{8, 9})).(*arrayObject)
	if len(arr.elems) != 2 || arr.elems[0].(float64) != 8 {
		t.Fatalf("array kind = %v", arr.elems)
	}

	// map kind (non-string-any) -> object; sortObjectKeys orders integer-like
	// keys ascending (string keys keep their map-iteration order).
	mo := reflectToValue(reflect.ValueOf(map[string]int{"10": 1, "2": 2, "1": 3})).(*object)
	if !reflect.DeepEqual(mo.keys, []string{"1", "2", "10"}) {
		t.Fatalf("map kind keys = %v", mo.keys)
	}

	// struct with json tags, comma options, "-" skip, unexported field
	type S struct {
		Name    string `json:"name"`
		Age     int    `json:"age,omitempty"`
		Skipped string `json:"-"`
		Empty   string `json:""`
		Plain   bool
		hidden  string // unexported -> skipped
	}
	so := reflectToValue(reflect.ValueOf(S{Name: "x", Age: 5, Skipped: "no", Empty: "e", Plain: true, hidden: "h"})).(*object)
	if v, _ := so.get("name"); v.(string) != "x" {
		t.Fatalf("name = %v", v)
	}
	if v, _ := so.get("age"); v.(float64) != 5 {
		t.Fatalf("age = %v", v)
	}
	// json:"-" keeps the Go field name "Skipped"
	if _, ok := so.get("Skipped"); !ok {
		t.Fatal("Skipped should keep its field name")
	}
	// json:"" empty tag keeps Go field name "Empty"
	if _, ok := so.get("Empty"); !ok {
		t.Fatal("Empty should keep its field name")
	}
	if _, ok := so.get("Plain"); !ok {
		t.Fatal("Plain field missing")
	}
	if _, ok := so.get("hidden"); ok {
		t.Fatal("unexported field should be skipped")
	}

	// unsupported kind (chan) -> undefined
	ch := make(chan int)
	if !isUndefined(reflectToValue(reflect.ValueOf(ch))) {
		t.Fatal("chan -> undefined")
	}
}

func TestCoverObjectToMapAndValueToGo(t *testing.T) {
	o := newObject()
	o.set("n", float64(1))
	o.set("s", "x")
	o.set("b", true)
	o.set("u", undefined)
	o.set("nul", null)
	o.set("arr", newArray(float64(1), "y"))
	inner := newObject()
	inner.set("k", float64(2))
	o.set("obj", inner)
	fn := &function{name: "f"}
	o.set("fn", fn)

	m := objectToMap(o)
	if m["n"].(float64) != 1 || m["s"].(string) != "x" || m["b"].(bool) != true {
		t.Fatalf("scalar conversion: %v", m)
	}
	if m["u"] != nil || m["nul"] != nil {
		t.Fatalf("nullish conversion: u=%v nul=%v", m["u"], m["nul"])
	}
	arr := m["arr"].([]any)
	if len(arr) != 2 || arr[0].(float64) != 1 || arr[1].(string) != "y" {
		t.Fatalf("array conversion: %v", arr)
	}
	sub := m["obj"].(map[string]any)
	if sub["k"].(float64) != 2 {
		t.Fatalf("nested object conversion: %v", sub)
	}
	if m["fn"] != fn {
		t.Fatalf("function passthrough: %v", m["fn"])
	}

	// valueToGo default branch: a value type not in the switch -> nil
	if valueToGo(value(123)) != nil {
		t.Fatal("unknown value -> nil")
	}
}

func TestCoverIndexByte(t *testing.T) {
	if indexByte("a,b", ',') != 1 {
		t.Fatal("found index")
	}
	if indexByte("abc", ',') != -1 {
		t.Fatal("not found -> -1")
	}
}

func TestCoverSortStable(t *testing.T) {
	keys := []string{"c", "a", "b", "a"}
	sortStable(keys)
	if !reflect.DeepEqual(keys, []string{"a", "a", "b", "c"}) {
		t.Fatalf("sortStable = %v", keys)
	}
}
