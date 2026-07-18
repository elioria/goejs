package goejs

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// interp is one execution of a compiled template program. It carries the
// runtime services (escape function, include resolver) and the output buffer.
type interp struct {
	out       *strings.Builder
	escapeFn  func(string) string
	includeFn func(name string, data map[string]any) (string, error)
	global    *scope
	depth     int // guards against runaway recursion
}

// thrown wraps a JS value propagating as an exception (throw / runtime error).
type thrown struct {
	val value
}

func (t thrown) Error() string { return toStr(t.val) }

// signal carries non-error control flow out of statement execution.
type sigKind int

const (
	sigNone sigKind = iota
	sigReturn
	sigBreak
	sigContinue
)

type signal struct {
	kind sigKind
	val  value // return value
}

const maxCallDepth = 5000

// throwError constructs a JS Error object and returns it as a thrown panic-able.
func throwError(kind, msg string) thrown {
	o := newObject()
	o.class = "Error"
	o.set("name", kind)
	o.set("message", msg)
	o.set("stack", kind+": "+msg)
	return thrown{val: o}
}

// --- statement execution ---

// execBlock runs a statement list in the given scope, returning the first
// non-none signal (return/break/continue) encountered.
func (ip *interp) execBlock(stmts []stmt, sc *scope) (signal, error) {
	// hoist function declarations so they are callable before their position
	for _, s := range stmts {
		if fs, ok := s.(*funcStmt); ok {
			fn := &function{name: fs.fn.name, decl: fs.fn, closure: sc}
			sc.declare(fs.fn.name, fn)
		}
	}
	for _, s := range stmts {
		sig, err := ip.execStmt(s, sc)
		if err != nil {
			return signal{}, err
		}
		if sig.kind != sigNone {
			return sig, nil
		}
	}
	return signal{}, nil
}

func (ip *interp) execStmt(s stmt, sc *scope) (signal, error) {
	switch st := s.(type) {
	case *emptyStmt:
		return signal{}, nil
	case *exprStmt:
		_, err := ip.eval(st.expr, sc)
		return signal{}, err
	case *varStmt:
		for _, d := range st.decls {
			var v value = undefined
			if d.init != nil {
				var err error
				v, err = ip.eval(d.init, sc)
				if err != nil {
					return signal{}, err
				}
			}
			sc.declare(d.name, v)
		}
		return signal{}, nil
	case *blockStmt:
		return ip.execBlock(st.body, newScope(sc))
	case *ifStmt:
		test, err := ip.eval(st.test, sc)
		if err != nil {
			return signal{}, err
		}
		if toBool(test) {
			return ip.execStmt(st.cons, newScope(sc))
		} else if st.alt != nil {
			return ip.execStmt(st.alt, newScope(sc))
		}
		return signal{}, nil
	case *funcStmt:
		// already hoisted in execBlock; ensure declared when executed directly
		if !sc.has(st.fn.name) {
			sc.declare(st.fn.name, &function{name: st.fn.name, decl: st.fn, closure: sc})
		}
		return signal{}, nil
	case *whileStmt:
		return ip.execWhile(st, sc)
	case *forStmt:
		return ip.execFor(st, sc)
	case *forInStmt:
		return ip.execForIn(st, sc)
	case *returnStmt:
		var v value = undefined
		if st.value != nil {
			var err error
			v, err = ip.eval(st.value, sc)
			if err != nil {
				return signal{}, err
			}
		}
		return signal{kind: sigReturn, val: v}, nil
	case *breakStmt:
		return signal{kind: sigBreak}, nil
	case *continueStmt:
		return signal{kind: sigContinue}, nil
	case *switchStmt:
		return ip.execSwitch(st, sc)
	case *tryStmt:
		return ip.execTry(st, sc)
	case *throwStmt:
		v, err := ip.eval(st.value, sc)
		if err != nil {
			return signal{}, err
		}
		return signal{}, thrown{val: v}
	default:
		return signal{}, fmt.Errorf("goejs: unhandled statement %T", s)
	}
}

// execSwitch matches the discriminant against each case with strict equality,
// then falls through subsequent cases until a break (JS semantics). A default
// clause runs when nothing matched, wherever it appears.
func (ip *interp) execSwitch(st *switchStmt, sc *scope) (signal, error) {
	d, err := ip.eval(st.disc, sc)
	if err != nil {
		return signal{}, err
	}
	body := newScope(sc) // one lexical scope for the whole case list
	matched := -1
	for i, c := range st.cases {
		if c.test == nil {
			continue
		}
		t, err := ip.eval(c.test, body)
		if err != nil {
			return signal{}, err
		}
		if strictEquals(d, t) {
			matched = i
			break
		}
	}
	if matched < 0 {
		for i, c := range st.cases {
			if c.test == nil {
				matched = i
				break
			}
		}
	}
	if matched < 0 {
		return signal{}, nil
	}
	for i := matched; i < len(st.cases); i++ {
		sig, err := ip.execBlock(st.cases[i].body, body)
		if err != nil {
			return signal{}, err
		}
		if sig.kind == sigBreak {
			return signal{}, nil
		}
		if sig.kind != sigNone {
			return sig, nil
		}
	}
	return signal{}, nil
}

// execTry runs try/catch/finally. Any interpreter error is catchable: thrown
// values surface as-is, other runtime errors are wrapped as Error objects.
func (ip *interp) execTry(st *tryStmt, sc *scope) (signal, error) {
	sig, err := ip.execStmt(st.block, newScope(sc))
	if err != nil && st.handler != nil {
		var caught value
		if th, ok := err.(thrown); ok {
			caught = th.val
		} else {
			eo := newObject()
			eo.set("name", "Error")
			eo.set("message", err.Error())
			caught = eo
		}
		csc := newScope(sc)
		if st.param != "" {
			csc.declare(st.param, caught)
		}
		sig, err = ip.execStmt(st.handler, csc)
	}
	if st.finalizer != nil {
		fsig, ferr := ip.execStmt(st.finalizer, newScope(sc))
		if ferr != nil {
			return signal{}, ferr
		}
		if fsig.kind != sigNone {
			return fsig, nil
		}
	}
	return sig, err
}

func (ip *interp) execWhile(st *whileStmt, sc *scope) (signal, error) {
	if st.isDo {
		for {
			sig, err := ip.execStmt(st.body, newScope(sc))
			if err != nil {
				return signal{}, err
			}
			if sig.kind == sigBreak {
				break
			}
			if sig.kind == sigReturn {
				return sig, nil
			}
			test, err := ip.eval(st.test, sc)
			if err != nil {
				return signal{}, err
			}
			if !toBool(test) {
				break
			}
		}
		return signal{}, nil
	}
	for {
		test, err := ip.eval(st.test, sc)
		if err != nil {
			return signal{}, err
		}
		if !toBool(test) {
			break
		}
		sig, err := ip.execStmt(st.body, newScope(sc))
		if err != nil {
			return signal{}, err
		}
		if sig.kind == sigBreak {
			break
		}
		if sig.kind == sigReturn {
			return sig, nil
		}
	}
	return signal{}, nil
}

func (ip *interp) execFor(st *forStmt, sc *scope) (signal, error) {
	loopScope := newScope(sc)
	if st.init != nil {
		if _, err := ip.execStmt(st.init, loopScope); err != nil {
			return signal{}, err
		}
	}
	for {
		if st.test != nil {
			t, err := ip.eval(st.test, loopScope)
			if err != nil {
				return signal{}, err
			}
			if !toBool(t) {
				break
			}
		}
		sig, err := ip.execStmt(st.body, newScope(loopScope))
		if err != nil {
			return signal{}, err
		}
		if sig.kind == sigBreak {
			break
		}
		if sig.kind == sigReturn {
			return sig, nil
		}
		if st.update != nil {
			if _, err := ip.eval(st.update, loopScope); err != nil {
				return signal{}, err
			}
		}
	}
	return signal{}, nil
}

func (ip *interp) execForIn(st *forInStmt, sc *scope) (signal, error) {
	src, err := ip.eval(st.source, sc)
	if err != nil {
		return signal{}, err
	}
	var items []value
	if st.of {
		items, err = iterableValues(src)
		if err != nil {
			return signal{}, err
		}
	} else {
		for _, k := range ownKeys(src) {
			items = append(items, k)
		}
	}
	for _, item := range items {
		loopScope := newScope(sc)
		loopScope.declare(st.name, item)
		sig, err := ip.execStmt(st.body, loopScope)
		if err != nil {
			return signal{}, err
		}
		if sig.kind == sigBreak {
			break
		}
		if sig.kind == sigReturn {
			return sig, nil
		}
	}
	return signal{}, nil
}

// iterableValues yields the for-of elements of a value (arrays, strings).
func iterableValues(v value) ([]value, error) {
	switch x := v.(type) {
	case *arrayObject:
		out := make([]value, len(x.elems))
		copy(out, x.elems)
		return out, nil
	case string:
		var out []value
		for _, r := range x {
			out = append(out, string(r))
		}
		return out, nil
	case *object:
		// Set (and other collections) expose their elements via @@items.
		if items, ok := x.props["@@items"]; ok {
			if arr, ok := items.(*arrayObject); ok {
				out := make([]value, len(arr.elems))
				copy(out, arr.elems)
				return out, nil
			}
		}
		// support objects with a numeric length (array-like) loosely
		if lv, ok := x.get("length"); ok {
			n := int(valueToNumber(lv))
			out := make([]value, 0, n)
			for i := 0; i < n; i++ {
				e, _ := x.get(strconv.Itoa(i))
				out = append(out, e)
			}
			return out, nil
		}
	}
	return nil, throwError("TypeError", typeOf(v)+" is not iterable")
}

// --- expression evaluation ---

func (ip *interp) eval(e expr, sc *scope) (value, error) {
	switch ex := e.(type) {
	case *literalExpr:
		return ex.value, nil
	case *identExpr:
		v, ok := sc.lookup(ex.name)
		if !ok {
			return nil, throwError("ReferenceError", ex.name+" is not defined")
		}
		return v, nil
	case *thisExpr:
		if v, ok := sc.lookup("this"); ok {
			return v, nil
		}
		return undefined, nil
	case *templateExpr:
		return ip.evalTemplate(ex, sc)
	case *regexExpr:
		return makeRegex(ex.pattern, ex.flags)
	case *arrayExpr:
		return ip.evalArray(ex, sc)
	case *objectExpr:
		return ip.evalObject(ex, sc)
	case *unaryExpr:
		return ip.evalUnary(ex, sc)
	case *updateExpr:
		return ip.evalUpdate(ex, sc)
	case *binaryExpr:
		return ip.evalBinary(ex, sc)
	case *logicalExpr:
		return ip.evalLogical(ex, sc)
	case *conditionalExpr:
		t, err := ip.eval(ex.test, sc)
		if err != nil {
			return nil, err
		}
		if toBool(t) {
			return ip.eval(ex.cons, sc)
		}
		return ip.eval(ex.alt, sc)
	case *assignExpr:
		return ip.evalAssign(ex, sc)
	case *sequenceExpr:
		var v value = undefined
		for _, sub := range ex.exprs {
			var err error
			v, err = ip.eval(sub, sc)
			if err != nil {
				return nil, err
			}
		}
		return v, nil
	case *memberExpr:
		v, _, err := ip.evalMember(ex, sc)
		return v, err
	case *callExpr:
		return ip.evalCall(ex, sc)
	case *newExpr:
		return ip.evalNew(ex, sc)
	case *funcExpr:
		return &function{name: ex.name, decl: ex, closure: sc}, nil
	default:
		return nil, fmt.Errorf("goejs: unhandled expression %T", e)
	}
}

func (ip *interp) evalTemplate(ex *templateExpr, sc *scope) (value, error) {
	var b strings.Builder
	for i, q := range ex.quasis {
		b.WriteString(q)
		if i < len(ex.exprs) {
			v, err := ip.eval(ex.exprs[i], sc)
			if err != nil {
				return nil, err
			}
			b.WriteString(toStr(v))
		}
	}
	return b.String(), nil
}

func (ip *interp) evalArray(ex *arrayExpr, sc *scope) (value, error) {
	arr := newArray()
	for _, el := range ex.elements {
		if el == nil {
			arr.elems = append(arr.elems, undefined)
			continue
		}
		if sp, ok := el.(*spreadExpr); ok {
			src, err := ip.eval(sp.arg, sc)
			if err != nil {
				return nil, err
			}
			items, err := iterableValues(src)
			if err != nil {
				return nil, err
			}
			arr.elems = append(arr.elems, items...)
			continue
		}
		v, err := ip.eval(el, sc)
		if err != nil {
			return nil, err
		}
		arr.elems = append(arr.elems, v)
	}
	return arr, nil
}

func (ip *interp) evalObject(ex *objectExpr, sc *scope) (value, error) {
	obj := newObject()
	for _, prop := range ex.props {
		if prop.spread {
			src, err := ip.eval(prop.value, sc)
			if err != nil {
				return nil, err
			}
			switch s := src.(type) {
			case *object:
				for _, k := range s.keys {
					obj.set(k, s.props[k])
				}
			case *arrayObject:
				for i, e := range s.elems {
					obj.set(strconv.Itoa(i), e)
				}
			}
			continue
		}
		var key string
		if prop.computed {
			kv, err := ip.eval(prop.key, sc)
			if err != nil {
				return nil, err
			}
			key = toStr(kv)
		} else {
			lit := prop.key.(*literalExpr)
			key = toStr(lit.value)
		}
		v, err := ip.eval(prop.value, sc)
		if err != nil {
			return nil, err
		}
		obj.set(key, v)
	}
	return obj, nil
}

func (ip *interp) evalUnary(ex *unaryExpr, sc *scope) (value, error) {
	if ex.op == "typeof" {
		// typeof on an undeclared identifier yields "undefined" without throwing
		if id, ok := ex.arg.(*identExpr); ok {
			if v, found := sc.lookup(id.name); found {
				return typeOf(v), nil
			}
			return "undefined", nil
		}
	}
	if ex.op == "delete" {
		return ip.evalDelete(ex.arg, sc)
	}
	v, err := ip.eval(ex.arg, sc)
	if err != nil {
		return nil, err
	}
	switch ex.op {
	case "!":
		return !toBool(v), nil
	case "-":
		return -valueToNumber(v), nil
	case "+":
		return valueToNumber(v), nil
	case "~":
		return float64(^int64(toInt32(v))), nil
	case "typeof":
		return typeOf(v), nil
	case "void":
		return undefined, nil
	}
	return nil, fmt.Errorf("goejs: unknown unary op %q", ex.op)
}

func (ip *interp) evalDelete(arg expr, sc *scope) (value, error) {
	m, ok := arg.(*memberExpr)
	if !ok {
		return true, nil
	}
	obj, err := ip.eval(m.obj, sc)
	if err != nil {
		return nil, err
	}
	key, err := ip.memberKey(m, sc)
	if err != nil {
		return nil, err
	}
	switch o := obj.(type) {
	case *object:
		o.delete(key)
	case *arrayObject:
		if idx, perr := strconv.Atoi(key); perr == nil && idx >= 0 && idx < len(o.elems) {
			o.elems[idx] = undefined
		}
	}
	return true, nil
}

func (ip *interp) evalUpdate(ex *updateExpr, sc *scope) (value, error) {
	old, err := ip.eval(ex.arg, sc)
	if err != nil {
		return nil, err
	}
	n := valueToNumber(old)
	var nv float64
	if ex.op == "++" {
		nv = n + 1
	} else {
		nv = n - 1
	}
	if err := ip.assignTo(ex.arg, nv, sc); err != nil {
		return nil, err
	}
	if ex.prefix {
		return nv, nil
	}
	return n, nil
}

func (ip *interp) evalBinary(ex *binaryExpr, sc *scope) (value, error) {
	l, err := ip.eval(ex.left, sc)
	if err != nil {
		return nil, err
	}
	r, err := ip.eval(ex.right, sc)
	if err != nil {
		return nil, err
	}
	return ip.applyBinary(ex.op, l, r)
}

func (ip *interp) applyBinary(op string, l, r value) (value, error) {
	switch op {
	case "+":
		// string concatenation if either side is a string (after ToPrimitive)
		lp, rp := toPrimitive(l), toPrimitive(r)
		_, lStr := lp.(string)
		_, rStr := rp.(string)
		if lStr || rStr {
			return toStr(lp) + toStr(rp), nil
		}
		return valueToNumber(lp) + valueToNumber(rp), nil
	case "-":
		return valueToNumber(l) - valueToNumber(r), nil
	case "*":
		return valueToNumber(l) * valueToNumber(r), nil
	case "/":
		return valueToNumber(l) / valueToNumber(r), nil
	case "%":
		return math.Mod(valueToNumber(l), valueToNumber(r)), nil
	case "**":
		return math.Pow(valueToNumber(l), valueToNumber(r)), nil
	case "==":
		return looseEquals(l, r), nil
	case "!=":
		return !looseEquals(l, r), nil
	case "===":
		return strictEquals(l, r), nil
	case "!==":
		return !strictEquals(l, r), nil
	case "<", ">", "<=", ">=":
		return compare(op, l, r), nil
	case "&":
		return float64(toInt32(l) & toInt32(r)), nil
	case "|":
		return float64(toInt32(l) | toInt32(r)), nil
	case "^":
		return float64(toInt32(l) ^ toInt32(r)), nil
	case "<<":
		return float64(toInt32(l) << (uint32(toInt32(r)) & 31)), nil
	case ">>":
		return float64(toInt32(l) >> (uint32(toInt32(r)) & 31)), nil
	case ">>>":
		return float64(uint32(toInt32(l)) >> (uint32(toInt32(r)) & 31)), nil
	case "instanceof":
		return ip.instanceOf(l, r), nil
	case "in":
		return hasProperty(r, toStr(l)), nil
	}
	return nil, fmt.Errorf("goejs: unknown binary op %q", op)
}

func compare(op string, l, r value) bool {
	ls, lStr := toPrimitive(l).(string)
	rs, rStr := toPrimitive(r).(string)
	if lStr && rStr {
		switch op {
		case "<":
			return ls < rs
		case ">":
			return ls > rs
		case "<=":
			return ls <= rs
		case ">=":
			return ls >= rs
		}
	}
	ln, rn := valueToNumber(l), valueToNumber(r)
	if math.IsNaN(ln) || math.IsNaN(rn) {
		return false
	}
	switch op {
	case "<":
		return ln < rn
	case ">":
		return ln > rn
	case "<=":
		return ln <= rn
	case ">=":
		return ln >= rn
	}
	return false
}

func (ip *interp) evalLogical(ex *logicalExpr, sc *scope) (value, error) {
	l, err := ip.eval(ex.left, sc)
	if err != nil {
		return nil, err
	}
	switch ex.op {
	case "&&":
		if !toBool(l) {
			return l, nil
		}
	case "||":
		if toBool(l) {
			return l, nil
		}
	case "??":
		if !isNullish(l) {
			return l, nil
		}
	}
	return ip.eval(ex.right, sc)
}

func (ip *interp) evalAssign(ex *assignExpr, sc *scope) (value, error) {
	if ex.op == "=" {
		v, err := ip.eval(ex.value, sc)
		if err != nil {
			return nil, err
		}
		if err := ip.assignTo(ex.target, v, sc); err != nil {
			return nil, err
		}
		return v, nil
	}
	// compound assignment / logical assignment
	switch ex.op {
	case "&&=", "||=", "??=":
		cur, err := ip.eval(ex.target, sc)
		if err != nil {
			return nil, err
		}
		short := (ex.op == "&&=" && !toBool(cur)) ||
			(ex.op == "||=" && toBool(cur)) ||
			(ex.op == "??=" && !isNullish(cur))
		if short {
			return cur, nil
		}
		v, err := ip.eval(ex.value, sc)
		if err != nil {
			return nil, err
		}
		if err := ip.assignTo(ex.target, v, sc); err != nil {
			return nil, err
		}
		return v, nil
	}
	cur, err := ip.eval(ex.target, sc)
	if err != nil {
		return nil, err
	}
	rhs, err := ip.eval(ex.value, sc)
	if err != nil {
		return nil, err
	}
	binOp := strings.TrimSuffix(ex.op, "=")
	res, err := ip.applyBinary(binOp, cur, rhs)
	if err != nil {
		return nil, err
	}
	if err := ip.assignTo(ex.target, res, sc); err != nil {
		return nil, err
	}
	return res, nil
}

// assignTo writes v into the location denoted by target (ident or member).
func (ip *interp) assignTo(target expr, v value, sc *scope) error {
	switch t := target.(type) {
	case *identExpr:
		sc.assign(t.name, v)
		return nil
	case *memberExpr:
		obj, err := ip.eval(t.obj, sc)
		if err != nil {
			return err
		}
		key, err := ip.memberKey(t, sc)
		if err != nil {
			return err
		}
		return setMember(obj, key, v)
	}
	return throwError("SyntaxError", "invalid assignment target")
}

func (ip *interp) memberKey(m *memberExpr, sc *scope) (string, error) {
	if m.computed {
		kv, err := ip.eval(m.prop, sc)
		if err != nil {
			return "", err
		}
		return toStr(kv), nil
	}
	return m.prop.(*identExpr).name, nil
}

// evalMember returns (value, receiver, error). The receiver is the object the
// property was read from, needed to bind `this` for method calls.
func (ip *interp) evalMember(m *memberExpr, sc *scope) (value, value, error) {
	obj, err := ip.eval(m.obj, sc)
	if err != nil {
		return nil, nil, err
	}
	if m.optional && isNullish(obj) {
		return undefined, undefined, nil
	}
	key, err := ip.memberKey(m, sc)
	if err != nil {
		return nil, nil, err
	}
	v, err := ip.getMember(obj, key)
	if err != nil {
		return nil, nil, err
	}
	return v, obj, nil
}

func (ip *interp) evalCall(ex *callExpr, sc *scope) (value, error) {
	var fn value
	var this value = undefined
	var err error

	if m, ok := ex.callee.(*memberExpr); ok {
		fn, this, err = ip.evalMember(m, sc)
		if err != nil {
			return nil, err
		}
		if m.optional && isNullish(this) {
			return undefined, nil
		}
	} else {
		fn, err = ip.eval(ex.callee, sc)
		if err != nil {
			return nil, err
		}
	}

	if ex.optional && isNullish(fn) {
		return undefined, nil
	}

	args, err := ip.evalArgs(ex.args, sc)
	if err != nil {
		return nil, err
	}

	f, ok := fn.(*function)
	if !ok {
		name := describeCallee(ex.callee)
		return nil, throwError("TypeError", name+" is not a function")
	}
	return ip.callFunction(f, this, args)
}

func (ip *interp) evalArgs(argExprs []expr, sc *scope) ([]value, error) {
	var args []value
	for _, a := range argExprs {
		if sp, ok := a.(*spreadExpr); ok {
			src, err := ip.eval(sp.arg, sc)
			if err != nil {
				return nil, err
			}
			items, err := iterableValues(src)
			if err != nil {
				return nil, err
			}
			args = append(args, items...)
			continue
		}
		v, err := ip.eval(a, sc)
		if err != nil {
			return nil, err
		}
		args = append(args, v)
	}
	return args, nil
}

// callFunction invokes a function value with the given `this` and arguments.
func (ip *interp) callFunction(f *function, this value, args []value) (value, error) {
	if f.hasBound {
		this = f.boundThis
	}
	if f.native != nil {
		return f.native(this, args)
	}
	ip.depth++
	if ip.depth > maxCallDepth {
		ip.depth--
		return nil, throwError("RangeError", "Maximum call stack size exceeded")
	}
	defer func() { ip.depth-- }()

	fnScope := newScope(f.closure)
	if !f.decl.isArrow {
		fnScope.declare("this", this)
		fnScope.declare("arguments", argumentsArray(args))
	}
	ip.bindParams(f.decl.params, args, fnScope)

	if f.decl.exprBody != nil { // concise arrow body
		return ip.eval(f.decl.exprBody, fnScope)
	}
	sig, err := ip.execBlock(f.decl.body, fnScope)
	if err != nil {
		return nil, err
	}
	if sig.kind == sigReturn {
		return sig.val, nil
	}
	return undefined, nil
}

func (ip *interp) bindParams(params []param, args []value, sc *scope) {
	for i, prm := range params {
		if prm.rest {
			rest := newArray()
			if i < len(args) {
				rest.elems = append(rest.elems, args[i:]...)
			}
			sc.declare(prm.name, rest)
			return
		}
		var v value = undefined
		if i < len(args) {
			v = args[i]
		}
		if isUndefined(v) && prm.def != nil {
			dv, err := ip.eval(prm.def, sc)
			if err == nil {
				v = dv
			}
		}
		sc.declare(prm.name, v)
	}
}

func argumentsArray(args []value) *arrayObject {
	a := newArray()
	a.elems = append(a.elems, args...)
	return a
}

func (ip *interp) evalNew(ex *newExpr, sc *scope) (value, error) {
	args, err := ip.evalArgs(ex.args, sc)
	if err != nil {
		return nil, err
	}
	// Built-in constructors recognized by identifier name take precedence and
	// are resolved without requiring a binding (Error, Map, Set, Date, ...).
	if id, ok := ex.callee.(*identExpr); ok && !sc.has(id.name) {
		if v, handled, err := ip.newBuiltin(id.name, args); handled {
			return v, err
		}
	}
	callee, err := ip.eval(ex.callee, sc)
	if err != nil {
		return nil, err
	}
	if id, ok := ex.callee.(*identExpr); ok {
		if v, handled, err := ip.newBuiltin(id.name, args); handled {
			return v, err
		}
	}
	f, ok := callee.(*function)
	if !ok {
		return nil, throwError("TypeError", "not a constructor")
	}
	inst := newObject()
	res, err := ip.callFunction(f, inst, args)
	if err != nil {
		return nil, err
	}
	if o, ok := res.(*object); ok {
		return o, nil
	}
	return inst, nil
}

func (ip *interp) instanceOf(l, r value) bool {
	rf, ok := r.(*function)
	if !ok {
		return false
	}
	switch rf.name {
	case "Array":
		_, ok := l.(*arrayObject)
		return ok
	case "Object":
		return isObjectLike(l)
	case "Function":
		_, ok := l.(*function)
		return ok
	}
	return false
}

// toInt32 implements ToInt32 for bitwise operators.
func toInt32(v value) int32 {
	f := valueToNumber(v)
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	return int32(int64(f))
}

func describeCallee(e expr) string {
	switch x := e.(type) {
	case *identExpr:
		return x.name
	case *memberExpr:
		if id, ok := x.prop.(*identExpr); ok && !x.computed {
			return describeCallee(x.obj) + "." + id.name
		}
		return describeCallee(x.obj) + "[...]"
	}
	return "expression"
}

func hasProperty(v value, key string) bool {
	switch x := v.(type) {
	case *object:
		_, ok := x.get(key)
		return ok
	case *arrayObject:
		if idx, err := strconv.Atoi(key); err == nil {
			return idx >= 0 && idx < len(x.elems)
		}
		if key == "length" {
			return true
		}
		if x.extra != nil {
			_, ok := x.extra.get(key)
			return ok
		}
	}
	return false
}
