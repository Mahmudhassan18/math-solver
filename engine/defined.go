package engine

import "math"

// floatVal evaluates a constant expression in float64. It is used only to notice
// constants that are undefined (like ln(sin(5)) or sqrt(sqrt(8) - 4)); answers never use it.
func floatVal(e *Expr) float64 {
	switch e.K {
	case Num:
		f, _ := e.V.Float64()
		return f
	case Const:
		if e.Name == "pi" {
			return math.Pi
		}
		return math.E
	case Add:
		s := 0.0
		for _, a := range e.Args {
			s += floatVal(a)
		}
		return s
	case Mul:
		p := 1.0
		for _, a := range e.Args {
			p *= floatVal(a)
		}
		return p
	case Neg:
		return -floatVal(e.Args[0])
	case Div:
		d := floatVal(e.Args[1])
		if d == 0 {
			return math.NaN()
		}
		return floatVal(e.Args[0]) / d
	case Pow:
		b, x := floatVal(e.Args[0]), floatVal(e.Args[1])
		if b < 0 && x != math.Trunc(x) {
			if e.Args[1].K == Num && e.Args[1].V.Denom().Bit(0) == 1 {
				r := math.Pow(-b, x)
				if e.Args[1].V.Num().Bit(0) == 1 {
					return -r
				}
				return r
			}
			return math.NaN()
		}
		if b == 0 && x <= 0 {
			return math.NaN()
		}
		return math.Pow(b, x)
	case Func:
		a := floatVal(e.Args[0])
		switch e.Name {
		case "sqrt":
			if a < 0 {
				return math.NaN()
			}
			return math.Sqrt(a)
		case "ln", "log":
			if a <= 0 {
				return math.NaN()
			}
			if e.Name == "ln" {
				return math.Log(a)
			}
			base := 10.0
			if len(e.Args) == 2 {
				base = floatVal(e.Args[1])
				if base <= 0 || base == 1 {
					return math.NaN()
				}
			}
			return math.Log(a) / math.Log(base)
		case "sin":
			return math.Sin(a)
		case "cos":
			return math.Cos(a)
		case "tan":
			return math.Tan(a)
		}
	}
	return math.NaN()
}

// undefinedConstant returns a constant part of e that is not a real number, or nil.
func undefinedConstant(e *Expr) *Expr {
	if e.K == Deriv {
		return undefinedConstant(e.Args[0])
	}
	if !e.HasAnyVar() {
		v := floatVal(e)
		if math.IsNaN(v) || math.IsInf(v, 0) {
			// report the smallest undefined piece
			for _, a := range e.Args {
				if u := undefinedConstant(a); u != nil {
					return u
				}
			}
			return e
		}
		return nil
	}
	for _, a := range e.Args {
		if u := undefinedConstant(a); u != nil {
			return u
		}
	}
	return nil
}
