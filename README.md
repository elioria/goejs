# goejs

**A native Go implementation of the [EJS](https://ejs.co) (Embedded JavaScript) template language — no JavaScript runtime required.**

`goejs` is the sibling of [`ejs4go`](../ejs4go). Both implement EJS for Go, but
they take opposite approaches to the hard part — EJS embeds **real JavaScript**:

- **ejs4go** compiles each template to a JavaScript function and runs it on
  [goja](https://github.com/dop251/goja), a pure-Go ECMAScript engine.
- **goejs** ships its own tree-walking interpreter for the JavaScript subset
  that EJS templates use. There is **no goja, no cgo, no Node.js** — just a
  lexer, parser, and evaluator written in Go, in the spirit of how
  [pongo2](https://github.com/flosch/pongo2) natively implements Jinja2.

```go
out, _ := goejs.Render("Hello <%= name.toUpperCase() %>!", map[string]any{"name": "world"})
// "Hello WORLD!"
```

The same `.ejs` templates run on either engine. Pick `goejs` when you want zero
runtime dependencies and a self-contained interpreter; pick `ejs4go` when you
need the full breadth of ECMAScript that a real engine provides.

---

## ejs4go vs goejs

| | goejs | ejs4go |
|---|---|---|
| JavaScript | **native interpreter** (Go) | goja engine |
| Dependencies | **none** (stdlib only) | `github.com/dop251/goja` |
| JS coverage | the EJS-relevant subset (see below) | full ECMAScript 5.1+ |
| Binary size | small | larger (bundles goja) |
| Parse model | template → one JS program → AST → walk | template → JS source → goja program |

If your templates stick to ordinary expressions, array/string methods, loops,
and function callbacks, `goejs` runs them identically while staying dependency-free.

---

## Install

```bash
go get github.com/elioria/goejs
```

Requires Go 1.21+.

---

## Tag reference

`goejs` implements the complete EJS tag set:

| Tag | Meaning |
|------|---------|
| `<% code %>` | Run JavaScript as a statement; produces **no output**. |
| `<%= expr %>` | Evaluate `expr` and output it, **HTML-escaped**. |
| `<%- expr %>` | Evaluate `expr` and output it **raw** (no escaping). |
| `<%# comment %>` | A comment. Never evaluated, never rendered. |
| `<%% ... %%>` | Emit a literal `<%` / `%>`. |
| `-%>` | Closing tag that **trims the following newline**. |
| `<%_` ... `_%>` | Tags that **slurp surrounding whitespace**. |

Delimiters are configurable (see [Options](#options)).

---

## Supported JavaScript

The native interpreter covers what real EJS templates rely on:

- **Declarations & control flow:** `var` / `let` / `const`, `if`/`else`,
  classic `for`, `for…of`, `for…in`, `while`, `do…while`, `break`, `continue`,
  `return`, `throw`.
- **Functions:** function declarations and expressions, **arrow functions**,
  **closures**, default parameters, rest parameters, `.call` / `.apply` / `.bind`.
- **Operators:** arithmetic, comparison (`==` / `===` with JS coercion),
  logical (`&&` / `||` / `??`), ternary, bitwise, `typeof`, `instanceof`, `in`,
  spread (`...`), optional chaining (`?.`), nullish coalescing (`??`).
- **Literals:** numbers (hex/bin/oct/float/exp), strings, **template literals**
  with `${…}`, arrays (with spread/elisions), objects (computed keys,
  shorthand, spread), regular expressions.
- **Standard library subset:**
  - `Array.prototype`: `map`, `filter`, `forEach`, `reduce`, `reduceRight`,
    `find`, `findIndex`, `some`, `every`, `slice`, `splice`, `concat`, `join`,
    `indexOf`, `includes`, `reverse`, `sort`, `flat`, `flatMap`, `push`, `pop`,
    `shift`, `unshift`, …
  - `String.prototype`: `toUpperCase`, `toLowerCase`, `trim`, `slice`,
    `substring`, `split`, `replace`, `replaceAll`, `padStart`, `padEnd`,
    `repeat`, `includes`, `startsWith`, `endsWith`, `match`, …
  - `Number.prototype`: `toFixed`, `toString(radix)`, `toPrecision`.
  - Globals: `Math`, `JSON` (`stringify`/`parse`), `Object`
    (`keys`/`values`/`entries`/`assign`/`fromEntries`), `Array`
    (`isArray`/`from`/`of`), `parseInt`, `parseFloat`, `isNaN`, `isFinite`,
    `Error`, lightweight `Map` / `Set`.

> **Not supported:** `async`/`await`, generators, classes, and `switch` are out
> of scope for the EJS use case. Regular expressions use Go's RE2 engine, so
> lookaround and backreferences are unavailable.

---

## Quick start

### One-shot render

```go
package main

import (
	"fmt"
	"github.com/elioria/goejs"
)

func main() {
	out, _ := goejs.Render(
		"<ul><% items.forEach(function(it){ %><li><%= it %></li><% }) %></ul>",
		map[string]any{"items": []any{"a", "b", "c"}},
	)
	fmt.Println(out)
	// <ul><li>a</li><li>b</li><li>c</li></ul>
}
```

### Compile once, render many times

```go
tmpl, _ := goejs.FromString("Hi <%= name %>")
a, _ := tmpl.Execute(map[string]any{"name": "Alice"}) // "Hi Alice"
b, _ := tmpl.Execute(map[string]any{"name": "Bob"})   // "Hi Bob"
```

> **Concurrency:** a `*Template` holds only the parsed AST; each `Execute`
> builds a fresh scope and output buffer, so one template is safe to call from
> multiple goroutines.

---

## Real JavaScript inside templates

```go
src := `
<%
  var nums   = data.numbers;
  var total  = nums.reduce(function(a, b){ return a + b; }, 0);
  var evens  = nums.filter(function(n){ return n % 2 === 0; });
-%>
sum=<%= total %>
evens=<%= evens.join(",") %>
max=<%= Math.max.apply(null, nums) %>
json=<%- JSON.stringify({ n: nums.length, total: total }) %>
parity=<%= total % 2 === 0 ? "even" : "odd" %>`

out, _ := goejs.Render(src, map[string]any{
	"data": map[string]any{"numbers": []any{1, 2, 3, 4, 5}},
})
// sum=15
// evens=2,4
// max=5
// json={"n":5,"total":15}
// parity=odd
```

This is the exact showcase template from ejs4go's README — it produces the same
output on the native engine.

---

## Escaping: `<%=` vs `<%-`

```go
data := map[string]any{"comment": "<script>alert(1)</script>"}

goejs.Render("<%= comment %>", data)
// &lt;script&gt;alert(1)&lt;/script&gt;   ← escaped, safe

goejs.Render("<%- comment %>", data)
// <script>alert(1)</script>             ← raw, only for trusted HTML
```

Override the default escaper with `WithEscapeFunc`.

---

## Includes (partials)

`include(path, data)` renders another template inline, resolved by a `Loader`.

```go
loader := goejs.NewMapLoader(map[string]string{
	"header.ejs": "<h1><%= title %></h1>",
})

out, _ := goejs.Render(
	"<%- include('header', { title: title }) %>!",
	map[string]any{"title": "Hi"},
	goejs.WithLoader(loader),
)
// <h1>Hi</h1>!
```

`FromFile` / `RenderFile` install a `FileLoader` automatically when none is
given. Implement the interface for embedded FS, databases, etc.:

```go
type Loader interface {
	Load(from, name string) (src string, resolved string, err error)
}
```

---

## Whitespace control

```go
// -%> removes the newline that follows the tag:
goejs.Render("<% items.forEach(function(i){ -%>\n<%= i %>\n<% }) -%>\nEND",
	map[string]any{"items": []any{"a", "b"}})
// a\nb\nEND

// <%_ and _%> slurp whitespace on each side:
goejs.Render("LEFT   <%_ var x = 1 _%>   RIGHT", nil)
// LEFTRIGHT
```

---

## Options

| Option | Default | Purpose |
|--------|---------|---------|
| `WithOpenDelimiter(s)` | `"<"` | Opening delimiter character. |
| `WithDelimiter(s)` | `"%"` | Inner delimiter character. |
| `WithCloseDelimiter(s)` | `">"` | Closing delimiter character. |
| `WithEscapeFunc(fn)` | `HTMLEscape` | Function applied to `<%= %>` output. |
| `WithLoader(l)` | filesystem | Resolver for `include()`. |
| `WithStrict(b)` | `false` | Disable bare-name locals fallback. |
| `WithWith(b)` | `true` | Expose locals by bare name. |
| `WithLocalsName(s)` | `"locals"` | Name of the locals object. |
| `WithRmWhitespace(b)` | `false` | Aggressive whitespace removal. |
| `WithFilename(s)` | `""` | Logical name for errors / relative includes. |

---

## Error handling

```go
_, err := goejs.Render(src, locals)
switch e := err.(type) {
case *goejs.SyntaxError:  // tokenizing/parsing the template or its JS failed
	log.Printf("syntax error at %d:%d: %s", e.Line, e.Col, e.Msg)
case *goejs.RuntimeError: // a JS exception was thrown while rendering
	log.Printf("runtime error: %s", e.Msg)
}
```

A `RuntimeError` carries the thrown JS value in its `Value` field. Referencing
an undeclared identifier throws a `ReferenceError`, exactly as real EJS does.

---

## API at a glance

```go
func FromString(src string, opts ...Option) (*Template, error)
func FromFile(filename string, opts ...Option) (*Template, error)

func (t *Template) Execute(locals map[string]any) (string, error)
func (t *Template) Source() string   // the generated JS program, for debugging

func Render(src string, locals map[string]any, opts ...Option) (string, error)
func RenderFile(filename string, locals map[string]any, opts ...Option) (string, error)

type Loader interface { Load(from, name string) (src, resolved string, err error) }
func NewFileLoader(dir string) *FileLoader
func NewMapLoader(sources map[string]string) *MapLoader

func HTMLEscape(s string) string
```

---

## How it works

1. **Tokenize the template** into segments (literal text and tag bodies),
   honoring delimiters and whitespace-control flags — identical to ejs4go.
2. **Compile to one JS program.** Text and output expressions become synthetic
   `__append(...)` / `__append(__escape(...))` statements; `<% %>` code is
   spliced verbatim. Because an EJS control tag can open a brace in one segment
   and close it in another, the whole template becomes a single program.
3. **Parse that program** with the native JS lexer + parser into an AST.
4. **Walk the AST** with the tree-walking evaluator, accumulating output. Locals
   are exposed by bare name through a `with`-style scope fallback.

Inspect the generated program with `Template.Source()`.

---

## Testing

```bash
go test ./...
```

---

## License

MIT.
