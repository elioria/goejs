package goejs

import "strings"

// Options controls how templates are parsed and rendered. The zero value is
// not usable directly; build via DefaultOptions or the functional Option
// setters passed to the constructors.
type Options struct {
	// Delimiter is the inner character of a tag (default "%").
	Delimiter string
	// OpenDelimiter is the opening character of a tag (default "<").
	OpenDelimiter string
	// CloseDelimiter is the closing character of a tag (default ">").
	CloseDelimiter string

	// LocalsName is the name of the object exposing template locals to code
	// that does not rely on the bare-name `with`-style fallback (default
	// "locals").
	LocalsName string
	// With, when true (the default), exposes locals by bare name (goejs scopes
	// resolve unknown identifiers against the locals object).
	With bool

	// RmWhitespace removes leading/trailing whitespace from every text line.
	RmWhitespace bool

	// Strict disables the bare-name locals fallback so locals must be reached
	// through LocalsName. (There is no `with` statement to forbid in the native
	// interpreter; Strict simply turns the fallback off, matching EJS.)
	Strict bool

	// EscapeFunc is applied to values emitted by <%= %>. Defaults to HTMLEscape.
	EscapeFunc func(string) string

	// Loader resolves include() paths to template source.
	Loader Loader

	// Filename is the logical name of the template, used for error messages and
	// as the base for resolving relative includes.
	Filename string
}

// Option mutates an Options value.
type Option func(*Options)

// DefaultOptions returns Options matching EJS defaults.
func DefaultOptions() Options {
	return Options{
		Delimiter:      "%",
		OpenDelimiter:  "<",
		CloseDelimiter: ">",
		LocalsName:     "locals",
		With:           true,
		EscapeFunc:     HTMLEscape,
	}
}

func (o *Options) normalize() {
	if o.Delimiter == "" {
		o.Delimiter = "%"
	}
	if o.OpenDelimiter == "" {
		o.OpenDelimiter = "<"
	}
	if o.CloseDelimiter == "" {
		o.CloseDelimiter = ">"
	}
	if o.LocalsName == "" {
		o.LocalsName = "locals"
	}
	if o.EscapeFunc == nil {
		o.EscapeFunc = HTMLEscape
	}
	if o.Strict {
		o.With = false
	}
}

func (o *Options) open() string  { return o.OpenDelimiter + o.Delimiter }
func (o *Options) close() string { return o.Delimiter + o.CloseDelimiter }

// --- functional options ---

func WithDelimiter(d string) Option      { return func(o *Options) { o.Delimiter = d } }
func WithOpenDelimiter(d string) Option  { return func(o *Options) { o.OpenDelimiter = d } }
func WithCloseDelimiter(d string) Option { return func(o *Options) { o.CloseDelimiter = d } }
func WithLocalsName(n string) Option     { return func(o *Options) { o.LocalsName = n } }
func WithWith(b bool) Option             { return func(o *Options) { o.With = b } }
func WithRmWhitespace(b bool) Option     { return func(o *Options) { o.RmWhitespace = b } }
func WithStrict(b bool) Option           { return func(o *Options) { o.Strict = b } }
func WithEscapeFunc(fn func(string) string) Option {
	return func(o *Options) { o.EscapeFunc = fn }
}
func WithLoader(l Loader) Option   { return func(o *Options) { o.Loader = l } }
func WithFilename(n string) Option { return func(o *Options) { o.Filename = n } }

// HTMLEscape escapes the five HTML-significant characters, matching EJS's
// default escape function.
func HTMLEscape(s string) string {
	replacer := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&#34;",
		"'", "&#39;",
	)
	return replacer.Replace(s)
}
