package engine

import (
	"math"
	"strings"
	"testing"
)

// evalF is a float evaluator used only by tests to compare values.
func evalF(e *Expr, x float64) float64 {
	switch e.K {
	case Num:
		f, _ := e.V.Float64()
		return f
	case Var:
		return x
	case Const:
		if e.Name == "pi" {
			return math.Pi
		}
		return math.E
	case Add:
		s := 0.0
		for _, a := range e.Args {
			s += evalF(a, x)
		}
		return s
	case Mul:
		p := 1.0
		for _, a := range e.Args {
			p *= evalF(a, x)
		}
		return p
	case Div:
		return evalF(e.Args[0], x) / evalF(e.Args[1], x)
	case Neg:
		return -evalF(e.Args[0], x)
	case Pow:
		return math.Pow(evalF(e.Args[0], x), evalF(e.Args[1], x))
	case Func:
		a := evalF(e.Args[0], x)
		switch e.Name {
		case "sqrt":
			return math.Sqrt(a)
		case "ln":
			return math.Log(a)
		case "log":
			if len(e.Args) == 2 {
				return math.Log(a) / math.Log(evalF(e.Args[1], x))
			}
			return math.Log10(a)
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

func TestReadAs(t *testing.T) {
	cases := map[string]string{
		"x^2":         "x^2",
		"x**2":        "x^2",
		"2x":          "2*x",
		"1/2x":        "(1/2)*x",
		"-x^2":        "-(x^2)",
		"2^3^2":       "2^(3^2)",
		"e^2x":        "e^(2*x)",
		"e^-3x":       "e^(-(3*x))",
		"e^x sin(x)":  "e^x*sin(x)",
		"sqrt(8)":     "sqrt(8)",
		"log(x, 2)":   "log(x, 2)",
		"ln(x)+ln(x-2)": "ln(x) + ln(x - 2)",
		"x(x+1)":      "x*(x + 1)",
		"(x-1)(x+1)":  "(x - 1)*(x + 1)",
		"2pi":         "2*pi",
		"xy":          "x*y",
		"0.5x":        "(1/2)*x",
		"exp(x)":      "e^x",
		"3 - -2":      "3 - (-2)",
	}
	for in, want := range cases {
		e, err := Parse(in)
		if err != nil {
			t.Errorf("Parse(%q): %v", in, err)
			continue
		}
		if got := Explicit(e); got != want {
			t.Errorf("Explicit(Parse(%q)) = %q, want %q", in, got, want)
		}
	}
}

func TestRightAssocPower(t *testing.T) {
	e, _ := Parse("2^3^2")
	if v := evalF(e, 0); v != 512 {
		t.Fatalf("2^3^2 = %v, want 512", v)
	}
}

func TestErrors(t *testing.T) {
	cases := map[string]string{
		"":          "empty",
		"2 +":       "ends too early",
		"(x+1":      "missing ')'",
		"x+1)":      "unmatched ')'",
		"sqrt x":    "expected '('",
		"foo(x)":    "unknown function",
		"2 3":       "missing operator",
		"x $ 2":     "unexpected character",
		"|x|":       "absolute value",
		"sin(x, y)": "exactly one argument",
		"1.2.3":     "bad number",
		"x = 2":     "unexpected '='",
		"*x":        "unexpected '*'",
	}
	for in, want := range cases {
		_, err := Parse(in)
		if err == nil {
			t.Errorf("Parse(%q) should fail", in)
			continue
		}
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Parse(%q) error %q should mention %q", in, err.Error(), want)
		}
	}
}

func TestPlainRoundTrip(t *testing.T) {
	inputs := []string{
		"x^2 - 3x + 2", "1/2x + 1/3", "-x^2", "2^3^2", "e^2x", "sqrt(x+1) - (x-1)",
		"(x-1)(x+1)/(x-1)", "x/(2x+1)", "-(x+1)", "3(x+1)^4", "x^(1/2)", "(1/2)x^2",
		"sin(x)^2 + cos(x)^2", "log(x, 2) - ln(x)/ln(2)", "2*sqrt(2)", "-3/x", "x - (-2)",
		"(2x+1)^(-1)", "tan(3x)*x", "d/dx(x^2)", "x^2(x+1)", "a - b*c", "(x+1)x",
		"1/(x*y)", "-2x/3", "x^-2", "(-2)^3", "x*(-1)", "2/3/x",
	}
	for _, in := range inputs {
		e, err := Parse(in)
		if err != nil {
			t.Fatalf("Parse(%q): %v", in, err)
		}
		if e.HasDeriv() {
			continue
		}
		for _, form := range []string{Plain(e), Explicit(e)} {
			e2, err := Parse(form)
			if err != nil {
				t.Errorf("re-reading %q (from %q): %v", form, in, err)
				continue
			}
			for _, x := range []float64{0.37, 1.7, 2.9} {
				a, b := evalF(e, x), evalF(e2, x)
				if math.Abs(a-b) > 1e-9*math.Max(1, math.Abs(a)) && !(math.IsNaN(a) && math.IsNaN(b)) {
					t.Errorf("%q printed as %q changes value at %v: %v vs %v", in, form, x, a, b)
				}
			}
		}
	}
}

func TestLaTeX(t *testing.T) {
	cases := map[string]string{
		"x^2/2":       `\frac{x^{2}}{2}`,
		"sqrt(x+1)":   `\sqrt{x + 1}`,
		"2*sqrt(2)":   `2 \sqrt{2}`,
		"x^2*sin(x)":  `x^{2} \sin\left(x\right)`,
		"pi*x":        `\pi x`,
		"log(x)":      `\log_{10}\left(x\right)`,
		"log(x, 2)":   `\log_{2}\left(x\right)`,
		"sin(x) - pi": `\sin\left(x\right) - \pi`,
		"e^(2x)":      `e^{2x}`,
	}
	for in, want := range cases {
		e, _ := Parse(in)
		if got := LaTeX(e); got != want {
			t.Errorf("LaTeX(%q) = %q, want %q", in, got, want)
		}
	}
}
