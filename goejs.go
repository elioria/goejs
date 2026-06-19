// Package goejs is a native Go implementation of the EJS (Embedded JavaScript)
// template language — a sibling of ejs4go.
//
// Where ejs4go runs templates by compiling them to JavaScript and executing
// that on the goja engine, goejs ships its own tree-walking interpreter for the
// JavaScript subset that EJS templates use. There is no external JS runtime and
// no cgo: the lexer, parser, and evaluator are pure Go, in the spirit of how
// pongo2 natively implements Jinja2.
//
// # Tags
//
//	<% code %>     control flow; no output
//	<%= expr %>    output, HTML-escaped
//	<%- expr %>    output, unescaped (raw)
//	<%# comment %> ignored
//	<%% / %%>      literal "<%" / "%>"
//	-%>            trim the following newline
//	<%_  /  _%>    slurp surrounding whitespace
//
// # Quick start
//
//	tmpl, _ := goejs.FromString("Hello <%= name.toUpperCase() %>!")
//	out, _ := tmpl.Execute(map[string]any{"name": "world"})
//	// out == "Hello WORLD!"
//
// # Supported JavaScript
//
// The interpreter covers the expression and statement forms that real EJS
// templates rely on: var/let/const, if/else, for, for-of, for-in, while,
// function declarations and expressions, arrow functions and closures, the
// usual operators (including ?., ??, ternary, spread), template literals, and a
// standard library subset — Array, String, and Number prototype methods, Math,
// JSON, Object, and the global helpers parseInt/parseFloat/isNaN.
//
// # Includes
//
//	<%- include('partials/header', { title: title }) %>
//
// Includes are resolved by a Loader (FileLoader, MapLoader, or your own).
// FromFile installs a filesystem loader automatically.
package goejs

// Render is a one-shot convenience: parse, compile, and execute src with the
// given locals.
func Render(src string, locals map[string]any, opts ...Option) (string, error) {
	tmpl, err := FromString(src, opts...)
	if err != nil {
		return "", err
	}
	return tmpl.Execute(locals)
}

// RenderFile is a one-shot convenience: load, compile, and execute the template
// at filename with the given locals.
func RenderFile(filename string, locals map[string]any, opts ...Option) (string, error) {
	tmpl, err := FromFile(filename, opts...)
	if err != nil {
		return "", err
	}
	return tmpl.Execute(locals)
}
