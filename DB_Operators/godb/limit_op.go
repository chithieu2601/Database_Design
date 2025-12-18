package godb

type LimitOp struct {
	// Required fields for parser
	child     Operator
	limitTups Expr
	// Add additional fields here, if needed
	count int
}

// Construct a new limit operator. lim is how many tuples to return and child is
// the child operator.
func NewLimitOp(lim Expr, child Operator) *LimitOp {
	return &LimitOp{child: child, limitTups: lim, count: 0}
}

// Return a TupleDescriptor for this limit.
func (l *LimitOp) Descriptor() *TupleDesc {
	return l.child.Descriptor()
}

// Limit operator implementation. This function should iterate over the results
// of the child iterator, and limit the result set to the first [lim] tuples it
// sees (where lim is specified in the constructor).
func (l *LimitOp) Iterator(tid TransactionID) (func() (*Tuple, error), error) {
	childIter, err := l.child.Iterator(tid)
	if err != nil {
		return nil, err
	}

	limitValue, err := l.limitTups.EvalExpr(nil) 
	if err != nil {
		return nil, err
	}

	limit := int((limitValue.(IntField)).Value)

	return func() (*Tuple, error) {
		if l.count >= limit {
			return nil, nil 
		}

		tuple, err := childIter()
		if err != nil {
			return nil, err
		}
		if tuple == nil {
			return nil, nil
		}

		l.count++ 
		return tuple, nil
	}, nil
}
