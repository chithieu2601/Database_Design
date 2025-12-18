package godb

type Filter struct {
	op    BoolOp
	left  Expr
	right Expr
	child Operator
}

// Construct a filter operator on ints.
func NewFilter(constExpr Expr, op BoolOp, field Expr, child Operator) (*Filter, error) {
	return &Filter{op, field, constExpr, child}, nil
}

// Return a TupleDescriptor for this filter op.
func (f *Filter) Descriptor() *TupleDesc {
	// TODO: some code goes here
	return f.child.Descriptor()
}

// Filter operator implementation. This function should iterate over the results
// of the child iterator and return a tuple if it satisfies the predicate.
//
// HINT: you can use [types.evalPred] to compare two values.
func (f *Filter) Iterator(tid TransactionID) (func() (*Tuple, error), error) {
	// TODO: some code goes here
	childIter, err := f.child.Iterator(tid)
	if err != nil {
		return nil, err
	}

	return func() (*Tuple, error) {
		for {
			tup, err := childIter()
			if err != nil {
				return nil, err
			}
			if tup == nil {
				return nil, nil
			}

			leftVal, err := f.left.EvalExpr(tup)
			if err != nil {
				return nil, err
			}
			rightVal, err := f.right.EvalExpr(tup)
			if err != nil {
				return nil, err
			}

			if evalPred(leftVal, rightVal, f.op) {
				return tup, nil
			}
		}
	}, nil
}

func evalPred(leftValue, rightValue DBValue, op BoolOp) bool {
	switch op {
	case OpEq:
		return leftValue == rightValue
	case OpGt:
		leftInt, leftOk := leftValue.(IntField)
		rightInt, rightOk := rightValue.(IntField)
		if leftOk && rightOk {
			return leftInt.Value > rightInt.Value
		}
	case OpLt:
		leftInt, leftOk := leftValue.(IntField)
		rightInt, rightOk := rightValue.(IntField)
		if leftOk && rightOk {
			return leftInt.Value < rightInt.Value
		}
	}
	return false
}
