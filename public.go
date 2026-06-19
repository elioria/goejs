package goejs

// This file exposes a small public surface for host programs that embed goejs
// and need to apply the engine's JavaScript coercion rules to values crossing
// the Go boundary (for example, a helper library injected via locals).

// ToString applies JS ToString semantics to a value produced by, or destined
// for, the interpreter (numbers render without a trailing ".0", arrays join with
// commas, nil/undefined become "undefined"/"null"/"" as in JS).
func ToString(v any) string {
	return toStr(goToValue(v))
}

// ToBoolean applies JS ToBoolean (truthiness) semantics: "", 0, NaN, null, and
// undefined are false; everything else is true.
func ToBoolean(v any) bool {
	return toBool(goToValue(v))
}

// ToNumber applies JS ToNumber coercion, returning the float64 result (which may
// be NaN). Integer-valued results can be cast by the caller.
func ToNumber(v any) float64 {
	return valueToNumber(goToValue(v))
}
