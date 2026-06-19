package goejs

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// jsonStringify serializes v to JSON text. The ok result is false when v has no
// JSON representation (undefined or a function at the top level), matching
// JSON.stringify returning undefined.
func jsonStringify(v value, indent, curIndent string) (string, bool) {
	switch x := v.(type) {
	case undefinedT:
		return "", false
	case *function:
		return "", false
	case nullT:
		return "null", true
	case bool:
		if x {
			return "true", true
		}
		return "false", true
	case float64:
		return numberToString(x), true
	case string:
		return jsonQuote(x), true
	case *arrayObject:
		return jsonArray(x, indent, curIndent), true
	case *object:
		return jsonObjectStr(x, indent, curIndent), true
	}
	return "null", true
}

func jsonArray(a *arrayObject, indent, curIndent string) string {
	if len(a.elems) == 0 {
		return "[]"
	}
	nl, pad, inner := jsonFraming(indent, curIndent)
	var b strings.Builder
	b.WriteByte('[')
	b.WriteString(nl)
	for i, e := range a.elems {
		if i > 0 {
			b.WriteByte(',')
			b.WriteString(nl)
		}
		b.WriteString(inner)
		s, ok := jsonStringify(e, indent, inner)
		if !ok {
			s = "null" // undefined/function become null inside arrays
		}
		b.WriteString(s)
	}
	b.WriteString(nl)
	b.WriteString(pad)
	b.WriteByte(']')
	return b.String()
}

func jsonObjectStr(o *object, indent, curIndent string) string {
	// gather serializable entries first (undefined/function values are skipped)
	type kv struct{ k, v string }
	var entries []kv
	for _, k := range o.keys {
		s, ok := jsonStringify(o.props[k], indent, jsonInner(indent, curIndent))
		if !ok {
			continue
		}
		entries = append(entries, kv{k, s})
	}
	if len(entries) == 0 {
		return "{}"
	}
	nl, pad, inner := jsonFraming(indent, curIndent)
	colon := ":"
	if indent != "" {
		colon = ": "
	}
	var b strings.Builder
	b.WriteByte('{')
	b.WriteString(nl)
	for i, e := range entries {
		if i > 0 {
			b.WriteByte(',')
			b.WriteString(nl)
		}
		b.WriteString(inner)
		b.WriteString(jsonQuote(e.k))
		b.WriteString(colon)
		b.WriteString(e.v)
	}
	b.WriteString(nl)
	b.WriteString(pad)
	b.WriteByte('}')
	return b.String()
}

func jsonFraming(indent, curIndent string) (nl, pad, inner string) {
	if indent == "" {
		return "", "", ""
	}
	return "\n", curIndent, curIndent + indent
}

func jsonInner(indent, curIndent string) string {
	if indent == "" {
		return ""
	}
	return curIndent + indent
}

// jsonQuote renders a JSON string literal.
func jsonQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		default:
			if r < 0x20 {
				b.WriteString(`\u00`)
				const hex = "0123456789abcdef"
				b.WriteByte(hex[r>>4])
				b.WriteByte(hex[r&0xf])
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// jsonParse parses JSON text into goejs values.
func jsonParse(s string) (value, error) {
	p := &jsonParser{src: s}
	p.ws()
	v, err := p.parseValue()
	if err != nil {
		return nil, throwError("SyntaxError", err.Error())
	}
	p.ws()
	if p.pos != len(p.src) {
		return nil, throwError("SyntaxError", "Unexpected token in JSON")
	}
	return v, nil
}

type jsonParser struct {
	src string
	pos int
}

func (p *jsonParser) ws() {
	for p.pos < len(p.src) {
		switch p.src[p.pos] {
		case ' ', '\t', '\n', '\r':
			p.pos++
		default:
			return
		}
	}
}

func (p *jsonParser) parseValue() (value, error) {
	if p.pos >= len(p.src) {
		return nil, errJSON("unexpected end of JSON input")
	}
	switch c := p.src[p.pos]; {
	case c == '{':
		return p.parseObject()
	case c == '[':
		return p.parseArray()
	case c == '"':
		s, err := p.parseString()
		return s, err
	case c == 't':
		return p.parseLit("true", true)
	case c == 'f':
		return p.parseLit("false", false)
	case c == 'n':
		return p.parseLit("null", null)
	case c == '-' || (c >= '0' && c <= '9'):
		return p.parseNumber()
	}
	return nil, errJSON("unexpected token")
}

func (p *jsonParser) parseLit(lit string, v value) (value, error) {
	if strings.HasPrefix(p.src[p.pos:], lit) {
		p.pos += len(lit)
		return v, nil
	}
	return nil, errJSON("invalid literal")
}

func (p *jsonParser) parseNumber() (value, error) {
	start := p.pos
	for p.pos < len(p.src) {
		c := p.src[p.pos]
		if (c >= '0' && c <= '9') || c == '-' || c == '+' || c == '.' || c == 'e' || c == 'E' {
			p.pos++
		} else {
			break
		}
	}
	f, err := strconv.ParseFloat(p.src[start:p.pos], 64)
	if err != nil {
		return nil, errJSON("invalid number")
	}
	return f, nil
}

func (p *jsonParser) parseString() (string, error) {
	p.pos++ // opening quote
	var b strings.Builder
	for p.pos < len(p.src) {
		c := p.src[p.pos]
		if c == '"' {
			p.pos++
			return b.String(), nil
		}
		if c == '\\' {
			p.pos++
			if p.pos >= len(p.src) {
				break
			}
			switch p.src[p.pos] {
			case '"':
				b.WriteByte('"')
			case '\\':
				b.WriteByte('\\')
			case '/':
				b.WriteByte('/')
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			case 'b':
				b.WriteByte('\b')
			case 'f':
				b.WriteByte('\f')
			case 'u':
				if p.pos+4 < len(p.src) {
					if r, ok := parseHexRune(p.src[p.pos+1 : p.pos+5]); ok {
						b.WriteRune(r)
						p.pos += 4
					}
				}
			}
			p.pos++
			continue
		}
		r, size := utf8.DecodeRuneInString(p.src[p.pos:])
		b.WriteRune(r)
		p.pos += size
	}
	return "", errJSON("unterminated string")
}

func (p *jsonParser) parseArray() (value, error) {
	p.pos++ // [
	arr := newArray()
	p.ws()
	if p.pos < len(p.src) && p.src[p.pos] == ']' {
		p.pos++
		return arr, nil
	}
	for {
		p.ws()
		v, err := p.parseValue()
		if err != nil {
			return nil, err
		}
		arr.elems = append(arr.elems, v)
		p.ws()
		if p.pos >= len(p.src) {
			return nil, errJSON("unterminated array")
		}
		if p.src[p.pos] == ',' {
			p.pos++
			continue
		}
		if p.src[p.pos] == ']' {
			p.pos++
			return arr, nil
		}
		return nil, errJSON("expected , or ]")
	}
}

func (p *jsonParser) parseObject() (value, error) {
	p.pos++ // {
	obj := newObject()
	p.ws()
	if p.pos < len(p.src) && p.src[p.pos] == '}' {
		p.pos++
		return obj, nil
	}
	for {
		p.ws()
		if p.pos >= len(p.src) || p.src[p.pos] != '"' {
			return nil, errJSON("expected string key")
		}
		key, err := p.parseString()
		if err != nil {
			return nil, err
		}
		p.ws()
		if p.pos >= len(p.src) || p.src[p.pos] != ':' {
			return nil, errJSON("expected :")
		}
		p.pos++
		p.ws()
		v, err := p.parseValue()
		if err != nil {
			return nil, err
		}
		obj.set(key, v)
		p.ws()
		if p.pos >= len(p.src) {
			return nil, errJSON("unterminated object")
		}
		if p.src[p.pos] == ',' {
			p.pos++
			continue
		}
		if p.src[p.pos] == '}' {
			p.pos++
			return obj, nil
		}
		return nil, errJSON("expected , or }")
	}
}

type jsonErr string

func (e jsonErr) Error() string { return string(e) }
func errJSON(msg string) error  { return jsonErr(msg) }
