package goejs

import (
	"strconv"
)

// getMember reads property key from a value, dispatching to the appropriate
// prototype method table for strings, arrays, and objects.
func (ip *interp) getMember(obj value, key string) (value, error) {
	switch o := obj.(type) {
	case undefinedT:
		return nil, throwError("TypeError", "Cannot read properties of undefined (reading '"+key+"')")
	case nullT:
		return nil, throwError("TypeError", "Cannot read properties of null (reading '"+key+"')")
	case string:
		return ip.stringMember(o, key)
	case float64:
		return numberMember(o, key)
	case bool:
		return undefined, nil
	case *arrayObject:
		return ip.arrayMember(o, key)
	case *object:
		return ip.objectMember(o, key)
	case *function:
		return ip.functionMember(o, key)
	}
	return undefined, nil
}

// setMember writes key=v into obj.
func setMember(obj value, key string, v value) error {
	switch o := obj.(type) {
	case *object:
		o.set(key, v)
		return nil
	case *arrayObject:
		if idx, err := strconv.Atoi(key); err == nil && idx >= 0 {
			for len(o.elems) <= idx {
				o.elems = append(o.elems, undefined)
			}
			o.elems[idx] = v
			return nil
		}
		if key == "length" {
			n := int(valueToNumber(v))
			if n < 0 {
				n = 0
			}
			if n < len(o.elems) {
				o.elems = o.elems[:n]
			} else {
				for len(o.elems) < n {
					o.elems = append(o.elems, undefined)
				}
			}
			return nil
		}
		if o.extra == nil {
			o.extra = newObject()
		}
		o.extra.set(key, v)
		return nil
	case undefinedT, nullT:
		return throwError("TypeError", "Cannot set properties of "+toStr(obj))
	}
	// primitives silently ignore property writes (sloppy mode)
	return nil
}

func (ip *interp) objectMember(o *object, key string) (value, error) {
	if v, ok := o.get(key); ok {
		return v, nil
	}
	if o.class == "RegExp" {
		if m := ip.regexMethod(o, key); m != nil {
			return m, nil
		}
	}
	// generic object methods
	switch key {
	case "hasOwnProperty":
		return nativeFn("hasOwnProperty", func(this value, args []value) (value, error) {
			if len(args) == 0 {
				return false, nil
			}
			_, ok := o.get(toStr(args[0]))
			return ok, nil
		}), nil
	case "toString":
		return nativeFn("toString", func(this value, args []value) (value, error) {
			return toStr(o), nil
		}), nil
	}
	if o.proto != nil {
		return ip.objectMember(o.proto, key)
	}
	return undefined, nil
}

func (ip *interp) functionMember(f *function, key string) (value, error) {
	if f.staticProps != nil {
		if v, ok := f.staticProps[key]; ok {
			return v, nil
		}
	}
	switch key {
	case "name":
		return f.name, nil
	case "call":
		return nativeFn("call", func(this value, args []value) (value, error) {
			var t value = undefined
			if len(args) > 0 {
				t = args[0]
			}
			var rest []value
			if len(args) > 1 {
				rest = args[1:]
			}
			return ip.callFunction(f, t, rest)
		}), nil
	case "apply":
		return nativeFn("apply", func(this value, args []value) (value, error) {
			var t value = undefined
			if len(args) > 0 {
				t = args[0]
			}
			var rest []value
			if len(args) > 1 {
				if arr, ok := args[1].(*arrayObject); ok {
					rest = arr.elems
				}
			}
			return ip.callFunction(f, t, rest)
		}), nil
	case "bind":
		return nativeFn("bind", func(this value, args []value) (value, error) {
			var bt value = undefined
			if len(args) > 0 {
				bt = args[0]
			}
			bound := &function{
				name:    "bound " + f.name,
				decl:    f.decl,
				native:  f.native,
				closure: f.closure,
			}
			bound.boundThis = bt
			bound.hasBound = true
			return bound, nil
		}), nil
	case "toString":
		return nativeFn("toString", func(this value, args []value) (value, error) {
			return toStr(f), nil
		}), nil
	}
	return undefined, nil
}

// nativeFn wraps a Go closure as a callable function value.
func nativeFn(name string, fn func(this value, args []value) (value, error)) *function {
	return &function{name: name, native: fn}
}

func arg(args []value, i int) value {
	if i < len(args) {
		return args[i]
	}
	return undefined
}
