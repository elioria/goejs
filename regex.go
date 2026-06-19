package goejs

import (
	"math"
	"regexp"
	"strings"
)

// makeRegex builds a RegExp object value from a literal.
func makeRegex(pattern, flags string) (value, error) {
	o := newObject()
	o.class = "RegExp"
	o.set("source", pattern)
	o.set("flags", flags)
	o.set("global", strings.Contains(flags, "g"))
	o.set("ignoreCase", strings.Contains(flags, "i"))
	o.set("multiline", strings.Contains(flags, "m"))
	// validate eagerly so errors surface at construction
	if _, err := compileGoRegex(pattern, flags); err != nil {
		return nil, throwError("SyntaxError", "Invalid regular expression: "+err.Error())
	}
	return o, nil
}

func flagsOf(re *object) string {
	if f, ok := re.get("flags"); ok {
		return toStr(f)
	}
	return ""
}

// compiledRegex builds a Go *regexp.Regexp from a RegExp object.
func compiledRegex(re *object) (*regexp.Regexp, error) {
	src := ""
	if s, ok := re.get("source"); ok {
		src = toStr(s)
	}
	rx, err := compileGoRegex(src, flagsOf(re))
	if err != nil {
		return nil, throwError("SyntaxError", "Invalid regular expression: "+err.Error())
	}
	return rx, nil
}

// compileGoRegex translates JS regex flags to Go's (?ims) inline form. Note:
// Go's RE2 lacks lookaround/backreferences; such patterns will error, which we
// surface as a SyntaxError.
func compileGoRegex(pattern, flags string) (*regexp.Regexp, error) {
	var inline strings.Builder
	if strings.ContainsAny(flags, "ims") {
		inline.WriteString("(?")
		if strings.Contains(flags, "i") {
			inline.WriteString("i")
		}
		if strings.Contains(flags, "m") {
			inline.WriteString("m")
		}
		if strings.Contains(flags, "s") {
			inline.WriteString("s")
		}
		inline.WriteString(")")
	}
	return regexp.Compile(inline.String() + pattern)
}

// regexMethod resolves methods/properties on a RegExp object beyond its own
// data properties (test/exec). Wired through objectMember via a class check.
func (ip *interp) regexMethod(re *object, key string) value {
	switch key {
	case "test":
		return nativeFn("test", func(_ value, args []value) (value, error) {
			rx, err := compiledRegex(re)
			if err != nil {
				return nil, err
			}
			return rx.MatchString(toStr(arg(args, 0))), nil
		})
	case "exec":
		return nativeFn("exec", func(_ value, args []value) (value, error) {
			rx, err := compiledRegex(re)
			if err != nil {
				return nil, err
			}
			m := rx.FindStringSubmatch(toStr(arg(args, 0)))
			if m == nil {
				return null, nil
			}
			out := newArray()
			for _, g := range m {
				out.elems = append(out.elems, g)
			}
			return out, nil
		})
	case "toString":
		return nativeFn("toString", func(_ value, args []value) (value, error) {
			return toStr(re), nil
		})
	}
	return nil
}

func zeroDivNaN() value { return math.NaN() }
