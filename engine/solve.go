package engine

import (
	"fmt"
	"math/big"
	"sort"
	"strings"
)

type eqn [2]*Expr

func eqText(e eqn) string { return Plain(e[0]) + " = " + Plain(e[1]) }
func eqTeX(e eqn) string  { return LaTeX(e[0]) + " = " + LaTeX(e[1]) }

type solver struct {
	v      string
	orig   eqn
	eqs    []eqn
	assume []string
	steps  []Step
}

type refusal struct{ msg string }

func (r refusal) Error() string { return r.msg }

func texts(es []eqn) []string {
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = eqText(e)
	}
	return out
}

func texs(es []eqn) []string {
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = eqTeX(e)
	}
	return out
}

func (s *solver) push(rule, rel, reason string, to []eqn, mod func(*Step)) {
	st := Step{Kind: "eq", Rule: rule, Reason: reason, From: texts(s.eqs), To: texts(to),
		FromTeX: texs(s.eqs), ToTeX: texs(to), Assume: append([]string{}, s.assume...), Relation: rel,
		Original: eqText(s.orig), Var: s.v}
	if mod != nil {
		mod(&st)
	}
	s.steps = append(s.steps, st)
	s.eqs = to
}

// classify what kind of equation this is
func scan(e *Expr, v string, sqrtFound, denFound, otherFound *bool) {
	for _, a := range e.Args {
		scan(a, v, sqrtFound, denFound, otherFound)
	}
	if !e.Has(v) {
		return
	}
	switch e.K {
	case Func:
		if e.Name == "sqrt" {
			*sqrtFound = true
		} else {
			*otherFound = true
		}
	case Div:
		if e.Args[1].Has(v) {
			*denFound = true
		}
	case Pow:
		x := e.Args[1]
		if x.Has(v) {
			*otherFound = true
		} else if xv, ok := constValue(x); ok {
			if !xv.IsInt() {
				if xv.Denom().Cmp(big.NewInt(2)) == 0 {
					*sqrtFound = true
				} else {
					*otherFound = true
				}
			} else if xv.Sign() < 0 {
				*denFound = true
			}
		} else {
			*otherFound = true
		}
	}
}

// Solve parses and solves an equation in one variable, with steps.
func Solve(input string) Result {
	res := Result{Type: "solve", Input: input, Steps: []Step{}, Assume: []string{}}
	L, R, err := ParseEquation(input)
	if err != nil {
		res.readError(err)
		return res
	}
	e := eqn{L, R}
	res.ReadAs, res.ReadTeX = Explicit(L)+" = "+Explicit(R), eqTeX(e)
	res.Equation = eqText(e)
	vars := AddE(L, R).Vars()
	if len(vars) == 0 {
		res.Status, res.Message = "refused", "there is no variable to solve for"
		return res
	}
	if len(vars) > 1 {
		res.Status, res.Message = "refused", "I can only solve equations in one variable (found "+strings.Join(vars, ", ")+")"
		return res
	}
	v := vars[0]
	res.Var = v
	if L.HasDeriv() || R.HasDeriv() {
		res.Status, res.Message = "refused", "equations with derivatives are not supported"
		return res
	}
	if u := undefinedConstant(AddE(L, R)); u != nil {
		res.Status, res.Message = "refused", Plain(u)+" is not a real number"
		return res
	}
	s := &solver{v: v, orig: e, eqs: []eqn{e}, steps: []Step{}}
	var sq, den, other bool
	scan(L, v, &sq, &den, &other)
	scan(R, v, &sq, &den, &other)
	var sols []*Expr
	var allReal bool
	switch {
	case other:
		err = refusal{"I can only solve polynomial, rational and square-root equations; this one has ln, log, trig or a variable exponent"}
	case sq && den:
		err = refusal{"equations with both square roots and fractions with the variable in the denominator are not supported yet"}
	case sq:
		sols, allReal, err = s.solveSqrt()
	case den:
		sols, allReal, err = s.solveRational()
	default:
		sols, allReal, err = s.polyStage()
	}
	res.Steps = s.steps
	res.Assume = nonNil(s.assume)
	if err != nil {
		if r, ok := err.(refusal); ok {
			res.Status, res.Message = "refused", r.msg
		} else {
			res.Status, res.Message = "refused", err.Error()
		}
		return res
	}
	res.Status = "ok"
	if allReal {
		res.AllReal = true
		res.Answer = "every real number " + v + " is a solution"
		if len(s.assume) > 0 {
			res.Answer += " (except where " + strings.Join(s.assume, " and ") + " fails)"
		}
		res.Solutions = []string{}
		return res
	}
	res.Solutions = []string{}
	var parts, partsTeX []string
	for _, x := range sols {
		res.Solutions = append(res.Solutions, Plain(x))
		parts = append(parts, v+" = "+Plain(x))
		partsTeX = append(partsTeX, v+" = "+LaTeX(x))
	}
	if len(sols) == 0 {
		res.Answer, res.AnswerTeX = "no real solution", `\text{no real solution}`
	} else {
		res.Answer = strings.Join(parts, " or ")
		res.AnswerTeX = strings.Join(partsTeX, `\ \text{or}\ `)
		if pm := plusMinus(sols, v); pm != "" {
			res.Answer = pm + "   (" + res.Answer + ")"
		}
	}
	return res
}

// plusMinus writes two roots p + q and p - q as "x = p ± q".
func plusMinus(sols []*Expr, v string) string {
	if len(sols) != 2 {
		return ""
	}
	a, b := sols[0], sols[1]
	if a.K == Add && b.K == Add && len(a.Args) == 2 && len(b.Args) == 2 && Plain(a.Args[0]) == Plain(b.Args[0]) {
		if Plain(negate(a.Args[1])) == Plain(b.Args[1]) {
			q := a.Args[1]
			if neg, rest := splitNeg(q); neg {
				q = rest
			}
			return v + " = " + Plain(a.Args[0]) + " ± " + Plain(q)
		}
	}
	return ""
}

// sideSteps simplifies one side of the single current equation, emitting a step per change.
func (s *solver) simplifySides() error {
	for side := 0; side < 2; side++ {
		e := s.eqs[0]
		steps, _, _, err := simplifySteps(e[side], CanonOpts{}, nil, "")
		if err != nil {
			return refusal{"cannot simplify " + Plain(e[side]) + ": " + err.Error()}
		}
		name := "left side"
		if side == 1 {
			name = "right side"
		}
		for _, st := range steps {
			ne, err := Parse(st.To.(string))
			if err != nil {
				return err
			}
			cur := s.eqs[0]
			next := cur
			next[side] = ne
			s.push("same", "equiv", name+": "+st.Reason, []eqn{next}, nil)
		}
	}
	return nil
}

func upOf(e *Expr, v string) (up, bool) {
	r, err := toRF(e, CanonOpts{})
	if err != nil || !polyIsOne(r.d) {
		return nil, false
	}
	if c, ok := polyConstValue(r.n); ok {
		return up{c}, true
	}
	u, ok := toUP(r.n, v)
	return u, ok
}

func coef(u up, i int) *big.Rat {
	if i < len(u) {
		return u[i]
	}
	return ri(0)
}

func upExpr(u up, v string) *Expr { return polyToExpr(fromUP(u, v)) }

func termWord(c *big.Rat, what string) (string, *big.Rat) {
	if c.Sign() < 0 {
		return "add " + what, rneg(c)
	}
	return "subtract " + what, c
}

// polyStage solves the single current polynomial equation.
func (s *solver) polyStage() ([]*Expr, bool, error) {
	if err := s.simplifySides(); err != nil {
		return nil, false, err
	}
	v := s.v
	x := VarE(v)
	e := s.eqs[0]
	uL, ok1 := upOf(e[0], v)
	uR, ok2 := upOf(e[1], v)
	if !ok1 || !ok2 {
		return nil, false, refusal{"this is not a polynomial equation I can handle"}
	}
	f := make(up, 0)
	for i := 0; i < len(uL) || i < len(uR); i++ {
		f = append(f, rsub(coef(uL, i), coef(uR, i)))
	}
	d := f.deg()
	switch {
	case d < 0:
		s.push("note", "equiv", "both sides are always equal", s.eqs, nil)
		return nil, true, nil
	case d == 0:
		s.push("roots", "equiv", fmt.Sprintf("%s is never true, so there is no solution", eqText(e)), []eqn{}, nil)
		return []*Expr{}, false, nil
	case d == 1 && uL.deg() <= 1 && uR.deg() <= 1:
		aL, bL, aR, bR := coef(uL, 1), coef(uL, 0), coef(uR, 1), coef(uR, 0)
		if aL.Sign() == 0 && aR.Sign() != 0 {
			s.push("same", "equiv", "swap the two sides", []eqn{{e[1], e[0]}}, nil)
			aL, bL, aR, bR = aR, bR, aL, bL
		}
		if aR.Sign() != 0 {
			word, _ := termWord(aR, Plain(upExpr(up{ri(0), rabs(aR)}, v)))
			a := rsub(aL, aR)
			l := upExpr(up{bL, a}, v)
			s.push("same", "equiv", word+" "+map[bool]string{true: "to", false: "from"}[aR.Sign() < 0]+" both sides",
				[]eqn{{l, NumR(bR)}}, nil)
			aL, aR = a, ri(0)
		}
		if bL.Sign() != 0 {
			word, _ := termWord(bL, rabs(bL).RatString())
			s.push("same", "equiv", word+" "+map[bool]string{true: "to", false: "from"}[bL.Sign() < 0]+" both sides",
				[]eqn{{upExpr(up{ri(0), aL}, v), NumR(rsub(bR, bL))}}, nil)
			bR = rsub(bR, bL)
		}
		if !risInt(aL, 1) {
			r := rquo(bR, aL)
			why := "divide both sides by " + aL.RatString()
			if risInt(aL, -1) {
				why = "multiply both sides by -1"
			} else if !aL.IsInt() && new(big.Rat).Inv(aL).IsInt() {
				why = "multiply both sides by " + new(big.Rat).Inv(aL).RatString()
			}
			s.push("same", "equiv", why, []eqn{{x, NumR(r)}}, nil)
			return []*Expr{NumR(r)}, false, nil
		}
		return []*Expr{NumR(bR)}, false, nil
	}
	// move everything to the left
	if f.lead().Sign() < 0 && uR.deg() >= 0 {
		nf := make(up, len(f))
		for i := range f {
			nf[i] = rneg(f[i])
		}
		f = nf
		s.push("same", "equiv", "move every term to the right side, then swap the sides", []eqn{{upExpr(f, v), NumI(0)}}, nil)
	} else if uR.deg() >= 0 {
		s.push("same", "equiv", "move every term to the left side", []eqn{{upExpr(f, v), NumI(0)}}, nil)
	} else if Plain(e[1]) != "0" {
		s.push("same", "equiv", "write with 0 on the right", []eqn{{upExpr(f, v), NumI(0)}}, nil)
	}
	ip, content := intCoeffs(f)
	if !risInt(content, 1) {
		why := ""
		switch {
		case risInt(content, -1):
			why = "multiply both sides by -1"
		case content.IsInt():
			why = "divide both sides by " + content.RatString()
		case new(big.Rat).Inv(content).IsInt():
			why = "multiply both sides by " + new(big.Rat).Inv(content).RatString()
		default:
			why = "multiply both sides by " + new(big.Rat).Inv(content).RatString() + " to get whole-number coefficients"
		}
		s.push("same", "equiv", why, []eqn{{upExpr(ip, v), NumI(0)}}, nil)
	}
	f = ip
	_, lins, rest := factorUP(f)
	if rest.deg() == 0 && len(lins) > 0 && (d > 1) {
		fe := factorExpr(f, v)
		why := "factor"
		if f[0].Sign() == 0 {
			why = "factor out " + v
		}
		s.push("same", "equiv", why, []eqn{{fe, NumI(0)}}, nil)
		var split []eqn
		var sols []eqn
		var roots []*Expr
		for _, l := range lins {
			split = append(split, eqn{linExpr(linFactor{l.a, l.b, 1}, v), NumI(0)})
			sols = append(sols, eqn{x, NumR(l.root())})
			roots = append(roots, NumR(l.root()))
		}
		if len(lins) > 1 {
			s.push("split", "equiv", "a product is 0 only when one of its factors is 0", split, nil)
		} else {
			s.push("split", "equiv", "a square is 0 only when its base is 0", split, nil)
		}
		if texts(split)[0] != texts(sols)[0] || len(split) > 1 {
			why := "solve each equation"
			if len(split) == 1 {
				why = "solve the equation"
			}
			s.push("same", "equiv", why, sols, nil)
		}
		return roots, false, nil
	}
	if d == 2 {
		a, b, c := f[2], f[1], f[0]
		s.push("note", "equiv", fmt.Sprintf("it does not factor nicely; use the quadratic formula with a = %s, b = %s, c = %s",
			a.RatString(), b.RatString(), c.RatString()), s.eqs, nil)
		D := rsub(rmul(b, b), rmul(ri(4), rmul(a, c)))
		s.push("note", "equiv", fmt.Sprintf("discriminant: b^2 - 4ac = %s", D.RatString()), s.eqs, nil)
		if D.Sign() < 0 {
			s.push("roots", "equiv", "the discriminant is negative, so there is no real solution", []eqn{}, nil)
			return []*Expr{}, false, nil
		}
		top := func(sign int64) *Expr {
			sq := FuncE("sqrt", NumR(D))
			if sign < 0 {
				return AddE(NumR(rneg(b)), NegE(sq))
			}
			return AddE(NumR(rneg(b)), sq)
		}
		r1 := DivE(top(1), NumR(rmul(ri(2), a)))
		r2 := DivE(top(-1), NumR(rmul(ri(2), a)))
		s.push("roots", "equiv", "quadratic formula: x = (-b ± sqrt(b^2 - 4ac))/(2a)", []eqn{{x, r1}, {x, r2}}, nil)
		st1, f1, _, err1 := simplifySteps(r1, CanonOpts{}, nil, "")
		st2, f2, _, err2 := simplifySteps(r2, CanonOpts{}, nil, "")
		if err1 != nil || err2 != nil {
			return nil, false, refusal{"could not simplify the roots"}
		}
		n := len(st1)
		if len(st2) > n {
			n = len(st2)
		}
		cur1, cur2 := r1, r2
		for i := 0; i < n; i++ {
			why := ""
			if i < len(st1) {
				cur1, _ = Parse(st1[i].To.(string))
				why = st1[i].Reason
			}
			if i < len(st2) {
				cur2, _ = Parse(st2[i].To.(string))
				if why == "" {
					why = st2[i].Reason
				}
			}
			s.push("same", "equiv", "simplify the roots: "+why, []eqn{{x, cur1}, {x, cur2}}, nil)
		}
		return []*Expr{f1, f2}, false, nil
	}
	return nil, false, refusal{fmt.Sprintf("I cannot solve this degree-%d equation exactly (no rational roots to factor out), and I will not guess", d)}
}

// ---------------------------------------------------------------------------
// rational equations

func collectDens(e *Expr, v string, out *[]*Expr) {
	for _, a := range e.Args {
		collectDens(a, v, out)
	}
	if e.K == Div && e.Args[1].Has(v) {
		*out = append(*out, e.Args[1])
	}
	if e.K == Pow && e.Args[0].Has(v) {
		if xv, ok := constValue(e.Args[1]); ok && xv.IsInt() && xv.Sign() < 0 {
			*out = append(*out, PowE(e.Args[0], NumR(rneg(xv))))
		}
	}
}

func (s *solver) solveRational() ([]*Expr, bool, error) {
	v := s.v
	var dens []*Expr
	collectDens(s.orig[0], v, &dens)
	collectDens(s.orig[1], v, &dens)
	// excluded values and LCD factors
	type fac struct {
		e    *Expr
		mult int
	}
	maxMult := map[string]int{}
	keyExpr := map[string]*Expr{}
	var order []string
	var excluded []*big.Rat
	var adds []string
	for _, d := range dens {
		u, ok := upOf(d, v)
		if !ok {
			return nil, false, refusal{"denominator " + Plain(d) + " is not a polynomial"}
		}
		content, lins, rest := factorUP(u)
		local := map[string]int{}
		add := func(k string, e *Expr, m int) {
			if _, seen := keyExpr[k]; !seen {
				order = append(order, k)
				keyExpr[k] = e
			}
			local[k] += m
		}
		if !content.IsInt() || rest.deg() > 0 {
			add(Plain(d), d, 1)
		}
		for _, l := range lins {
			if !content.IsInt() || rest.deg() > 0 {
				break
			}
			le := linExpr(l, v)
			add(Plain(le), le, l.mult)
		}
		for _, l := range lins {
			r := l.root()
			dup := false
			for _, x := range excluded {
				if req(x, r) {
					dup = true
				}
			}
			if !dup {
				excluded = append(excluded, r)
			}
		}
		if hasRealRoots(rest) {
			adds = addUnique(adds, Plain(upExpr(rest, v))+" != 0")
		}
		for k, m := range local {
			if m > maxMult[k] {
				maxMult[k] = m
			}
		}
	}
	sort.Slice(excluded, func(i, j int) bool { return excluded[i].Cmp(excluded[j]) < 0 })
	var exTexts []string
	for _, r := range excluded {
		exTexts = append(exTexts, v+" != "+r.RatString())
	}
	adds = append(exTexts, adds...)
	s.assume = addUnique(s.assume, adds...)
	s.push("domain", "equiv", "excluded values: "+strings.Join(adds, ", ")+" (they make a denominator zero)", s.eqs,
		func(st *Step) { st.Adds = adds })
	var lcdParts []*Expr
	for _, k := range order {
		if m := maxMult[k]; m == 1 {
			lcdParts = append(lcdParts, keyExpr[k])
		} else {
			lcdParts = append(lcdParts, PowE(keyExpr[k], NumI(int64(m))))
		}
	}
	lcd := MulE(lcdParts...)
	// multiply each term by the LCD and cancel
	mulSide := func(side *Expr) *Expr {
		side = tidyLite(side)
		terms := []*Expr{side}
		if side.K == Add {
			terms = side.Args
		}
		var out []*Expr
		for _, t := range terms {
			out = append(out, timesLCD(t, lcd, v))
		}
		return AddE(out...)
	}
	e := s.eqs[0]
	ne := eqn{mulSide(e[0]), mulSide(e[1])}
	s.push("mul", "equiv", "multiply both sides by "+Plain(lcd)+" to clear the fractions", []eqn{ne},
		func(st *Step) { st.Factor = Plain(lcd) })
	sols, all, err := s.polyStage()
	if err != nil || all {
		return sols, all, err
	}
	var keep []*Expr
	for _, r := range sols {
		bad := false
		if rv, ok := constValue(r); ok {
			for _, x := range excluded {
				if req(x, rv) {
					bad = true
				}
			}
		}
		if bad {
			var to []eqn
			for _, q := range s.eqs {
				if Plain(q[1]) != Plain(r) {
					to = append(to, q)
				}
			}
			s.push("reject", "equiv", fmt.Sprintf("%s = %s is an excluded value (it makes a denominator zero), so reject it", v, Plain(r)), to, nil)
			continue
		}
		keep = append(keep, r)
	}
	if keep == nil {
		keep = []*Expr{}
	}
	return keep, false, nil
}

// timesLCD multiplies one term by the LCD, cancelling its denominator.
func timesLCD(t *Expr, lcd *Expr, v string) *Expr {
	neg := false
	if t.K == Neg {
		neg, t = true, t.Args[0]
	}
	var res *Expr
	if t.K == Div && t.Args[1].Has(v) {
		N, D := t.Args[0], t.Args[1]
		// remove D's factors from the LCD
		var rest []*Expr
		dFactors := map[string]int{}
		if u, ok := upOf(D, v); ok {
			content, lins, r := factorUP(u)
			if content.IsInt() && risInt(content, 1) && r.deg() <= 0 {
				for _, l := range lins {
					dFactors[Plain(linExpr(l, v))] += l.mult
				}
			} else {
				dFactors[Plain(D)] = 1
			}
		}
		parts := []*Expr{lcd}
		if lcd.K == Mul {
			parts = lcd.Args
		}
		ok := true
		for _, p := range parts {
			base, m := p, 1
			if p.K == Pow {
				base, m = p.Args[0], int(p.Args[1].V.Num().Int64())
			}
			k := Plain(base)
			left := m - dFactors[k]
			delete(dFactors, k)
			if left == 1 {
				rest = append(rest, base)
			} else if left > 1 {
				rest = append(rest, PowE(base, NumI(int64(left))))
			}
		}
		if len(dFactors) > 0 {
			ok = false
		}
		if ok {
			if N.IsOne() && len(rest) > 0 {
				res = MulE(rest...)
			} else {
				res = MulE(append([]*Expr{N}, rest...)...)
			}
		}
	}
	if res == nil {
		c, err := Canon(MulE(t, lcd), CanonOpts{})
		if err != nil {
			res = MulE(t, lcd)
		} else {
			res = c
		}
		if !t.HasAnyVar() || isMonomialish(t) || t.K == Add {
			res = MulE(t, lcd)
			if t.IsOne() {
				res = lcd
			}
		}
	}
	if neg {
		return NegE(res)
	}
	return res
}

// ---------------------------------------------------------------------------
// square-root equations

func isSqrtTerm(t *Expr, v string) bool {
	return t.Has(v) && containsSqrt(t)
}

func containsSqrt(e *Expr) bool {
	if e.K == Func && e.Name == "sqrt" {
		return true
	}
	if e.K == Pow && e.Args[1].K == Num && !e.Args[1].V.IsInt() {
		return true
	}
	for _, a := range e.Args {
		if containsSqrt(a) {
			return true
		}
	}
	return false
}

func termsOf(e *Expr) []*Expr {
	e = tidyLite(e)
	if e.K == Add {
		return e.Args
	}
	return []*Expr{e}
}

// splitCoefSqrt: t = c * sqrt(u) -> (c, u)
func splitCoefSqrt(t *Expr) (*big.Rat, *Expr, bool) {
	neg := false
	if t.K == Neg {
		neg, t = true, t.Args[0]
	}
	c := ri(1)
	if t.K == Mul && len(t.Args) == 2 && t.Args[0].K == Num {
		c, t = t.Args[0].V, t.Args[1]
	}
	if neg {
		c = rneg(c)
	}
	if t.K == Func && t.Name == "sqrt" && !containsSqrt(t.Args[0]) {
		return c, t.Args[0], true
	}
	if t.K == Pow && t.Args[1].K == Num && req(t.Args[1].V, big.NewRat(1, 2)) && !containsSqrt(t.Args[0]) {
		return c, t.Args[0], true
	}
	return nil, nil, false
}

func (s *solver) solveSqrt() ([]*Expr, bool, error) {
	v := s.v
	e := s.eqs[0]
	lt, rt := termsOf(e[0]), termsOf(e[1])
	count := func(ts []*Expr) (int, int) {
		n, idx := 0, -1
		for i, t := range ts {
			if isSqrtTerm(t, v) {
				n++
				idx = i
			}
		}
		return n, idx
	}
	nl, il := count(lt)
	nr, ir := count(rt)
	if nl+nr > 2 || nl > 1 || nr > 1 {
		return nil, false, refusal{"I can only solve equations with one square root on each side"}
	}
	if nl == 0 {
		s.push("same", "equiv", "swap the two sides", []eqn{{e[1], e[0]}}, nil)
		lt, rt, nl, il, nr, ir = rt, lt, nr, ir, nl, il
		e = s.eqs[0]
	}
	// isolate the root on the left
	if len(lt) > 1 {
		var others []*Expr
		for i, t := range lt {
			if i != il {
				others = append(others, t)
			}
		}
		newR := AddE(append(append([]*Expr{}, rt...), negateAll(others)...)...)
		if c, err := Canon(newR, CanonOpts{}); err == nil && nr == 0 {
			newR = c
		}
		s.push("same", "equiv", "isolate the square root: move "+Plain(AddE(others...))+" to the right side",
			[]eqn{{lt[il], newR}}, nil)
		lt, rt = []*Expr{lt[il]}, termsOf(newR)
		_, ir = count(rt)
	}
	c, u, ok := splitCoefSqrt(lt[0])
	if !ok {
		return nil, false, refusal{"the square root is not in a form I can isolate"}
	}
	R := AddE(rt...)
	if !risInt(c, 1) {
		nr := R
		if cc, err := Canon(DivE(R, NumR(c)), CanonOpts{}); err == nil {
			nr = cc
		}
		why := "divide both sides by " + c.RatString()
		if risInt(c, -1) {
			why = "multiply both sides by -1"
		}
		s.push("same", "equiv", why, []eqn{{FuncE("sqrt", u), nr}}, nil)
		R = nr
		rt = termsOf(R)
	}
	isolated := eqn{FuncE("sqrt", u), R}
	// square both sides
	var newR *Expr
	if c2, u2, ok := splitCoefSqrt(R); ok && len(rt) == 1 {
		newR = MulE(NumR(rmul(c2, c2)), u2)
		if risInt(c2, 1) || risInt(c2, -1) {
			newR = u2
		}
	} else if nr == 0 || len(rt) == 1 {
		if R.K == Num || R.K == Var {
			newR = PowE(R, NumI(2))
			if R.K == Num {
				newR = NumR(rmul(R.V, R.V))
			}
		} else {
			newR = PowE(R, NumI(2))
		}
	} else {
		return nil, false, refusal{"after isolating, the other side still has a square root with other terms"}
	}
	if containsSqrt(newR) && !(R.K == Func) {
		return nil, false, refusal{"the other side still contains a square root after squaring"}
	}
	s.push("square", "implies", "square both sides (this can add false solutions, so each one is checked at the end)",
		[]eqn{{u, newR}}, nil)
	sols, all, err := s.polyStage()
	if err != nil {
		return nil, false, err
	}
	if all {
		return nil, false, refusal{"after squaring every number works; checking all of them is not supported"}
	}
	var keep []*Expr
	for _, r := range sols {
		ok, lv, rv := checkCandidate(s.orig, v, r)
		if ok {
			s.push("note", "equiv", fmt.Sprintf("check %s = %s in the original equation: both sides equal %s", v, Plain(r), lv), s.eqs, nil)
			keep = append(keep, r)
			continue
		}
		var to []eqn
		for _, q := range s.eqs {
			if Plain(q[1]) != Plain(r) {
				to = append(to, q)
			}
		}
		why := fmt.Sprintf("check %s = %s in the original equation: the left side is %s but the right side is %s, so it is a false solution; reject it", v, Plain(r), lv, rv)
		if lv == "" {
			why = fmt.Sprintf("check %s = %s in the original equation: it is not defined there, so reject it", v, Plain(r))
		}
		s.push("reject", "equiv", why, to, nil)
	}
	_ = isolated
	if keep == nil {
		keep = []*Expr{}
	}
	return keep, false, nil
}

func negateAll(ts []*Expr) []*Expr {
	out := make([]*Expr, len(ts))
	for i, t := range ts {
		out[i] = negate(t)
	}
	return out
}

// checkCandidate substitutes r into the original equation and decides exactly (or with
// 256-bit arithmetic for nested radicals) whether both sides agree.
func checkCandidate(e eqn, v string, r *Expr) (bool, string, string) {
	L := Subst(e[0], v, r)
	R := Subst(e[1], v, r)
	lc, err1 := Canon(L, CanonOpts{})
	rc, err2 := Canon(R, CanonOpts{})
	if err1 != nil || err2 != nil {
		return false, "", ""
	}
	lv, rv := Plain(lc), Plain(rc)
	if d, err := Canon(AddE(lc, NegE(rc)), CanonOpts{}); err == nil && d.IsZero() {
		return true, lv, rv
	}
	lf, ok1 := evalBig(lc)
	rf, ok2 := evalBig(rc)
	if !ok1 || !ok2 {
		return false, lv, rv
	}
	diff := new(big.Float).Sub(lf, rf)
	tol := new(big.Float).SetMantExp(big.NewFloat(1), -150)
	if diff.Abs(diff).Cmp(tol) < 0 {
		return true, lv, rv
	}
	return false, lv, rv
}

// evalBig evaluates a constant expression (numbers, + - * /, integer powers, sqrt) at 256 bits.
func evalBig(e *Expr) (*big.Float, bool) {
	const prec = 256
	switch e.K {
	case Num:
		return new(big.Float).SetPrec(prec).SetRat(e.V), true
	case Add:
		s := new(big.Float).SetPrec(prec)
		for _, a := range e.Args {
			x, ok := evalBig(a)
			if !ok {
				return nil, false
			}
			s.Add(s, x)
		}
		return s, true
	case Mul:
		s := new(big.Float).SetPrec(prec).SetInt64(1)
		for _, a := range e.Args {
			x, ok := evalBig(a)
			if !ok {
				return nil, false
			}
			s.Mul(s, x)
		}
		return s, true
	case Neg:
		x, ok := evalBig(e.Args[0])
		if !ok {
			return nil, false
		}
		return x.Neg(x), true
	case Div:
		a, ok1 := evalBig(e.Args[0])
		b, ok2 := evalBig(e.Args[1])
		if !ok1 || !ok2 || b.Sign() == 0 {
			return nil, false
		}
		return a.Quo(a, b), true
	case Pow:
		if e.Args[1].K == Num && e.Args[1].V.IsInt() && e.Args[1].V.Num().IsInt64() {
			n := e.Args[1].V.Num().Int64()
			b, ok := evalBig(e.Args[0])
			if !ok || n < 0 || n > 64 {
				return nil, false
			}
			s := new(big.Float).SetPrec(prec).SetInt64(1)
			for i := int64(0); i < n; i++ {
				s.Mul(s, b)
			}
			return s, true
		}
	case Func:
		if e.Name == "sqrt" {
			a, ok := evalBig(e.Args[0])
			if !ok || a.Sign() < 0 {
				return nil, false
			}
			return a.Sqrt(a), true
		}
	}
	return nil, false
}
