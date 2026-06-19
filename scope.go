package goejs

// scope is a lexical environment frame. Closures capture a *scope; lookups walk
// the parent chain. The outermost scope's `locals` mirrors the `with(locals)`
// behaviour of EJS so bare template variables resolve against the data map.
type scope struct {
	vars   map[string]value
	parent *scope
	// locals, when non-nil on the root scope, is consulted after the var chain
	// is exhausted (the EJS `with(locals)` fallback).
	locals *object
}

func newScope(parent *scope) *scope {
	return &scope{vars: map[string]value{}, parent: parent}
}

// lookup resolves name through the scope chain, then the locals fallback.
// The boolean reports whether the binding was found.
func (s *scope) lookup(name string) (value, bool) {
	for cur := s; cur != nil; cur = cur.parent {
		if v, ok := cur.vars[name]; ok {
			return v, true
		}
		if cur.locals != nil {
			if v, ok := cur.locals.get(name); ok {
				return v, true
			}
		}
	}
	return undefined, false
}

// declare binds name in this scope (var/let/const/param introduction).
func (s *scope) declare(name string, v value) {
	s.vars[name] = v
}

// assign updates an existing binding in the nearest scope that defines it.
// If none defines it (and no locals override), it creates a global binding in
// the root scope (sloppy-mode semantics).
func (s *scope) assign(name string, v value) {
	for cur := s; cur != nil; cur = cur.parent {
		if _, ok := cur.vars[name]; ok {
			cur.vars[name] = v
			return
		}
		if cur.locals != nil {
			if _, ok := cur.locals.get(name); ok {
				cur.locals.set(name, v)
				return
			}
		}
	}
	// not found anywhere: define at root
	root := s
	for root.parent != nil {
		root = root.parent
	}
	root.vars[name] = v
}

// has reports whether name is resolvable from this scope.
func (s *scope) has(name string) bool {
	_, ok := s.lookup(name)
	return ok
}
