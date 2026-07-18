package goejs

import (
	"fmt"
	"strconv"
	"strings"
)

// jsParser builds an AST from a token slice. Statements are parsed by
// recursive descent; expressions use precedence climbing (a compact Pratt
// parser) driven by the binaryPrec table.
type jsParser struct {
	toks []token
	pos  int
}

// parseProgram parses a full statement list (the body of an EJS tag stream).
func parseProgram(src string) ([]stmt, error) {
	toks, err := lex(src)
	if err != nil {
		return nil, err
	}
	p := &jsParser{toks: toks}
	var stmts []stmt
	for !p.atEOF() {
		s, err := p.parseStatement()
		if err != nil {
			return nil, err
		}
		if s != nil {
			stmts = append(stmts, s)
		}
	}
	return stmts, nil
}

// parseExpressionSource parses a single expression (the body of <%= %> / <%- %>).
func parseExpressionSource(src string) (expr, error) {
	toks, err := lex(src)
	if err != nil {
		return nil, err
	}
	p := &jsParser{toks: toks}
	e, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	p.skipSemicolons()
	if !p.atEOF() {
		t := p.cur()
		return nil, &SyntaxError{Msg: fmt.Sprintf("unexpected token %q after expression", t.val), Line: t.line, Col: t.col}
	}
	return e, nil
}

// --- token cursor helpers ---

func (p *jsParser) cur() token  { return p.toks[p.pos] }
func (p *jsParser) atEOF() bool { return p.toks[p.pos].typ == tEOF }

func (p *jsParser) peek(off int) token {
	i := p.pos + off
	if i >= len(p.toks) {
		return p.toks[len(p.toks)-1] // EOF
	}
	return p.toks[i]
}

func (p *jsParser) next() token {
	t := p.toks[p.pos]
	if p.pos < len(p.toks)-1 {
		p.pos++
	}
	return t
}

// isPunct reports whether the current token is the given punctuator.
func (p *jsParser) isPunct(s string) bool {
	t := p.cur()
	return t.typ == tPunct && t.val == s
}

func (p *jsParser) isKeyword(s string) bool {
	t := p.cur()
	return t.typ == tKeyword && t.val == s
}

func (p *jsParser) eatPunct(s string) bool {
	if p.isPunct(s) {
		p.next()
		return true
	}
	return false
}

func (p *jsParser) expectPunct(s string) error {
	if !p.eatPunct(s) {
		t := p.cur()
		return &SyntaxError{Msg: fmt.Sprintf("expected %q, got %q", s, t.val), Line: t.line, Col: t.col}
	}
	return nil
}

func (p *jsParser) skipSemicolons() {
	for p.isPunct(";") {
		p.next()
	}
}

func nd(t token) node { return node{line: t.line, col: t.col} }

// --- statements ---

func (p *jsParser) parseStatement() (stmt, error) {
	t := p.cur()
	if t.typ == tPunct {
		switch t.val {
		case ";":
			p.next()
			return &emptyStmt{node: nd(t)}, nil
		case "{":
			return p.parseBlock()
		}
	}
	if t.typ == tKeyword {
		switch t.val {
		case "var", "let", "const":
			return p.parseVarStatement()
		case "if":
			return p.parseIf()
		case "for":
			return p.parseFor()
		case "while":
			return p.parseWhile()
		case "do":
			return p.parseDoWhile()
		case "function":
			return p.parseFuncDecl()
		case "return":
			return p.parseReturn()
		case "break":
			p.next()
			p.eatPunct(";")
			return &breakStmt{node: nd(t)}, nil
		case "continue":
			p.next()
			p.eatPunct(";")
			return &continueStmt{node: nd(t)}, nil
		case "throw":
			return p.parseThrow()
		case "switch":
			return p.parseSwitch()
		case "try":
			return p.parseTry()
		}
	}
	// expression statement
	e, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	p.eatPunct(";")
	return &exprStmt{node: node{e.posLine(), e.posCol()}, expr: e}, nil
}

func (p *jsParser) parseBlock() (stmt, error) {
	open := p.cur()
	if err := p.expectPunct("{"); err != nil {
		return nil, err
	}
	var body []stmt
	for !p.isPunct("}") && !p.atEOF() {
		s, err := p.parseStatement()
		if err != nil {
			return nil, err
		}
		if s != nil {
			body = append(body, s)
		}
	}
	if err := p.expectPunct("}"); err != nil {
		return nil, err
	}
	return &blockStmt{node: nd(open), body: body}, nil
}

func (p *jsParser) parseVarStatement() (stmt, error) {
	kw := p.next() // var/let/const
	decls, err := p.parseVarDecls()
	if err != nil {
		return nil, err
	}
	p.eatPunct(";")
	return &varStmt{node: nd(kw), kind: kw.val, decls: decls}, nil
}

func (p *jsParser) parseVarDecls() ([]varDecl, error) {
	var decls []varDecl
	for {
		nameTok := p.cur()
		if nameTok.typ != tIdent {
			return nil, &SyntaxError{Msg: "expected variable name, got " + nameTok.val, Line: nameTok.line, Col: nameTok.col}
		}
		p.next()
		d := varDecl{name: nameTok.val}
		if p.eatPunct("=") {
			init, err := p.parseAssign()
			if err != nil {
				return nil, err
			}
			d.init = init
		}
		decls = append(decls, d)
		if !p.eatPunct(",") {
			break
		}
	}
	return decls, nil
}

func (p *jsParser) parseIf() (stmt, error) {
	kw := p.next()
	if err := p.expectPunct("("); err != nil {
		return nil, err
	}
	test, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	if err := p.expectPunct(")"); err != nil {
		return nil, err
	}
	cons, err := p.parseStatement()
	if err != nil {
		return nil, err
	}
	var alt stmt
	if p.isKeyword("else") {
		p.next()
		alt, err = p.parseStatement()
		if err != nil {
			return nil, err
		}
	}
	return &ifStmt{node: nd(kw), test: test, cons: cons, alt: alt}, nil
}

func (p *jsParser) parseFor() (stmt, error) {
	kw := p.next()
	if err := p.expectPunct("("); err != nil {
		return nil, err
	}

	// Detect for-in / for-of by scanning the header.
	declKind := ""
	if p.isKeyword("var") || p.isKeyword("let") || p.isKeyword("const") {
		// could be classic or for-in/of; look ahead past "kind name"
		if p.peek(1).typ == tIdent && (p.peek(2).val == "in" || p.peek(2).val == "of") {
			declKind = p.next().val
			name := p.next().val
			of := p.next().val == "of"
			source, err := p.parseExpression()
			if err != nil {
				return nil, err
			}
			if err := p.expectPunct(")"); err != nil {
				return nil, err
			}
			body, err := p.parseStatement()
			if err != nil {
				return nil, err
			}
			return &forInStmt{node: nd(kw), decl: declKind, name: name, of: of, source: source, body: body}, nil
		}
	} else if p.cur().typ == tIdent && (p.peek(1).val == "in" || p.peek(1).val == "of") {
		name := p.next().val
		of := p.next().val == "of"
		source, err := p.parseExpression()
		if err != nil {
			return nil, err
		}
		if err := p.expectPunct(")"); err != nil {
			return nil, err
		}
		body, err := p.parseStatement()
		if err != nil {
			return nil, err
		}
		return &forInStmt{node: nd(kw), name: name, of: of, source: source, body: body}, nil
	}

	// classic for(init; test; update)
	var init stmt
	if !p.isPunct(";") {
		if p.isKeyword("var") || p.isKeyword("let") || p.isKeyword("const") {
			kwTok := p.next()
			decls, err := p.parseVarDecls()
			if err != nil {
				return nil, err
			}
			init = &varStmt{node: nd(kwTok), kind: kwTok.val, decls: decls}
		} else {
			e, err := p.parseExpression()
			if err != nil {
				return nil, err
			}
			init = &exprStmt{node: node{e.posLine(), e.posCol()}, expr: e}
		}
	}
	if err := p.expectPunct(";"); err != nil {
		return nil, err
	}
	var test expr
	if !p.isPunct(";") {
		var err error
		test, err = p.parseExpression()
		if err != nil {
			return nil, err
		}
	}
	if err := p.expectPunct(";"); err != nil {
		return nil, err
	}
	var update expr
	if !p.isPunct(")") {
		var err error
		update, err = p.parseExpression()
		if err != nil {
			return nil, err
		}
	}
	if err := p.expectPunct(")"); err != nil {
		return nil, err
	}
	body, err := p.parseStatement()
	if err != nil {
		return nil, err
	}
	return &forStmt{node: nd(kw), init: init, test: test, update: update, body: body}, nil
}

func (p *jsParser) parseWhile() (stmt, error) {
	kw := p.next()
	if err := p.expectPunct("("); err != nil {
		return nil, err
	}
	test, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	if err := p.expectPunct(")"); err != nil {
		return nil, err
	}
	body, err := p.parseStatement()
	if err != nil {
		return nil, err
	}
	return &whileStmt{node: nd(kw), test: test, body: body}, nil
}

func (p *jsParser) parseDoWhile() (stmt, error) {
	kw := p.next()
	body, err := p.parseStatement()
	if err != nil {
		return nil, err
	}
	if !p.isKeyword("while") {
		t := p.cur()
		return nil, &SyntaxError{Msg: "expected 'while' after do-block", Line: t.line, Col: t.col}
	}
	p.next()
	if err := p.expectPunct("("); err != nil {
		return nil, err
	}
	test, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	if err := p.expectPunct(")"); err != nil {
		return nil, err
	}
	p.eatPunct(";")
	return &whileStmt{node: nd(kw), test: test, body: body, isDo: true}, nil
}

func (p *jsParser) parseReturn() (stmt, error) {
	kw := p.next()
	var val expr
	if !p.isPunct(";") && !p.isPunct("}") && !p.atEOF() {
		var err error
		val, err = p.parseExpression()
		if err != nil {
			return nil, err
		}
	}
	p.eatPunct(";")
	return &returnStmt{node: nd(kw), value: val}, nil
}

func (p *jsParser) parseThrow() (stmt, error) {
	kw := p.next()
	val, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	p.eatPunct(";")
	return &throwStmt{node: nd(kw), value: val}, nil
}

func (p *jsParser) parseSwitch() (stmt, error) {
	kw := p.next() // switch
	if err := p.expectPunct("("); err != nil {
		return nil, err
	}
	disc, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	if err := p.expectPunct(")"); err != nil {
		return nil, err
	}
	if err := p.expectPunct("{"); err != nil {
		return nil, err
	}
	var cases []switchCase
	for !p.isPunct("}") && !p.atEOF() {
		var test expr
		switch {
		case p.isKeyword("case"):
			p.next()
			test, err = p.parseExpression()
			if err != nil {
				return nil, err
			}
		case p.isKeyword("default"):
			p.next()
		default:
			t := p.cur()
			return nil, &SyntaxError{Msg: "expected case or default, got " + t.val, Line: t.line, Col: t.col}
		}
		if err := p.expectPunct(":"); err != nil {
			return nil, err
		}
		var body []stmt
		for !p.isPunct("}") && !p.isKeyword("case") && !p.isKeyword("default") && !p.atEOF() {
			s, err := p.parseStatement()
			if err != nil {
				return nil, err
			}
			if s != nil {
				body = append(body, s)
			}
		}
		cases = append(cases, switchCase{test: test, body: body})
	}
	if err := p.expectPunct("}"); err != nil {
		return nil, err
	}
	return &switchStmt{node: nd(kw), disc: disc, cases: cases}, nil
}

func (p *jsParser) parseTry() (stmt, error) {
	kw := p.next() // try
	block, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	st := &tryStmt{node: nd(kw), block: block}
	if p.isKeyword("catch") {
		p.next()
		if p.eatPunct("(") {
			nameTok := p.cur()
			if nameTok.typ != tIdent {
				return nil, &SyntaxError{Msg: "expected catch parameter name, got " + nameTok.val, Line: nameTok.line, Col: nameTok.col}
			}
			p.next()
			st.param = nameTok.val
			if err := p.expectPunct(")"); err != nil {
				return nil, err
			}
		}
		st.handler, err = p.parseBlock()
		if err != nil {
			return nil, err
		}
	}
	if p.isKeyword("finally") {
		p.next()
		st.finalizer, err = p.parseBlock()
		if err != nil {
			return nil, err
		}
	}
	if st.handler == nil && st.finalizer == nil {
		return nil, &SyntaxError{Msg: "try requires catch or finally", Line: kw.line, Col: kw.col}
	}
	return st, nil
}

func (p *jsParser) parseFuncDecl() (stmt, error) {
	kw := p.next() // function
	nameTok := p.cur()
	if nameTok.typ != tIdent {
		return nil, &SyntaxError{Msg: "expected function name", Line: nameTok.line, Col: nameTok.col}
	}
	p.next()
	fn, err := p.parseFuncRest(nd(kw), nameTok.val)
	if err != nil {
		return nil, err
	}
	return &funcStmt{node: nd(kw), fn: fn}, nil
}

// parseFuncRest parses (params){body} after the name has been consumed.
func (p *jsParser) parseFuncRest(n node, name string) (*funcExpr, error) {
	params, err := p.parseParams()
	if err != nil {
		return nil, err
	}
	bodyOpen := p.cur()
	if err := p.expectPunct("{"); err != nil {
		return nil, err
	}
	var body []stmt
	for !p.isPunct("}") && !p.atEOF() {
		s, err := p.parseStatement()
		if err != nil {
			return nil, err
		}
		if s != nil {
			body = append(body, s)
		}
	}
	if err := p.expectPunct("}"); err != nil {
		return nil, err
	}
	_ = bodyOpen
	return &funcExpr{node: n, name: name, params: params, body: body}, nil
}

func (p *jsParser) parseParams() ([]param, error) {
	if err := p.expectPunct("("); err != nil {
		return nil, err
	}
	var params []param
	for !p.isPunct(")") && !p.atEOF() {
		var pr param
		if p.eatPunct("...") {
			pr.rest = true
		}
		nameTok := p.cur()
		if nameTok.typ != tIdent {
			return nil, &SyntaxError{Msg: "expected parameter name", Line: nameTok.line, Col: nameTok.col}
		}
		p.next()
		pr.name = nameTok.val
		if !pr.rest && p.eatPunct("=") {
			def, err := p.parseAssign()
			if err != nil {
				return nil, err
			}
			pr.def = def
		}
		params = append(params, pr)
		if !p.eatPunct(",") {
			break
		}
	}
	if err := p.expectPunct(")"); err != nil {
		return nil, err
	}
	return params, nil
}

// --- expressions (precedence climbing) ---

func (p *jsParser) parseExpression() (expr, error) {
	e, err := p.parseAssign()
	if err != nil {
		return nil, err
	}
	if p.isPunct(",") {
		exprs := []expr{e}
		for p.eatPunct(",") {
			next, err := p.parseAssign()
			if err != nil {
				return nil, err
			}
			exprs = append(exprs, next)
		}
		return &sequenceExpr{node: node{e.posLine(), e.posCol()}, exprs: exprs}, nil
	}
	return e, nil
}

var assignOps = map[string]bool{
	"=": true, "+=": true, "-=": true, "*=": true, "/=": true, "%=": true,
	"**=": true, "<<=": true, ">>=": true, ">>>=": true,
	"&=": true, "|=": true, "^=": true, "&&=": true, "||=": true, "??=": true,
}

func (p *jsParser) parseAssign() (expr, error) {
	// Arrow function lookahead: IDENT => ... or ( ... ) => ...
	if arrow, ok, err := p.tryParseArrow(); err != nil {
		return nil, err
	} else if ok {
		return arrow, nil
	}

	left, err := p.parseConditional()
	if err != nil {
		return nil, err
	}
	t := p.cur()
	if t.typ == tPunct && assignOps[t.val] {
		p.next()
		right, err := p.parseAssign()
		if err != nil {
			return nil, err
		}
		return &assignExpr{node: node{left.posLine(), left.posCol()}, op: t.val, target: left, value: right}, nil
	}
	return left, nil
}

func (p *jsParser) parseConditional() (expr, error) {
	cond, err := p.parseBinary(0)
	if err != nil {
		return nil, err
	}
	if p.isPunct("?") {
		p.next()
		cons, err := p.parseAssign()
		if err != nil {
			return nil, err
		}
		if err := p.expectPunct(":"); err != nil {
			return nil, err
		}
		alt, err := p.parseAssign()
		if err != nil {
			return nil, err
		}
		return &conditionalExpr{node: node{cond.posLine(), cond.posCol()}, test: cond, cons: cons, alt: alt}, nil
	}
	return cond, nil
}

// binaryPrec maps an operator to its binding power. Higher binds tighter.
var binaryPrec = map[string]int{
	"??": 1,
	"||": 2,
	"&&": 3,
	"|":  4,
	"^":  5,
	"&":  6,
	"==": 7, "!=": 7, "===": 7, "!==": 7,
	"<": 8, ">": 8, "<=": 8, ">=": 8, "instanceof": 8, "in": 8,
	"<<": 9, ">>": 9, ">>>": 9,
	"+": 10, "-": 10,
	"*": 11, "/": 11, "%": 11,
	"**": 12,
}

func (p *jsParser) parseBinary(minPrec int) (expr, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for {
		t := p.cur()
		var op string
		if t.typ == tPunct {
			op = t.val
		} else if t.typ == tKeyword && (t.val == "instanceof" || t.val == "in") {
			op = t.val
		} else {
			break
		}
		prec, ok := binaryPrec[op]
		if !ok || prec < minPrec {
			break
		}
		p.next()
		// ** is right-associative; everything else left-associative.
		nextMin := prec + 1
		if op == "**" {
			nextMin = prec
		}
		right, err := p.parseBinary(nextMin)
		if err != nil {
			return nil, err
		}
		n := node{left.posLine(), left.posCol()}
		if op == "&&" || op == "||" || op == "??" {
			left = &logicalExpr{node: n, op: op, left: left, right: right}
		} else {
			left = &binaryExpr{node: n, op: op, left: left, right: right}
		}
	}
	return left, nil
}

func (p *jsParser) parseUnary() (expr, error) {
	t := p.cur()
	if t.typ == tPunct {
		switch t.val {
		case "!", "-", "+", "~":
			p.next()
			arg, err := p.parseUnary()
			if err != nil {
				return nil, err
			}
			return &unaryExpr{node: nd(t), op: t.val, arg: arg, prefix: true}, nil
		case "++", "--":
			p.next()
			arg, err := p.parseUnary()
			if err != nil {
				return nil, err
			}
			return &updateExpr{node: nd(t), op: t.val, arg: arg, prefix: true}, nil
		}
	}
	if t.typ == tKeyword {
		switch t.val {
		case "typeof", "void", "delete":
			p.next()
			arg, err := p.parseUnary()
			if err != nil {
				return nil, err
			}
			return &unaryExpr{node: nd(t), op: t.val, arg: arg, prefix: true}, nil
		case "new":
			return p.parseNew()
		}
	}
	return p.parsePostfix()
}

func (p *jsParser) parseNew() (expr, error) {
	kw := p.next() // new
	callee, err := p.parseMemberOnly()
	if err != nil {
		return nil, err
	}
	var args []expr
	if p.isPunct("(") {
		args, err = p.parseArgs()
		if err != nil {
			return nil, err
		}
	}
	e := expr(&newExpr{node: nd(kw), callee: callee, args: args})
	// allow trailing member/call access on the new-expression
	return p.parseCallTail(e)
}

// parseMemberOnly parses a primary plus member accesses but stops before a call
// (used for the constructor in `new X.Y(...)`).
func (p *jsParser) parseMemberOnly() (expr, error) {
	e, err := p.parsePrimary()
	if err != nil {
		return nil, err
	}
	for {
		if p.isPunct(".") {
			p.next()
			nameTok := p.cur()
			p.next()
			e = &memberExpr{node: node{e.posLine(), e.posCol()}, obj: e, prop: &identExpr{node: nd(nameTok), name: nameTok.val}}
		} else if p.isPunct("[") {
			p.next()
			idx, err := p.parseExpression()
			if err != nil {
				return nil, err
			}
			if err := p.expectPunct("]"); err != nil {
				return nil, err
			}
			e = &memberExpr{node: node{e.posLine(), e.posCol()}, obj: e, prop: idx, computed: true}
		} else {
			break
		}
	}
	return e, nil
}

func (p *jsParser) parsePostfix() (expr, error) {
	e, err := p.parsePrimary()
	if err != nil {
		return nil, err
	}
	e, err = p.parseCallTail(e)
	if err != nil {
		return nil, err
	}
	// postfix ++ / --
	if p.isPunct("++") || p.isPunct("--") {
		t := p.next()
		e = &updateExpr{node: node{e.posLine(), e.posCol()}, op: t.val, arg: e, prefix: false}
	}
	return e, nil
}

// parseCallTail consumes a chain of member accesses, calls, and optional
// chaining following a primary expression.
func (p *jsParser) parseCallTail(e expr) (expr, error) {
	for {
		switch {
		case p.isPunct("."):
			p.next()
			nameTok := p.cur()
			p.next()
			e = &memberExpr{node: node{e.posLine(), e.posCol()}, obj: e, prop: &identExpr{node: nd(nameTok), name: nameTok.val}}
		case p.isPunct("?."):
			p.next()
			if p.isPunct("(") {
				args, err := p.parseArgs()
				if err != nil {
					return nil, err
				}
				e = &callExpr{node: node{e.posLine(), e.posCol()}, callee: e, args: args, optional: true}
			} else if p.isPunct("[") {
				p.next()
				idx, err := p.parseExpression()
				if err != nil {
					return nil, err
				}
				if err := p.expectPunct("]"); err != nil {
					return nil, err
				}
				e = &memberExpr{node: node{e.posLine(), e.posCol()}, obj: e, prop: idx, computed: true, optional: true}
			} else {
				nameTok := p.cur()
				p.next()
				e = &memberExpr{node: node{e.posLine(), e.posCol()}, obj: e, prop: &identExpr{node: nd(nameTok), name: nameTok.val}, optional: true}
			}
		case p.isPunct("["):
			p.next()
			idx, err := p.parseExpression()
			if err != nil {
				return nil, err
			}
			if err := p.expectPunct("]"); err != nil {
				return nil, err
			}
			e = &memberExpr{node: node{e.posLine(), e.posCol()}, obj: e, prop: idx, computed: true}
		case p.isPunct("("):
			args, err := p.parseArgs()
			if err != nil {
				return nil, err
			}
			e = &callExpr{node: node{e.posLine(), e.posCol()}, callee: e, args: args}
		default:
			return e, nil
		}
	}
}

func (p *jsParser) parseArgs() ([]expr, error) {
	if err := p.expectPunct("("); err != nil {
		return nil, err
	}
	var args []expr
	for !p.isPunct(")") && !p.atEOF() {
		if p.isPunct("...") {
			t := p.next()
			arg, err := p.parseAssign()
			if err != nil {
				return nil, err
			}
			args = append(args, &spreadExpr{node: nd(t), arg: arg})
		} else {
			arg, err := p.parseAssign()
			if err != nil {
				return nil, err
			}
			args = append(args, arg)
		}
		if !p.eatPunct(",") {
			break
		}
	}
	if err := p.expectPunct(")"); err != nil {
		return nil, err
	}
	return args, nil
}

func (p *jsParser) parsePrimary() (expr, error) {
	t := p.cur()
	switch t.typ {
	case tNumber:
		p.next()
		return &literalExpr{node: nd(t), value: parseNumberLiteral(t.val)}, nil
	case tString:
		p.next()
		return &literalExpr{node: nd(t), value: t.val}, nil
	case tTemplate:
		p.next()
		return p.parseTemplate(t)
	case tRegex:
		p.next()
		return parseRegexLiteral(t), nil
	case tIdent:
		p.next()
		return &identExpr{node: nd(t), name: t.val}, nil
	case tKeyword:
		switch t.val {
		case "true":
			p.next()
			return &literalExpr{node: nd(t), value: true}, nil
		case "false":
			p.next()
			return &literalExpr{node: nd(t), value: false}, nil
		case "null":
			p.next()
			return &literalExpr{node: nd(t), value: null}, nil
		case "undefined":
			p.next()
			return &literalExpr{node: nd(t), value: undefined}, nil
		case "this":
			p.next()
			return &thisExpr{node: nd(t)}, nil
		case "function":
			p.next()
			name := ""
			if p.cur().typ == tIdent {
				name = p.next().val
			}
			return p.parseFuncRest(nd(t), name)
		}
	case tPunct:
		switch t.val {
		case "(":
			return p.parseParenOrArrow()
		case "[":
			return p.parseArrayLiteral()
		case "{":
			return p.parseObjectLiteral()
		}
	}
	return nil, &SyntaxError{Msg: "unexpected token " + strconv.Quote(t.val), Line: t.line, Col: t.col}
}

func (p *jsParser) parseParenOrArrow() (expr, error) {
	open := p.next() // (
	e, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	if err := p.expectPunct(")"); err != nil {
		return nil, err
	}
	_ = open
	return e, nil
}

func (p *jsParser) parseArrayLiteral() (expr, error) {
	open := p.next() // [
	var elems []expr
	for !p.isPunct("]") && !p.atEOF() {
		if p.isPunct(",") { // elision
			p.next()
			elems = append(elems, nil)
			continue
		}
		if p.isPunct("...") {
			t := p.next()
			arg, err := p.parseAssign()
			if err != nil {
				return nil, err
			}
			elems = append(elems, &spreadExpr{node: nd(t), arg: arg})
		} else {
			el, err := p.parseAssign()
			if err != nil {
				return nil, err
			}
			elems = append(elems, el)
		}
		if !p.eatPunct(",") {
			break
		}
	}
	if err := p.expectPunct("]"); err != nil {
		return nil, err
	}
	return &arrayExpr{node: nd(open), elements: elems}, nil
}

func (p *jsParser) parseObjectLiteral() (expr, error) {
	open := p.next() // {
	var props []objectProp
	for !p.isPunct("}") && !p.atEOF() {
		var prop objectProp
		if p.isPunct("...") {
			p.next()
			src, err := p.parseAssign()
			if err != nil {
				return nil, err
			}
			prop.spread = true
			prop.value = src
			props = append(props, prop)
			if !p.eatPunct(",") {
				break
			}
			continue
		}
		// key
		if p.isPunct("[") {
			p.next()
			ke, err := p.parseAssign()
			if err != nil {
				return nil, err
			}
			if err := p.expectPunct("]"); err != nil {
				return nil, err
			}
			prop.key = ke
			prop.computed = true
		} else {
			kt := p.cur()
			switch kt.typ {
			case tIdent, tKeyword:
				prop.key = &literalExpr{node: nd(kt), value: kt.val}
			case tString:
				prop.key = &literalExpr{node: nd(kt), value: kt.val}
			case tNumber:
				prop.key = &literalExpr{node: nd(kt), value: numberToString(parseNumberLiteral(kt.val).(float64))}
			default:
				return nil, &SyntaxError{Msg: "invalid object key " + kt.val, Line: kt.line, Col: kt.col}
			}
			p.next()
		}
		// value
		if p.isPunct(":") {
			p.next()
			ve, err := p.parseAssign()
			if err != nil {
				return nil, err
			}
			prop.value = ve
		} else if p.isPunct("(") {
			// method shorthand: key(params){body}
			lit := prop.key.(*literalExpr)
			fn, err := p.parseFuncRest(nd(open), toStr(lit.value))
			if err != nil {
				return nil, err
			}
			prop.value = fn
		} else {
			// shorthand { x } -> key & value both ident
			lit, ok := prop.key.(*literalExpr)
			if !ok || prop.computed {
				return nil, &SyntaxError{Msg: "invalid shorthand property", Line: open.line, Col: open.col}
			}
			prop.value = &identExpr{node: lit.node, name: toStr(lit.value)}
		}
		props = append(props, prop)
		if !p.eatPunct(",") {
			break
		}
	}
	if err := p.expectPunct("}"); err != nil {
		return nil, err
	}
	return &objectExpr{node: nd(open), props: props}, nil
}

// tryParseArrow attempts to parse an arrow function at the current position.
// It returns ok=false (without consuming) when the lookahead is not an arrow.
func (p *jsParser) tryParseArrow() (expr, bool, error) {
	start := p.pos
	t := p.cur()

	// single-ident arrow: x => ...
	if t.typ == tIdent && p.peek(1).typ == tPunct && p.peek(1).val == "=>" {
		p.next() // ident
		p.next() // =>
		fn, err := p.finishArrow(nd(t), []param{{name: t.val}})
		if err != nil {
			return nil, false, err
		}
		return fn, true, nil
	}

	// parenthesized arrow: ( params ) => ...
	if t.typ == tPunct && t.val == "(" {
		if end, ok := p.matchParenArrow(); ok {
			// reparse params properly
			params, err := p.parseParams()
			if err != nil {
				p.pos = start
				return nil, false, err
			}
			// matchParenArrow only returns ok when the matching ")" is
			// immediately followed by "=>", and parseParams consumes exactly up
			// to that ")", so "=>" is guaranteed to be current here.
			p.next() // =>
			fn, err := p.finishArrow(nd(t), params)
			if err != nil {
				return nil, false, err
			}
			_ = end
			return fn, true, nil
		}
	}
	return nil, false, nil
}

// matchParenArrow scans from the current "(" to its matching ")" and reports
// whether it is immediately followed by "=>".
func (p *jsParser) matchParenArrow() (int, bool) {
	depth := 0
	for i := p.pos; i < len(p.toks); i++ {
		t := p.toks[i]
		if t.typ == tPunct {
			switch t.val {
			case "(", "[", "{":
				depth++
			case ")", "]", "}":
				depth--
				if depth == 0 {
					nx := i + 1
					if nx < len(p.toks) && p.toks[nx].typ == tPunct && p.toks[nx].val == "=>" {
						return i, true
					}
					return i, false
				}
			}
		}
		if t.typ == tEOF {
			break
		}
	}
	return 0, false
}

func (p *jsParser) finishArrow(n node, params []param) (expr, error) {
	if p.isPunct("{") {
		p.next()
		var body []stmt
		for !p.isPunct("}") && !p.atEOF() {
			s, err := p.parseStatement()
			if err != nil {
				return nil, err
			}
			if s != nil {
				body = append(body, s)
			}
		}
		if err := p.expectPunct("}"); err != nil {
			return nil, err
		}
		return &funcExpr{node: n, params: params, body: body, isArrow: true}, nil
	}
	// concise body: expression
	e, err := p.parseAssign()
	if err != nil {
		return nil, err
	}
	return &funcExpr{node: n, params: params, exprBody: e, isArrow: true}, nil
}

func (p *jsParser) parseTemplate(t token) (expr, error) {
	quasis, exprSrcs, err := splitTemplate(t.raw)
	if err != nil {
		return nil, &SyntaxError{Msg: err.Error(), Line: t.line, Col: t.col}
	}
	exprs := make([]expr, len(exprSrcs))
	for i, src := range exprSrcs {
		e, perr := parseExpressionSource(src)
		if perr != nil {
			return nil, perr
		}
		exprs[i] = e
	}
	return &templateExpr{node: nd(t), quasis: quasis, exprs: exprs}, nil
}

// --- literal helpers ---

func parseNumberLiteral(s string) value {
	// ES2021 numeric separators are purely cosmetic; drop them before parsing.
	if strings.IndexByte(s, '_') >= 0 {
		s = strings.ReplaceAll(s, "_", "")
	}
	if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
		if n, err := strconv.ParseInt(s[2:], 16, 64); err == nil {
			return float64(n)
		}
	}
	if strings.HasPrefix(s, "0b") || strings.HasPrefix(s, "0B") {
		if n, err := strconv.ParseInt(s[2:], 2, 64); err == nil {
			return float64(n)
		}
	}
	if strings.HasPrefix(s, "0o") || strings.HasPrefix(s, "0O") {
		if n, err := strconv.ParseInt(s[2:], 8, 64); err == nil {
			return float64(n)
		}
	}
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

func parseRegexLiteral(t token) expr {
	body := t.val
	// strip leading slash, split on last slash for flags
	last := strings.LastIndex(body, "/")
	pattern := body[1:last]
	flags := body[last+1:]
	return &regexExpr{node: nd(t), pattern: pattern, flags: flags}
}

// splitTemplate breaks a raw `...${...}...` literal into string quasis and the
// source of each interpolated expression. The surrounding backticks are
// included in raw.
func splitTemplate(raw string) ([]string, []string, error) {
	inner := raw
	if len(inner) >= 2 && inner[0] == '`' && inner[len(inner)-1] == '`' {
		inner = inner[1 : len(inner)-1]
	}
	var quasis []string
	var exprs []string
	var cur strings.Builder
	i := 0
	for i < len(inner) {
		c := inner[i]
		if c == '\\' && i+1 < len(inner) {
			cur.WriteString(decodeStringEscapes(inner[i : i+2]))
			i += 2
			continue
		}
		if c == '$' && i+1 < len(inner) && inner[i+1] == '{' {
			quasis = append(quasis, cur.String())
			cur.Reset()
			depth := 1
			i += 2
			start := i
			for i < len(inner) && depth > 0 {
				switch inner[i] {
				case '{':
					depth++
				case '}':
					depth--
				}
				if depth == 0 {
					break
				}
				i++
			}
			if depth != 0 {
				return nil, nil, fmt.Errorf("unterminated ${} in template literal")
			}
			exprs = append(exprs, inner[start:i])
			i++ // skip closing }
			continue
		}
		cur.WriteByte(c)
		i++
	}
	quasis = append(quasis, cur.String())
	return quasis, exprs, nil
}
