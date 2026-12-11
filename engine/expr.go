// Package engine is the step-by-step math solver: reader, printer, exact
// algebra, simplifier, equation solver and differentiator.
package engine

import (
	"math/big"
)

// Kind is the type of an expression node.
type Kind int

const (
	Num   Kind = iota // exact rational number (V)
	Var               // variable (Name)
	Const             // e or pi (Name)
	Add               // n-ary sum
	Mul               // n-ary product
	Div               // Args[0] / Args[1]
	Neg               // -Args[0]
	Pow               // Args[0] ^ Args[1]
	Func              // Name(Args...): sqrt, ln, log, sin, cos, tan
	Deriv             // d/dName (Args[0])
)

// Expr is an immutable expression tree node.
type Expr struct {
	K    Kind
	V    *big.Rat
	Name string
	Args []*Expr
}

// ---- constructors ----

func NumR(r *big.Rat) *Expr { return &Expr{K: Num, V: new(big.Rat).Set(r)} }
func NumI(n int64) *Expr    { return &Expr{K: Num, V: big.NewRat(n, 1)} }
func NumF(a, b int64) *Expr { return &Expr{K: Num, V: big.NewRat(a, b)} }
func VarE(name string) *Expr {
	return &Expr{K: Var, Name: name}
}
func ConstE(name string) *Expr { return &Expr{K: Const, Name: name} }
func AddE(args ...*Expr) *Expr {
	if len(args) == 1 {
		return args[0]
	}
	if len(args) == 0 {
		return NumI(0)
	}
	return &Expr{K: Add, Args: args}
}
func MulE(args ...*Expr) *Expr {
	if len(args) == 1 {
		return args[0]
	}
	if len(args) == 0 {
		return NumI(1)
	}
	return &Expr{K: Mul, Args: args}
}
func DivE(a, b *Expr) *Expr    { return &Expr{K: Div, Args: []*Expr{a, b}} }
func NegE(a *Expr) *Expr       { return &Expr{K: Neg, Args: []*Expr{a}} }
func PowE(a, b *Expr) *Expr    { return &Expr{K: Pow, Args: []*Expr{a, b}} }
func DerivE(v string, a *Expr) *Expr {
	return &Expr{K: Deriv, Name: v, Args: []*Expr{a}}
}
func FuncE(name string, args ...*Expr) *Expr {
	return &Expr{K: Func, Name: name, Args: args}
}

// ---- predicates ----

func (e *Expr) IsNum() bool { return e.K == Num }
func (e *Expr) IsInt() bool { return e.K == Num && e.V.IsInt() }
func (e *Expr) IsZero() bool {
	return e.K == Num && e.V.Sign() == 0
}
func (e *Expr) IsOne() bool {
	return e.K == Num && e.V.Cmp(big.NewRat(1, 1)) == 0
}
func (e *Expr) IsNumVal(n int64) bool {
	return e.K == Num && e.V.Cmp(big.NewRat(n, 1)) == 0
}

// Has reports whether variable v occurs in e.
func (e *Expr) Has(v string) bool {
	if e.K == Var && e.Name == v {
		return true
	}
	for _, a := range e.Args {
		if a.Has(v) {
			return true
		}
	}
	return false
}

// HasAnyVar reports whether e contains any variable.
func (e *Expr) HasAnyVar() bool {
	if e.K == Var {
		return true
	}
	for _, a := range e.Args {
		if a.HasAnyVar() {
			return true
		}
	}
	return false
}

// HasDeriv reports whether e contains an unevaluated derivative.
func (e *Expr) HasDeriv() bool {
	if e.K == Deriv {
		return true
	}
	for _, a := range e.Args {
		if a.HasDeriv() {
			return true
		}
	}
	return false
}

// Vars returns the sorted set of variable names in e.
func (e *Expr) Vars() []string {
	set := map[string]bool{}
	var walk func(*Expr)
	walk = func(x *Expr) {
		if x.K == Var {
			set[x.Name] = true
		}
		for _, a := range x.Args {
			walk(a)
		}
	}
	walk(e)
	out := []string{}
	for k := range set {
		out = append(out, k)
	}
	sortStrings(out)
	return out
}

// Equal is structural equality.
func Equal(a, b *Expr) bool {
	if a.K != b.K || a.Name != b.Name || len(a.Args) != len(b.Args) {
		return false
	}
	if a.K == Num && a.V.Cmp(b.V) != 0 {
		return false
	}
	for i := range a.Args {
		if !Equal(a.Args[i], b.Args[i]) {
			return false
		}
	}
	return true
}

// Subst replaces variable v by r everywhere.
func Subst(e *Expr, v string, r *Expr) *Expr {
	if e.K == Var && e.Name == v {
		return r
	}
	if len(e.Args) == 0 {
		return e
	}
	args := make([]*Expr, len(e.Args))
	for i, a := range e.Args {
		args[i] = Subst(a, v, r)
	}
	return &Expr{K: e.K, V: e.V, Name: e.Name, Args: args}
}

// withArgs returns a copy of e with new children.
func withArgs(e *Expr, args []*Expr) *Expr {
	return &Expr{K: e.K, V: e.V, Name: e.Name, Args: args}
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// ---- rational helpers ----

func ri(n int64) *big.Rat           { return big.NewRat(n, 1) }
func radd(a, b *big.Rat) *big.Rat   { return new(big.Rat).Add(a, b) }
func rsub(a, b *big.Rat) *big.Rat   { return new(big.Rat).Sub(a, b) }
func rmul(a, b *big.Rat) *big.Rat   { return new(big.Rat).Mul(a, b) }
func rquo(a, b *big.Rat) *big.Rat   { return new(big.Rat).Quo(a, b) }
func rneg(a *big.Rat) *big.Rat      { return new(big.Rat).Neg(a) }
func rabs(a *big.Rat) *big.Rat      { return new(big.Rat).Abs(a) }
func rcopy(a *big.Rat) *big.Rat     { return new(big.Rat).Set(a) }
func req(a, b *big.Rat) bool        { return a.Cmp(b) == 0 }
func risInt(a *big.Rat, n int64) bool { return a.Cmp(big.NewRat(n, 1)) == 0 }

// rpowInt computes a^n for integer n (a != 0 when n < 0).
func rpowInt(a *big.Rat, n int64) *big.Rat {
	if n < 0 {
		return rpowInt(new(big.Rat).Inv(a), -n)
	}
	res := ri(1)
	base := rcopy(a)
	for n > 0 {
		if n&1 == 1 {
			res = rmul(res, base)
		}
		base = rmul(base, base)
		n >>= 1
	}
	return res
}
