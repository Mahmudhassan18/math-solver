package engine

import (
	"math"
	"math/big"
	"sort"
)

func pow(a, b float64) float64 { return math.Pow(a, b) }

// up is a polynomial in one variable with rational coefficients, low -> high.
type up []*big.Rat

func (p up) deg() int {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i].Sign() != 0 {
			return i
		}
	}
	return -1
}

func (p up) trim() up {
	d := p.deg()
	return p[:d+1]
}

func (p up) lead() *big.Rat { return p[p.deg()] }

func (p up) eval(x *big.Rat) *big.Rat {
	s := ri(0)
	for i := p.deg(); i >= 0; i-- {
		s = radd(rmul(s, x), p[i])
	}
	return s
}

func toUP(p poly, v string) (up, bool) {
	var out up
	for _, m := range p {
		if m.rad != 1 {
			return nil, false
		}
		d := 0
		for _, f := range m.fs {
			if f.e.K != Var || f.e.Name != v {
				return nil, false
			}
			d = f.exp
		}
		for len(out) <= d {
			out = append(out, ri(0))
		}
		out[d] = radd(out[d], m.c)
	}
	return out, true
}

func fromUP(p up, v string) poly {
	var out poly
	for i, c := range p {
		if c.Sign() == 0 {
			continue
		}
		m := mono{c: rcopy(c), rad: 1}
		if i > 0 {
			m.fs = []factor{{v, VarE(v), i}}
		}
		out = append(out, m)
	}
	return normPoly(out)
}

func upDivMod(a, b up) (up, up) {
	a, b = a.trim(), b.trim()
	r := make(up, len(a))
	for i := range a {
		r[i] = rcopy(a[i])
	}
	db := b.deg()
	if a.deg() < db {
		return up{ri(0)}, r
	}
	q := make(up, a.deg()-db+1)
	for i := range q {
		q[i] = ri(0)
	}
	for r.deg() >= db && r.deg() >= 0 {
		d := r.deg()
		c := rquo(r[d], b[db])
		q[d-db] = c
		for i := 0; i <= db; i++ {
			r[i+d-db] = rsub(r[i+d-db], rmul(c, b[i]))
		}
		r = r.trim()
		if len(r) == 0 {
			r = up{ri(0)}
		}
	}
	return q, r
}

func upGCD(a, b up) up {
	a, b = a.trim(), b.trim()
	for b.deg() >= 0 {
		_, r := upDivMod(a, b)
		a, b = b, r.trim()
	}
	if a.deg() < 0 {
		return up{ri(1)}
	}
	l := a.lead()
	out := make(up, len(a))
	for i := range a {
		out[i] = rquo(a[i], l)
	}
	return out
}

// intCoeffs scales p to primitive integer coefficients with positive leading coefficient;
// returns the scaled poly and the content c with p = c * scaled.
func intCoeffs(p up) (up, *big.Rat) {
	p = p.trim()
	l := big.NewInt(1)
	for _, c := range p {
		l = lcm(l, c.Denom())
	}
	g := big.NewInt(0)
	for _, c := range p {
		n := new(big.Int).Mul(c.Num(), new(big.Int).Quo(l, c.Denom()))
		g.GCD(nil, nil, g, new(big.Int).Abs(n))
	}
	content := new(big.Rat).SetFrac(g, l)
	if p.lead().Sign() < 0 {
		content = rneg(content)
	}
	out := make(up, len(p))
	for i, c := range p {
		out[i] = rquo(c, content)
	}
	return out, content
}

func divisors(n *big.Int) []int64 {
	if !n.IsInt64() {
		return nil
	}
	x := n.Int64()
	if x < 0 {
		x = -x
	}
	if x == 0 || x > 1e12 {
		return nil
	}
	var out []int64
	for i := int64(1); i*i <= x; i++ {
		if i > 1000000 {
			return nil
		}
		if x%i == 0 {
			out = append(out, i)
			if i*i != x {
				out = append(out, x/i)
			}
		}
	}
	return out
}

// linFactor is (a x + b)^mult with integer a > 0, b.
type linFactor struct {
	a, b *big.Rat
	mult int
}

// root of the linear factor
func (l linFactor) root() *big.Rat { return rneg(rquo(l.b, l.a)) }

// factorUP splits p = content * prod(linear^mult) * rest with rational roots only.
func factorUP(p up) (content *big.Rat, lins []linFactor, rest up) {
	p = p.trim()
	ip, content := intCoeffs(p)
	rest = ip
	add := func(a, b *big.Rat) {
		for i := range lins {
			if req(lins[i].a, a) && req(lins[i].b, b) {
				lins[i].mult++
				return
			}
		}
		lins = append(lins, linFactor{a, b, 1})
	}
	for rest.deg() >= 1 && rest[0].Sign() == 0 {
		add(ri(1), ri(0))
		rest = rest[1:]
	}
	if rest.deg() >= 1 {
		ps := divisors(rest[0].Num())
		qs := divisors(rest.lead().Num())
		for _, a := range ps {
			for _, b := range qs {
				for _, s := range []int64{1, -1} {
					cand := big.NewRat(s*a, b)
					for rest.deg() >= 1 && rest.eval(cand).Sign() == 0 {
						// factor (b x - s a)
						add(ri(b), ri(-s*a))
						q, _ := upDivMod(rest, up{ri(-s * a), ri(b)})
						rest = q
					}
				}
			}
		}
	}
	sort.SliceStable(lins, func(i, j int) bool { return lins[i].root().Cmp(lins[j].root()) < 0 })
	return content, lins, rest
}

// rationalRoots returns the distinct rational roots of p and whether p has no other real roots.
func rationalRoots(p up) ([]*big.Rat, bool) {
	_, lins, rest := factorUP(p)
	var roots []*big.Rat
	for _, l := range lins {
		roots = append(roots, l.root())
	}
	return roots, !hasRealRoots(rest)
}

// hasRealRoots: conservative (true if it cannot rule real roots out) for rest polys.
func hasRealRoots(p up) bool {
	d := p.deg()
	if d <= 0 {
		return false
	}
	if d == 2 {
		disc := rsub(rmul(p[1], p[1]), rmul(ri(4), rmul(p[2], p[0])))
		return disc.Sign() >= 0
	}
	if d%2 == 1 {
		return true
	}
	// even degree: check positivity by sampling is not proof; be conservative
	return true
}

func linExpr(l linFactor, v string) *Expr {
	x := VarE(v)
	var t *Expr = x
	if !risInt(l.a, 1) {
		t = MulE(NumR(l.a), x)
	}
	if l.b.Sign() == 0 {
		return t
	}
	return AddE(t, NumR(l.b))
}

// factorExpr writes p as content * (a x + b)^k ... * rest.
func factorExpr(p up, v string) *Expr {
	content, lins, rest := factorUP(p)
	var fs []*Expr
	if rest.deg() > 0 {
		re := polyToExpr(fromUP(rest, v))
		fs = append(fs, re)
	}
	for _, l := range lins {
		le := linExpr(l, v)
		if l.mult > 1 {
			fs = append(fs, PowE(le, NumI(int64(l.mult))))
		} else {
			fs = append(fs, le)
		}
	}
	// put a lone x factor first: x(x - 3)
	sort.SliceStable(fs, func(i, j int) bool {
		return isVarPow(fs[i]) && !isVarPow(fs[j])
	})
	if rest.deg() <= 0 && len(rest) > 0 {
		content = rmul(content, rest[0])
	}
	if len(fs) == 0 {
		return NumR(content)
	}
	if risInt(content, 1) {
		return MulE(fs...)
	}
	if risInt(content, -1) {
		return NegE(MulE(fs...))
	}
	return MulE(append([]*Expr{NumR(content)}, fs...)...)
}
