package goejs

import "fmt"

// SyntaxError is returned when a template or its embedded JavaScript cannot be
// tokenized or parsed (unterminated tag, unexpected token, etc.).
type SyntaxError struct {
	Msg  string
	Line int
	Col  int
	File string
}

func (e *SyntaxError) Error() string {
	loc := ""
	if e.File != "" {
		loc = e.File + ":"
	}
	if e.Line > 0 {
		return fmt.Sprintf("goejs: syntax error at %s%d:%d: %s", loc, e.Line, e.Col, e.Msg)
	}
	return fmt.Sprintf("goejs: syntax error: %s", e.Msg)
}

// RuntimeError wraps a JavaScript exception thrown while rendering (a thrown
// Error object, a ReferenceError for an undeclared identifier, etc.).
type RuntimeError struct {
	Msg  string
	File string
	// Value is the thrown JS value when available (an Error object or other).
	Value any
}

func (e *RuntimeError) Error() string {
	if e.File != "" {
		return fmt.Sprintf("goejs: runtime error in %s: %s", e.File, e.Msg)
	}
	return fmt.Sprintf("goejs: runtime error: %s", e.Msg)
}
