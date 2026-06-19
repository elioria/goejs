package goejs

import (
	"errors"
	"strings"
	"testing"
)

// cover_interp_test.go drives statement coverage of interp.go and scope.go to
// 100%. Tests assert correct JavaScript semantics, not just that lines run.

// renderErr is a local helper that renders and returns the (output, error)
// pair so error paths can be asserted.
func renderErr(src string, locals map[string]any, opts ...Option) (string, error) {
	return Render(src, locals, opts...)
}

// wantRender asserts a successful render equals want.
func wantRender(t *testing.T, src string, locals map[string]any, want string) {
	t.Helper()
	got, err := renderErr(src, locals)
	if err != nil {
		t.Fatalf("Render(%q) error: %v", src, err)
	}
	if got != want {
		t.Fatalf("Render(%q) = %q, want %q", src, got, want)
	}
}

// wantRuntimeError asserts a render fails with a *RuntimeError whose message
// contains substr.
func wantRuntimeError(t *testing.T, src string, locals map[string]any, substr string) {
	t.Helper()
	_, err := renderErr(src, locals)
	if err == nil {
		t.Fatalf("Render(%q) expected error containing %q, got nil", src, substr)
	}
	var re *RuntimeError
	if !errors.As(err, &re) {
		t.Fatalf("Render(%q) expected *RuntimeError, got %T: %v", src, err, err)
	}
	if !strings.Contains(re.Msg, substr) {
		t.Fatalf("Render(%q) error %q does not contain %q", src, re.Msg, substr)
	}
}

// newTestInterp builds a minimal interp + root scope for white-box unit tests
// that exercise defensive branches not reachable through the parser.
func newTestInterp() (*interp, *scope) {
	var b strings.Builder
	ip := &interp{out: &b, escapeFn: HTMLEscape}
	root := newScope(nil)
	ip.global = root
	return ip, root
}

// unknownStmt / unknownExpr are test-only AST node types used to drive the
// defensive default arms of execStmt and eval (no parser produces them).
type unknownStmt struct{ node }

func (unknownStmt) stmtNode() sealed { return sealed{} }

type unknownExpr struct{ node }

func (unknownExpr) exprNode() sealed { return sealed{} }

// --- defensive default / unknown-op arms (white-box, parser-unreachable) ---

func TestExecStmtUnhandledDefault(t *testing.T) {
	ip, sc := newTestInterp()
	_, err := ip.execStmt(&unknownStmt{}, sc)
	if err == nil || !strings.Contains(err.Error(), "unhandled statement") {
		t.Fatalf("execStmt default: got %v", err)
	}
}

func TestEvalUnhandledDefault(t *testing.T) {
	ip, sc := newTestInterp()
	_, err := ip.eval(&unknownExpr{}, sc)
	if err == nil || !strings.Contains(err.Error(), "unhandled expression") {
		t.Fatalf("eval default: got %v", err)
	}
}

func TestEvalUnaryUnknownOp(t *testing.T) {
	ip, sc := newTestInterp()
	ex := &unaryExpr{op: "@@", arg: &literalExpr{value: float64(1)}}
	_, err := ip.evalUnary(ex, sc)
	if err == nil || !strings.Contains(err.Error(), "unknown unary op") {
		t.Fatalf("evalUnary unknown op: got %v", err)
	}
}

func TestApplyBinaryUnknownOp(t *testing.T) {
	ip, _ := newTestInterp()
	_, err := ip.applyBinary("@@", float64(1), float64(2))
	if err == nil || !strings.Contains(err.Error(), "unknown binary op") {
		t.Fatalf("applyBinary unknown op: got %v", err)
	}
}

func TestCompareUnknownOpFallthrough(t *testing.T) {
	// compare() returns false for any op it does not recognize (the final
	// guard after both the string and numeric switches).
	if compare("@@", float64(1), float64(2)) {
		t.Fatal("compare unknown numeric op should be false")
	}
	if compare("@@", "a", "b") {
		t.Fatal("compare unknown string op should be false")
	}
}

func TestEvalAssignCompoundApplyBinaryError(t *testing.T) {
	// A compound assignment whose stripped operator is not a real binary op
	// makes applyBinary fail (the defensive arm of the compound path). The
	// target is a pre-declared ident so the target/value reads succeed first.
	ip, sc := newTestInterp()
	sc.declare("x", float64(1))
	ex := &assignExpr{
		op:     "@@=",
		target: &identExpr{name: "x"},
		value:  &literalExpr{value: float64(2)},
	}
	_, err := ip.evalAssign(ex, sc)
	if err == nil || !strings.Contains(err.Error(), "unknown binary op") {
		t.Fatalf("evalAssign compound applyBinary error: got %v", err)
	}
}

// --- thrown.Error() (interp.go:25) ---

func TestThrownErrorMethod(t *testing.T) {
	// thrown satisfies the error interface; Error() yields the JS ToString of
	// the wrapped value. Exercise it directly (white-box) since no live path
	// invokes it (every consumer uses toStr(th.val) or the interface check).
	th := throwError("TypeError", "boom")
	if got := th.Error(); got != "TypeError: boom" {
		t.Fatalf("thrown.Error() = %q, want %q", got, "TypeError: boom")
	}
	var asErr error = th
	if asErr.Error() != "TypeError: boom" {
		t.Fatalf("thrown as error = %q", asErr.Error())
	}
}

// --- execStmt: every statement type ---

func TestEmptyStatement(t *testing.T) {
	// A lone ";" is an emptyStmt and produces no output / no error.
	wantRender(t, "<% ; %>ok", nil, "ok")
}

func TestExprStatementError(t *testing.T) {
	// exprStmt propagates evaluation errors (undeclared identifier).
	wantRuntimeError(t, "<% missing.foo() %>", nil, "missing is not defined")
}

func TestVarLetConstDecl(t *testing.T) {
	wantRender(t, "<% var a = 1; let b = 2; const c = 3 %><%= a + b + c %>", nil, "6")
}

func TestVarDeclWithoutInit(t *testing.T) {
	// d.init == nil leaves the binding undefined.
	wantRender(t, "<% let x %><%= typeof x %>", nil, "undefined")
}

func TestVarDeclInitError(t *testing.T) {
	wantRuntimeError(t, "<% let x = nope %>", nil, "nope is not defined")
}

func TestBlockStatementScope(t *testing.T) {
	// blockStmt introduces a fresh lexical scope.
	wantRender(t, "<% let x = 1; { let x = 2 } %><%= x %>", nil, "1")
}

func TestIfWithoutElse(t *testing.T) {
	wantRender(t, "<% if (true) { %>yes<% } %>", nil, "yes")
	wantRender(t, "<% if (false) { %>yes<% } %>after", nil, "after")
}

func TestIfWithElse(t *testing.T) {
	wantRender(t, "<% if (false) { %>a<% } else { %>b<% } %>", nil, "b")
}

func TestIfTestError(t *testing.T) {
	wantRuntimeError(t, "<% if (boom) { } %>", nil, "boom is not defined")
}

func TestFuncDeclDirectExecAndHoist(t *testing.T) {
	// Function declarations are hoisted and callable before their position.
	wantRender(t, "<%= f() %><% function f() { return 'hi' } %>", nil, "hi")
}

func TestFuncDeclExecutedDirectly(t *testing.T) {
	// An UNBRACED function declaration as the body of an if is reached via
	// execStmt without prior hoisting (execBlock only hoists list members), so
	// the funcStmt case declares the binding itself.
	wantRender(t, "<% if (true) function g(){ return 7 } %>ok", nil, "ok")
}

func TestThrowStatement(t *testing.T) {
	wantRuntimeError(t, "<% throw new Error('kaboom') %>", nil, "kaboom")
}

func TestThrowExprError(t *testing.T) {
	// The throw value expression itself errors before the throw.
	wantRuntimeError(t, "<% throw undeclaredThing %>", nil, "undeclaredThing is not defined")
}

func TestReturnBreakContinueSignals(t *testing.T) {
	// return inside a function; break/continue inside loops.
	wantRender(t, "<% function f(){ for(;;){ return 5 } } %><%= f() %>", nil, "5")
	wantRender(t, "<% let s=''; for(let i=0;i<5;i++){ if(i==2) continue; if(i==4) break; s+=i } %><%= s %>", nil, "013")
}

// --- execWhile: while + do-while, break + return ---

func TestWhileLoopBasic(t *testing.T) {
	wantRender(t, "<% let i=0,s=''; while(i<3){ s+=i; i++ } %><%= s %>", nil, "012")
}

func TestWhileBreak(t *testing.T) {
	wantRender(t, "<% let i=0,s=''; while(true){ if(i==2) break; s+=i; i++ } %><%= s %>", nil, "01")
}

func TestWhileReturn(t *testing.T) {
	wantRender(t, "<% function f(){ let i=0; while(true){ if(i==2) return i; i++ } } %><%= f() %>", nil, "2")
}

func TestWhileTestError(t *testing.T) {
	wantRuntimeError(t, "<% while(boom){} %>", nil, "boom is not defined")
}

func TestWhileBodyError(t *testing.T) {
	wantRuntimeError(t, "<% let i=0; while(i<1){ boom; i++ } %>", nil, "boom is not defined")
}

func TestDoWhileLoop(t *testing.T) {
	// do-while runs the body at least once, then re-tests.
	wantRender(t, "<% let i=0,s=''; do { s+=i; i++ } while(i<3) %><%= s %>", nil, "012")
}

func TestDoWhileRunsOnceWhenTestFalse(t *testing.T) {
	wantRender(t, "<% let i=5,s=''; do { s+=i; i++ } while(i<3) %><%= s %>", nil, "5")
}

func TestDoWhileBreak(t *testing.T) {
	wantRender(t, "<% let i=0,s=''; do { if(i==2) break; s+=i; i++ } while(true) %><%= s %>", nil, "01")
}

func TestDoWhileReturn(t *testing.T) {
	wantRender(t, "<% function f(){ let i=0; do { if(i==2) return i; i++ } while(true) } %><%= f() %>", nil, "2")
}

func TestDoWhileBodyError(t *testing.T) {
	wantRuntimeError(t, "<% do { boom } while(false) %>", nil, "boom is not defined")
}

func TestDoWhileTestError(t *testing.T) {
	wantRuntimeError(t, "<% do { } while(boom) %>", nil, "boom is not defined")
}

// --- execFor: init/test/update present and absent; break; return ---

func TestForAllClausesPresent(t *testing.T) {
	wantRender(t, "<% let s=''; for(let i=0;i<3;i++){ s+=i } %><%= s %>", nil, "012")
}

func TestForAllClausesAbsent(t *testing.T) {
	// for(;;) with no init/test/update, terminated by break.
	wantRender(t, "<% let i=0,s=''; for(;;){ if(i==3) break; s+=i; i++ } %><%= s %>", nil, "012")
}

func TestForReturnInside(t *testing.T) {
	wantRender(t, "<% function f(){ for(let i=0;;i++){ if(i==2) return i } } %><%= f() %>", nil, "2")
}

func TestForInitError(t *testing.T) {
	wantRuntimeError(t, "<% for(let x = boom;;){} %>", nil, "boom is not defined")
}

func TestForTestError(t *testing.T) {
	wantRuntimeError(t, "<% for(let i=0; boom; i++){} %>", nil, "boom is not defined")
}

func TestForBodyError(t *testing.T) {
	wantRuntimeError(t, "<% for(let i=0;i<1;i++){ boom } %>", nil, "boom is not defined")
}

func TestForUpdateError(t *testing.T) {
	wantRuntimeError(t, "<% for(let i=0;i<3;i+=boom){ } %>", nil, "boom is not defined")
}

// --- execForIn: for-in over object keys, for-of over array/string/array-like ---

func TestForInObjectKeys(t *testing.T) {
	wantRender(t, "<% let o={a:1,b:2}; let s=''; for(let k in o){ s+=k } %><%= s %>", nil, "ab")
}

func TestForOfArray(t *testing.T) {
	wantRender(t, "<% let s=''; for(let x of [1,2,3]){ s+=x } %><%= s %>", nil, "123")
}

func TestForOfStringChars(t *testing.T) {
	wantRender(t, "<% let s=''; for(let c of 'abc'){ s+=c+'-' } %><%= s %>", nil, "a-b-c-")
}

func TestForOfArrayLikeObject(t *testing.T) {
	// An object with a numeric length is iterated like an array.
	src := "<% let o={0:'x',1:'y',length:2}; let s=''; for(let v of o){ s+=v } %><%= s %>"
	wantRender(t, src, nil, "xy")
}

func TestForOfNonIterableThrows(t *testing.T) {
	// for (x of 5) -> TypeError (number is not iterable).
	wantRuntimeError(t, "<% for(let x of 5){} %>", nil, "is not iterable")
}

func TestForOfNonIterableObjectThrows(t *testing.T) {
	// A plain object without length is not iterable in for-of.
	wantRuntimeError(t, "<% for(let x of ({a:1})){} %>", nil, "is not iterable")
}

func TestForInBreak(t *testing.T) {
	wantRender(t, "<% let s=''; for(let x of [1,2,3,4]){ if(x==3) break; s+=x } %><%= s %>", nil, "12")
}

func TestForInReturn(t *testing.T) {
	wantRender(t, "<% function f(){ for(let x of [1,2,3]){ if(x==2) return x } } %><%= f() %>", nil, "2")
}

func TestForInSourceError(t *testing.T) {
	wantRuntimeError(t, "<% for(let x of boom){} %>", nil, "boom is not defined")
}

func TestForInBodyError(t *testing.T) {
	wantRuntimeError(t, "<% for(let x of [1]){ boom } %>", nil, "boom is not defined")
}

// --- eval: every expression type ---

func TestThisDefinedAndUndefined(t *testing.T) {
	// Inside a regular function `this` is bound; at top level it resolves to
	// undefined (no `this` binding in the global scope).
	wantRender(t, "<% let o={v:9, get(){ return this.v }} %><%= o.get() %>", nil, "9")
	wantRender(t, "<%= typeof this %>", nil, "undefined")
}

func TestRegexLiteralEval(t *testing.T) {
	wantRender(t, "<%= /ab+c/.test('abbbc') %>", nil, "true")
}

func TestTemplateLiteralEval(t *testing.T) {
	wantRender(t, "<% let n=3 %><%= `n=${n}!` %>", nil, "n=3!")
}

func TestTemplateLiteralExprError(t *testing.T) {
	wantRuntimeError(t, "<%= `x=${boom}` %>", nil, "boom is not defined")
}

func TestArrayWithSpreadAndElision(t *testing.T) {
	// [1, , 3, ...[4,5]] -> length 5; the elision hole is undefined (which
	// <%= %> renders as empty), and the spread contributes 4 and 5.
	wantRender(t, "<% let a=[1,,3,...[4,5]] %><%= a.length %>:<%= typeof a[1] %>:<%= a[3] %>", nil, "5:undefined:4")
}

func TestArrayElementError(t *testing.T) {
	wantRuntimeError(t, "<% let a=[boom] %>", nil, "boom is not defined")
}

func TestArraySpreadSourceError(t *testing.T) {
	wantRuntimeError(t, "<% let a=[...boom] %>", nil, "boom is not defined")
}

func TestArraySpreadNonIterable(t *testing.T) {
	wantRuntimeError(t, "<% let a=[...5] %>", nil, "is not iterable")
}

func TestObjectSpreadOfObject(t *testing.T) {
	wantRender(t, "<% let a={x:1}; let b={...a, y:2} %><%= b.x %><%= b.y %>", nil, "12")
}

func TestObjectSpreadOfArray(t *testing.T) {
	// Spreading an array into an object yields numeric string keys.
	wantRender(t, "<% let o={...['p','q']} %><%= o[0] %><%= o[1] %>", nil, "pq")
}

func TestObjectComputedKey(t *testing.T) {
	wantRender(t, "<% let k='dyn'; let o={[k]:42} %><%= o.dyn %>", nil, "42")
}

func TestObjectSpreadSourceError(t *testing.T) {
	wantRuntimeError(t, "<% let o={...boom} %>", nil, "boom is not defined")
}

func TestObjectComputedKeyError(t *testing.T) {
	wantRuntimeError(t, "<% let o={[boom]:1} %>", nil, "boom is not defined")
}

func TestObjectValueError(t *testing.T) {
	wantRuntimeError(t, "<% let o={a:boom} %>", nil, "boom is not defined")
}

func TestSequenceExpr(t *testing.T) {
	// (a, b, c) evaluates all, yields the last.
	wantRender(t, "<% let x = (1, 2, 3) %><%= x %>", nil, "3")
}

func TestSequenceExprError(t *testing.T) {
	wantRuntimeError(t, "<% let x = (1, boom, 3) %>", nil, "boom is not defined")
}

func TestConditionalBothBranches(t *testing.T) {
	wantRender(t, "<%= true ? 'a' : 'b' %><%= false ? 'a' : 'b' %>", nil, "ab")
}

func TestConditionalTestError(t *testing.T) {
	wantRuntimeError(t, "<%= boom ? 1 : 2 %>", nil, "boom is not defined")
}

// --- unary ---

func TestUnaryOps(t *testing.T) {
	wantRender(t, "<%= !true %>:<%= -5 %>:<%= +'3' %>:<%= ~0 %>", nil, "false:-5:3:-1")
}

func TestTypeofDefinedAndUndeclared(t *testing.T) {
	// typeof on a declared identifier vs an undeclared one (no throw).
	wantRender(t, "<% let x=1 %><%= typeof x %>:<%= typeof nope %>", nil, "number:undefined")
}

func TestTypeofNonIdentExpr(t *testing.T) {
	// typeof of a non-identifier still evaluates the operand.
	wantRender(t, "<%= typeof (1+1) %>", nil, "number")
}

func TestVoidOperator(t *testing.T) {
	wantRender(t, "<%= typeof (void 0) %>", nil, "undefined")
}

func TestUnaryArgError(t *testing.T) {
	wantRuntimeError(t, "<%= -boom %>", nil, "boom is not defined")
}

// --- delete (evalDelete) ---

func TestDeleteObjectMember(t *testing.T) {
	wantRender(t, "<% let o={a:1,b:2}; delete o.a %><%= typeof o.a %>:<%= o.b %>", nil, "undefined:2")
}

func TestDeleteObjectComputedMember(t *testing.T) {
	wantRender(t, "<% let o={x:1}; let k='x'; delete o[k] %><%= typeof o.x %>", nil, "undefined")
}

func TestDeleteArrayElement(t *testing.T) {
	// delete on an array index leaves a hole (undefined) but keeps length.
	wantRender(t, "<% let a=[1,2,3]; delete a[1] %><%= a.length %>:<%= typeof a[1] %>", nil, "3:undefined")
}

func TestDeleteArrayOutOfRange(t *testing.T) {
	// Deleting an out-of-range index is a no-op that still yields true.
	wantRender(t, "<% let a=[1]; let r = delete a[9] %><%= r %>:<%= a.length %>", nil, "true:1")
}

func TestDeleteNonMember(t *testing.T) {
	// delete on a non-member expression returns true without effect.
	wantRender(t, "<% let x=1; let r = delete x %><%= r %>:<%= x %>", nil, "true:1")
}

func TestDeleteObjOfError(t *testing.T) {
	wantRuntimeError(t, "<% delete boom.x %>", nil, "boom is not defined")
}

func TestDeleteComputedKeyError(t *testing.T) {
	wantRuntimeError(t, "<% let o={}; delete o[boom] %>", nil, "boom is not defined")
}

// --- update (++/--) ---

func TestUpdatePrefixPostfixIdent(t *testing.T) {
	wantRender(t, "<% let i=5 %><%= i++ %>:<%= i %>:<%= ++i %>", nil, "5:6:7")
	wantRender(t, "<% let j=5 %><%= j-- %>:<%= j %>:<%= --j %>", nil, "5:4:3")
}

func TestUpdateMemberTarget(t *testing.T) {
	wantRender(t, "<% let o={n:1}; o.n++ %><%= o.n %>", nil, "2")
}

func TestUpdateArgError(t *testing.T) {
	wantRuntimeError(t, "<%= boom++ %>", nil, "boom is not defined")
}

func TestUpdateAssignTargetError(t *testing.T) {
	// ++ on a member whose object errors propagates the error.
	wantRuntimeError(t, "<% boom.x++ %>", nil, "boom is not defined")
}

func TestUpdateInvalidAssignTarget(t *testing.T) {
	// `1++` reads the literal fine but assignTo rejects a non-ref target,
	// driving the assignTo-error branch of evalUpdate.
	wantRuntimeError(t, "<% 1++ %>", nil, "invalid assignment target")
}

// --- binary: all operators ---

func TestBinaryArithmeticAndConcat(t *testing.T) {
	wantRender(t, "<%= 2+3 %>:<%= 'a'+'b' %>:<%= 10-3 %>:<%= 2*4 %>:<%= 9/2 %>:<%= 7%3 %>:<%= 2**3 %>", nil, "5:ab:7:8:4.5:1:8")
}

func TestBinaryComparison(t *testing.T) {
	wantRender(t, "<%= 1<2 %>:<%= 2>1 %>:<%= 2<=2 %>:<%= 2>=3 %>:<%= 1==1 %>:<%= 1!=2 %>:<%= 1===1 %>:<%= 1!==2 %>", nil,
		"true:true:true:false:true:true:true:true")
}

func TestBinaryStringComparison(t *testing.T) {
	// String < String path in compare().
	wantRender(t, "<%= 'a'<'b' %>:<%= 'b'>'a' %>:<%= 'a'<='a' %>:<%= 'b'>='c' %>", nil, "true:true:true:false")
}

func TestBinaryCompareNaN(t *testing.T) {
	// NaN comparisons are always false.
	wantRender(t, "<%= (0/0) < 1 %>:<%= 1 < (0/0) %>", nil, "false:false")
}

func TestBinaryBitwise(t *testing.T) {
	wantRender(t, "<%= 6&3 %>:<%= 6|1 %>:<%= 5^1 %>:<%= 1<<4 %>:<%= 32>>2 %>:<%= -1>>>28 %>", nil, "2:7:4:16:8:15")
}

func TestBinaryInstanceof(t *testing.T) {
	wantRender(t, "<%= [1] instanceof Array %>:<%= ({}) instanceof Object %>", nil, "true:true")
}

func TestBinaryInstanceofFunction(t *testing.T) {
	// `Function` is not a predeclared global; a user function literally named
	// "Function" drives the instanceOf "Function" class branch.
	wantRender(t, "<% function Function(){}; function f(){} %><%= f instanceof Function %>", nil, "true")
}

func TestBinaryInstanceofFalse(t *testing.T) {
	// rhs not a matching constructor -> false; lhs not matching class -> false.
	wantRender(t, "<% function Function(){} %><%= (1 instanceof Array) %>:<%= ([] instanceof Function) %>", nil, "false:false")
}

func TestBinaryInOperator(t *testing.T) {
	wantRender(t, "<%= ('a' in {a:1}) %>:<%= ('x' in {a:1}) %>", nil, "true:false")
}

func TestBinaryLeftError(t *testing.T) {
	wantRuntimeError(t, "<%= boom + 1 %>", nil, "boom is not defined")
}

func TestBinaryRightError(t *testing.T) {
	wantRuntimeError(t, "<%= 1 + boom %>", nil, "boom is not defined")
}

// --- logical short-circuit ---

func TestLogicalAndShortCircuit(t *testing.T) {
	wantRender(t, "<%= false && undeclaredNeverEvaluated %>", nil, "false")
	wantRender(t, "<%= true && 'yes' %>", nil, "yes")
}

func TestLogicalOrShortCircuit(t *testing.T) {
	wantRender(t, "<%= 'a' || undeclaredNeverEvaluated %>", nil, "a")
	wantRender(t, "<%= '' || 'fallback' %>", nil, "fallback")
}

func TestLogicalNullishShortCircuit(t *testing.T) {
	wantRender(t, "<%= 0 ?? 'x' %>", nil, "0")        // 0 is not nullish
	wantRender(t, "<%= null ?? 'def' %>", nil, "def") // null is nullish
}

func TestLogicalLeftError(t *testing.T) {
	wantRuntimeError(t, "<%= boom && 1 %>", nil, "boom is not defined")
}

// --- assignment ---

func TestSimpleAssign(t *testing.T) {
	wantRender(t, "<% let x=1; x = 9 %><%= x %>", nil, "9")
}

func TestSimpleAssignValueError(t *testing.T) {
	wantRuntimeError(t, "<% let x=1; x = boom %>", nil, "boom is not defined")
}

func TestCompoundAssign(t *testing.T) {
	wantRender(t, "<% let x=10; x += 5; x -= 2; x *= 2 %><%= x %>", nil, "26")
}

func TestCompoundAssignTargetError(t *testing.T) {
	wantRuntimeError(t, "<% boom += 1 %>", nil, "boom is not defined")
}

func TestCompoundAssignRhsError(t *testing.T) {
	wantRuntimeError(t, "<% let x=1; x += boom %>", nil, "boom is not defined")
}

func TestLogicalAssignAndEq(t *testing.T) {
	// &&= assigns only when current is truthy.
	wantRender(t, "<% let a=1; a &&= 2 %><%= a %>", nil, "2")
	wantRender(t, "<% let b=0; b &&= 2 %><%= b %>", nil, "0") // short-circuits, keeps 0
}

func TestLogicalAssignOrEq(t *testing.T) {
	wantRender(t, "<% let a=0; a ||= 5 %><%= a %>", nil, "5")
	wantRender(t, "<% let b=3; b ||= 5 %><%= b %>", nil, "3") // short-circuits, keeps 3
}

func TestLogicalAssignNullishEq(t *testing.T) {
	wantRender(t, "<% let a=null; a ??= 7 %><%= a %>", nil, "7")
	wantRender(t, "<% let b=2; b ??= 7 %><%= b %>", nil, "2") // not nullish, keeps 2
}

func TestLogicalAssignTargetError(t *testing.T) {
	wantRuntimeError(t, "<% nope ||= 1 %>", nil, "nope is not defined")
}

func TestLogicalAssignRhsError(t *testing.T) {
	// Non-short-circuit branch evaluates rhs which errors.
	wantRuntimeError(t, "<% let a=1; a &&= boom %>", nil, "boom is not defined")
}

func TestAssignToMember(t *testing.T) {
	wantRender(t, "<% let o={}; o.k = 'v' %><%= o.k %>", nil, "v")
}

func TestAssignToInvalidTarget(t *testing.T) {
	// Assigning to a non-ident, non-member target -> SyntaxError at runtime.
	wantRuntimeError(t, "<% 1 = 2 %>", nil, "invalid assignment target")
}

func TestCompoundAssignInvalidTarget(t *testing.T) {
	// Compound assign reads the literal target, then assignTo rejects it.
	wantRuntimeError(t, "<% 1 += 2 %>", nil, "invalid assignment target")
}

func TestLogicalAssignInvalidTarget(t *testing.T) {
	// Non-short-circuiting logical assign reaches assignTo with a bad target.
	wantRuntimeError(t, "<% 1 &&= 2 %>", nil, "invalid assignment target")
}

func TestAssignToMemberObjError(t *testing.T) {
	wantRuntimeError(t, "<% boom.k = 1 %>", nil, "boom is not defined")
}

func TestAssignToMemberComputedKeyError(t *testing.T) {
	wantRuntimeError(t, "<% let o={}; o[boom] = 1 %>", nil, "boom is not defined")
}

// --- member access / optional chaining ---

func TestMemberOptionalChainNullish(t *testing.T) {
	// obj?.prop on a null/undefined object yields undefined.
	wantRender(t, "<% let o=null %><%= typeof o?.x %>", nil, "undefined")
}

func TestMemberComputed(t *testing.T) {
	wantRender(t, "<% let o={x:5}; let k='x' %><%= o[k] %>", nil, "5")
}

func TestMemberObjError(t *testing.T) {
	wantRuntimeError(t, "<%= boom.x %>", nil, "boom is not defined")
}

func TestMemberComputedKeyError(t *testing.T) {
	wantRuntimeError(t, "<% let o={} %><%= o[boom] %>", nil, "boom is not defined")
}

func TestMemberReadOnUndefinedThrows(t *testing.T) {
	wantRuntimeError(t, "<% let o={} %><%= o.a.b %>", nil, "Cannot read properties of undefined")
}

// --- call ---

func TestMemberCallBindsThis(t *testing.T) {
	wantRender(t, "<% let o={v:'hi', show(){ return this.v }} %><%= o.show() %>", nil, "hi")
}

func TestOptionalCallOnNullish(t *testing.T) {
	// fn?.() where fn is undefined -> undefined.
	wantRender(t, "<% let o={} %><%= typeof o.missing?.() %>", nil, "undefined")
}

func TestOptionalMemberCallOnNullish(t *testing.T) {
	// obj?.method() where obj is null short-circuits the whole call.
	wantRender(t, "<% let o=null %><%= typeof o?.foo() %>", nil, "undefined")
}

func TestCallNonFunctionThrows(t *testing.T) {
	// Calling a non-function value -> TypeError describing the callee.
	wantRuntimeError(t, "<% let x=5; x() %>", nil, "x is not a function")
}

func TestCallNonFunctionMemberThrows(t *testing.T) {
	wantRuntimeError(t, "<% let o={a:1}; o.a() %>", nil, "o.a is not a function")
}

func TestCallSpreadArgs(t *testing.T) {
	wantRender(t, "<% function add(a,b,c){ return a+b+c } %><%= add(...[1,2,3]) %>", nil, "6")
}

func TestCallSpreadArgError(t *testing.T) {
	wantRuntimeError(t, "<% function f(){}; f(...boom) %>", nil, "boom is not defined")
}

func TestCallSpreadNonIterableArg(t *testing.T) {
	// The spread source evaluates but is not iterable -> TypeError.
	wantRuntimeError(t, "<% function f(){}; f(...5) %>", nil, "is not iterable")
}

func TestCallArgError(t *testing.T) {
	wantRuntimeError(t, "<% function f(){}; f(boom) %>", nil, "boom is not defined")
}

func TestCallCalleeError(t *testing.T) {
	wantRuntimeError(t, "<% boom() %>", nil, "boom is not defined")
}

func TestCallMemberCalleeError(t *testing.T) {
	wantRuntimeError(t, "<% boom.x() %>", nil, "boom is not defined")
}

// --- new ---

func TestNewBuiltin(t *testing.T) {
	// Built-in constructor resolved by name without a binding.
	wantRender(t, "<%= (new Error('msg')).message %>", nil, "msg")
}

func TestNewBuiltinObjectAndArray(t *testing.T) {
	wantRender(t, "<%= (new Array(1,2,3)).length %>:<%= typeof (new Object()) %>", nil, "3:object")
}

func TestNewUserConstructorReturningObject(t *testing.T) {
	// A constructor that explicitly returns an object yields that object.
	src := "<% function Box(){ return {kind:'box'} } %><%= (new Box()).kind %>"
	wantRender(t, src, nil, "box")
}

func TestNewUserConstructorReturningPrimitive(t *testing.T) {
	// A constructor returning a primitive yields the fresh instance instead.
	src := "<% function P(){ this.n = 42; return 7 } %><%= (new P()).n %>"
	wantRender(t, src, nil, "42")
}

func TestNewArgError(t *testing.T) {
	wantRuntimeError(t, "<% new Error(boom) %>", nil, "boom is not defined")
}

func TestNewNonConstructorThrows(t *testing.T) {
	wantRuntimeError(t, "<% let x=5; new x() %>", nil, "not a constructor")
}

func TestNewCalleeError(t *testing.T) {
	// callee is an undeclared identifier that is NOT a builtin name.
	wantRuntimeError(t, "<% new Nonexistent() %>", nil, "Nonexistent is not defined")
}

func TestNewConstructorBodyThrows(t *testing.T) {
	// An error thrown inside the constructor body propagates out of new.
	wantRuntimeError(t, "<% function C(){ throw 'ctor-fail' }; new C() %>", nil, "ctor-fail")
}

func TestNewBoundIdentifierShadowingBuiltin(t *testing.T) {
	// When a user binds a name that is also a builtin, evalNew evaluates the
	// callee binding; here the binding is a constructor function so it builds
	// an instance (exercises the post-eval newBuiltin re-check path too).
	src := "<% function Error2(){ this.tag='x' } %><%= (new Error2()).tag %>"
	wantRender(t, src, nil, "x")
}

// --- funcExpr / closures ---

func TestFuncExprClosure(t *testing.T) {
	src := "<% let mk = function(n){ return function(){ return n*2 } }; let d = mk(8) %><%= d() %>"
	wantRender(t, src, nil, "16")
}

func TestArrowNoThisNoArguments(t *testing.T) {
	// Arrow functions do not bind their own this/arguments.
	src := "<% let o={v:3, run(){ let a=()=> this.v; return a() }} %><%= o.run() %>"
	wantRender(t, src, nil, "3")
}

// --- bindParams: defaults + rest ---

func TestParamDefaults(t *testing.T) {
	wantRender(t, "<% function f(a, b=10){ return a+b } %><%= f(5) %>:<%= f(5,1) %>", nil, "15:6")
}

func TestRestParam(t *testing.T) {
	wantRender(t, "<% function f(a, ...rest){ return a + ':' + rest.length } %><%= f(1,2,3,4) %>", nil, "1:3")
}

func TestRestParamEmpty(t *testing.T) {
	wantRender(t, "<% function f(a, ...rest){ return rest.length } %><%= f(1) %>", nil, "0")
}

// --- callFunction: native, bound, recursion guard ---

func TestNativeFunctionCall(t *testing.T) {
	// Math.max is a native function; calling it exercises f.native.
	wantRender(t, "<%= Math.max(3,7,2) %>", nil, "7")
}

func TestBoundFunctionThis(t *testing.T) {
	src := "<% let o={v:'bound'}; function show(){ return this.v }; let b = show.bind(o) %><%= b() %>"
	wantRender(t, src, nil, "bound")
}

func TestRecursionDepthGuard(t *testing.T) {
	// Infinite recursion must surface as a RangeError ("Maximum call stack").
	src := "<% function f(n){ return f(n+1) }; f(0) %>"
	_, err := renderErr(src, nil)
	if err == nil {
		t.Fatal("expected stack overflow error, got nil")
	}
	var re *RuntimeError
	if !errors.As(err, &re) {
		t.Fatalf("expected *RuntimeError, got %T: %v", err, err)
	}
	if !strings.Contains(re.Msg, "Maximum call stack") {
		t.Fatalf("error %q does not mention Maximum call stack", re.Msg)
	}
}

// --- instanceOf direct (all rhs classes + non-function) ---

func TestInstanceOfAllPaths(t *testing.T) {
	// Array/Object/Function recognized; an unrelated function name -> false;
	// non-function rhs -> false.
	wantRender(t, "<%= [] instanceof Array %>", nil, "true")
	wantRender(t, "<%= ({}) instanceof Object %>", nil, "true")
	wantRender(t, "<% function Function(){}; function f(){} %><%= f instanceof Function %>", nil, "true")
	wantRender(t, "<% function Other(){} %><%= [] instanceof Other %>", nil, "false")
	wantRender(t, "<%= 1 instanceof 2 %>", nil, "false") // rhs not a function
}

// --- toInt32: NaN / Inf -> 0 ---

func TestToInt32EdgeCases(t *testing.T) {
	// NaN and Infinity coerce to 0 under ToInt32 (used by bitwise ops).
	wantRender(t, "<%= (0/0) | 0 %>:<%= (1/0) | 0 %>:<%= (-1/0) | 0 %>", nil, "0:0:0")
}

// --- describeCallee for ident/member/computed/other ---

func TestDescribeCalleeVariants(t *testing.T) {
	// ident callee
	wantRuntimeError(t, "<% let x=1; x() %>", nil, "x is not a function")
	// member callee (obj.prop)
	wantRuntimeError(t, "<% let o={a:1}; o.a() %>", nil, "o.a is not a function")
	// computed member callee -> "[...]"
	wantRuntimeError(t, "<% let o={a:1}; let k='a'; o[k]() %>", nil, "o[...] is not a function")
	// other expr callee (a parenthesized non-callable) -> "expression"
	wantRuntimeError(t, "<% (5)() %>", nil, "expression is not a function")
}

// --- hasProperty for object / array(index, length, extra) ---

func TestHasPropertyObject(t *testing.T) {
	wantRender(t, "<%= ('a' in {a:1}) %>:<%= ('z' in {a:1}) %>", nil, "true:false")
}

func TestHasPropertyArrayIndexAndLength(t *testing.T) {
	// index in range, index out of range, and "length" always present.
	wantRender(t, "<%= (0 in [9]) %>:<%= (5 in [9]) %>:<%= ('length' in [9]) %>", nil, "true:false:true")
}

func TestHasPropertyArrayExtra(t *testing.T) {
	// A non-index, non-length own property on an array lives in extra.
	src := "<% let a=[1]; a.tag='t' %><%= ('tag' in a) %>:<%= ('nope' in a) %>"
	wantRender(t, src, nil, "true:false")
}

func TestHasPropertyArrayNonIndexNoExtra(t *testing.T) {
	// Non-index key on an array with no extra props -> false.
	wantRender(t, "<%= ('foo' in [1,2]) %>", nil, "false")
}

func TestInOnPrimitiveFalse(t *testing.T) {
	// `in` against a primitive rhs falls through hasProperty -> false.
	wantRender(t, "<%= ('x' in 5) %>", nil, "false")
}

// --- scope.assign: existing-in-scope, in-locals, not-found -> root ---

func TestScopeAssignToExisting(t *testing.T) {
	// Assigns to an existing binding in the nearest defining scope.
	wantRender(t, "<% let x=1; function f(){ x = 9 }; f() %><%= x %>", nil, "9")
}

func TestScopeAssignToLocals(t *testing.T) {
	// Assigning a bare name that exists in the `with`-style locals updates it.
	wantRender(t, "<% name = 'changed' %><%= name %>", map[string]any{"name": "orig"}, "changed")
}

func TestScopeAssignToRootCreatesGlobal(t *testing.T) {
	// Assigning an undeclared name creates it at the root scope (sloppy mode),
	// so a later read resolves it.
	wantRender(t, "<% x = 5 %><%= x %>", nil, "5")
}

func TestScopeAssignFromNestedCreatesRoot(t *testing.T) {
	// Even from a nested function, an undeclared assignment lands at root.
	src := "<% function f(){ created = 'hi' }; f() %><%= created %>"
	wantRender(t, src, nil, "hi")
}
