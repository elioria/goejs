package goejs

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// stringMember resolves a property/method on a string primitive.
func (ip *interp) stringMember(s string, key string) (value, error) {
	if key == "length" {
		return float64(utf8.RuneCountInString(s)), nil
	}
	if idx, err := strconv.Atoi(key); err == nil {
		runes := []rune(s)
		if idx >= 0 && idx < len(runes) {
			return string(runes[idx]), nil
		}
		return undefined, nil
	}
	if m := ip.stringMethod(s, key); m != nil {
		return m, nil
	}
	return undefined, nil
}

func (ip *interp) stringMethod(s string, key string) value {
	runes := []rune(s)
	switch key {
	case "toUpperCase":
		return nativeFn("toUpperCase", func(_ value, args []value) (value, error) {
			return strings.ToUpper(s), nil
		})
	case "toLowerCase":
		return nativeFn("toLowerCase", func(_ value, args []value) (value, error) {
			return strings.ToLower(s), nil
		})
	case "trim":
		return nativeFn("trim", func(_ value, args []value) (value, error) {
			return strings.TrimSpace(s), nil
		})
	case "trimStart":
		return nativeFn("trimStart", func(_ value, args []value) (value, error) {
			return strings.TrimLeft(s, " \t\r\n\v\f"), nil
		})
	case "trimEnd":
		return nativeFn("trimEnd", func(_ value, args []value) (value, error) {
			return strings.TrimRight(s, " \t\r\n\v\f"), nil
		})
	case "charAt":
		return nativeFn("charAt", func(_ value, args []value) (value, error) {
			i := int(valueToNumber(arg(args, 0)))
			if i >= 0 && i < len(runes) {
				return string(runes[i]), nil
			}
			return "", nil
		})
	case "charCodeAt":
		return nativeFn("charCodeAt", func(_ value, args []value) (value, error) {
			i := int(valueToNumber(arg(args, 0)))
			if i >= 0 && i < len(runes) {
				return float64(runes[i]), nil
			}
			return nan(), nil
		})
	case "codePointAt":
		return nativeFn("codePointAt", func(_ value, args []value) (value, error) {
			i := int(valueToNumber(arg(args, 0)))
			if i >= 0 && i < len(runes) {
				return float64(runes[i]), nil
			}
			return undefined, nil
		})
	case "indexOf":
		return nativeFn("indexOf", func(_ value, args []value) (value, error) {
			sub := toStr(arg(args, 0))
			from := 0
			if len(args) > 1 && !isUndefined(args[1]) {
				from = int(valueToNumber(args[1]))
			}
			if from < 0 {
				from = 0
			}
			if from > len(runes) {
				from = len(runes)
			}
			byteFrom := len(string(runes[:from]))
			idx := strings.Index(s[byteFrom:], sub)
			if idx < 0 {
				return float64(-1), nil
			}
			return float64(runeIndex(s, byteFrom+idx)), nil
		})
	case "lastIndexOf":
		return nativeFn("lastIndexOf", func(_ value, args []value) (value, error) {
			sub := toStr(arg(args, 0))
			return float64(runeIndex(s, strings.LastIndex(s, sub))), nil
		})
	case "includes":
		return nativeFn("includes", func(_ value, args []value) (value, error) {
			sub := toStr(arg(args, 0))
			from := 0
			if len(args) > 1 && !isUndefined(args[1]) {
				from = clampIndex(int(valueToNumber(args[1])), len(runes))
			}
			return strings.Contains(string(runes[from:]), sub), nil
		})
	case "startsWith":
		return nativeFn("startsWith", func(_ value, args []value) (value, error) {
			sub := toStr(arg(args, 0))
			from := 0
			if len(args) > 1 && !isUndefined(args[1]) {
				from = clampIndex(int(valueToNumber(args[1])), len(runes))
			}
			return strings.HasPrefix(string(runes[from:]), sub), nil
		})
	case "endsWith":
		return nativeFn("endsWith", func(_ value, args []value) (value, error) {
			sub := toStr(arg(args, 0))
			end := len(runes)
			if len(args) > 1 && !isUndefined(args[1]) {
				end = clampIndex(int(valueToNumber(args[1])), len(runes))
			}
			return strings.HasSuffix(string(runes[:end]), sub), nil
		})
	case "slice":
		return nativeFn("slice", func(_ value, args []value) (value, error) {
			start, end := sliceBounds(args, len(runes))
			return string(runes[start:end]), nil
		})
	case "substring":
		return nativeFn("substring", func(_ value, args []value) (value, error) {
			a := clampIndex(int(valueToNumber(arg(args, 0))), len(runes))
			b := len(runes)
			if len(args) > 1 && !isUndefined(args[1]) {
				b = clampIndex(int(valueToNumber(args[1])), len(runes))
			}
			if a > b {
				a, b = b, a
			}
			return string(runes[a:b]), nil
		})
	case "substr":
		return nativeFn("substr", func(_ value, args []value) (value, error) {
			start := normIndex(int(valueToNumber(arg(args, 0))), len(runes))
			length := len(runes) - start
			if len(args) > 1 && !isUndefined(args[1]) {
				length = int(valueToNumber(args[1]))
			}
			if length < 0 {
				length = 0
			}
			end := start + length
			if end > len(runes) {
				end = len(runes)
			}
			return string(runes[start:end]), nil
		})
	case "split":
		return nativeFn("split", func(_ value, args []value) (value, error) {
			out := newArray()
			// optional limit (second arg) caps the number of returned segments
			limit := -1
			if len(args) > 1 && !isUndefined(args[1]) {
				limit = int(valueToNumber(args[1]))
				if limit < 0 {
					limit = 0
				}
			}
			capLimit := func() {
				if limit >= 0 && len(out.elems) > limit {
					out.elems = out.elems[:limit]
				}
			}
			if len(args) == 0 || isUndefined(args[0]) {
				out.elems = append(out.elems, s)
				capLimit()
				return out, nil
			}
			if re, ok := args[0].(*object); ok && re.class == "RegExp" {
				rx, err := compiledRegex(re)
				if err != nil {
					return nil, err
				}
				for _, part := range rx.Split(s, -1) {
					out.elems = append(out.elems, part)
				}
				capLimit()
				return out, nil
			}
			sep := toStr(args[0])
			if sep == "" {
				for _, r := range s {
					out.elems = append(out.elems, string(r))
				}
				capLimit()
				return out, nil
			}
			for _, part := range strings.Split(s, sep) {
				out.elems = append(out.elems, part)
			}
			capLimit()
			return out, nil
		})
	case "replace":
		return nativeFn("replace", func(_ value, args []value) (value, error) {
			return ip.stringReplace(s, arg(args, 0), arg(args, 1), false)
		})
	case "replaceAll":
		return nativeFn("replaceAll", func(_ value, args []value) (value, error) {
			return ip.stringReplace(s, arg(args, 0), arg(args, 1), true)
		})
	case "repeat":
		return nativeFn("repeat", func(_ value, args []value) (value, error) {
			n := int(valueToNumber(arg(args, 0)))
			if n < 0 {
				return nil, throwError("RangeError", "Invalid count value")
			}
			return strings.Repeat(s, n), nil
		})
	case "padStart":
		return nativeFn("padStart", func(_ value, args []value) (value, error) {
			return pad(s, args, true), nil
		})
	case "padEnd":
		return nativeFn("padEnd", func(_ value, args []value) (value, error) {
			return pad(s, args, false), nil
		})
	case "concat":
		return nativeFn("concat", func(_ value, args []value) (value, error) {
			var b strings.Builder
			b.WriteString(s)
			for _, a := range args {
				b.WriteString(toStr(a))
			}
			return b.String(), nil
		})
	case "match":
		return nativeFn("match", func(_ value, args []value) (value, error) {
			re, ok := arg(args, 0).(*object)
			if !ok || re.class != "RegExp" {
				return null, nil
			}
			rx, err := compiledRegex(re)
			if err != nil {
				return nil, err
			}
			global := strings.Contains(flagsOf(re), "g")
			if global {
				ms := rx.FindAllString(s, -1)
				if ms == nil {
					return null, nil
				}
				out := newArray()
				for _, m := range ms {
					out.elems = append(out.elems, m)
				}
				return out, nil
			}
			m := rx.FindStringSubmatch(s)
			if m == nil {
				return null, nil
			}
			out := newArray()
			for _, g := range m {
				out.elems = append(out.elems, g)
			}
			return out, nil
		})
	case "test":
		// not a string method, but harmless
		return nil
	case "toString", "valueOf":
		return nativeFn(key, func(_ value, args []value) (value, error) {
			return s, nil
		})
	}
	return nil
}

func pad(s string, args []value, atStart bool) string {
	targetLen := int(valueToNumber(arg(args, 0)))
	padStr := " "
	if len(args) > 1 && !isUndefined(args[1]) {
		padStr = toStr(args[1])
	}
	cur := utf8.RuneCountInString(s)
	if cur >= targetLen || padStr == "" {
		return s
	}
	need := targetLen - cur
	var fill strings.Builder
	padRunes := []rune(padStr)
	for fill.Len() < need*utf8.RuneLen(padRunes[0]) && utf8.RuneCountInString(fill.String()) < need {
		fill.WriteString(padStr)
	}
	f := []rune(fill.String())
	if len(f) > need {
		f = f[:need]
	}
	if atStart {
		return string(f) + s
	}
	return s + string(f)
}

func (ip *interp) stringReplace(s string, pat, repl value, all bool) (value, error) {
	replFn, replIsFn := repl.(*function)

	// regex pattern
	if re, ok := pat.(*object); ok && re.class == "RegExp" {
		rx, err := compiledRegex(re)
		if err != nil {
			return nil, err
		}
		global := all || strings.Contains(flagsOf(re), "g")
		limit := 1
		if global {
			limit = -1
		}
		locs := rx.FindAllStringSubmatchIndex(s, limit)
		if locs == nil {
			return s, nil
		}
		var b strings.Builder
		last := 0
		for _, loc := range locs {
			b.WriteString(s[last:loc[0]])
			groups := submatchStrings(s, loc)
			if replIsFn {
				callArgs := make([]value, 0, len(groups)+2)
				for _, g := range groups {
					callArgs = append(callArgs, g)
				}
				callArgs = append(callArgs, float64(runeIndex(s, loc[0])), s)
				r, err := ip.callFunction(replFn, undefined, callArgs)
				if err != nil {
					return nil, err
				}
				b.WriteString(toStr(r))
			} else {
				b.WriteString(expandReplacement(toStr(repl), groups, s, loc[0], loc[1]))
			}
			last = loc[1]
		}
		b.WriteString(s[last:])
		return b.String(), nil
	}

	// plain string pattern
	target := toStr(pat)
	if replIsFn {
		idx := strings.Index(s, target)
		if idx < 0 {
			return s, nil
		}
		replaceOne := func(at int) (string, error) {
			r, err := ip.callFunction(replFn, undefined, []value{target, float64(runeIndex(s, at)), s})
			if err != nil {
				return "", err
			}
			return toStr(r), nil
		}
		if !all {
			rep, err := replaceOne(idx)
			if err != nil {
				return nil, err
			}
			return s[:idx] + rep + s[idx+len(target):], nil
		}
		var b strings.Builder
		rest := s
		offset := 0
		for {
			i := strings.Index(rest, target)
			if i < 0 || target == "" {
				b.WriteString(rest)
				break
			}
			b.WriteString(rest[:i])
			rep, err := replaceOne(offset + i)
			if err != nil {
				return nil, err
			}
			b.WriteString(rep)
			rest = rest[i+len(target):]
			offset += i + len(target)
		}
		return b.String(), nil
	}

	// For string-pattern replacement, JS only honors $$ and $& specials (not $1).
	replStr := expandReplacementSimple(toStr(repl))
	if all {
		return strings.ReplaceAll(s, target, replStr), nil
	}
	return strings.Replace(s, target, replStr, 1), nil
}

// submatchStrings extracts the matched groups (group 0 = whole match) from a
// FindAllStringSubmatchIndex result. Unmatched optional groups become undefined.
func submatchStrings(s string, loc []int) []value {
	out := make([]value, 0, len(loc)/2)
	for i := 0; i < len(loc); i += 2 {
		if loc[i] < 0 {
			out = append(out, undefined)
		} else {
			out = append(out, s[loc[i]:loc[i+1]])
		}
	}
	return out
}

// expandReplacement applies JS $-substitution to a regex replacement string:
// $$ -> $, $& -> whole match, $` -> prefix, $' -> suffix, $N / $NN -> group N.
func expandReplacement(repl string, groups []value, s string, start, end int) string {
	var b strings.Builder
	for i := 0; i < len(repl); i++ {
		if repl[i] != '$' || i+1 >= len(repl) {
			b.WriteByte(repl[i])
			continue
		}
		next := repl[i+1]
		switch {
		case next == '$':
			b.WriteByte('$')
			i++
		case next == '&':
			if len(groups) > 0 && !isUndefined(groups[0]) {
				b.WriteString(toStr(groups[0]))
			}
			i++
		case next == '`':
			b.WriteString(s[:start])
			i++
		case next == '\'':
			b.WriteString(s[end:])
			i++
		case next >= '0' && next <= '9':
			// try two-digit group first, then one-digit
			n := int(next - '0')
			consumed := 1
			if i+2 < len(repl) && repl[i+2] >= '0' && repl[i+2] <= '9' {
				two := n*10 + int(repl[i+2]-'0')
				if two < len(groups) {
					n = two
					consumed = 2
				}
			}
			if n >= 1 && n < len(groups) {
				if !isUndefined(groups[n]) {
					b.WriteString(toStr(groups[n]))
				}
				i += consumed
			} else {
				b.WriteByte('$')
			}
		default:
			b.WriteByte('$')
		}
	}
	return b.String()
}

// expandReplacementSimple handles $$ -> $ for plain-string replacement.
func expandReplacementSimple(repl string) string {
	if !strings.Contains(repl, "$") {
		return repl
	}
	return strings.ReplaceAll(repl, "$$", "$")
}

func runeIndex(s string, byteIdx int) int {
	if byteIdx < 0 {
		return -1
	}
	return utf8.RuneCountInString(s[:byteIdx])
}

func clampIndex(i, n int) int {
	if i < 0 {
		return 0
	}
	if i > n {
		return n
	}
	return i
}

func nan() value {
	return zeroDivNaN()
}

// numberMember resolves Number.prototype methods.
func numberMember(f float64, key string) (value, error) {
	switch key {
	case "toFixed":
		return nativeFn("toFixed", func(_ value, args []value) (value, error) {
			digits := 0
			if len(args) > 0 {
				digits = int(valueToNumber(args[0]))
			}
			return strconv.FormatFloat(f, 'f', digits, 64), nil
		}), nil
	case "toString":
		return nativeFn("toString", func(_ value, args []value) (value, error) {
			if len(args) > 0 && !isUndefined(args[0]) {
				base := int(valueToNumber(args[0]))
				if base >= 2 && base <= 36 && f == float64(int64(f)) {
					return strconv.FormatInt(int64(f), base), nil
				}
			}
			return numberToString(f), nil
		}), nil
	case "toPrecision":
		return nativeFn("toPrecision", func(_ value, args []value) (value, error) {
			if len(args) == 0 || isUndefined(args[0]) {
				return numberToString(f), nil
			}
			p := int(valueToNumber(args[0]))
			return strconv.FormatFloat(f, 'g', p, 64), nil
		}), nil
	case "valueOf":
		return nativeFn("valueOf", func(_ value, args []value) (value, error) {
			return f, nil
		}), nil
	}
	return undefined, nil
}
