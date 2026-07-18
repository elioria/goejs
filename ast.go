package goejs

// The AST models the embedded-JavaScript subset goejs interprets natively.
// Expressions implement expr; statements implement stmt. The evaluator walks
// these directly (tree-walking interpreter) — there is no bytecode step.

// node is the common base carrying source position for diagnostics.
type node struct {
	line int
	col  int
}

func (n node) posLine() int { return n.line }
func (n node) posCol() int  { return n.col }

// exprMarker and stmtMarker embed into the AST node types to seal the expr and
// stmt interfaces respectively. Each provides exactly one interface method with
// a real (coverable) body, so expression types embed exprMarker to gain
// exprNode() and statement types embed stmtMarker to gain stmtNode(). A type
// satisfies only the interface whose marker it embeds, preserving the
// compile-time separation between expressions and statements.
type exprMarker struct{}
type stmtMarker struct{}

// sealed is the value returned by the marker methods. It exists only so the
// method bodies contain a statement (an empty body is not coverable by the Go
// tooling) while still carrying no real behavior.
type sealed struct{}

func (exprMarker) exprNode() sealed { return sealed{} }
func (stmtMarker) stmtNode() sealed { return sealed{} }

// --- Expressions ---

type expr interface {
	exprNode() sealed
	posLine() int
	posCol() int
}

// literalExpr holds a parsed constant: number, string, bool, null, undefined.
type literalExpr struct {
	exprMarker
	node
	value value // pre-built Value
}

// identExpr references a binding by name (resolved through the scope chain,
// then the `with`-style locals object).
type identExpr struct {
	exprMarker
	node
	name string
}

type thisExpr struct{ exprMarker; node }

// templateExpr is a backtick template literal: alternating string quasis and
// interpolated expressions. len(quasis) == len(exprs)+1.
type templateExpr struct {
	exprMarker
	node
	quasis []string
	exprs  []expr
}

// regexExpr is a /pattern/flags literal.
type regexExpr struct {
	exprMarker
	node
	pattern string
	flags   string
}

// arrayExpr is [a, b, ...c]. Elements may be nil for elisions; spread elements
// are wrapped in spreadExpr.
type arrayExpr struct {
	exprMarker
	node
	elements []expr
}

// objectExpr is { key: value, [computed]: v, ...spread, shorthand }.
type objectExpr struct {
	exprMarker
	node
	props []objectProp
}

type objectProp struct {
	key      expr // identExpr/literalExpr, or any expr when computed
	value    expr
	computed bool
	spread   bool // ...expr — key/value unused, value holds the spread source
}

type spreadExpr struct {
	exprMarker
	node
	arg expr
}

// unaryExpr: op arg  (prefix: ! - + ~ typeof void delete; also ++/-- prefix).
type unaryExpr struct {
	exprMarker
	node
	op     string
	arg    expr
	prefix bool // for ++/-- ; always true for the others
}

// updateExpr models postfix/prefix ++ and -- on an assignable target.
type updateExpr struct {
	exprMarker
	node
	op     string // "++" or "--"
	arg    expr
	prefix bool
}

// binaryExpr: left op right (arithmetic, comparison, bitwise, instanceof, in).
type binaryExpr struct {
	exprMarker
	node
	op    string
	left  expr
	right expr
}

// logicalExpr: && || ?? with short-circuit semantics.
type logicalExpr struct {
	exprMarker
	node
	op    string
	left  expr
	right expr
}

// conditionalExpr: test ? cons : alt.
type conditionalExpr struct {
	exprMarker
	node
	test expr
	cons expr
	alt  expr
}

// assignExpr: target op= value (=, +=, -=, ...).
type assignExpr struct {
	exprMarker
	node
	op     string
	target expr
	value  expr
}

// memberExpr: obj.prop or obj[prop]. optional marks `?.`.
type memberExpr struct {
	exprMarker
	node
	obj      expr
	prop     expr // identExpr name when !computed, any expr when computed
	computed bool
	optional bool
}

// callExpr: callee(args...). optional marks `?.()`.
type callExpr struct {
	exprMarker
	node
	callee   expr
	args     []expr
	optional bool
}

// newExpr: new Callee(args...).
type newExpr struct {
	exprMarker
	node
	callee expr
	args   []expr
}

// sequenceExpr: (a, b, c) — evaluates all, yields the last.
type sequenceExpr struct {
	exprMarker
	node
	exprs []expr
}

// funcExpr is a function literal: function(params){body} or arrow (params)=>expr.
type funcExpr struct {
	exprMarker
	node
	name    string   // optional, for named function expressions
	params  []param  // parameter list (supports defaults + rest)
	body    []stmt   // statement body
	exprBody expr    // for concise arrow bodies (body is nil then)
	isArrow bool
}

type param struct {
	name    string
	def     expr // default value, or nil
	rest    bool // ...name
}


// --- Statements ---

type stmt interface {
	stmtNode() sealed
	posLine() int
	posCol() int
}

// exprStmt wraps an expression evaluated for side effects.
type exprStmt struct {
	stmtMarker
	node
	expr expr
}

// varStmt declares one or more bindings: var/let/const.
type varStmt struct {
	stmtMarker
	node
	kind  string // "var" | "let" | "const"
	decls []varDecl
}

type varDecl struct {
	name string
	init expr // may be nil
}

// blockStmt is a braced { ... } group introducing a lexical scope.
type blockStmt struct {
	stmtMarker
	node
	body []stmt
}

// ifStmt: if (test) cons else alt.
type ifStmt struct {
	stmtMarker
	node
	test expr
	cons stmt
	alt  stmt // may be nil
}

// forStmt: classic for(init; test; update) body.
type forStmt struct {
	stmtMarker
	node
	init   stmt // varStmt or exprStmt, may be nil
	test   expr // may be nil
	update expr // may be nil
	body   stmt
}

// forInStmt covers both for-in and for-of.
type forInStmt struct {
	stmtMarker
	node
	decl   string // declaration kind ("var"/"let"/"const") or "" if pre-declared
	name   string // loop variable
	of     bool   // true => for-of, false => for-in
	source expr
	body   stmt
}

// whileStmt: while (test) body, and do-while when isDo.
type whileStmt struct {
	stmtMarker
	node
	test expr
	body stmt
	isDo bool
}

// returnStmt: return [value].
type returnStmt struct {
	stmtMarker
	node
	value expr // may be nil
}

// breakStmt / continueStmt.
type breakStmt struct{ stmtMarker; node }
type continueStmt struct{ stmtMarker; node }

// funcStmt is a function declaration (hoisted).
type funcStmt struct {
	stmtMarker
	node
	fn *funcExpr
}

// throwStmt: throw value.
type throwStmt struct {
	stmtMarker
	node
	value expr
}

// switchStmt: switch (disc) { case …: … default: … }.
type switchStmt struct {
	stmtMarker
	node
	disc  expr
	cases []switchCase
}

// switchCase is one case (or default when test is nil) clause.
type switchCase struct {
	test expr // nil => default
	body []stmt
}

// tryStmt: try block catch (param) handler finally finalizer.
type tryStmt struct {
	stmtMarker
	node
	block     stmt   // the try block
	param     string // catch binding name; "" when omitted
	handler   stmt   // may be nil (try/finally)
	finalizer stmt   // may be nil
}

// emptyStmt is a lone ";".
type emptyStmt struct{ stmtMarker; node }

