package goejs

import (
	"strings"
)

// Template is a parsed and compiled EJS template ready to be executed.
//
// A Template holds the AST of the combined program and is independent of any
// execution state: each Execute builds a fresh scope and output buffer, so a
// single *Template is safe to call from multiple goroutines concurrently.
type Template struct {
	opts   Options
	source string // generated JS program source (for debugging via Source)
	prog   []stmt // parsed AST of the program
	name   string
}

// FromString parses and compiles an EJS template from source text.
func FromString(src string, opts ...Option) (*Template, error) {
	o := DefaultOptions()
	for _, fn := range opts {
		fn(&o)
	}
	o.normalize()
	return fromStringWith(src, o)
}

func fromStringWith(src string, o Options) (*Template, error) {
	segs, err := parseTemplate(src, &o)
	if err != nil {
		if se, ok := err.(*SyntaxError); ok && se.File == "" {
			se.File = o.Filename
		}
		return nil, err
	}
	source := compileToSource(segs)
	prog, err := parseProgram(source)
	if err != nil {
		if se, ok := err.(*SyntaxError); ok && se.File == "" {
			se.File = o.Filename
		}
		return nil, err
	}
	return &Template{opts: o, source: source, prog: prog, name: o.Filename}, nil
}

// FromFile reads, parses, and compiles an EJS template from a file. A FileLoader
// rooted at the file's directory is installed when no Loader was provided.
func FromFile(filename string, opts ...Option) (*Template, error) {
	o := DefaultOptions()
	for _, fn := range opts {
		fn(&o)
	}
	o.Filename = filename
	if o.Loader == nil {
		o.Loader = NewFileLoader(".")
	}
	o.normalize()

	src, resolved, err := o.Loader.Load("", filename)
	if err != nil {
		return nil, err
	}
	o.Filename = resolved
	return fromStringWith(src, o)
}

// Source returns the generated JavaScript program source. Useful for debugging
// the compilation step.
func (t *Template) Source() string { return t.source }

// Execute renders the template with the given locals and returns the output.
func (t *Template) Execute(locals map[string]any) (string, error) {
	var out strings.Builder
	ip := &interp{
		out:      &out,
		escapeFn: t.opts.EscapeFunc,
	}
	if ip.escapeFn == nil {
		ip.escapeFn = HTMLEscape
	}

	root := newScope(nil)
	ip.global = root
	ip.installGlobals(root)
	t.installRuntime(ip, root, locals)

	// Expose locals: bare-name access via the `with`-style locals fallback, and
	// as an explicit object under LocalsName.
	localsObj := mapToObject(locals)
	if t.opts.With {
		root.locals = localsObj
	}
	root.declare(t.opts.LocalsName, localsObj)

	if err := t.run(ip, root); err != nil {
		return out.String(), err
	}
	return out.String(), nil
}

// run executes the parsed program in the given scope, translating thrown JS
// values and Go errors into a *RuntimeError.
func (t *Template) run(ip *interp, sc *scope) error {
	_, err := ip.execBlock(t.prog, sc)
	if err != nil {
		return t.wrapErr(err)
	}
	return nil
}

func (t *Template) wrapErr(err error) error {
	if th, ok := err.(thrown); ok {
		return &RuntimeError{Msg: toStr(th.val), File: t.name, Value: th.val}
	}
	return &RuntimeError{Msg: err.Error(), File: t.name}
}

// installRuntime seeds __append, __escape, and include into the scope.
// parentLocals are the locals of the executing template; include() merges them
// under its explicit data argument so a partial inherits the parent context
// (matching EJS, where include shares the caller's locals and the data argument
// extends them). This is what lets nested partials reference shared values such
// as helper namespaces without re-passing them at every include site.
func (t *Template) installRuntime(ip *interp, sc *scope, parentLocals map[string]any) {
	sc.declare("__append", nativeFn("__append", func(_ value, args []value) (value, error) {
		if len(args) == 0 {
			return undefined, nil
		}
		v := args[0]
		if !isNullish(v) {
			ip.out.WriteString(toStr(v))
		}
		return undefined, nil
	}))
	sc.declare("__escape", nativeFn("__escape", func(_ value, args []value) (value, error) {
		if len(args) == 0 {
			return "", nil
		}
		v := args[0]
		if isNullish(v) {
			return "", nil
		}
		return ip.escapeFn(toStr(v)), nil
	}))
	sc.declare("include", nativeFn("include", func(_ value, args []value) (value, error) {
		name := toStr(arg(args, 0))
		// Start from the parent's locals so partials inherit context, then
		// overlay the explicit data argument (which takes precedence).
		data := make(map[string]any, len(parentLocals)+4)
		for k, v := range parentLocals {
			data[k] = v
		}
		if len(args) > 1 {
			if o, ok := args[1].(*object); ok {
				for k, v := range objectToMap(o) {
					data[k] = v
				}
			}
		}
		out, err := t.renderInclude(name, data)
		if err != nil {
			return nil, throwError("Error", err.Error())
		}
		return out, nil
	}))
}

// renderInclude resolves name via the loader, compiles a sub-template, and
// renders it, returning its output.
func (t *Template) renderInclude(name string, data map[string]any) (string, error) {
	if t.opts.Loader == nil {
		return "", &RuntimeError{Msg: "include() used but no Loader configured", File: t.name}
	}
	src, resolved, err := t.opts.Loader.Load(t.name, name)
	if err != nil {
		return "", &RuntimeError{Msg: "cannot load include " + name + ": " + err.Error(), File: t.name}
	}
	subOpts := t.opts
	subOpts.Filename = resolved
	sub, err := fromStringWith(src, subOpts)
	if err != nil {
		return "", err
	}
	return sub.Execute(data)
}
