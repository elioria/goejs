package goejs

import (
	"reflect"
)

// goToValue converts an arbitrary Go value into a goejs runtime value. This is
// the boundary where template locals (map[string]any, slices, structs, …) enter
// the interpreter. Reflection mirrors pongo2's approach so callers can pass
// ordinary Go data without wrapping.
func goToValue(v any) value {
	switch x := v.(type) {
	case nil:
		return null
	case undefinedT, nullT:
		return x
	case *object, *arrayObject, *function:
		// already a goejs composite value
		return x
	case bool:
		return x
	case string:
		return x
	case float64:
		return x
	case float32:
		return float64(x)
	case int:
		return float64(x)
	case int8:
		return float64(x)
	case int16:
		return float64(x)
	case int32:
		return float64(x)
	case int64:
		return float64(x)
	case uint:
		return float64(x)
	case uint8:
		return float64(x)
	case uint16:
		return float64(x)
	case uint32:
		return float64(x)
	case uint64:
		return float64(x)
	case map[string]any:
		return mapToObject(x)
	case []any:
		arr := newArray()
		for _, e := range x {
			arr.elems = append(arr.elems, goToValue(e))
		}
		return arr
	}
	return reflectToValue(reflect.ValueOf(v))
}

// reflectToValue handles Go values whose concrete type is not in the fast path
// above (named slices/maps/structs/pointers).
func reflectToValue(rv reflect.Value) value {
	if !rv.IsValid() {
		return undefined
	}
	switch rv.Kind() {
	case reflect.Ptr, reflect.Interface:
		if rv.IsNil() {
			return null
		}
		return reflectToValue(rv.Elem())
	case reflect.Bool:
		return rv.Bool()
	case reflect.String:
		return rv.String()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return float64(rv.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return float64(rv.Uint())
	case reflect.Float32, reflect.Float64:
		return rv.Float()
	case reflect.Slice, reflect.Array:
		arr := newArray()
		for i := 0; i < rv.Len(); i++ {
			arr.elems = append(arr.elems, reflectToValue(rv.Index(i)))
		}
		return arr
	case reflect.Map:
		obj := newObject()
		for _, k := range rv.MapKeys() {
			obj.set(toStr(reflectToValue(k)), reflectToValue(rv.MapIndex(k)))
		}
		sortObjectKeys(obj.keys)
		return obj
	case reflect.Struct:
		obj := newObject()
		rt := rv.Type()
		for i := 0; i < rt.NumField(); i++ {
			f := rt.Field(i)
			if f.PkgPath != "" { // unexported
				continue
			}
			name := f.Name
			if tag := f.Tag.Get("json"); tag != "" && tag != "-" {
				if comma := indexByte(tag, ','); comma >= 0 {
					tag = tag[:comma]
				}
				if tag != "" {
					name = tag
				}
			}
			obj.set(name, reflectToValue(rv.Field(i)))
		}
		return obj
	}
	return undefined
}

// mapToObject converts a Go string map into a goejs object, preserving the
// natural (sorted) key order for determinism.
func mapToObject(m map[string]any) *object {
	obj := newObject()
	if m == nil {
		return obj
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	// stable order: sort keys so iteration/output is deterministic
	sortStable(keys)
	for _, k := range keys {
		obj.set(k, goToValue(m[k]))
	}
	return obj
}

// objectToMap converts a goejs object back into a Go map (used when passing
// include data through the Go-side renderInclude).
func objectToMap(o *object) map[string]any {
	m := make(map[string]any, len(o.keys))
	for _, k := range o.keys {
		m[k] = valueToGo(o.props[k])
	}
	return m
}

// valueToGo converts a goejs runtime value back to a plain Go value.
func valueToGo(v value) any {
	switch x := v.(type) {
	case undefinedT, nullT:
		return nil
	case bool:
		return x
	case float64:
		return x
	case string:
		return x
	case *arrayObject:
		out := make([]any, len(x.elems))
		for i, e := range x.elems {
			out[i] = valueToGo(e)
		}
		return out
	case *object:
		return objectToMap(x)
	case *function:
		return x
	}
	return nil
}

func indexByte(s string, c byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return i
		}
	}
	return -1
}

func sortStable(keys []string) {
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j-1] > keys[j]; j-- {
			keys[j-1], keys[j] = keys[j], keys[j-1]
		}
	}
}
