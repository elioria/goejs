package goejs

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// value is a JavaScript runtime value. goejs uses Go's native types directly
// for the primitives and dedicated structs for objects, arrays, and functions:
//
//	undefined  -> undefinedT{}
//	null       -> nullT{}
//	boolean    -> bool
//	number     -> float64
//	string     -> string
//	object     -> *object
//	array      -> *arrayObject
//	function   -> *function
//
// Keeping primitives as plain Go values keeps the evaluator allocation-light;
// the helpers below centralize JS coercion semantics (ToString/ToNumber/etc.).
type value interface{}

// undefinedT and nullT are distinct singletons mirroring JS's two empty types.
type undefinedT struct{}
type nullT struct{}

var (
	undefined value = undefinedT{}
	null      value = nullT{}
)

func isUndefined(v value) bool { _, ok := v.(undefinedT); return ok }
func isNull(v value) bool      { _, ok := v.(nullT); return ok }
func isNullish(v value) bool   { return isUndefined(v) || isNull(v) }

// object is a JS plain object. Insertion order is preserved (JS spec for
// string keys) via the keys slice.
type object struct {
	keys  []string
	props map[string]value
	// proto is consulted for method lookups; nil means Object.prototype only.
	proto *object
	class string // internal hint: "Object", "RegExp", "Error", ...
}

func newObject() *object {
	return &object{props: map[string]value{}, class: "Object"}
}

func (o *object) get(key string) (value, bool) {
	v, ok := o.props[key]
	return v, ok
}

func (o *object) set(key string, v value) {
	if _, ok := o.props[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.props[key] = v
}

func (o *object) delete(key string) {
	if _, ok := o.props[key]; ok {
		delete(o.props, key)
		for i, k := range o.keys {
			if k == key {
				o.keys = append(o.keys[:i], o.keys[i+1:]...)
				break
			}
		}
	}
}

// arrayObject is a JS array. Backed by a Go slice; sparse semantics are
// approximated by storing undefined in holes.
type arrayObject struct {
	elems []value
	// extra holds non-index own properties assigned to the array.
	extra *object
}

func newArray(elems ...value) *arrayObject {
	return &arrayObject{elems: elems}
}

// function is a callable. Native functions are Go closures; user functions
// carry an AST body and the defining scope (closure).
type function struct {
	name    string
	native  func(this value, args []value) (value, error)
	decl    *funcExpr
	closure *scope
	boundThis value
	hasBound  bool
	// staticProps holds constructor statics like Object.keys / Array.isArray.
	staticProps map[string]value
}

func (f *function) callName() string {
	if f.name != "" {
		return f.name
	}
	return "anonymous"
}

// --- truthiness & equality ---

// toBool implements JS ToBoolean.
func toBool(v value) bool {
	switch x := v.(type) {
	case undefinedT, nullT:
		return false
	case bool:
		return x
	case float64:
		return x != 0 && !math.IsNaN(x)
	case string:
		return x != ""
	default:
		return true // objects, arrays, functions are always truthy
	}
}

// strictEquals implements ===.
func strictEquals(a, b value) bool {
	switch x := a.(type) {
	case undefinedT:
		return isUndefined(b)
	case nullT:
		return isNull(b)
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	case float64:
		y, ok := b.(float64)
		return ok && x == y // NaN != NaN falls out naturally
	case string:
		y, ok := b.(string)
		return ok && x == y
	default:
		return a == b // reference identity for objects/arrays/functions
	}
}

// looseEquals implements == (with JS coercion).
func looseEquals(a, b value) bool {
	if strictEquals(a, b) {
		return true
	}
	// null == undefined
	if isNullish(a) && isNullish(b) {
		return true
	}
	if isNullish(a) || isNullish(b) {
		return false
	}
	an, aNum := a.(float64)
	bn, bNum := b.(float64)
	as, aStr := a.(string)
	bs, bStr := b.(string)
	ab, aBool := a.(bool)
	bb, bBool := b.(bool)

	// number == string
	if aNum && bStr {
		return an == toNumber(bs)
	}
	if aStr && bNum {
		return toNumber(as) == bn
	}
	// boolean coerces to number then compares
	if aBool {
		return looseEquals(boolToNum(ab), b)
	}
	if bBool {
		return looseEquals(a, boolToNum(bb))
	}
	// object vs primitive: compare primitive of object
	if isObjectLike(a) && (bNum || bStr) {
		return looseEquals(toPrimitive(a), b)
	}
	if isObjectLike(b) && (aNum || aStr) {
		return looseEquals(a, toPrimitive(b))
	}
	return false
}

func boolToNum(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func isObjectLike(v value) bool {
	switch v.(type) {
	case *object, *arrayObject, *function:
		return true
	}
	return false
}

// --- coercions ---

// toNumber implements JS ToNumber over a primitive string.
func toNumber(s string) float64 {
	t := strings.TrimSpace(s)
	if t == "" {
		return 0
	}
	if t == "Infinity" || t == "+Infinity" {
		return math.Inf(1)
	}
	if t == "-Infinity" {
		return math.Inf(-1)
	}
	if strings.HasPrefix(t, "0x") || strings.HasPrefix(t, "0X") {
		if n, err := strconv.ParseInt(t[2:], 16, 64); err == nil {
			return float64(n)
		}
	}
	f, err := strconv.ParseFloat(t, 64)
	if err != nil {
		return math.NaN()
	}
	return f
}

// valueToNumber implements JS ToNumber over any value.
func valueToNumber(v value) float64 {
	switch x := v.(type) {
	case undefinedT:
		return math.NaN()
	case nullT:
		return 0
	case bool:
		return boolToNum(x)
	case float64:
		return x
	case string:
		return toNumber(x)
	case *arrayObject:
		if len(x.elems) == 0 {
			return 0
		}
		if len(x.elems) == 1 {
			return valueToNumber(x.elems[0])
		}
		return math.NaN()
	default:
		return math.NaN()
	}
}

// toPrimitive reduces an object/array to a primitive (string-biased, matching
// the default hint used by == and string concatenation).
func toPrimitive(v value) value {
	switch x := v.(type) {
	case *arrayObject:
		return arrayJoin(x, ",")
	case *object:
		return "[object Object]"
	case *function:
		return "function " + x.callName() + "() { [native code] }"
	default:
		return v
	}
}

// toStr implements JS ToString.
func toStr(v value) string {
	switch x := v.(type) {
	case undefinedT:
		return "undefined"
	case nullT:
		return "null"
	case bool:
		if x {
			return "true"
		}
		return "false"
	case float64:
		return numberToString(x)
	case string:
		return x
	case *arrayObject:
		return arrayJoin(x, ",")
	case *object:
		if x.class == "RegExp" {
			if src, ok := x.props["source"]; ok {
				fl, _ := x.props["flags"].(string)
				return "/" + toStr(src) + "/" + fl
			}
		}
		if x.class == "Error" {
			name := "Error"
			if n, ok := x.props["name"]; ok {
				name = toStr(n)
			}
			msg := ""
			if m, ok := x.props["message"]; ok {
				msg = toStr(m)
			}
			if msg == "" {
				return name
			}
			return name + ": " + msg
		}
		return "[object Object]"
	case *function:
		return "function " + x.callName() + "() { [native code] }"
	default:
		return fmt.Sprintf("%v", v)
	}
}

// numberToString renders a float64 the way JS does (integers without ".0",
// NaN/Infinity spelled out).
func numberToString(f float64) string {
	if math.IsNaN(f) {
		return "NaN"
	}
	if math.IsInf(f, 1) {
		return "Infinity"
	}
	if math.IsInf(f, -1) {
		return "-Infinity"
	}
	if f == math.Trunc(f) && math.Abs(f) < 1e21 {
		return strconv.FormatInt(int64(f), 10)
	}
	return strconv.FormatFloat(f, 'g', -1, 64)
}

// typeOf implements the typeof operator.
func typeOf(v value) string {
	switch v.(type) {
	case undefinedT:
		return "undefined"
	case nullT:
		return "object"
	case bool:
		return "boolean"
	case float64:
		return "number"
	case string:
		return "string"
	case *function:
		return "function"
	default:
		return "object"
	}
}

// arrayJoin renders an array's elements separated by sep (undefined/null
// become empty strings, matching Array.prototype.join).
func arrayJoin(a *arrayObject, sep string) string {
	var b strings.Builder
	for i, e := range a.elems {
		if i > 0 {
			b.WriteString(sep)
		}
		if !isNullish(e) {
			b.WriteString(toStr(e))
		}
	}
	return b.String()
}

// ownKeys returns enumerable own keys in insertion/index order (used by
// for-in and Object.keys).
func ownKeys(v value) []string {
	switch x := v.(type) {
	case *object:
		out := make([]string, len(x.keys))
		copy(out, x.keys)
		orderOwnKeys(out)
		return out
	case *arrayObject:
		out := make([]string, 0, len(x.elems))
		for i := range x.elems {
			out = append(out, strconv.Itoa(i))
		}
		if x.extra != nil {
			out = append(out, x.extra.keys...)
		}
		return out
	}
	return nil
}

// orderOwnKeys reorders own property keys per the JS [[OwnPropertyKeys]] rule:
// canonical array-index keys come first in ascending numeric order, followed by
// the remaining string keys in their original insertion order.
func orderOwnKeys(keys []string) {
	var idxKeys, strKeys []string
	for _, k := range keys {
		if isArrayIndexKey(k) {
			idxKeys = append(idxKeys, k)
		} else {
			strKeys = append(strKeys, k)
		}
	}
	if len(idxKeys) == 0 {
		return // all string keys: insertion order already correct
	}
	sort.Slice(idxKeys, func(i, j int) bool {
		a, _ := strconv.ParseUint(idxKeys[i], 10, 64)
		b, _ := strconv.ParseUint(idxKeys[j], 10, 64)
		return a < b
	})
	copy(keys, append(idxKeys, strKeys...))
}

// isArrayIndexKey reports whether k is a canonical array index ("0".."2^32-2"),
// the only keys JS treats as integer-ordered.
func isArrayIndexKey(k string) bool {
	if k == "" || (len(k) > 1 && k[0] == '0') {
		return false // "01", "00" are string keys; "0" itself is allowed
	}
	n, err := strconv.ParseUint(k, 10, 64)
	if err != nil {
		return false
	}
	return n < 4294967295
}

// sortStringsStable is used by Object.keys-style helpers where JS orders
// integer-like keys ascending before insertion-order string keys.
func sortObjectKeys(keys []string) {
	var ints, strs []string
	for _, k := range keys {
		if _, err := strconv.Atoi(k); err == nil {
			ints = append(ints, k)
		} else {
			strs = append(strs, k)
		}
	}
	sort.Slice(ints, func(i, j int) bool {
		a, _ := strconv.Atoi(ints[i])
		b, _ := strconv.Atoi(ints[j])
		return a < b
	})
	copy(keys, append(ints, strs...))
}
