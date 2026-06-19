package goejs

import (
	"math"
	"strconv"
	"strings"
)

// installGlobals seeds the root scope with the standard global objects and
// functions goejs supports natively.
func (ip *interp) installGlobals(sc *scope) {
	sc.declare("Math", mathObject())
	sc.declare("JSON", ip.jsonObject())
	sc.declare("Object", ip.objectConstructor())
	sc.declare("Array", ip.arrayConstructor())
	sc.declare("Number", numberConstructor())
	sc.declare("String", stringConstructor())
	sc.declare("Boolean", booleanConstructor())
	sc.declare("console", consoleObject())
	sc.declare("NaN", math.NaN())
	sc.declare("Infinity", math.Inf(1))
	sc.declare("undefined", undefined)

	sc.declare("parseInt", nativeFn("parseInt", builtinParseInt))
	sc.declare("parseFloat", nativeFn("parseFloat", builtinParseFloat))
	sc.declare("isNaN", nativeFn("isNaN", func(_ value, args []value) (value, error) {
		return math.IsNaN(valueToNumber(arg(args, 0))), nil
	}))
	sc.declare("isFinite", nativeFn("isFinite", func(_ value, args []value) (value, error) {
		n := valueToNumber(arg(args, 0))
		return !math.IsNaN(n) && !math.IsInf(n, 0), nil
	}))
	sc.declare("String", stringConstructor())
	sc.declare("encodeURIComponent", nativeFn("encodeURIComponent", func(_ value, args []value) (value, error) {
		return encodeURIComponent(toStr(arg(args, 0))), nil
	}))
}

func mathObject() *object {
	m := newObject()
	m.set("PI", math.Pi)
	m.set("E", math.E)
	m.set("LN2", math.Ln2)
	m.set("LN10", math.Log(10))
	m.set("SQRT2", math.Sqrt2)

	unary := func(name string, fn func(float64) float64) {
		m.set(name, nativeFn(name, func(_ value, args []value) (value, error) {
			return fn(valueToNumber(arg(args, 0))), nil
		}))
	}
	unary("abs", math.Abs)
	unary("floor", math.Floor)
	unary("ceil", math.Ceil)
	unary("trunc", math.Trunc)
	unary("sqrt", math.Sqrt)
	unary("cbrt", math.Cbrt)
	unary("sin", math.Sin)
	unary("cos", math.Cos)
	unary("tan", math.Tan)
	unary("asin", math.Asin)
	unary("acos", math.Acos)
	unary("atan", math.Atan)
	unary("log", math.Log)
	unary("log2", math.Log2)
	unary("log10", math.Log10)
	unary("exp", math.Exp)
	unary("sign", func(f float64) float64 {
		if math.IsNaN(f) {
			return math.NaN()
		}
		if f > 0 {
			return 1
		}
		if f < 0 {
			return -1
		}
		return f
	})
	m.set("round", nativeFn("round", func(_ value, args []value) (value, error) {
		return math.Floor(valueToNumber(arg(args, 0)) + 0.5), nil
	}))
	m.set("pow", nativeFn("pow", func(_ value, args []value) (value, error) {
		return math.Pow(valueToNumber(arg(args, 0)), valueToNumber(arg(args, 1))), nil
	}))
	m.set("atan2", nativeFn("atan2", func(_ value, args []value) (value, error) {
		return math.Atan2(valueToNumber(arg(args, 0)), valueToNumber(arg(args, 1))), nil
	}))
	m.set("hypot", nativeFn("hypot", func(_ value, args []value) (value, error) {
		sum := 0.0
		for _, a := range args {
			n := valueToNumber(a)
			sum += n * n
		}
		return math.Sqrt(sum), nil
	}))
	m.set("max", nativeFn("max", func(_ value, args []value) (value, error) {
		if len(args) == 0 {
			return math.Inf(-1), nil
		}
		best := math.Inf(-1)
		for _, a := range args {
			n := valueToNumber(a)
			if math.IsNaN(n) {
				return math.NaN(), nil
			}
			if n > best {
				best = n
			}
		}
		return best, nil
	}))
	m.set("min", nativeFn("min", func(_ value, args []value) (value, error) {
		if len(args) == 0 {
			return math.Inf(1), nil
		}
		best := math.Inf(1)
		for _, a := range args {
			n := valueToNumber(a)
			if math.IsNaN(n) {
				return math.NaN(), nil
			}
			if n < best {
				best = n
			}
		}
		return best, nil
	}))
	// Math.random is intentionally deterministic-free: not provided to keep
	// templates pure. Callers needing randomness can pass it via locals.
	return m
}

func (ip *interp) jsonObject() *object {
	j := newObject()
	j.set("stringify", nativeFn("stringify", func(_ value, args []value) (value, error) {
		v := arg(args, 0)
		indent := ""
		if len(args) > 2 {
			switch x := args[2].(type) {
			case float64:
				indent = strings.Repeat(" ", int(x))
			case string:
				indent = x
			}
		}
		s, ok := jsonStringify(v, indent, "")
		if !ok {
			return undefined, nil
		}
		return s, nil
	}))
	j.set("parse", nativeFn("parse", func(_ value, args []value) (value, error) {
		return jsonParse(toStr(arg(args, 0)))
	}))
	return j
}

func (ip *interp) objectConstructor() *function {
	c := nativeFn("Object", func(this value, args []value) (value, error) {
		if len(args) > 0 && isObjectLike(args[0]) {
			return args[0], nil
		}
		return newObject(), nil
	})
	// attach static helpers as bound natives via a side object the evaluator
	// reads through functionMember? Simpler: store on a companion object.
	c.staticProps = map[string]value{
		"keys": nativeFn("keys", func(_ value, args []value) (value, error) {
			out := newArray()
			for _, k := range ownKeys(arg(args, 0)) {
				out.elems = append(out.elems, k)
			}
			return out, nil
		}),
		"values": nativeFn("values", func(_ value, args []value) (value, error) {
			out := newArray()
			src := arg(args, 0)
			for _, k := range ownKeys(src) {
				v, _ := ip.getMember(src, k)
				out.elems = append(out.elems, v)
			}
			return out, nil
		}),
		"entries": nativeFn("entries", func(_ value, args []value) (value, error) {
			out := newArray()
			src := arg(args, 0)
			for _, k := range ownKeys(src) {
				v, _ := ip.getMember(src, k)
				pair := newArray(k, v)
				out.elems = append(out.elems, pair)
			}
			return out, nil
		}),
		"assign": nativeFn("assign", func(_ value, args []value) (value, error) {
			if len(args) == 0 {
				return newObject(), nil
			}
			target, ok := args[0].(*object)
			if !ok {
				target = newObject()
			}
			for _, src := range args[1:] {
				if so, ok := src.(*object); ok {
					for _, k := range so.keys {
						target.set(k, so.props[k])
					}
				}
			}
			return target, nil
		}),
		"freeze": nativeFn("freeze", func(_ value, args []value) (value, error) {
			return arg(args, 0), nil
		}),
		"fromEntries": nativeFn("fromEntries", func(_ value, args []value) (value, error) {
			obj := newObject()
			if arr, ok := arg(args, 0).(*arrayObject); ok {
				for _, e := range arr.elems {
					if pair, ok := e.(*arrayObject); ok && len(pair.elems) >= 2 {
						obj.set(toStr(pair.elems[0]), pair.elems[1])
					}
				}
			}
			return obj, nil
		}),
	}
	return c
}

func (ip *interp) arrayConstructor() *function {
	c := nativeFn("Array", func(this value, args []value) (value, error) {
		if len(args) == 1 {
			if n, ok := args[0].(float64); ok {
				arr := newArray()
				for i := 0; i < int(n); i++ {
					arr.elems = append(arr.elems, undefined)
				}
				return arr, nil
			}
		}
		return newArray(args...), nil
	})
	c.staticProps = map[string]value{
		"isArray": nativeFn("isArray", func(_ value, args []value) (value, error) {
			_, ok := arg(args, 0).(*arrayObject)
			return ok, nil
		}),
		"from": nativeFn("from", func(_ value, args []value) (value, error) {
			items, err := iterableValues(arg(args, 0))
			if err != nil {
				return newArray(), nil
			}
			out := newArray()
			if mapFn, ok := arg(args, 1).(*function); ok {
				for i, it := range items {
					r, err := ip.callFunction(mapFn, undefined, []value{it, float64(i)})
					if err != nil {
						return nil, err
					}
					out.elems = append(out.elems, r)
				}
			} else {
				out.elems = append(out.elems, items...)
			}
			return out, nil
		}),
		"of": nativeFn("of", func(_ value, args []value) (value, error) {
			return newArray(args...), nil
		}),
	}
	return c
}

func numberConstructor() *function {
	c := nativeFn("Number", func(this value, args []value) (value, error) {
		if len(args) == 0 {
			return float64(0), nil
		}
		return valueToNumber(args[0]), nil
	})
	c.staticProps = map[string]value{
		"isInteger": nativeFn("isInteger", func(_ value, args []value) (value, error) {
			f, ok := arg(args, 0).(float64)
			return ok && f == math.Trunc(f) && !math.IsInf(f, 0), nil
		}),
		"isFinite": nativeFn("isFinite", func(_ value, args []value) (value, error) {
			f, ok := arg(args, 0).(float64)
			return ok && !math.IsNaN(f) && !math.IsInf(f, 0), nil
		}),
		"isNaN": nativeFn("isNaN", func(_ value, args []value) (value, error) {
			f, ok := arg(args, 0).(float64)
			return ok && math.IsNaN(f), nil
		}),
		"parseFloat": nativeFn("parseFloat", builtinParseFloat),
		"parseInt":   nativeFn("parseInt", builtinParseInt),
		"MAX_SAFE_INTEGER": float64(9007199254740991),
		"MIN_SAFE_INTEGER": float64(-9007199254740991),
		"MAX_VALUE":        math.MaxFloat64,
		"EPSILON":          2.220446049250313e-16,
		"POSITIVE_INFINITY": math.Inf(1),
		"NEGATIVE_INFINITY": math.Inf(-1),
		"NaN":               math.NaN(),
	}
	return c
}

func stringConstructor() *function {
	c := nativeFn("String", func(this value, args []value) (value, error) {
		if len(args) == 0 {
			return "", nil
		}
		return toStr(args[0]), nil
	})
	c.staticProps = map[string]value{
		"fromCharCode": nativeFn("fromCharCode", func(_ value, args []value) (value, error) {
			var b strings.Builder
			for _, a := range args {
				b.WriteRune(rune(int(valueToNumber(a))))
			}
			return b.String(), nil
		}),
	}
	return c
}

func booleanConstructor() *function {
	return nativeFn("Boolean", func(this value, args []value) (value, error) {
		return toBool(arg(args, 0)), nil
	})
}

func consoleObject() *object {
	o := newObject()
	noop := nativeFn("log", func(_ value, args []value) (value, error) {
		return undefined, nil
	})
	o.set("log", noop)
	o.set("error", noop)
	o.set("warn", noop)
	o.set("info", noop)
	o.set("debug", noop)
	return o
}

func builtinParseInt(_ value, args []value) (value, error) {
	s := strings.TrimSpace(toStr(arg(args, 0)))
	radix := 10
	if len(args) > 1 && !isUndefined(args[1]) {
		if r := int(valueToNumber(args[1])); r != 0 {
			radix = r
		}
	}
	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = s[1:]
	} else if strings.HasPrefix(s, "+") {
		s = s[1:]
	}
	if (radix == 16 || radix == 10) && (strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X")) {
		s = s[2:]
		radix = 16
	}
	// take the longest valid prefix
	end := 0
	for end < len(s) && isRadixDigit(s[end], radix) {
		end++
	}
	if end == 0 {
		return math.NaN(), nil
	}
	n, err := strconv.ParseInt(s[:end], radix, 64)
	if err != nil {
		return math.NaN(), nil
	}
	f := float64(n)
	if neg {
		f = -f
	}
	return f, nil
}

func builtinParseFloat(_ value, args []value) (value, error) {
	s := strings.TrimSpace(toStr(arg(args, 0)))
	switch {
	case strings.HasPrefix(s, "Infinity") || strings.HasPrefix(s, "+Infinity"):
		return math.Inf(1), nil
	case strings.HasPrefix(s, "-Infinity"):
		return math.Inf(-1), nil
	}
	end := 0
	seenDot := false
	seenE := false
	for end < len(s) {
		c := s[end]
		if c >= '0' && c <= '9' {
			end++
		} else if c == '.' && !seenDot && !seenE {
			seenDot = true
			end++
		} else if (c == 'e' || c == 'E') && !seenE && end > 0 {
			seenE = true
			end++
			if end < len(s) && (s[end] == '+' || s[end] == '-') {
				end++
			}
		} else if (c == '-' || c == '+') && end == 0 {
			end++
		} else {
			break
		}
	}
	if end == 0 {
		return math.NaN(), nil
	}
	f, err := strconv.ParseFloat(s[:end], 64)
	if err != nil {
		return math.NaN(), nil
	}
	return f, nil
}

func isRadixDigit(c byte, radix int) bool {
	var d int
	switch {
	case c >= '0' && c <= '9':
		d = int(c - '0')
	case c >= 'a' && c <= 'z':
		d = int(c-'a') + 10
	case c >= 'A' && c <= 'Z':
		d = int(c-'A') + 10
	default:
		return false
	}
	return d < radix
}

// newBuiltin handles `new X(...)` for the built-in constructors.
func (ip *interp) newBuiltin(name string, args []value) (value, bool, error) {
	switch name {
	case "Array":
		v, err := ip.arrayConstructor().native(undefined, args)
		return v, true, err
	case "Object":
		return newObject(), true, nil
	case "Error", "TypeError", "RangeError", "SyntaxError", "ReferenceError":
		o := newObject()
		o.class = "Error"
		o.set("name", name)
		msg := ""
		if len(args) > 0 {
			msg = toStr(args[0])
		}
		o.set("message", msg)
		o.set("stack", name+": "+msg)
		return o, true, nil
	case "Map":
		return newMap(), true, nil
	case "Set":
		return newSet(args), true, nil
	case "Date":
		// Minimal Date: stores nothing time-based to stay deterministic.
		o := newObject()
		o.class = "Date"
		o.set("getTime", nativeFn("getTime", func(_ value, a []value) (value, error) { return float64(0), nil }))
		o.set("toISOString", nativeFn("toISOString", func(_ value, a []value) (value, error) {
			return "1970-01-01T00:00:00.000Z", nil
		}))
		return o, true, nil
	}
	return nil, false, nil
}

// newMap / newSet provide lightweight versions backed by an object.
func newMap() *object {
	o := newObject()
	o.class = "Map"
	store := newObject()
	o.set("set", nativeFn("set", func(_ value, args []value) (value, error) {
		store.set(toStr(arg(args, 0)), arg(args, 1))
		o.set("size", float64(len(store.keys)))
		return o, nil
	}))
	o.set("get", nativeFn("get", func(_ value, args []value) (value, error) {
		if v, ok := store.get(toStr(arg(args, 0))); ok {
			return v, nil
		}
		return undefined, nil
	}))
	o.set("has", nativeFn("has", func(_ value, args []value) (value, error) {
		_, ok := store.get(toStr(arg(args, 0)))
		return ok, nil
	}))
	o.set("delete", nativeFn("delete", func(_ value, args []value) (value, error) {
		store.delete(toStr(arg(args, 0)))
		o.set("size", float64(len(store.keys)))
		return true, nil
	}))
	o.set("size", float64(0))
	return o
}

func newSet(args []value) *object {
	o := newObject()
	o.class = "Set"
	seen := map[string]bool{}
	// items is stored on the object (under a hidden key) so the Set is iterable
	// via for-of / spread / Array.from, which read it through setItems().
	items := newArray()
	add := func(v value) {
		k := toStr(v)
		if !seen[k] {
			seen[k] = true
			items.elems = append(items.elems, v)
		}
	}
	if len(args) > 0 {
		if it, err := iterableValues(args[0]); err == nil {
			for _, e := range it {
				add(e)
			}
		}
	}
	o.props["@@items"] = items // hidden: not added to keys, so non-enumerable
	o.set("add", nativeFn("add", func(_ value, a []value) (value, error) {
		add(arg(a, 0))
		o.set("size", float64(len(items.elems)))
		return o, nil
	}))
	o.set("has", nativeFn("has", func(_ value, a []value) (value, error) {
		return seen[toStr(arg(a, 0))], nil
	}))
	o.set("delete", nativeFn("delete", func(_ value, a []value) (value, error) {
		k := toStr(arg(a, 0))
		if !seen[k] {
			return false, nil
		}
		delete(seen, k)
		for i, e := range items.elems {
			if toStr(e) == k {
				items.elems = append(items.elems[:i], items.elems[i+1:]...)
				break
			}
		}
		o.set("size", float64(len(items.elems)))
		return true, nil
	}))
	o.set("values", nativeFn("values", func(_ value, a []value) (value, error) {
		out := newArray()
		out.elems = append(out.elems, items.elems...)
		return out, nil
	}))
	o.set("size", float64(len(items.elems)))
	return o
}

func encodeURIComponent(s string) string {
	const upperhex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			strings.IndexByte("-_.!~*'()", c) >= 0 {
			b.WriteByte(c)
		} else {
			b.WriteByte('%')
			b.WriteByte(upperhex[c>>4])
			b.WriteByte(upperhex[c&0x0f])
		}
	}
	return b.String()
}
