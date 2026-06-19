package goejs

import "testing"

// TestMarkerMethods invokes the two interface-sealing marker methods and the
// position accessors. The markers are promoted from exprMarker/stmtMarker into
// every AST node type and carry no behavior, but calling each keeps coverage
// complete.
func TestMarkerMethods(t *testing.T) {
	_ = exprMarker{}.exprNode()
	_ = stmtMarker{}.stmtNode()

	n := node{line: 3, col: 7}
	if n.posLine() != 3 || n.posCol() != 7 {
		t.Fatalf("pos: got %d:%d", n.posLine(), n.posCol())
	}

	// Promotion makes concrete nodes satisfy the right interface.
	var e expr = &literalExpr{}
	var s stmt = &emptyStmt{}
	_ = e.exprNode()
	_ = s.stmtNode()
}
