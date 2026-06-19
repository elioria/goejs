package goejs

import "strings"

// compileToSource turns parsed segments into a single JavaScript program source
// string, mirroring the mde/ejs strategy: text and output expressions become
// __append(...) statements, while <% %> code is spliced verbatim. Because EJS
// control-flow tags open a brace in one segment and close it in another, the
// whole template must be one program — so we build that program here and hand
// it to the native JS parser as a unit.
//
// The generated program references two names provided by the runtime:
//
//	__append(s)   appends s to the output (dropping null/undefined)
//	__escape(s)   the HTML escape function for <%= %>
//
// Both are seeded into the root scope before execution.
func compileToSource(segs []segment) string {
	var b strings.Builder
	for _, s := range segs {
		switch s.mode {
		case segText:
			if s.text == "" {
				continue
			}
			b.WriteString("__append(")
			b.WriteString(jsStringLiteral(s.text))
			b.WriteString(");\n")
		case segEscaped:
			b.WriteString("__append(__escape(")
			b.WriteString(stripTrailingSemi(s.text))
			b.WriteString("));\n")
		case segRaw:
			b.WriteString("__append(")
			b.WriteString(stripTrailingSemi(s.text))
			b.WriteString(");\n")
		case segEval:
			b.WriteString(strings.TrimSpace(s.text))
			b.WriteString("\n")
		case segComment:
			// dropped during parsing
		}
	}
	return b.String()
}

// stripTrailingSemi removes a single trailing semicolon so `<%= foo; %>` parses
// as an expression inside __append(...).
func stripTrailingSemi(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(s, ";")
	return strings.TrimSpace(s)
}

// jsStringLiteral encodes a Go string as a double-quoted JS string literal.
func jsStringLiteral(s string) string {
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
		default:
			if r < 0x20 {
				const hex = "0123456789abcdef"
				b.WriteString(`\u00`)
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
