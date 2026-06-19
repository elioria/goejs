package goejs

import (
	"sort"
	"strconv"
	"strings"
)

// arrayMember resolves a property/method on an array value.
func (ip *interp) arrayMember(a *arrayObject, key string) (value, error) {
	if key == "length" {
		return float64(len(a.elems)), nil
	}
	if idx, err := strconv.Atoi(key); err == nil {
		if idx >= 0 && idx < len(a.elems) {
			return a.elems[idx], nil
		}
		return undefined, nil
	}
	if a.extra != nil {
		if v, ok := a.extra.get(key); ok {
			return v, nil
		}
	}
	if m := ip.arrayMethod(a, key); m != nil {
		return m, nil
	}
	return undefined, nil
}

// arrayMethod returns the named Array.prototype method bound to a, or nil.
func (ip *interp) arrayMethod(a *arrayObject, key string) value {
	switch key {
	case "push":
		return nativeFn("push", func(_ value, args []value) (value, error) {
			a.elems = append(a.elems, args...)
			return float64(len(a.elems)), nil
		})
	case "pop":
		return nativeFn("pop", func(_ value, args []value) (value, error) {
			if len(a.elems) == 0 {
				return undefined, nil
			}
			last := a.elems[len(a.elems)-1]
			a.elems = a.elems[:len(a.elems)-1]
			return last, nil
		})
	case "shift":
		return nativeFn("shift", func(_ value, args []value) (value, error) {
			if len(a.elems) == 0 {
				return undefined, nil
			}
			first := a.elems[0]
			a.elems = a.elems[1:]
			return first, nil
		})
	case "unshift":
		return nativeFn("unshift", func(_ value, args []value) (value, error) {
			a.elems = append(append([]value{}, args...), a.elems...)
			return float64(len(a.elems)), nil
		})
	case "slice":
		return nativeFn("slice", func(_ value, args []value) (value, error) {
			start, end := sliceBounds(args, len(a.elems))
			out := newArray()
			out.elems = append(out.elems, a.elems[start:end]...)
			return out, nil
		})
	case "splice":
		return nativeFn("splice", func(_ value, args []value) (value, error) {
			return a.splice(args), nil
		})
	case "concat":
		return nativeFn("concat", func(_ value, args []value) (value, error) {
			out := newArray()
			out.elems = append(out.elems, a.elems...)
			for _, x := range args {
				if other, ok := x.(*arrayObject); ok {
					out.elems = append(out.elems, other.elems...)
				} else {
					out.elems = append(out.elems, x)
				}
			}
			return out, nil
		})
	case "join":
		return nativeFn("join", func(_ value, args []value) (value, error) {
			sep := ","
			if len(args) > 0 && !isUndefined(args[0]) {
				sep = toStr(args[0])
			}
			return arrayJoin(a, sep), nil
		})
	case "indexOf":
		return nativeFn("indexOf", func(_ value, args []value) (value, error) {
			target := arg(args, 0)
			from := 0
			if len(args) > 1 && !isUndefined(args[1]) {
				from = int(valueToNumber(args[1]))
				if from < 0 {
					from += len(a.elems)
				}
				if from < 0 {
					from = 0
				}
			}
			for i := from; i < len(a.elems); i++ {
				if strictEquals(a.elems[i], target) {
					return float64(i), nil
				}
			}
			return float64(-1), nil
		})
	case "lastIndexOf":
		return nativeFn("lastIndexOf", func(_ value, args []value) (value, error) {
			target := arg(args, 0)
			for i := len(a.elems) - 1; i >= 0; i-- {
				if strictEquals(a.elems[i], target) {
					return float64(i), nil
				}
			}
			return float64(-1), nil
		})
	case "includes":
		return nativeFn("includes", func(_ value, args []value) (value, error) {
			target := arg(args, 0)
			for _, e := range a.elems {
				if strictEquals(e, target) {
					return true, nil
				}
			}
			return false, nil
		})
	case "reverse":
		return nativeFn("reverse", func(_ value, args []value) (value, error) {
			for i, j := 0, len(a.elems)-1; i < j; i, j = i+1, j-1 {
				a.elems[i], a.elems[j] = a.elems[j], a.elems[i]
			}
			return a, nil
		})
	case "fill":
		return nativeFn("fill", func(_ value, args []value) (value, error) {
			v := arg(args, 0)
			start, end := sliceBounds(args[1:], len(a.elems))
			for i := start; i < end; i++ {
				a.elems[i] = v
			}
			return a, nil
		})
	case "flat":
		return nativeFn("flat", func(_ value, args []value) (value, error) {
			depth := 1
			if len(args) > 0 {
				depth = int(valueToNumber(args[0]))
			}
			return flatten(a, depth), nil
		})
	case "map":
		return ip.arrayCallback("map", a, func(cb *function, _ value) (value, error) {
			out := newArray()
			for i, e := range a.elems {
				r, err := ip.callFunction(cb, undefined, []value{e, float64(i), a})
				if err != nil {
					return nil, err
				}
				out.elems = append(out.elems, r)
			}
			return out, nil
		})
	case "filter":
		return ip.arrayCallback("filter", a, func(cb *function, _ value) (value, error) {
			out := newArray()
			for i, e := range a.elems {
				r, err := ip.callFunction(cb, undefined, []value{e, float64(i), a})
				if err != nil {
					return nil, err
				}
				if toBool(r) {
					out.elems = append(out.elems, e)
				}
			}
			return out, nil
		})
	case "forEach":
		return ip.arrayCallback("forEach", a, func(cb *function, _ value) (value, error) {
			for i, e := range a.elems {
				if _, err := ip.callFunction(cb, undefined, []value{e, float64(i), a}); err != nil {
					return nil, err
				}
			}
			return undefined, nil
		})
	case "find":
		return ip.arrayCallback("find", a, func(cb *function, _ value) (value, error) {
			for i, e := range a.elems {
				r, err := ip.callFunction(cb, undefined, []value{e, float64(i), a})
				if err != nil {
					return nil, err
				}
				if toBool(r) {
					return e, nil
				}
			}
			return undefined, nil
		})
	case "findIndex":
		return ip.arrayCallback("findIndex", a, func(cb *function, _ value) (value, error) {
			for i, e := range a.elems {
				r, err := ip.callFunction(cb, undefined, []value{e, float64(i), a})
				if err != nil {
					return nil, err
				}
				if toBool(r) {
					return float64(i), nil
				}
			}
			return float64(-1), nil
		})
	case "some":
		return ip.arrayCallback("some", a, func(cb *function, _ value) (value, error) {
			for i, e := range a.elems {
				r, err := ip.callFunction(cb, undefined, []value{e, float64(i), a})
				if err != nil {
					return nil, err
				}
				if toBool(r) {
					return true, nil
				}
			}
			return false, nil
		})
	case "every":
		return ip.arrayCallback("every", a, func(cb *function, _ value) (value, error) {
			for i, e := range a.elems {
				r, err := ip.callFunction(cb, undefined, []value{e, float64(i), a})
				if err != nil {
					return nil, err
				}
				if !toBool(r) {
					return false, nil
				}
			}
			return true, nil
		})
	case "reduce":
		return nativeFn("reduce", func(_ value, args []value) (value, error) {
			cb, ok := arg(args, 0).(*function)
			if !ok {
				return nil, throwError("TypeError", "reduce callback is not a function")
			}
			var acc value
			start := 0
			if len(args) > 1 {
				acc = args[1]
			} else {
				if len(a.elems) == 0 {
					return nil, throwError("TypeError", "Reduce of empty array with no initial value")
				}
				acc = a.elems[0]
				start = 1
			}
			for i := start; i < len(a.elems); i++ {
				r, err := ip.callFunction(cb, undefined, []value{acc, a.elems[i], float64(i), a})
				if err != nil {
					return nil, err
				}
				acc = r
			}
			return acc, nil
		})
	case "reduceRight":
		return nativeFn("reduceRight", func(_ value, args []value) (value, error) {
			cb, ok := arg(args, 0).(*function)
			if !ok {
				return nil, throwError("TypeError", "reduceRight callback is not a function")
			}
			var acc value
			start := len(a.elems) - 1
			if len(args) > 1 {
				acc = args[1]
			} else {
				if len(a.elems) == 0 {
					return nil, throwError("TypeError", "Reduce of empty array with no initial value")
				}
				acc = a.elems[start]
				start--
			}
			for i := start; i >= 0; i-- {
				r, err := ip.callFunction(cb, undefined, []value{acc, a.elems[i], float64(i), a})
				if err != nil {
					return nil, err
				}
				acc = r
			}
			return acc, nil
		})
	case "sort":
		return nativeFn("sort", func(_ value, args []value) (value, error) {
			return ip.arraySort(a, arg(args, 0))
		})
	case "flatMap":
		return ip.arrayCallback("flatMap", a, func(cb *function, _ value) (value, error) {
			out := newArray()
			for i, e := range a.elems {
				r, err := ip.callFunction(cb, undefined, []value{e, float64(i), a})
				if err != nil {
					return nil, err
				}
				if sub, ok := r.(*arrayObject); ok {
					out.elems = append(out.elems, sub.elems...)
				} else {
					out.elems = append(out.elems, r)
				}
			}
			return out, nil
		})
	case "keys":
		return nativeFn("keys", func(_ value, args []value) (value, error) {
			out := newArray()
			for i := range a.elems {
				out.elems = append(out.elems, float64(i))
			}
			return out, nil
		})
	case "toString":
		return nativeFn("toString", func(_ value, args []value) (value, error) {
			return arrayJoin(a, ","), nil
		})
	}
	return nil
}

// arrayCallback wraps a method that requires a function first argument.
func (ip *interp) arrayCallback(name string, a *arrayObject, body func(cb *function, this value) (value, error)) value {
	return nativeFn(name, func(this value, args []value) (value, error) {
		cb, ok := arg(args, 0).(*function)
		if !ok {
			return nil, throwError("TypeError", name+" callback is not a function")
		}
		return body(cb, this)
	})
}

func (ip *interp) arraySort(a *arrayObject, cmp value) (value, error) {
	cmpFn, hasCmp := cmp.(*function)
	var sortErr error
	sort.SliceStable(a.elems, func(i, j int) bool {
		if sortErr != nil {
			return false
		}
		x, y := a.elems[i], a.elems[j]
		// undefined sorts to the end
		if isUndefined(x) {
			return false
		}
		if isUndefined(y) {
			return true
		}
		if hasCmp {
			r, err := ip.callFunction(cmpFn, undefined, []value{x, y})
			if err != nil {
				sortErr = err
				return false
			}
			return valueToNumber(r) < 0
		}
		return toStr(x) < toStr(y)
	})
	if sortErr != nil {
		return nil, sortErr
	}
	return a, nil
}

func (a *arrayObject) splice(args []value) value {
	n := len(a.elems)
	start := 0
	if len(args) > 0 {
		start = normIndex(int(valueToNumber(args[0])), n)
	}
	delCount := n - start
	if len(args) > 1 {
		delCount = int(valueToNumber(args[1]))
		if delCount < 0 {
			delCount = 0
		}
		if delCount > n-start {
			delCount = n - start
		}
	}
	removed := newArray()
	removed.elems = append(removed.elems, a.elems[start:start+delCount]...)
	var inserts []value
	if len(args) > 2 {
		inserts = args[2:]
	}
	tail := append([]value{}, a.elems[start+delCount:]...)
	a.elems = append(a.elems[:start], append(inserts, tail...)...)
	return removed
}

func flatten(a *arrayObject, depth int) *arrayObject {
	out := newArray()
	for _, e := range a.elems {
		if sub, ok := e.(*arrayObject); ok && depth > 0 {
			flat := flatten(sub, depth-1)
			out.elems = append(out.elems, flat.elems...)
		} else {
			out.elems = append(out.elems, e)
		}
	}
	return out
}

// sliceBounds resolves (start, end) arguments against length, JS-style.
func sliceBounds(args []value, n int) (int, int) {
	start := 0
	end := n
	if len(args) > 0 && !isUndefined(args[0]) {
		start = normIndex(int(valueToNumber(args[0])), n)
	}
	if len(args) > 1 && !isUndefined(args[1]) {
		end = normIndex(int(valueToNumber(args[1])), n)
	}
	if start > end {
		start = end
	}
	return start, end
}

func normIndex(i, n int) int {
	if i < 0 {
		i += n
	}
	if i < 0 {
		return 0
	}
	if i > n {
		return n
	}
	return i
}

var _ = strings.TrimSpace
