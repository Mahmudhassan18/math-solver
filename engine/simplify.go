package engine

import (
	"fmt"
	"math/big"
	"strings"
)

type ruleFn func(e *Expr, o CanonOpts) (*Expr, string, bool)

// rewriteFirst applies fn at the first node (children before parents, left to right) where it applies.
func rewriteFirst(e *Expr, fn ruleFn, o CanonOpts) (*Expr, string, bool) {
	if e.K != Deriv {
		for i, a := range e.Args {
			na, why, ok := rewriteFirst(a, fn, o)
			if ok {
				args := append([]*Expr{}, e.Args...)
				args[i] = na
				return withArgs(e, args), why, true
			}
		}
	}
	ne, why, ok := fn(e, o)
	if ok && Plain(ne) == Plain(e) {
		return nil, "", false
	}
	return ne, why, ok
}

// tidyLite makes changes nobody writes down: flattening, -(3) -> -3, dropping *1 and +0.
func tidyLite(e *Expr) *Expr {
	if len(e.Args) == 0 {
		return e
	}
	args := make([]*Expr, 0, len(e.Args))
	for _, a := range e.Args {
		args = append(args, tidyLite(a))
	}
	switch e.K {
	case Neg:
		if a := args[0]; a.K == Num {
			return NumR(rneg(a.V))
		}
	case Div:
		a, b := args[0], args[1]
		if a.K == Num && b.K == Num && b.V.Sign() != 0 {
			q := rquo(a.V, b.V)
			if new(big.Rat).SetFrac(a.V.Num(), b.V.Num()).Cmp(q) == 0 && a.V.IsInt() && b.V.IsInt() &&
				new(big.Int).GCD(nil, nil, new(big.Int).Abs(a.V.Num()), new(big.Int).Abs(b.V.Num())).Cmp(big.NewInt(1)) == 0 &&
				b.V.Sign() > 0 {
				return NumR(q)
			}
		}
		if b.IsOne() {
			return a
		}
	case Add:
		var flat []*Expr
		for _, a := range args {
			if a.K == Add {
				flat = append(flat, a.Args...)
			} else if !a.IsZero() {
				flat = append(flat, a)
			}
		}
		if len(flat) == 0 {
			return NumI(0)
		}
		return AddE(flat...)
	case Mul:
		var flat []*Expr
		for _, a := range args {
			if a.K == Mul {
				flat = append(flat, a.Args...)
			} else if !a.IsOne() {
				flat = append(flat, a)
			}
		}
		if len(flat) == 0 {
			return NumI(1)
		}
		return MulE(flat...)
	case Pow:
		if args[1].IsOne() {
			return args[0]
		}
	}
	return withArgs(e, args)
}

func canonOrNil(e *Expr, o CanonOpts) *Expr {
	c, err := Canon(e, o)
	if err != nil {
		return nil
	}
	return c
}

// ---------------------------------------------------------------------------
// rules

func allNum(args []*Expr) bool {
	for _, a := range args {
		if a.K != Num {
			return false
		}
	}
	return true
}

func ruleNumeric(e *Expr, o CanonOpts) (*Expr, string, bool) {
	switch e.K {
	case Add:
		if len(e.Args) >= 2 && allNum(e.Args) {
			c := canonOrNil(e, o)
			if c != nil {
				return c, fmt.Sprintf("add the numbers: %s = %s", Plain(e), Plain(c)), true
			}
		}
	case Mul:
		if len(e.Args) >= 2 && allNum(e.Args) {
			c := canonOrNil(e, o)
			if c != nil {
				return c, fmt.Sprintf("multiply the numbers: %s = %s", Plain(e), Plain(c)), true
			}
		}
	case Div:
		if allNum(e.Args) && e.Args[1].V.Sign() != 0 {
			c := canonOrNil(e, o)
			if c != nil {
				return c, fmt.Sprintf("reduce the fraction: %s = %s", Plain(e), Plain(c)), true
			}
		}
	case Pow:
		if allNum(e.Args) {
			x := e.Args[1].V
			if x.IsInt() && x.Num().IsInt64() && x.Num().Int64() > 64 {
				return nil, "", false
			}
			c := canonOrNil(e, o)
			if c != nil && c.K == Num {
				return c, fmt.Sprintf("evaluate the power: %s = %s", Plain(e), Plain(c)), true
			}
		}
	}
	return nil, "", false
}

func isNumSqrt(e *Expr) bool {
	return e.K == Func && e.Name == "sqrt" && e.Args[0].K == Num
}

func ruleRootNum(e *Expr, o CanonOpts) (*Expr, string, bool) {
	if isNumSqrt(e) {
		v := e.Args[0].V
		if v.Sign() < 0 {
			return nil, "", false
		}
		c := canonOrNil(e, o)
		if c == nil {
			return nil, "", false
		}
		if v.IsInt() {
			if c.K == Num {
				return c, fmt.Sprintf("%s is a perfect square: %s = %s", v.RatString(), Plain(e), Plain(c)), true
			}
			n := v.Num().Int64()
			k, m, _ := squareSplit(n)
			if k > 1 {
				return c, fmt.Sprintf("simplify the root: %d = %d*%d, so %s = %s", n, k*k, m, Plain(e), Plain(c)), true
			}
			return nil, "", false
		}
		return c, fmt.Sprintf("simplify the root of a fraction: %s = %s", Plain(e), Plain(c)), true
	}
	if e.K == Mul {
		var roots, rest []*Expr
		for _, a := range e.Args {
			if isNumSqrt(a) {
				roots = append(roots, a)
			} else {
				rest = append(rest, a)
			}
		}
		if len(roots) >= 2 {
			prod := ri(1)
			for _, r := range roots {
				prod = rmul(prod, r.Args[0].V)
			}
			nr := FuncE("sqrt", NumR(prod))
			return MulE(append(rest, nr)...), fmt.Sprintf("multiply the roots: %s = %s", Plain(MulE(roots...)), Plain(nr)), true
		}
	}
	return nil, "", false
}

func ruleFuncValue(e *Expr, o CanonOpts) (*Expr, string, bool) {
	if (e.K == Func && e.Name != "sqrt") || (e.K == Pow && e.Args[0].K == Const) {
		if e.HasAnyVar() {
			if e.K == Func && (e.Name == "ln") && e.Args[0].K == Pow && e.Args[0].Args[0].K == Const && e.Args[0].Args[0].Name == "e" {
				return e.Args[0].Args[1], fmt.Sprintf("ln and e^ undo each other: %s = %s", Plain(e), Plain(e.Args[0].Args[1])), true
			}
			return nil, "", false
		}
		c := canonOrNil(e, o)
		if c != nil && c.K == Num {
			return c, fmt.Sprintf("evaluate: %s = %s", Plain(e), Plain(c)), true
		}
	}
	return nil, "", false
}

func negate(t *Expr) *Expr {
	switch t.K {
	case Num:
		return NumR(rneg(t.V))
	case Neg:
		return t.Args[0]
	case Mul:
		if t.Args[0].K == Num {
			args := append([]*Expr{}, t.Args...)
			args[0] = NumR(rneg(args[0].V))
			if args[0].IsOne() {
				args = args[1:]
			}
			return MulE(args...)
		}
	}
	return NegE(t)
}

func ruleNeg(e *Expr, o CanonOpts) (*Expr, string, bool) {
	if e.K != Neg {
		return nil, "", false
	}
	a := e.Args[0]
	if a.K == Neg {
		return a.Args[0], "two minus signs make a plus", true
	}
	if a.K == Add {
		terms := make([]*Expr, len(a.Args))
		for i, t := range a.Args {
			terms[i] = negate(t)
		}
		return AddE(terms...), "distribute the minus sign", true
	}
	return nil, "", false
}

// polyIn reports the single variable of e's canonical polynomial form.
func univariate(e *Expr) (up, string, bool) {
	r, err := toRF(e, CanonOpts{})
	if err != nil || !polyIsOne(r.d) {
		return nil, "", false
	}
	v, ok := singleVar(r.n)
	if !ok {
		if _, isc := polyConstValue(r.n); isc {
			return nil, "", false
		}
		return nil, "", false
	}
	u, ok := toUP(r.n, v)
	return u, v, ok
}

func ruleRational(e *Expr, o CanonOpts) (*Expr, string, bool) {
	if e.K != Div {
		return nil, "", false
	}
	N, D := e.Args[0], e.Args[1]
	if !D.HasAnyVar() {
		if D.K == Num && D.V.Sign() != 0 && (N.HasAnyVar() || containsSqrt(N)) {
			c := canonOrNil(e, o)
			if c == nil {
				return nil, "", false
			}
			if N.K == Add {
				return c, fmt.Sprintf("divide each term by %s", Plain(D)), true
			}
			if isMonomialish(N) {
				return c, "simplify the fraction", true
			}
		}
		return nil, "", false
	}
	if N.K == Div || D.K == Div {
		c := canonOrNil(e, o)
		if c != nil {
			return c, "simplify the fraction inside the fraction", true
		}
		return nil, "", false
	}
	un, v1, ok1 := univariate(N)
	ud, v2, ok2 := univariate(D)
	if !ok2 {
		return nil, "", false
	}
	if !ok1 {
		// numerator constant?
		if nv, ok := constValue(N); ok && nv.Sign() != 0 {
			un, v1, ok1 = up{nv}, v2, true
		} else {
			return nil, "", false
		}
	}
	if v1 != v2 {
		return nil, "", false
	}
	v := v1
	g := upGCD(un, ud)
	if g.deg() >= 1 {
		fN, fD := factorExpr(un, v), factorExpr(ud, v)
		if Plain(N) != Plain(fN) && un.deg() >= 1 {
			return DivE(fN, D), fmt.Sprintf("factor the numerator: %s = %s", Plain(N), Plain(fN)), true
		}
		if Plain(D) != Plain(fD) {
			return DivE(N, fD), fmt.Sprintf("factor the denominator: %s = %s", Plain(D), Plain(fD)), true
		}
		_, linsN, _ := factorUP(un)
		_, linsD, _ := factorUP(ud)
		for _, ln := range linsN {
			for _, ld := range linsD {
				if req(ln.a, ld.a) && req(ln.b, ld.b) {
					k := ln.mult
					if ld.mult < k {
						k = ld.mult
					}
					fac := up{ln.b, ln.a}
					facK := up{ri(1)}
					for i := 0; i < k; i++ {
						facK = upMul(facK, fac)
					}
					qn, _ := upDivMod(un, facK)
					qd, _ := upDivMod(ud, facK)
					nn := factorExpr(qn, v)
					var res *Expr
					if qd.deg() == 0 {
						if risInt(qd[0], 1) {
							res = nn
						} else {
							res = DivE(nn, NumR(qd[0]))
						}
					} else {
						res = DivE(nn, factorExpr(qd, v))
					}
					le := linExpr(linFactor{ln.a, ln.b, 1}, v)
					var shown *Expr = le
					if k > 1 {
						shown = PowE(le, NumI(int64(k)))
					}
					return res, fmt.Sprintf("cancel the common factor %s, %s != %s", Plain(MulE(shown)), v, ln.root().RatString()), true
				}
			}
		}
		// common factor without rational roots: cancel it whole
		qn, _ := upDivMod(un, g)
		qd, _ := upDivMod(ud, g)
		ge := polyToExpr(fromUP(g, v))
		return DivE(factorExpr(qn, v), factorExpr(qd, v)), fmt.Sprintf("cancel the common factor (%s), %s != 0", Plain(ge), Plain(ge)), true
	}
	// no common factor: maybe common numbers, e.g. (2x + 4)/(2x + 6)
	rn, _ := toRF(N, o)
	rd, _ := toRF(D, o)
	if Plain(N) == Plain(rfToExpr(rn)) && Plain(D) == Plain(rfToExpr(rd)) {
		c := canonOrNil(e, o)
		if c != nil && Plain(c) != Plain(e) {
			return c, "divide the top and bottom by the same number", true
		}
	}
	return nil, "", false
}

func upMul(a, b up) up {
	out := make(up, len(a)+len(b)-1)
	for i := range out {
		out[i] = ri(0)
	}
	for i, x := range a {
		for j, y := range b {
			out[i+j] = radd(out[i+j], rmul(x, y))
		}
	}
	return out
}

func constValue(e *Expr) (*big.Rat, bool) {
	if e.HasAnyVar() {
		return nil, false
	}
	r, err := toRF(e, CanonOpts{})
	if err != nil {
		return nil, false
	}
	return rfConstValue(r)
}

// isMonomialish: a product/power of numbers, variables and functions, no sums.
func isMonomialish(e *Expr) bool {
	switch e.K {
	case Num, Var, Const, Func:
		return true
	case Neg:
		return isMonomialish(e.Args[0])
	case Mul:
		for _, a := range e.Args {
			if !isMonomialish(a) {
				return false
			}
		}
		return true
	case Pow:
		return isMonomialish(e.Args[0]) && e.Args[1].K == Num
	case Div:
		return isMonomialish(e.Args[0]) && e.Args[1].K == Num
	}
	return false
}

func sameBaseTwice(args []*Expr) bool {
	seen := map[string]bool{}
	nums := 0
	for _, a := range args {
		b := a
		if a.K == Pow {
			b = a.Args[0]
		}
		if a.K == Num {
			nums++
			continue
		}
		k := Plain(b)
		if seen[k] {
			return true
		}
		seen[k] = true
	}
	return false
}

func ruleMonomial(e *Expr, o CanonOpts) (*Expr, string, bool) {
	if e.K == Mul && isMonomialish(e) {
		c := canonOrNil(e, o)
		if c == nil || c.K == Add {
			return nil, "", false
		}
		if sameBaseTwice(e.Args) {
			return c, fmt.Sprintf("multiply, adding exponents of the same base: %s = %s", Plain(e), Plain(c)), true
		}
		return c, fmt.Sprintf("multiply: %s = %s", Plain(e), Plain(c)), true
	}
	if e.K == Pow && e.Args[1].K == Num && isMonomialish(e.Args[0]) && e.Args[0].HasAnyVar() {
		b := e.Args[0]
		c := canonOrNil(e, o)
		if c == nil || c.K == Add {
			return nil, "", false
		}
		switch b.K {
		case Pow:
			return c, fmt.Sprintf("power of a power, multiply the exponents: %s = %s", Plain(e), Plain(c)), true
		case Mul, Neg:
			return c, fmt.Sprintf("power of a product: %s = %s", Plain(e), Plain(c)), true
		case Div:
			return c, fmt.Sprintf("power of a fraction: %s = %s", Plain(e), Plain(c)), true
		}
		if e.Args[1].V.Sign() < 0 {
			return c, fmt.Sprintf("a negative exponent means a reciprocal: %s = %s", Plain(e), Plain(c)), true
		}
	}
	if e.K == Neg && e.Args[0].K == Mul && isMonomialish(e.Args[0]) && e.Args[0].Args[0].K == Num {
		c := canonOrNil(e, o)
		if c != nil && c.K != Add {
			return c, fmt.Sprintf("multiply: %s = %s", Plain(e), Plain(c)), true
		}
	}
	return nil, "", false
}

func ruleExpandPow(e *Expr, o CanonOpts) (*Expr, string, bool) {
	if o.Tidy || e.K != Pow || e.Args[0].K != Add || e.Args[1].K != Num {
		return nil, "", false
	}
	n := e.Args[1].V
	if !n.IsInt() || n.Cmp(ri(2)) < 0 || n.Cmp(ri(4)) > 0 {
		return nil, "", false
	}
	c := canonOrNil(e, o)
	if c == nil {
		return nil, "", false
	}
	return c, fmt.Sprintf("expand %s", Plain(e)), true
}

func canonTerm(t *Expr, o CanonOpts) *Expr {
	c := canonOrNil(t, o)
	if c == nil || c.K == Add {
		return t
	}
	if c.K == Div && c.Args[1].HasAnyVar() {
		return t
	}
	return c
}

func ruleDistribute(e *Expr, o CanonOpts) (*Expr, string, bool) {
	if e.K != Mul {
		return nil, "", false
	}
	var adds []int
	for i, a := range e.Args {
		if a.K == Add {
			adds = append(adds, i)
		}
	}
	if len(adds) == 0 {
		return nil, "", false
	}
	if len(adds) >= 2 {
		A, B := e.Args[adds[0]], e.Args[adds[1]]
		var terms []*Expr
		for _, a := range A.Args {
			for _, b := range B.Args {
				terms = append(terms, canonTerm(MulE(a, b), o))
			}
		}
		prod := AddE(terms...)
		var rest []*Expr
		for i, a := range e.Args {
			if i == adds[0] {
				rest = append(rest, prod)
			} else if i != adds[1] {
				rest = append(rest, a)
			}
		}
		return MulE(rest...), fmt.Sprintf("multiply out (%s)(%s)", Plain(A), Plain(B)), true
	}
	if len(e.Args) < 2 {
		return nil, "", false
	}
	A := e.Args[adds[0]]
	var others []*Expr
	for i, a := range e.Args {
		if i != adds[0] {
			others = append(others, a)
		}
	}
	var terms []*Expr
	for _, t := range A.Args {
		f := append(append([]*Expr{}, others...), t)
		terms = append(terms, canonTerm(MulE(f...), o))
	}
	return AddE(terms...), fmt.Sprintf("distribute %s over (%s)", Plain(MulE(others...)), Plain(A)), true
}

func ruleLikeTerms(e *Expr, o CanonOpts) (*Expr, string, bool) {
	if e.K != Add {
		return nil, "", false
	}
	for _, t := range e.Args {
		if !isMonomialish(t) {
			return nil, "", false
		}
	}
	r, err := toRF(e, o)
	if err != nil || !polyIsOne(r.d) {
		return nil, "", false
	}
	if len(r.n) < len(e.Args) {
		c := rfToExpr(r)
		return c, "combine like terms", true
	}
	return nil, "", false
}

// fraction term: numerator expression and denominator polynomial
type fracTerm struct {
	neg bool
	num *Expr
	den *Expr // nil for polynomial terms
}

func ruleAddFractions(e *Expr, o CanonOpts) (*Expr, string, bool) {
	if e.K != Add {
		return nil, "", false
	}
	var terms []fracTerm
	hasVarDen := false
	for _, t := range e.Args {
		ft := fracTerm{}
		x := t
		if x.K == Neg {
			ft.neg = true
			x = x.Args[0]
		}
		if x.K == Div {
			ft.num, ft.den = x.Args[0], x.Args[1]
			if ft.den.HasAnyVar() {
				hasVarDen = true
			}
		} else {
			if !isMonomialish(x) && x.K != Add {
				return nil, "", false
			}
			ft.num = x
		}
		terms = append(terms, ft)
	}
	if !hasVarDen {
		return nil, "", false
	}
	// factor every denominator
	type fac struct {
		e    *Expr
		mult int
	}
	var lcd []fac
	var v string
	termFacs := make([]map[string]int, len(terms))
	keyExpr := map[string]*Expr{}
	for i, t := range terms {
		termFacs[i] = map[string]int{}
		if t.den == nil {
			continue
		}
		u, tv, ok := univariate(t.den)
		if !ok {
			return nil, "", false
		}
		if v != "" && tv != v {
			return nil, "", false
		}
		v = tv
		content, lins, rest := factorUP(u)
		if !risInt(content, 1) || rest.deg() > 0 {
			k := Plain(t.den)
			keyExpr[k] = t.den
			termFacs[i][k] = 1
			continue
		}
		for _, l := range lins {
			le := linExpr(l, v)
			k := Plain(le)
			keyExpr[k] = le
			termFacs[i][k] += l.mult
		}
	}
	maxMult := map[string]int{}
	var order []string
	for _, tf := range termFacs {
		for k, m := range tf {
			if _, ok := maxMult[k]; !ok {
				order = append(order, k)
			}
			if m > maxMult[k] {
				maxMult[k] = m
			}
		}
	}
	sortStrings(order)
	for _, k := range order {
		lcd = append(lcd, fac{keyExpr[k], maxMult[k]})
	}
	toExpr := func(fs []fac) []*Expr {
		var out []*Expr
		for _, f := range fs {
			if f.mult == 1 {
				out = append(out, f.e)
			} else if f.mult > 1 {
				out = append(out, PowE(f.e, NumI(int64(f.mult))))
			}
		}
		return out
	}
	var nums []*Expr
	for i, t := range terms {
		var miss []fac
		for _, k := range order {
			if m := maxMult[k] - termFacs[i][k]; m > 0 {
				miss = append(miss, fac{keyExpr[k], m})
			}
		}
		mf := toExpr(miss)
		var n *Expr
		if t.num.IsOne() && len(mf) > 0 {
			n = MulE(mf...)
		} else {
			n = MulE(append([]*Expr{t.num}, mf...)...)
		}
		if t.den != nil && t.den.K == Num {
			n = DivE(n, t.den)
		}
		if t.neg {
			n = NegE(n)
		}
		nums = append(nums, n)
	}
	den := MulE(toExpr(lcd)...)
	return DivE(AddE(nums...), den), fmt.Sprintf("write everything over the common denominator %s", Plain(den)), true
}

// ---------------------------------------------------------------------------

type namedRule struct {
	name string
	fn   ruleFn
}

var simplifyRules = []namedRule{
	{"numeric", ruleNumeric},
	{"root", ruleRootNum},
	{"func", ruleFuncValue},
	{"neg", ruleNeg},
	{"monomial", ruleMonomial},
	{"rational", ruleRational},
	{"expand", ruleExpandPow},
	{"distribute", ruleDistribute},
	{"like", ruleLikeTerms},
	{"addfrac", ruleAddFractions},
}

// simplifySteps rewrites e one change at a time until it reaches the canonical clean form.
func simplifySteps(e *Expr, o CanonOpts, assume []string, domainOf string) ([]Step, *Expr, []string, error) {
	target, err := Canon(e, o)
	if err != nil {
		return nil, nil, assume, err
	}
	steps := []Step{}
	cur := e
	seen := map[string]bool{Plain(cur): true}
	record := func(to *Expr, why string) {
		lost := lostConds(cur, to)
		var extra []string
		for _, c := range lost {
			if !strings.Contains(why, c) {
				extra = append(extra, c)
			}
			assume = addUnique(assume, c)
		}
		if len(extra) > 0 {
			why += " (for " + strings.Join(extra, " and ") + ")"
		}
		steps = append(steps, Step{Kind: "expr", Reason: why, From: Plain(cur), To: Plain(to),
			FromTeX: LaTeX(cur), ToTeX: LaTeX(to), Assume: append([]string{}, assume...), DomainOf: domainOf})
		cur = to
	}
	for iter := 0; iter < 80; iter++ {
		lite := tidyLite(cur)
		applied := false
		for _, r := range simplifyRules {
			ne, why, ok := rewriteFirst(lite, r.fn, o)
			if ok {
				ne = tidyLite(ne)
				if seen[Plain(ne)] {
					continue
				}
				record(ne, why)
				seen[Plain(ne)] = true
				applied = true
				break
			}
		}
		if !applied {
			break
		}
	}
	if Plain(cur) != Plain(target) {
		record(target, "write in standard form")
	}
	return steps, cur, assume, nil
}

// Simplify parses and simplifies an expression with steps.
func Simplify(input string) Result {
	res := Result{Type: "simplify", Input: input, Steps: []Step{}, Assume: []string{}}
	e, err := Parse(input)
	if err != nil {
		res.readError(err)
		return res
	}
	res.ReadAs, res.ReadTeX = Explicit(e), LaTeX(e)
	if e.HasDeriv() {
		res.Status, res.Message = "refused", "use 'derive' for derivatives"
		return res
	}
	if u := undefinedConstant(e); u != nil {
		res.Status, res.Message = "refused", Plain(u)+" is not a real number"
		return res
	}
	steps, final, assume, err := simplifySteps(e, CanonOpts{}, nil, "")
	if err != nil {
		res.Status, res.Message = "refused", "cannot simplify: "+err.Error()
		return res
	}
	res.Steps, res.Assume = steps, nonNil(assume)
	res.Status = "ok"
	res.Answer, res.AnswerTeX = Plain(final), LaTeX(final)
	return res
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
