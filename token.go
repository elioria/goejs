package goejs

// tokenType classifies a lexical token of the embedded JavaScript subset.
type tokenType int

const (
	tEOF tokenType = iota
	tIdent
	tNumber
	tString   // single, double, or backtick (no interpolation) string literal
	tTemplate // backtick template literal with ${...} interpolation
	tRegex    // /pattern/flags
	tPunct    // operator or punctuation, value held verbatim
	tKeyword  // reserved word (var/let/const/function/if/else/for/while/return/...)
)

// token is one lexical unit with source position for error reporting.
type token struct {
	typ  tokenType
	val  string // literal text (string tokens hold the *decoded* value)
	raw  string // original source slice (used for template/regex reconstruction)
	line int    // 1-based
	col  int    // 1-based
}

// keywords recognized by the lexer. Reserved words that introduce statements
// or are operators in their own right (in, instanceof, typeof, new, etc.).
var keywords = map[string]bool{
	"var": true, "let": true, "const": true,
	"function": true, "return": true,
	"if": true, "else": true,
	"for": true, "while": true, "do": true,
	"break": true, "continue": true,
	"true": true, "false": true, "null": true, "undefined": true,
	"new": true, "typeof": true, "instanceof": true, "in": true,
	"this": true, "delete": true, "void": true,
	"switch": true, "case": true, "default": true,
	"throw": true, "try": true, "catch": true, "finally": true,
}

func (t token) String() string {
	if t.typ == tEOF {
		return "<eof>"
	}
	return t.val
}
