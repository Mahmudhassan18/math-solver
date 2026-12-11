package engine

import (
	"strings"
)

// precedence levels
const (
	pAdd  = 1
	pMul  = 2
	pNeg  = 3
	pPow  = 4
	pAtom = 5
)

func prec(e *Expr) int {
	switch e.K {
	case Num:
		if e.V.Sign() < 0 {
			return pNeg
		}
		if !e.V.IsInt() {
			return pMul
		}
		return pAtom
	case Add:
		return pAdd
	case Mul, Div:
		return pMul
	case Neg:
		return pNeg
	case Pow:
		return pPow
	}
	return pAtom
}

func paren(s string) string { return "(" + s + ")" }

// Plain prints e as readable typed math that both readers parse back to the same value.
func Plain(e *Expr) string { return plainP(e, false) }

// Explicit prints e with every multiplication and grouping shown, to show how input was read.
func Explicit(e *Expr) string { return plainP(e, true) }

func plainP(e *Expr, ex bool) string {
	switch e.K {
	case Num:
		return e.V.RatString()
	case Var, Const:
		return e.Name
	case Func:
		parts := make([]string, len(e.Args))
		for i, a := range e.Args {
			parts[i] = plainP(a, ex)
		}
		return e.Name + "(" + strings.Join(parts, ", ") + ")"
	case Deriv:
		return "d/d" + e.Name + "(" + plainP(e.Args[0], ex) + ")"
	case Add:
		var b strings.Builder
		for i, t := range e.Args {
			if i == 0 {
				s := plainP(t, ex)
				if t.K == Add {
					s = paren(s)
				}
				b.WriteString(s)
				continue
			}
			if neg, rest := splitNeg(t); neg && !ex {
				s := plainP(rest, ex)
				if prec(rest) < pMul || (rest.K == Num && rest.V.Sign() < 0) {
					s = paren(s)
				}
				b.WriteString(" - " + s)
			} else if t.K == Neg {
				s := plainP(t.Args[0], ex)
				if prec(t.Args[0]) < pMul || (ex && prec(t.Args[0]) < pAtom) {
					s = paren(s)
				}
				b.WriteString(" - " + s)
			} else {
				s := plainP(t, ex)
				if prec(t) <= pAdd || (t.K == Num && t.V.Sign() < 0) {
					s = paren(s)
				}
				b.WriteString(" + " + s)
			}
		}
		return b.String()
	case Mul:
		var b strings.Builder
		prevS := ""
		var prev *Expr
		for i, f := range e.Args {
			s := plainP(f, ex)
			needParen := false
			if ex {
				needParen = prec(f) < pAtom && !(f.K == Pow && i >= 0 && false)
				if f.K == Pow || f.K == Func {
					needParen = false
				}
				if f.K == Num && f.V.IsInt() && f.V.Sign() >= 0 {
					needParen = false
				}
			} else {
				switch {
				case f.K == Add:
					needParen = true
				case f.K == Num && !f.V.IsInt():
					needParen = true
				case f.K == Num && f.V.Sign() < 0 && i > 0:
					needParen = true
				case f.K == Neg && i > 0:
					needParen = true
				case f.K == Div:
					needParen = true
				case f.K == Mul:
					needParen = true
				}
			}
			if needParen {
				s = paren(s)
			}
			if i > 0 {
				if !ex && juxtapose(prev, prevS, f, s) {
					// implicit multiplication
				} else {
					b.WriteString("*")
				}
			}
			b.WriteString(s)
			prev, prevS = f, s
		}
		return b.String()
	case Div:
		n, d := e.Args[0], e.Args[1]
		ns, ds := plainP(n, ex), plainP(d, ex)
		if prec(n) < pMul || (n.K == Num && !n.V.IsInt()) || (ex && prec(n) < pAtom && n.K != Pow && n.K != Func) {
			ns = paren(ns)
		}
		if prec(d) < pPow || (ex && prec(d) < pAtom && d.K != Func) {
			ds = paren(ds)
		}
		return ns + "/" + ds
	case Neg:
		a := e.Args[0]
		s := plainP(a, ex)
		if prec(a) < pMul || a.K == Neg || (a.K == Num && a.V.Sign() < 0) || (ex && prec(a) < pAtom) {
			s = paren(s)
		}
		return "-" + s
	case Pow:
		b, x := e.Args[0], e.Args[1]
		bs, xs := plainP(b, ex), plainP(x, ex)
		if prec(b) < pAtom || b.K == Pow {
			bs = paren(bs)
		}
		if !(x.K == Var || x.K == Const || (x.K == Num && x.V.IsInt() && x.V.Sign() >= 0)) {
			xs = paren(xs)
		}
		return bs + "^" + xs
	}
	return "?"
}

// splitNeg reports whether term t prints with a leading minus, and returns its absolute form.
func splitNeg(t *Expr) (bool, *Expr) {
	switch t.K {
	case Num:
		if t.V.Sign() < 0 {
			return true, NumR(rneg(t.V))
		}
	case Neg:
		return true, t.Args[0]
	case Mul:
		if c := t.Args[0]; c.K == Num && c.V.Sign() < 0 {
			args := append([]*Expr{}, t.Args...)
			if risInt(c.V, -1) {
				args = args[1:]
			} else {
				args[0] = NumR(rneg(c.V))
			}
			return true, MulE(args...)
		}
	case Div:
		if neg, rest := splitNeg(t.Args[0]); neg {
			return true, DivE(rest, t.Args[1])
		}
	}
	return false, t
}

// isVarPow: x or x^n
func isVarPow(e *Expr) bool {
	return e.K == Var || (e.K == Pow && e.Args[0].K == Var)
}

func juxtapose(prev *Expr, prevS string, f *Expr, s string) bool {
	startsParen := strings.HasPrefix(s, "(")
	endsParen := strings.HasSuffix(prevS, ")")
	// 3x, 3x^2, 3(x + 1)
	if prev.K == Num && prev.V.IsInt() && (prev.V.Sign() > 0 || prevS[0] == '-') && (isVarPow(f) || startsParen) {
		return true
	}
	// (1/2)x, (x - 1)(x + 1), (x + 1)x
	if endsParen && (prev.K == Num || prev.K == Add || prev.K == Div) && (isVarPow(f) || startsParen) {
		return true
	}
	// x(x - 3)
	if isVarPow(prev) && startsParen && f.K == Add {
		return true
	}
	return false
}

// LaTeX prints e as LaTeX.
func LaTeX(e *Expr) string {
	switch e.K {
	case Num:
		if e.V.IsInt() {
			return e.V.RatString()
		}
		a := rabs(e.V)
		s := `\frac{` + a.Num().String() + `}{` + a.Denom().String() + `}`
		if e.V.Sign() < 0 {
			return "-" + s
		}
		return s
	case Var:
		return e.Name
	case Const:
		if e.Name == "pi" {
			return `\pi`
		}
		return "e"
	case Func:
		a := LaTeX(e.Args[0])
		switch e.Name {
		case "sqrt":
			return `\sqrt{` + a + `}`
		case "log":
			if len(e.Args) == 2 {
				return `\log_{` + LaTeX(e.Args[1]) + `}\left(` + a + `\right)`
			}
			return `\log_{10}\left(` + a + `\right)`
		default:
			return `\` + e.Name + `\left(` + a + `\right)`
		}
	case Deriv:
		return `\frac{d}{d` + e.Name + `}\left(` + LaTeX(e.Args[0]) + `\right)`
	case Add:
		var b strings.Builder
		for i, t := range e.Args {
			if i == 0 {
				s := LaTeX(t)
				if t.K == Add {
					s = `\left(` + s + `\right)`
				}
				b.WriteString(s)
				continue
			}
			if neg, rest := splitNeg(t); neg {
				s := LaTeX(rest)
				if prec(rest) < pMul || rest.K == Neg {
					s = `\left(` + s + `\right)`
				}
				b.WriteString(" - " + s)
			} else {
				s := LaTeX(t)
				if t.K == Add {
					s = `\left(` + s + `\right)`
				}
				b.WriteString(" + " + s)
			}
		}
		return b.String()
	case Mul:
		var b strings.Builder
		for i, f := range e.Args {
			s := LaTeX(f)
			if f.K == Add || (f.K == Neg && i > 0) || (f.K == Num && f.V.Sign() < 0 && i > 0) || f.K == Mul {
				s = `\left(` + s + `\right)`
			}
			if i > 0 {
				if f.K == Num || (f.K == Pow && f.Args[0].K == Num) || (f.K == Neg) {
					b.WriteString(` \cdot `)
				} else if e.Args[i-1].K != Num || !isVarPow(f) {
					b.WriteString(" ")
				}
			}
			b.WriteString(s)
		}
		return b.String()
	case Div:
		return `\frac{` + LaTeX(e.Args[0]) + `}{` + LaTeX(e.Args[1]) + `}`
	case Neg:
		a := e.Args[0]
		s := LaTeX(a)
		if prec(a) < pMul || a.K == Neg || (a.K == Num && a.V.Sign() < 0) {
			s = `\left(` + s + `\right)`
		}
		return "-" + s
	case Pow:
		b, x := e.Args[0], e.Args[1]
		bs := LaTeX(b)
		if prec(b) < pAtom || b.K == Pow || (b.K == Num && !b.V.IsInt()) {
			bs = `\left(` + bs + `\right)`
		}
		if b.K == Func && b.Name != "sqrt" {
			bs = `\left(` + bs + `\right)`
		}
		return bs + "^{" + LaTeX(x) + "}"
	}
	return "?"
}
