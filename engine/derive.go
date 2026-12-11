package engine

import (
	"fmt"
	"strings"
)

// findDeriv returns the path to the first (outermost, leftmost) unevaluated derivative.
func findDeriv(e *Expr) []int {
	if e.K == Deriv {
		return []int{}
	}
	for i, a := range e.Args {
		if p := findDeriv(a); p != nil {
			return append([]int{i}, p...)
		}
	}
	return nil
}

func replaceAt(e *Expr, path []int, r *Expr) *Expr {
	if len(path) == 0 {
		return r
	}
	args := append([]*Expr{}, e.Args...)
	args[path[0]] = replaceAt(args[path[0]], path[1:], r)
	return withArgs(e, args)
}

func getAt(e *Expr, path []int) *Expr {
	for _, i := range path {
		e = e.Args[i]
	}
	return e
}

func minusOne(n *Expr) *Expr {
	if n.K == Num {
		return NumR(rsub(n.V, ri(1)))
	}
	if c, err := Canon(AddE(n, NumI(-1)), CanonOpts{}); err == nil {
		return c
	}
	return AddE(n, NumI(-1))
}

// applyRule rewrites one derivative d/dv(u) by one rule.
func applyRule(u *Expr, v string) (*Expr, string, error) {
	D := func(a *Expr) *Expr { return DerivE(v, a) }
	x := VarE(v)
	if !u.Has(v) {
		return NumI(0), fmt.Sprintf("constant rule: %s does not depend on %s, so its derivative is 0", Plain(u), v), nil
	}
	switch u.K {
	case Var:
		return NumI(1), fmt.Sprintf("the derivative of %s is 1", v), nil
	case Add:
		terms := make([]*Expr, len(u.Args))
		for i, t := range u.Args {
			if t.K == Neg {
				terms[i] = NegE(D(t.Args[0]))
			} else {
				terms[i] = D(t)
			}
		}
		return AddE(terms...), "sum rule: differentiate term by term", nil
	case Neg:
		return NegE(D(u.Args[0])), "constant multiple rule: the minus sign stays in front", nil
	case Mul:
		var consts, rest []*Expr
		for _, f := range u.Args {
			if f.Has(v) {
				rest = append(rest, f)
			} else {
				consts = append(consts, f)
			}
		}
		if len(consts) > 0 {
			return MulE(append(consts, D(MulE(rest...)))...),
				fmt.Sprintf("constant multiple rule: keep %s and differentiate the rest", Plain(MulE(consts...))), nil
		}
		f, g := rest[0], MulE(rest[1:]...)
		return AddE(MulE(D(f), g), MulE(f, D(g))),
			fmt.Sprintf("product rule: (f*g)' = f'*g + f*g' with f = %s and g = %s", Plain(f), Plain(g)), nil
	case Div:
		n, d := u.Args[0], u.Args[1]
		if !d.Has(v) {
			return DivE(D(n), d), fmt.Sprintf("constant multiple rule: keep the division by %s", Plain(d)), nil
		}
		return DivE(AddE(MulE(D(n), d), NegE(MulE(n, D(d)))), PowE(d, NumI(2))),
			fmt.Sprintf("quotient rule: (f/g)' = (f'*g - f*g')/g^2 with f = %s and g = %s", Plain(n), Plain(d)), nil
	case Pow:
		b, n := u.Args[0], u.Args[1]
		switch {
		case !n.Has(v):
			if b.K == Var {
				return MulE(n, PowE(b, minusOne(n))), fmt.Sprintf("power rule: the derivative of %s^n is n*%s^(n-1)", v, v), nil
			}
			return MulE(n, PowE(b, minusOne(n)), D(b)),
				fmt.Sprintf("chain rule with the power rule: outer part u^%s, inner part u = %s", Plain(n), Plain(b)), nil
		case b.K == Const && b.Name == "e":
			if n.K == Var {
				return u, fmt.Sprintf("the derivative of e^%s is e^%s", v, v), nil
			}
			return MulE(u, D(n)), fmt.Sprintf("chain rule: outer part e^u, inner part u = %s", Plain(n)), nil
		case !b.Has(v):
			if n.K == Var {
				return MulE(u, FuncE("ln", b)), fmt.Sprintf("exponential rule: the derivative of a^%s is a^%s*ln(a)", v, v), nil
			}
			return MulE(u, FuncE("ln", b), D(n)), fmt.Sprintf("chain rule: outer part %s^u, inner part u = %s", Plain(b), Plain(n)), nil
		default:
			return nil, "", refusal{"the variable is in both the base and the exponent; that needs logarithmic differentiation, which is not supported"}
		}
	case Func:
		w := u.Args[0]
		var outer *Expr
		var name string
		switch u.Name {
		case "sqrt":
			outer, name = DivE(NumI(1), MulE(NumI(2), FuncE("sqrt", w))), "the derivative of sqrt(u) is 1/(2*sqrt(u))"
		case "ln":
			outer, name = DivE(NumI(1), w), "the derivative of ln(u) is 1/u"
		case "log":
			base := NumI(10)
			if len(u.Args) == 2 {
				base = u.Args[1]
				if base.Has(v) {
					return nil, "", refusal{"a logarithm whose base contains the variable is not supported"}
				}
			}
			outer = DivE(NumI(1), MulE(w, FuncE("ln", base)))
			name = fmt.Sprintf("the derivative of log base %s of u is 1/(u*ln(%s))", Plain(base), Plain(base))
		case "sin":
			outer, name = FuncE("cos", w), "the derivative of sin(u) is cos(u)"
		case "cos":
			outer, name = NegE(FuncE("sin", w)), "the derivative of cos(u) is -sin(u)"
		case "tan":
			outer, name = DivE(NumI(1), PowE(FuncE("cos", w), NumI(2))), "the derivative of tan(u) is 1/cos(u)^2"
		default:
			return nil, "", refusal{"cannot differentiate " + u.Name}
		}
		if w.K == Var && w.Name == v {
			return Subst(outer, "u", x), strings.ReplaceAll(name, "u", v), nil
		}
		if outer.K == Neg {
			return NegE(MulE(outer.Args[0], D(w))), fmt.Sprintf("chain rule: %s, with inner part u = %s", name, Plain(w)), nil
		}
		return MulE(outer, D(w)), fmt.Sprintf("chain rule: %s, with inner part u = %s", name, Plain(w)), nil
	case Deriv:
		return nil, "", refusal{"higher derivatives are not supported"}
	}
	return nil, "", refusal{"cannot differentiate " + Plain(u)}
}

// Derive differentiates an expression with respect to x (or its only variable), with steps.
func Derive(input string) Result {
	res := Result{Type: "derive", Input: input, Steps: []Step{}, Assume: []string{}}
	f, err := Parse(input)
	if err != nil {
		res.readError(err)
		return res
	}
	res.ReadAs, res.ReadTeX = Explicit(f), LaTeX(f)
	if f.HasDeriv() {
		res.Status, res.Message = "refused", "the input already contains a derivative"
		return res
	}
	v := "x"
	if vs := f.Vars(); len(vs) == 1 {
		v = vs[0]
	} else if len(vs) > 1 && !f.Has("x") {
		res.Status, res.Message = "refused", "say which variable: I differentiate with respect to x"
		return res
	}
	res.Var = v
	if u := undefinedConstant(f); u != nil {
		res.Status, res.Message = "refused", Plain(u)+" is not a real number"
		return res
	}
	if _, err := Canon(f, CanonOpts{}); err != nil && strings.Contains(err.Error(), "undefined") {
		res.Status, res.Message = "refused", "the function is not defined: "+err.Error()
		return res
	}
	domainOf := Plain(f)
	cur := DerivE(v, f)
	for i := 0; i < 200; i++ {
		path := findDeriv(cur)
		if path == nil {
			break
		}
		node := getAt(cur, path)
		r, why, err := applyRule(node.Args[0], v)
		if err != nil {
			res.Status, res.Message = "refused", err.Error()
			return res
		}
		next := tidyLite(replaceAt(cur, path, r))
		res.Steps = append(res.Steps, Step{Kind: "expr", Reason: why, From: Plain(cur), To: Plain(next),
			FromTeX: LaTeX(cur), ToTeX: LaTeX(next), Assume: []string{}, DomainOf: domainOf})
		cur = next
	}
	if cur.HasDeriv() {
		res.Status, res.Message = "refused", "too many steps"
		return res
	}
	steps, final, _, err := simplifySteps(cur, CanonOpts{Tidy: true}, nil, domainOf)
	if err != nil {
		res.Status, res.Message = "refused", "could not tidy the result: "+err.Error()
		return res
	}
	for _, s := range steps {
		s.Reason = "tidy up: " + s.Reason
		res.Steps = append(res.Steps, s)
	}
	res.Status = "ok"
	res.Answer, res.AnswerTeX = Plain(final), LaTeX(final)
	return res
}
