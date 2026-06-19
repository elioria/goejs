package goejs

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// lexer tokenizes the embedded-JavaScript subset that appears inside EJS tags.
// It is a hand-written scanner that tracks line/column for diagnostics. The
// regex-vs-division ambiguity is resolved with the standard heuristic: a "/"
// begins a regex literal only when the previous significant token cannot end
// an expression.
type lexer struct {
	src  string
	pos  int
	line int
	col  int

	tokens []token
	prev   token // last emitted token (for regex/division disambiguation)
}

// lex scans src into a token slice terminated by a tEOF token.
func lex(src string) ([]token, error) {
	l := &lexer{src: src, line: 1, col: 1}
	if err := l.run(); err != nil {
		return nil, err
	}
	return l.tokens, nil
}

func (l *lexer) run() error {
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			l.advance()
		case c == '/' && l.peekAt(1) == '/':
			l.skipLineComment()
		case c == '/' && l.peekAt(1) == '*':
			if err := l.skipBlockComment(); err != nil {
				return err
			}
		case c == '/' && l.regexAllowed():
			if err := l.lexRegex(); err != nil {
				return err
			}
		case c == '"' || c == '\'':
			if err := l.lexString(c); err != nil {
				return err
			}
		case c == '`':
			if err := l.lexTemplate(); err != nil {
				return err
			}
		case isDigit(c) || (c == '.' && isDigit(l.peekAt(1))):
			l.lexNumber()
		case isIdentStart(c):
			l.lexIdent()
		default:
			if err := l.lexPunct(); err != nil {
				return err
			}
		}
	}
	l.tokens = append(l.tokens, token{typ: tEOF, line: l.line, col: l.col})
	return nil
}

// advance consumes one byte, updating line/column counters.
func (l *lexer) advance() byte {
	c := l.src[l.pos]
	l.pos++
	if c == '\n' {
		l.line++
		l.col = 1
	} else {
		l.col++
	}
	return c
}

func (l *lexer) peekAt(off int) byte {
	if l.pos+off < len(l.src) {
		return l.src[l.pos+off]
	}
	return 0
}

func (l *lexer) emit(typ tokenType, val, raw string, line, col int) {
	t := token{typ: typ, val: val, raw: raw, line: line, col: col}
	l.tokens = append(l.tokens, t)
	l.prev = t
}

// regexAllowed reports whether a "/" at the cursor should start a regex
// literal, based on the previous significant token.
func (l *lexer) regexAllowed() bool {
	p := l.prev
	switch p.typ {
	case tNumber, tString, tTemplate, tRegex:
		return false
	case tIdent:
		return false
	case tKeyword:
		// keywords like return/typeof/in/new are followed by an expression
		switch p.val {
		case "this", "true", "false", "null", "undefined":
			return false
		}
		return true
	case tPunct:
		// after ) ] } a regex is not expected (those close expressions)
		switch p.val {
		case ")", "]", "}":
			return false
		}
		return true
	}
	return true // start of input
}

func (l *lexer) skipLineComment() {
	for l.pos < len(l.src) && l.src[l.pos] != '\n' {
		l.advance()
	}
}

func (l *lexer) skipBlockComment() error {
	startLine, startCol := l.line, l.col
	l.advance() // /
	l.advance() // *
	for l.pos < len(l.src) {
		if l.src[l.pos] == '*' && l.peekAt(1) == '/' {
			l.advance()
			l.advance()
			return nil
		}
		l.advance()
	}
	return l.errAt(startLine, startCol, "unterminated block comment")
}

func (l *lexer) lexString(quote byte) error {
	startLine, startCol := l.line, l.col
	rawStart := l.pos
	l.advance() // opening quote
	var b strings.Builder
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		if c == '\\' {
			l.advance()
			if l.pos >= len(l.src) {
				break
			}
			b.WriteString(l.decodeEscape())
			continue
		}
		if c == quote {
			l.advance()
			l.emit(tString, b.String(), l.src[rawStart:l.pos], startLine, startCol)
			return nil
		}
		if c == '\n' {
			return l.errAt(startLine, startCol, "unterminated string literal")
		}
		r, size := utf8.DecodeRuneInString(l.src[l.pos:])
		b.WriteRune(r)
		for i := 0; i < size; i++ {
			l.advance()
		}
	}
	return l.errAt(startLine, startCol, "unterminated string literal")
}

// decodeEscape consumes the escape body following a backslash and returns the
// decoded sequence. The backslash has already been consumed.
func (l *lexer) decodeEscape() string {
	c := l.src[l.pos]
	switch c {
	case 'n':
		l.advance()
		return "\n"
	case 't':
		l.advance()
		return "\t"
	case 'r':
		l.advance()
		return "\r"
	case 'b':
		l.advance()
		return "\b"
	case 'f':
		l.advance()
		return "\f"
	case 'v':
		l.advance()
		return "\v"
	case '0':
		l.advance()
		return "\x00"
	case 'x':
		l.advance()
		h := l.takeHex(2)
		if r, ok := parseHexRune(h); ok {
			return string(r)
		}
		return "x" + h
	case 'u':
		l.advance()
		if l.pos < len(l.src) && l.src[l.pos] == '{' {
			l.advance()
			var hb strings.Builder
			for l.pos < len(l.src) && l.src[l.pos] != '}' {
				hb.WriteByte(l.advance())
			}
			if l.pos < len(l.src) {
				l.advance() // }
			}
			if r, ok := parseHexRune(hb.String()); ok {
				return string(r)
			}
			return ""
		}
		h := l.takeHex(4)
		if r, ok := parseHexRune(h); ok {
			return string(r)
		}
		return "u" + h
	default:
		r, size := utf8.DecodeRuneInString(l.src[l.pos:])
		for i := 0; i < size; i++ {
			l.advance()
		}
		return string(r)
	}
}

func (l *lexer) takeHex(n int) string {
	var b strings.Builder
	for i := 0; i < n && l.pos < len(l.src) && isHex(l.src[l.pos]); i++ {
		b.WriteByte(l.advance())
	}
	return b.String()
}

// lexTemplate scans a backtick template literal. If it contains no ${...} it is
// emitted as a plain tString (decoded); otherwise as tTemplate with the raw
// backtick body preserved for the parser to split.
func (l *lexer) lexTemplate() error {
	startLine, startCol := l.line, l.col
	rawStart := l.pos
	l.advance() // opening backtick
	hasInterp := false
	depth := 0
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		if c == '\\' {
			l.advance()
			if l.pos < len(l.src) {
				l.advance()
			}
			continue
		}
		if c == '$' && l.peekAt(1) == '{' {
			hasInterp = true
			depth++
			l.advance()
			l.advance()
			continue
		}
		if c == '}' && depth > 0 {
			depth--
			l.advance()
			continue
		}
		if c == '`' && depth == 0 {
			l.advance()
			raw := l.src[rawStart:l.pos]
			if hasInterp {
				l.emit(tTemplate, raw, raw, startLine, startCol)
			} else {
				l.emit(tString, decodeTemplateNoInterp(raw), raw, startLine, startCol)
			}
			return nil
		}
		l.advance()
	}
	return l.errAt(startLine, startCol, "unterminated template literal")
}

func (l *lexer) lexNumber() {
	startLine, startCol := l.line, l.col
	start := l.pos
	// digitRun consumes a maximal run of digits accepted by ok, allowing the
	// ES2021 numeric separator '_' between digits.
	digitRun := func(ok func(byte) bool) {
		for l.pos < len(l.src) && (ok(l.src[l.pos]) || l.src[l.pos] == '_') {
			l.advance()
		}
	}
	if l.src[l.pos] == '0' && (l.peekAt(1) == 'x' || l.peekAt(1) == 'X') {
		l.advance()
		l.advance()
		digitRun(isHex)
	} else if l.src[l.pos] == '0' && (l.peekAt(1) == 'b' || l.peekAt(1) == 'B') {
		l.advance()
		l.advance()
		digitRun(func(c byte) bool { return c == '0' || c == '1' })
	} else if l.src[l.pos] == '0' && (l.peekAt(1) == 'o' || l.peekAt(1) == 'O') {
		l.advance()
		l.advance()
		digitRun(func(c byte) bool { return c >= '0' && c <= '7' })
	} else {
		digitRun(isDigit)
		if l.pos < len(l.src) && l.src[l.pos] == '.' {
			l.advance()
			digitRun(isDigit)
		}
		if l.pos < len(l.src) && (l.src[l.pos] == 'e' || l.src[l.pos] == 'E') {
			l.advance()
			if l.pos < len(l.src) && (l.src[l.pos] == '+' || l.src[l.pos] == '-') {
				l.advance()
			}
			digitRun(isDigit)
		}
	}
	val := l.src[start:l.pos]
	l.emit(tNumber, val, val, startLine, startCol)
}

func (l *lexer) lexIdent() {
	startLine, startCol := l.line, l.col
	start := l.pos
	for l.pos < len(l.src) && isIdentPart(l.src[l.pos]) {
		l.advance()
	}
	val := l.src[start:l.pos]
	if keywords[val] {
		l.emit(tKeyword, val, val, startLine, startCol)
	} else {
		l.emit(tIdent, val, val, startLine, startCol)
	}
}

func (l *lexer) lexRegex() error {
	startLine, startCol := l.line, l.col
	start := l.pos
	l.advance() // /
	inClass := false
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		if c == '\\' {
			l.advance()
			if l.pos < len(l.src) {
				l.advance()
			}
			continue
		}
		if c == '[' {
			inClass = true
		} else if c == ']' {
			inClass = false
		} else if c == '/' && !inClass {
			l.advance() // closing /
			for l.pos < len(l.src) && isIdentPart(l.src[l.pos]) {
				l.advance() // flags
			}
			val := l.src[start:l.pos]
			l.emit(tRegex, val, val, startLine, startCol)
			return nil
		} else if c == '\n' {
			break
		}
		l.advance()
	}
	return l.errAt(startLine, startCol, "unterminated regular expression")
}

// punctuators ordered longest-first for greedy matching.
var punctuators = []string{
	">>>=", "===", "!==", "**=", ">>>", "<<=", ">>=", "&&=", "||=", "??=", "...",
	"=>", "==", "!=", "<=", ">=", "&&", "||", "??", "?.", "++", "--",
	"+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=", "**", "<<", ">>",
	"+", "-", "*", "/", "%", "=", "<", ">", "!", "~", "&", "|", "^",
	"?", ":", ".", ",", ";", "(", ")", "[", "]", "{", "}",
}

func (l *lexer) lexPunct() error {
	startLine, startCol := l.line, l.col
	for _, p := range punctuators {
		if strings.HasPrefix(l.src[l.pos:], p) {
			for i := 0; i < len(p); i++ {
				l.advance()
			}
			l.emit(tPunct, p, p, startLine, startCol)
			return nil
		}
	}
	return l.errAt(startLine, startCol, fmt.Sprintf("unexpected character %q", l.src[l.pos]))
}

func (l *lexer) errAt(line, col int, msg string) error {
	return &SyntaxError{Msg: msg, Line: line, Col: col}
}

// --- character class helpers ---

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
func isHex(c byte) bool {
	return isDigit(c) || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}
func isIdentStart(c byte) bool {
	return c == '_' || c == '$' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c >= 0x80
}
func isIdentPart(c byte) bool { return isIdentStart(c) || isDigit(c) }

func parseHexRune(h string) (rune, bool) {
	if h == "" {
		return 0, false
	}
	var n int64
	for i := 0; i < len(h); i++ {
		c := h[i]
		var d int64
		switch {
		case c >= '0' && c <= '9':
			d = int64(c - '0')
		case c >= 'a' && c <= 'f':
			d = int64(c-'a') + 10
		case c >= 'A' && c <= 'F':
			d = int64(c-'A') + 10
		default:
			return 0, false
		}
		n = n*16 + d
	}
	return rune(n), true
}

// decodeTemplateNoInterp decodes a backtick literal (with no ${}) including its
// surrounding backticks, applying escape sequences.
func decodeTemplateNoInterp(raw string) string {
	inner := raw
	if len(inner) >= 2 && inner[0] == '`' && inner[len(inner)-1] == '`' {
		inner = inner[1 : len(inner)-1]
	}
	return decodeStringEscapes(inner)
}

// decodeStringEscapes applies JS escape sequences to a raw (unquoted) body.
func decodeStringEscapes(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	sub := &lexer{src: s, line: 1, col: 1}
	var b strings.Builder
	for sub.pos < len(sub.src) {
		c := sub.src[sub.pos]
		if c == '\\' {
			sub.advance()
			if sub.pos >= len(sub.src) {
				break
			}
			b.WriteString(sub.decodeEscape())
			continue
		}
		b.WriteByte(sub.advance())
	}
	return b.String()
}
