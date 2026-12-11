package engine

import (
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strings"
)

// ---------------------------------------------------------------------------
// Generalised polynomials: sums of monomials c * sqrt(rad) * atom1^k1 * ...
// where atoms are variables, e, pi, or function applications kept whole.
// A rational form rf is n/d with n, d such polynomials.

type factor struct {
	key string
	e   *Expr
	exp int
}

type mono struct {
	c   *big.Rat
	rad int64 // squarefree integer under a square root; 1 = none
	fs  []factor
}

type poly []mono

type rf struct{ n, d poly }

// CanonOpts controls what the canonical form expands.
type CanonOpts struct {
	// Tidy keeps powers of sums such as (2x + 1)^4 unexpanded (used for derivatives).
	Tidy bool
}

// ErrUndefined is returned for things like division by zero or sqrt(-4).
var ErrUndefined = errors.New("undefined")

func undefinedf(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrUndefined, fmt.Sprintf(format, a...))
}

func (m mono) key() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d", m.rad)
	for _, f := range m.fs {
		fmt.Fprintf(&b, "|%s^%d", f.key, f.exp)
	}
	return b.String()
}

func (m mono) isConst() bool { return len(m.fs) == 0 }

func (m mono) varDeg() int {
	d := 0
	for _, f := range m.fs {
		if f.e.K == Var {
			d += f.exp
		}
	}
	return d
}

func gcd64(a, b int64) int64 {
	if a < 0 {
		a = -a
	}
	if b < 0 {
		b = -b
	}
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func monoMul(a, b mono) mono {
	c := rmul(a.c, b.c)
	g := gcd64(a.rad, b.rad)
	rad := (a.rad / g) * (b.rad / g)
	c = rmul(c, ri(g))
	fs := make([]factor, 0, len(a.fs)+len(b.fs))
	i, j := 0, 0
	for i < len(a.fs) || j < len(b.fs) {
		switch {
		case j >= len(b.fs) || (i < len(a.fs) && a.fs[i].key < b.fs[j].key):
			fs = append(fs, a.fs[i])
			i++
		case i >= len(a.fs) || b.fs[j].key < a.fs[i].key:
			fs = append(fs, b.fs[j])
			j++
		default:
			e := a.fs[i].exp + b.fs[j].exp
			if e != 0 {
				fs = append(fs, factor{a.fs[i].key, a.fs[i].e, e})
			}
			i++
			j++
		}
	}
	return combineExp(mono{c: c, rad: rad, fs: fs})
}

// isEPow: e or e^X
func isEPow(e *Expr) (*Expr, bool) {
	if e.K == Const && e.Name == "e" {
		return NumI(1), true
	}
	if e.K == Pow && e.Args[0].K == Const && e.Args[0].Name == "e" {
		return e.Args[1], true
	}
	return nil, false
}

// combineExp merges e^a * e^b into e^(a + b).
func combineExp(m mono) mono {
	var exps []*Expr
	var rest []factor
	for _, f := range m.fs {
		if x, ok := isEPow(f.e); ok {
			exps = append(exps, MulE(NumI(int64(f.exp)), x))
		} else {
			rest = append(rest, f)
		}
	}
	if len(exps) < 2 {
		return m
	}
	sum, err := Canon(AddE(exps...), CanonOpts{})
	if err != nil {
		return m
	}
	var nf factor
	switch {
	case sum.IsZero():
		return mono{c: m.c, rad: m.rad, fs: rest}
	case sum.IsInt() && sum.V.Sign() > 0 && sum.V.Num().IsInt64():
		ce := ConstE("e")
		nf = factor{Plain(ce), ce, int(sum.V.Num().Int64())}
	default:
		pe := PowE(ConstE("e"), sum)
		nf = factor{Plain(pe), pe, 1}
	}
	fs := append([]factor{}, rest...)
	inserted := false
	for i, f := range fs {
		if nf.key < f.key {
			fs = append(fs[:i], append([]factor{nf}, fs[i:]...)...)
			inserted = true
			break
		}
	}
	if !inserted {
		fs = append(fs, nf)
	}
	return mono{c: m.c, rad: m.rad, fs: fs}
}

func varExps(m mono) map[string]int {
	out := map[string]int{}
	for _, f := range m.fs {
		if f.e.K == Var {
			out[f.e.Name] += f.exp
		}
	}
	return out
}

func monoLess(a, b mono) bool {
	da, db := a.varDeg(), b.varDeg()
	if da != db {
		return da > db
	}
	ea, eb := varExps(a), varExps(b)
	names := []string{}
	for k := range ea {
		names = append(names, k)
	}
	for k := range eb {
		if _, ok := ea[k]; !ok {
			names = append(names, k)
		}
	}
	sortStrings(names)
	for _, k := range names {
		if ea[k] != eb[k] {
			return ea[k] > eb[k]
		}
	}
	ca, cb := a.isConst(), b.isConst()
	if ca != cb {
		return !ca
	}
	if (a.rad == 1) != (b.rad == 1) {
		return a.rad == 1
	}
	return a.key() < b.key()
}

func normPoly(p poly) poly {
	idx := map[string]int{}
	var out poly
	for _, m := range p {
		if m.c.Sign() == 0 {
			continue
		}
		k := m.key()
		if i, ok := idx[k]; ok {
			out[i].c = radd(out[i].c, m.c)
		} else {
			idx[k] = len(out)
			out = append(out, mono{c: rcopy(m.c), rad: m.rad, fs: m.fs})
		}
	}
	res := out[:0]
	for _, m := range out {
		if m.c.Sign() != 0 {
			res = append(res, m)
		}
	}
	sort.SliceStable(res, func(i, j int) bool { return monoLess(res[i], res[j]) })
	return res
}

func polyAdd(a, b poly) poly {
	return normPoly(append(append(poly{}, a...), b...))
}
func polyNeg(a poly) poly {
	out := make(poly, len(a))
	for i, m := range a {
		out[i] = mono{c: rneg(m.c), rad: m.rad, fs: m.fs}
	}
	return out
}
func polyMul(a, b poly) poly {
	var out poly
	for _, x := range a {
		for _, y := range b {
			out = append(out, monoMul(x, y))
		}
	}
	return reduceSqrt(normPoly(out))
}
func polyScale(a poly, c *big.Rat) poly {
	return polyMul(a, poly{constMono(c)})
}
func constMono(c *big.Rat) mono { return mono{c: rcopy(c), rad: 1} }
func polyConst(c *big.Rat) poly {
	if c.Sign() == 0 {
		return nil
	}
	return poly{constMono(c)}
}
func polyAtom(e *Expr, exp int) poly {
	return poly{{c: ri(1), rad: 1, fs: []factor{{Plain(e), e, exp}}}}
}
func polyIsZero(a poly) bool { return len(a) == 0 }
func polyEqual(a, b poly) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].key() != b[i].key() || !req(a[i].c, b[i].c) {
			return false
		}
	}
	return true
}
func polyIsOne(a poly) bool {
	return len(a) == 1 && a[0].isConst() && a[0].rad == 1 && risInt(a[0].c, 1)
}

// polyConstValue: the rational value if a is a plain rational constant.
func polyConstValue(a poly) (*big.Rat, bool) {
	if len(a) == 0 {
		return ri(0), true
	}
	if len(a) == 1 && a[0].isConst() && a[0].rad == 1 {
		return a[0].c, true
	}
	return nil, false
}

// polyIsNumeric: no atoms at all (rationals and numeric square roots only).
func polyIsNumeric(a poly) bool {
	for _, m := range a {
		if !m.isConst() {
			return false
		}
	}
	return true
}

func polyPow(a poly, n int) poly {
	res := polyConst(ri(1))
	for i := 0; i < n; i++ {
		res = polyMul(res, a)
	}
	return res
}

// reduceSqrt rewrites sqrt(A)^k with k >= 2 as A^(k/2) * sqrt(A)^(k%2).
func reduceSqrt(p poly) poly {
	changed := false
	var out poly
	for _, m := range p {
		idx := -1
		for i, f := range m.fs {
			if f.e.K == Func && f.e.Name == "sqrt" && f.exp >= 2 {
				idx = i
				break
			}
		}
		if idx < 0 {
			out = append(out, m)
			continue
		}
		arg, err := toRF(m.fs[idx].e.Args[0], CanonOpts{})
		if err != nil || !polyIsOne(arg.d) {
			out = append(out, m)
			continue
		}
		changed = true
		f := m.fs[idx]
		rest := mono{c: m.c, rad: m.rad}
		for i, g := range m.fs {
			if i != idx {
				rest.fs = append(rest.fs, g)
			}
		}
		if f.exp%2 == 1 {
			rest = monoMul(rest, mono{c: ri(1), rad: 1, fs: []factor{{f.key, f.e, 1}}})
		}
		out = append(out, polyMul(poly{rest}, polyPow(arg.n, f.exp/2))...)
	}
	if !changed {
		return p
	}
	return normPoly(out)
}

// ---------------------------------------------------------------------------
// rational forms

func rfConst(c *big.Rat) rf { return rf{polyConst(c), polyConst(ri(1))} }
func rfPoly(p poly) rf      { return rf{p, polyConst(ri(1))} }

func rfAdd(a, b rf) rf {
	if polyEqual(a.d, b.d) {
		return rf{polyAdd(a.n, b.n), a.d}
	}
	return rf{polyAdd(polyMul(a.n, b.d), polyMul(b.n, a.d)), polyMul(a.d, b.d)}
}
func rfMul(a, b rf) rf { return rf{polyMul(a.n, b.n), polyMul(a.d, b.d)} }
func rfNeg(a rf) rf    { return rf{polyNeg(a.n), a.d} }
func rfInv(a rf) (rf, error) {
	if polyIsZero(a.n) {
		return rf{}, undefinedf("division by zero")
	}
	return rf{a.d, a.n}, nil
}

// toRF converts an expression to a (normalised) rational form.
func toRF(e *Expr, o CanonOpts) (rf, error) {
	r, err := toRFraw(e, o)
	if err != nil {
		return rf{}, err
	}
	return rfNormalize(r), nil
}

func toRFraw(e *Expr, o CanonOpts) (rf, error) {
	switch e.K {
	case Num:
		return rfConst(e.V), nil
	case Var, Const:
		return rfPoly(polyAtom(e, 1)), nil
	case Add:
		acc := rfConst(ri(0))
		for _, a := range e.Args {
			r, err := toRFraw(a, o)
			if err != nil {
				return rf{}, err
			}
			acc = rfAdd(acc, r)
		}
		return acc, nil
	case Mul:
		acc := rfConst(ri(1))
		for _, a := range e.Args {
			r, err := toRFraw(a, o)
			if err != nil {
				return rf{}, err
			}
			acc = rfMul(acc, r)
		}
		return acc, nil
	case Neg:
		r, err := toRFraw(e.Args[0], o)
		if err != nil {
			return rf{}, err
		}
		return rfNeg(r), nil
	case Div:
		a, err := toRFraw(e.Args[0], o)
		if err != nil {
			return rf{}, err
		}
		b, err := toRF(e.Args[1], o)
		if err != nil {
			return rf{}, err
		}
		bi, err := rfInv(b)
		if err != nil {
			return rf{}, err
		}
		return rfMul(a, bi), nil
	case Pow:
		return powRF(e, o)
	case Func:
		return funcRF(e, o)
	case Deriv:
		return rf{}, fmt.Errorf("cannot simplify an unevaluated derivative")
	}
	return rf{}, fmt.Errorf("unknown expression")
}

func rfIntPow(b rf, n int) (rf, error) {
	if n < 0 {
		inv, err := rfInv(b)
		if err != nil {
			return rf{}, undefinedf("0 to a negative power")
		}
		b, n = inv, -n
	}
	if n == 0 {
		if polyIsZero(b.n) {
			return rf{}, undefinedf("0^0")
		}
		return rfConst(ri(1)), nil
	}
	return rf{polyPow(b.n, n), polyPow(b.d, n)}, nil
}

func powRF(e *Expr, o CanonOpts) (rf, error) {
	base, ex := e.Args[0], e.Args[1]
	xr, err := toRF(ex, o)
	if err != nil {
		return rf{}, err
	}
	B, err := toRF(base, o)
	if err != nil {
		return rf{}, err
	}
	if xv, ok := rfConstValue(xr); ok {
		if xv.IsInt() {
			if !xv.Num().IsInt64() || xv.Num().Int64() > 64 || xv.Num().Int64() < -64 {
				return rf{}, fmt.Errorf("exponent too large")
			}
			n := int(xv.Num().Int64())
			if n == 1 {
				return B, nil
			}
			bigSum := polyIsOne(B.d) && len(B.n) >= 2 && !polyIsNumeric(B.n)
			if bigSum && (o.Tidy || n > 6 || n < -6 || (n < 0 && len(B.n) > 1 && o.Tidy)) {
				be := polyToExpr(B.n)
				if n > 0 {
					return rfPoly(polyAtom(be, n)), nil
				}
				return rf{polyConst(ri(1)), polyAtom(be, -n)}, nil
			}
			return rfIntPow(B, n)
		}
		// fractional exponent p/q
		p := xv.Num().Int64()
		q := xv.Denom().Int64()
		if bv, ok := rfConstValue(B); ok {
			if r, ok := exactRoot(bv, q); ok {
				return rfIntPow(rfConst(r), int(p))
			}
			if q == 2 && bv.Sign() > 0 {
				s, err := sqrtRF(bv)
				if err != nil {
					return rf{}, err
				}
				return rfIntPow(s, int(p))
			}
		}
		be := rfToExpr(B)
		if q == 2 {
			atom := FuncE("sqrt", be)
			if p > 0 {
				return rfPoly(polyAtom(atom, int(p))), nil
			}
			return rf{polyConst(ri(1)), polyAtom(atom, int(-p))}, nil
		}
		atom := PowE(be, NumF(1, q))
		if p > 0 {
			return rfPoly(polyAtom(atom, int(p))), nil
		}
		return rf{polyConst(ri(1)), polyAtom(atom, int(-p))}, nil
	}
	be, xe := rfToExpr(B), rfToExpr(xr)
	if be.K == Const && be.Name == "e" && xe.K == Func && xe.Name == "ln" {
		// e^(ln u) = u only for u > 0: keep as a power
	}
	return rfPoly(polyAtom(PowE(be, xe), 1)), nil
}

func rfConstValue(r rf) (*big.Rat, bool) {
	n, ok1 := polyConstValue(r.n)
	d, ok2 := polyConstValue(r.d)
	if !ok1 || !ok2 || d.Sign() == 0 {
		return nil, false
	}
	return rquo(n, d), true
}

// exactRoot returns the q-th root of r if it is rational (real root for odd q).
func exactRoot(r *big.Rat, q int64) (*big.Rat, bool) {
	if r.Sign() < 0 {
		if q%2 == 0 {
			return nil, false
		}
		x, ok := exactRoot(rneg(r), q)
		if !ok {
			return nil, false
		}
		return rneg(x), true
	}
	n, ok1 := intRoot(r.Num(), q)
	d, ok2 := intRoot(r.Denom(), q)
	if !ok1 || !ok2 {
		return nil, false
	}
	return new(big.Rat).SetFrac(n, d), true
}

func intRoot(n *big.Int, q int64) (*big.Int, bool) {
	if n.Sign() == 0 {
		return big.NewInt(0), true
	}
	f, _ := new(big.Float).SetInt(n).Float64()
	guess := int64(0)
	if q == 2 {
		r := new(big.Int).Sqrt(n)
		if new(big.Int).Mul(r, r).Cmp(n) == 0 {
			return r, true
		}
		return nil, false
	}
	guess = int64(pow(f, 1/float64(q)) + 0.5)
	for g := guess - 1; g <= guess+1; g++ {
		if g < 0 {
			continue
		}
		x := new(big.Int).Exp(big.NewInt(g), big.NewInt(q), nil)
		if x.Cmp(n) == 0 {
			return big.NewInt(g), true
		}
	}
	return nil, false
}

// sqrtRF: exact sqrt of a non-negative rational as k*sqrt(m)/d.
func sqrtRF(v *big.Rat) (rf, error) {
	if v.Sign() < 0 {
		return rf{}, undefinedf("square root of a negative number")
	}
	if v.Sign() == 0 {
		return rfConst(ri(0)), nil
	}
	n := new(big.Int).Mul(v.Num(), v.Denom())
	if !n.IsInt64() {
		return rf{}, fmt.Errorf("number too large")
	}
	k, m, ok := squareSplit(n.Int64())
	if !ok {
		return rf{}, fmt.Errorf("number too large")
	}
	c := new(big.Rat).SetFrac(big.NewInt(k), v.Denom())
	return rfPoly(poly{{c: c, rad: m}}), nil
}

// squareSplit: n = k^2 * m with m squarefree.
func squareSplit(n int64) (k, m int64, ok bool) {
	k, m = 1, 1
	for p := int64(2); p*p <= n; p++ {
		if p > 2000000 {
			return 0, 0, false
		}
		for n%(p*p) == 0 {
			n /= p * p
			k *= p
		}
		if n%p == 0 {
			n /= p
			m *= p
		}
	}
	return k, m * n, true
}

func funcRF(e *Expr, o CanonOpts) (rf, error) {
	args := make([]*Expr, len(e.Args))
	vals := make([]rf, len(e.Args))
	for i, a := range e.Args {
		r, err := toRF(a, o)
		if err != nil {
			return rf{}, err
		}
		vals[i] = r
		args[i] = rfToExpr(r)
	}
	a := args[0]
	av, aconst := rfConstValue(vals[0])
	switch e.Name {
	case "sqrt":
		if aconst {
			return sqrtRF(av)
		}
	case "ln":
		if aconst && risInt(av, 1) {
			return rfConst(ri(0)), nil
		}
		if aconst && av.Sign() <= 0 {
			return rf{}, undefinedf("ln of a number <= 0")
		}
		if a.K == Const && a.Name == "e" {
			return rfConst(ri(1)), nil
		}
		if a.K == Pow && a.Args[0].K == Const && a.Args[0].Name == "e" {
			return toRF(a.Args[1], o)
		}
	case "log":
		base := ri(10)
		bconst := true
		if len(args) == 2 {
			base, bconst = rfConstValue(vals[1])
		}
		if aconst && av.Sign() <= 0 {
			return rf{}, undefinedf("log of a number <= 0")
		}
		if aconst && bconst && base.Sign() > 0 && !risInt(base, 1) {
			for k := int64(-12); k <= 12; k++ {
				if req(rpowInt(base, k), av) {
					return rfConst(ri(k)), nil
				}
			}
		}
		if len(args) == 2 && Plain(args[0]) == Plain(args[1]) {
			return rfConst(ri(1)), nil
		}
	case "sin", "tan":
		if aconst && av.Sign() == 0 {
			return rfConst(ri(0)), nil
		}
		if a.K == Const && a.Name == "pi" {
			return rfConst(ri(0)), nil
		}
	case "cos":
		if aconst && av.Sign() == 0 {
			return rfConst(ri(1)), nil
		}
		if a.K == Const && a.Name == "pi" {
			return rfConst(ri(-1)), nil
		}
	}
	return rfPoly(polyAtom(FuncE(e.Name, args...), 1)), nil
}

// ---------------------------------------------------------------------------
// normalisation of n/d

func rfNormalize(r rf) rf {
	if polyIsZero(r.n) {
		return rfConst(ri(0))
	}
	// rationalise numeric radicals in the denominator
	for i := 0; i < 8 && polyIsNumeric(r.d) && hasRad(r.d); i++ {
		c := conjugate(r.d)
		r = rf{polyMul(r.n, c), polyMul(r.d, c)}
	}
	// cancel the common atom powers
	r = cancelMonomial(r)
	// cancel a common polynomial factor in one variable
	if v, ok := singleVar(r.n, r.d); ok {
		un, ok1 := toUP(r.n, v)
		ud, ok2 := toUP(r.d, v)
		if ok1 && ok2 && ud.deg() > 0 {
			g := upGCD(un, ud)
			if g.deg() > 0 {
				qn, _ := upDivMod(un, g)
				qd, _ := upDivMod(ud, g)
				r = rf{fromUP(qn, v), fromUP(qd, v)}
			}
		}
	}
	// integer coefficients, positive leading denominator
	l := big.NewInt(1)
	g := big.NewInt(0)
	for _, p := range []poly{r.n, r.d} {
		for _, m := range p {
			l = lcm(l, m.c.Denom())
		}
	}
	for _, p := range []poly{r.n, r.d} {
		for _, m := range p {
			num := new(big.Int).Mul(m.c.Num(), new(big.Int).Quo(l, m.c.Denom()))
			g = new(big.Int).GCD(nil, nil, new(big.Int).Abs(g), new(big.Int).Abs(num))
		}
	}
	scale := new(big.Rat).SetFrac(l, g)
	if len(r.d) > 0 && r.d[0].c.Sign() < 0 {
		scale = rneg(scale)
	}
	r = rf{polyScale(r.n, scale), polyScale(r.d, scale)}
	if dv, ok := polyConstValue(r.d); ok {
		return rf{polyScale(r.n, new(big.Rat).Inv(dv)), polyConst(ri(1))}
	}
	return r
}

func lcm(a, b *big.Int) *big.Int {
	g := new(big.Int).GCD(nil, nil, a, b)
	return new(big.Int).Mul(a, new(big.Int).Quo(b, g))
}

func hasRad(p poly) bool {
	for _, m := range p {
		if m.rad != 1 {
			return true
		}
	}
	return false
}

// conjugate flips the sign of terms containing sqrt(prime) for one prime dividing some radical.
func conjugate(p poly) poly {
	var prime int64
	for _, m := range p {
		if m.rad != 1 {
			for q := int64(2); q <= m.rad; q++ {
				if m.rad%q == 0 {
					prime = q
					break
				}
			}
			break
		}
	}
	out := make(poly, len(p))
	for i, m := range p {
		c := m.c
		if m.rad%prime == 0 {
			c = rneg(c)
		}
		out[i] = mono{c: c, rad: m.rad, fs: m.fs}
	}
	return out
}

func cancelMonomial(r rf) rf {
	all := append(append(poly{}, r.n...), r.d...)
	if len(all) == 0 {
		return r
	}
	minExp := map[string]int{}
	for i, m := range all {
		cur := map[string]int{}
		for _, f := range m.fs {
			cur[f.key] = f.exp
		}
		if i == 0 {
			minExp = cur
			continue
		}
		for k, e := range minExp {
			if ce, ok := cur[k]; !ok {
				delete(minExp, k)
			} else if ce < e {
				minExp[k] = ce
			}
		}
	}
	if len(minExp) == 0 {
		return r
	}
	strip := func(p poly) poly {
		out := make(poly, len(p))
		for i, m := range p {
			var fs []factor
			for _, f := range m.fs {
				if e, ok := minExp[f.key]; ok {
					if f.exp-e > 0 {
						fs = append(fs, factor{f.key, f.e, f.exp - e})
					}
				} else {
					fs = append(fs, f)
				}
			}
			out[i] = mono{c: m.c, rad: m.rad, fs: fs}
		}
		return normPoly(out)
	}
	return rf{strip(r.n), strip(r.d)}
}

// singleVar: the only atom used by n and d is one variable (and no radicals).
func singleVar(ps ...poly) (string, bool) {
	v := ""
	for _, p := range ps {
		for _, m := range p {
			if m.rad != 1 {
				return "", false
			}
			for _, f := range m.fs {
				if f.e.K != Var {
					return "", false
				}
				if v == "" {
					v = f.e.Name
				} else if v != f.e.Name {
					return "", false
				}
			}
		}
	}
	return v, v != ""
}

// ---------------------------------------------------------------------------
// back to expressions

func monoToExpr(m mono, withSign bool) *Expr {
	var fs []*Expr
	var others []*Expr
	for _, f := range m.fs {
		var x *Expr
		switch {
		case f.exp == 1:
			x = f.e
		case f.e.K == Pow && f.e.Args[1].K == Num:
			x = PowE(f.e.Args[0], NumR(rmul(f.e.Args[1].V, ri(int64(f.exp)))))
		default:
			x = PowE(f.e, NumI(int64(f.exp)))
		}
		if f.e.K == Var {
			fs = append(fs, x)
		} else {
			others = append(others, x)
		}
	}
	if m.rad != 1 {
		others = append([]*Expr{FuncE("sqrt", NumI(m.rad))}, others...)
	}
	body := append(fs, others...)
	c := m.c
	neg := c.Sign() < 0
	a := rabs(c)
	var res *Expr
	num := new(big.Rat).SetInt(a.Num())
	den := new(big.Rat).SetInt(a.Denom())
	if len(body) == 0 {
		res = NumR(a)
	} else {
		var top *Expr
		if risInt(num, 1) {
			top = MulE(body...)
		} else {
			top = MulE(append([]*Expr{NumR(num)}, body...)...)
		}
		if risInt(den, 1) {
			res = top
		} else {
			res = DivE(top, NumR(den))
		}
	}
	if neg && withSign {
		if res.K == Num {
			return NumR(rneg(res.V))
		}
		if res.K == Mul && res.Args[0].K == Num {
			args := append([]*Expr{NumR(rneg(res.Args[0].V))}, res.Args[1:]...)
			return MulE(args...)
		}
		return NegE(res)
	}
	return res
}

func polyToExpr(p poly) *Expr {
	if len(p) == 0 {
		return NumI(0)
	}
	// numeric constants with a common denominator print as (a + b*sqrt(m))/d
	if polyIsNumeric(p) && len(p) > 1 {
		l := big.NewInt(1)
		for _, m := range p {
			l = lcm(l, m.c.Denom())
		}
		if l.Cmp(big.NewInt(1)) != 0 {
			scaled := polyScale(p, new(big.Rat).SetInt(l))
			return DivE(polyToExpr(scaled), NumR(new(big.Rat).SetInt(l)))
		}
	}
	terms := make([]*Expr, len(p))
	for i, m := range p {
		terms[i] = monoToExpr(m, true)
	}
	return AddE(terms...)
}

func rfToExpr(r rf) *Expr {
	if polyIsOne(r.d) {
		return polyToExpr(r.n)
	}
	n := polyToExpr(r.n)
	d := polyToExpr(r.d)
	return DivE(n, d)
}

// Canon returns the clean canonical form of e.
func Canon(e *Expr, o CanonOpts) (*Expr, error) {
	r, err := toRF(e, o)
	if err != nil {
		return nil, err
	}
	return rfToExpr(r), nil
}
