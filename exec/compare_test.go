package exec_test

import (
	"errors"
	"testing"

	"github.com/nikolalohinski/gonja/v2"
	"github.com/nikolalohinski/gonja/v2/config"
	"github.com/nikolalohinski/gonja/v2/exec"
	"github.com/nikolalohinski/gonja/v2/nodes"
	"github.com/nikolalohinski/gonja/v2/tokens"
)

// countingExpr records how many times it is evaluated.
type countingExpr struct {
	value any
	err   error
	calls *int
	label string
}

func (c countingExpr) Position() *tokens.Token { return &tokens.Token{Val: c.label, Line: 1, Col: 1} }
func (c countingExpr) String() string          { return c.label }
func (c countingExpr) Evaluate(*exec.Evaluator) *exec.Value {
	if c.calls != nil {
		*c.calls++
	}
	if c.err != nil {
		return exec.AsValue(c.err)
	}
	return exec.AsValue(c.value)
}

func compareToken(kind tokens.Type, symbol string) *tokens.Token {
	return &tokens.Token{Type: kind, Val: symbol, Line: 1, Col: 1}
}

func compareOp(kind tokens.Type, symbol string) *nodes.BinOperator {
	return &nodes.BinOperator{Token: compareToken(kind, symbol)}
}

func compareInt(n int) *nodes.Integer {
	return &nodes.Integer{Location: compareToken(tokens.Integer, "n"), Val: n}
}

func TestCompareExpressionEvaluatesPairsOnceAndShortCircuits(t *testing.T) {
	evaluator := &exec.Evaluator{Config: gonja.DefaultConfig}

	var middle, tail int
	chain := &nodes.CompareExpression{
		Left: compareInt(0),
		Ops: []*nodes.BinOperator{
			compareOp(tokens.LowerThan, "<"),
			compareOp(tokens.LowerThan, "<"),
		},
		Operands: []nodes.Expression{
			countingExpr{value: 1, calls: &middle, label: "middle"},
			countingExpr{value: 2, calls: &tail, label: "tail"},
		},
	}
	// 0 < middle() < 2. Calling middle twice would compare 2 < 2 and yield false.
	got := evaluator.Eval(chain)
	if got.IsError() || !got.IsBool() || !got.Bool() {
		t.Fatalf("0 < middle < 2 = %v err=%v", got, got.Error())
	}
	if middle != 1 || tail != 1 {
		t.Fatalf("operand calls middle=%d tail=%d, want 1 and 1", middle, tail)
	}

	middle, tail = 0, 0
	falseChain := &nodes.CompareExpression{
		Left: compareInt(0),
		Ops: []*nodes.BinOperator{
			compareOp(tokens.GreaterThan, ">"),
			compareOp(tokens.LowerThan, "<"),
		},
		Operands: []nodes.Expression{
			countingExpr{value: 1, calls: &middle, label: "middle"},
			countingExpr{value: 2, calls: &tail, label: "tail"},
		},
	}
	got = evaluator.Eval(falseChain)
	if got.IsError() || !got.IsBool() || got.Bool() {
		t.Fatalf("0 > middle < tail = %v err=%v", got, got.Error())
	}
	if middle != 1 || tail != 0 {
		t.Fatalf("short-circuit calls middle=%d tail=%d, want 1 and 0", middle, tail)
	}
}

func TestCompareExpressionPropagatesErrors(t *testing.T) {
	evaluator := &exec.Evaluator{Config: gonja.DefaultConfig}
	boom := errors.New("boom")

	var middle, tail int
	first := &nodes.CompareExpression{
		Left: countingExpr{err: boom, calls: &middle, label: "boom"},
		Ops: []*nodes.BinOperator{
			compareOp(tokens.LowerThan, "<"),
			compareOp(tokens.LowerThan, "<"),
		},
		Operands: []nodes.Expression{
			countingExpr{value: 1, calls: &tail, label: "next"},
			compareInt(2),
		},
	}
	got := evaluator.Eval(first)
	if !got.IsError() || got.Error() == "" || !errors.Is(got, boom) {
		t.Fatalf("first operand error = %q", got.Error())
	}
	if middle != 1 || tail != 0 {
		t.Fatalf("first operand error calls middle=%d tail=%d", middle, tail)
	}

	middle, tail = 0, 0
	mid := &nodes.CompareExpression{
		Left: compareInt(1),
		Ops: []*nodes.BinOperator{
			compareOp(tokens.LowerThan, "<"),
			compareOp(tokens.LowerThan, "<"),
		},
		Operands: []nodes.Expression{
			countingExpr{err: boom, calls: &middle, label: "boom"},
			countingExpr{value: 1, calls: &tail, label: "tail"},
		},
	}
	got = evaluator.Eval(mid)
	if !got.IsError() || !errors.Is(got, boom) {
		t.Fatalf("middle operand error = %q", got.Error())
	}
	if middle != 1 || tail != 0 {
		t.Fatalf("middle operand error calls middle=%d tail=%d", middle, tail)
	}

	strictConfig := config.New()
	strictConfig.StrictUndefined = true
	strict := &exec.Evaluator{Config: strictConfig}
	var after int
	undefinedChain := &nodes.CompareExpression{
		Left: &nodes.Undefined{Location: compareToken(tokens.Name, "missing")},
		Ops: []*nodes.BinOperator{
			compareOp(tokens.LowerThan, "<"),
			compareOp(tokens.LowerThan, "<"),
		},
		Operands: []nodes.Expression{
			compareInt(1),
			countingExpr{value: 2, calls: &after, label: "after"},
		},
	}
	got = strict.Eval(undefinedChain)
	if !got.IsError() || got.Error() != "value is undefined" {
		t.Fatalf("strict undefined chain = %q", got.Error())
	}
	if after != 0 {
		t.Fatalf("strict undefined evaluated the operand after the failing pair %d times", after)
	}

	lenient := &exec.Evaluator{Config: config.New()}
	got = lenient.Eval(undefinedChain)
	if !got.IsError() || got.Error() == "" {
		t.Fatalf("lenient undefined chain = %q", got.Error())
	}
	if after != 0 {
		t.Fatalf("lenient undefined evaluated the operand after the failing pair %d times", after)
	}

	invalid := &nodes.CompareExpression{Left: compareInt(1)}
	if got := evaluator.Eval(invalid); !got.IsError() {
		t.Fatalf("invalid chain returned %v", got)
	}
}
