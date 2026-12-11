package engine

import (
	"math/big"
	"sort"
	"strings"
)

// Step is one change, with the reason a teacher would write.
type Step struct {
	Kind     string   `json:"kind"` // "expr" or "eq"
	Rule     string   `json:"rule,omitempty"`
	Reason   string   `json:"reason"`
	From     any      `json:"from"` // string (expr) or []string (eq)
	To       any      `json:"to"`
	FromTeX  any      `json:"from_latex,omitempty"`
	ToTeX    any      `json:"to_latex,omitempty"`
	Assume   []string `json:"assume"`
	Relation string   `json:"relation,omitempty"`
	Factor   string   `json:"factor,omitempty"`
	Original string   `json:"original,omitempty"`
	Adds     []string `json:"adds,omitempty"`
	DomainOf string   `json:"domain_of,omitempty"`
	Var      string   `json:"var,omitempty"`
}

// Result is the full answer for one command.
type Result struct {
	Type      string   `json:"type"` // simplify, solve, derive
	Input     string   `json:"input"`
	ReadAs    string   `json:"read_as,omitempty"`
	ReadTeX   string   `json:"read_as_latex,omitempty"`
	Status    string   `json:"status"` // ok, refused, error
	Message   string   `json:"message,omitempty"`
	ErrorPos  int      `json:"error_pos,omitempty"` // 1-based position of a reading error
	Steps     []Step   `json:"steps"`
	Answer    string   `json:"answer,omitempty"`
	AnswerTeX string   `json:"answer_latex,omitempty"`
	Assume    []string `json:"assume"`
	// solve only
	Equation  string   `json:"equation,omitempty"`
	Var       string   `json:"var,omitempty"`
	Solutions []string `json:"solutions"`
	AllReal   bool     `json:"all_real,omitempty"`
	ElapsedMS float64  `json:"elapsed_ms"`
}

// ---------------------------------------------------------------------------
// domain conditions, as normalised text like "x != 1", "x >= -1", "x^2 + 1 > 0"

type cond struct {
	e  *Expr
	op string // "!=", ">=", ">"
}

func rawConds(e *Expr, out *[]cond) {
	for _, a := range e.Args {
		rawConds(a, out)
	}
	switch e.K {
	case Div:
		*out = append(*out, cond{e.Args[1], "!="})
	case Pow:
		x := e.Args[1]
		if x.K == Num {
			switch {
			case x.V.IsInt() && x.V.Sign() <= 0:
				*out = append(*out, cond{e.Args[0], "!="})
			case !x.V.IsInt() && x.V.Denom().Bit(0) == 0:
				if x.V.Sign() < 0 {
					*out = append(*out, cond{e.Args[0], ">"})
				} else {
					*out = append(*out, cond{e.Args[0], ">="})
				}
			case !x.V.IsInt() && x.V.Sign() < 0:
				*out = append(*out, cond{e.Args[0], "!="})
			}
		} else if x.K == Neg && x.Args[0].K == Num {
			*out = append(*out, cond{e.Args[0], "!="})
		} else if !(e.Args[0].K == Const && e.Args[0].Name == "e") && x.HasAnyVar() {
			*out = append(*out, cond{e.Args[0], ">"})
		}
	case Func:
		switch e.Name {
		case "sqrt":
			*out = append(*out, cond{e.Args[0], ">="})
		case "ln", "log":
			*out = append(*out, cond{e.Args[0], ">"})
		case "tan":
			*out = append(*out, cond{FuncE("cos", e.Args[0]), "!="})
		}
	}
}

// condTexts returns the normalised domain conditions of e (sorted, unique).
func condTexts(e *Expr) []string {
	var cs []cond
	rawConds(e, &cs)
	set := map[string]bool{}
	for _, c := range cs {
		for _, s := range normCond(c) {
			set[s] = true
		}
	}
	out := make([]string, 0, len(set))
	for s := range set {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

func normCond(c cond) []string {
	if !c.e.HasAnyVar() {
		return nil
	}
	r, err := toRF(c.e, CanonOpts{})
	if err != nil {
		return []string{Plain(c.e) + " " + c.op + " 0"}
	}
	if v, ok := singleVar(r.n, r.d); ok {
		un, ok1 := toUP(r.n, v)
		ud, ok2 := toUP(r.d, v)
		if ok1 && ok2 {
			if c.op == "!=" {
				// n/d != 0 means n != 0 (d != 0 is recorded separately)
				var out []string
				_, lins, rest := factorUP(un)
				for _, l := range lins {
					out = append(out, v+" != "+l.root().RatString())
				}
				if hasRealRoots(rest) {
					out = append(out, Plain(polyToExpr(fromUP(rest, v)))+" != 0")
				}
				return out
			}
			if ud.deg() == 0 && un.deg() == 1 {
				root := rneg(rquo(un[0], un[1]))
				op := c.op
				if rquo(un[1], ud[0]).Sign() < 0 {
					op = strings.ReplaceAll(op, ">", "<")
				}
				return []string{v + " " + op + " " + root.RatString()}
			}
		}
	}
	if c.op == "!=" {
		n := r.n
		if len(n) == 1 {
			// c * a1^k1 * a2^k2 != 0  <=>  each atom != 0
			var out []string
			for _, f := range n[0].fs {
				switch {
				case f.e.K == Var:
					out = append(out, f.e.Name+" != 0")
				case f.e.K == Func && f.e.Name == "sqrt":
					out = append(out, normCond(cond{f.e.Args[0], "!="})...)
				case f.e.K == Pow && f.e.Args[0].K == Const:
					// e^u is never 0
				case f.e.K == Pow && f.e.Args[1].K == Num && f.e.Args[1].V.Sign() > 0:
					out = append(out, normCond(cond{f.e.Args[0], "!="})...)
				default:
					if f.e.HasAnyVar() {
						out = append(out, Plain(f.e)+" != 0")
					}
				}
			}
			return out
		}
		if len(n) > 0 {
			monic := polyScale(n, new(big.Rat).Inv(n[0].c))
			return []string{Plain(polyToExpr(monic)) + " != 0"}
		}
	}
	return []string{Plain(rfToExpr(r)) + " " + c.op + " 0"}
}

// lostConds: conditions of from that to no longer carries.
func lostConds(from, to *Expr) []string {
	have := map[string]bool{}
	for _, s := range condTexts(to) {
		have[s] = true
	}
	var out []string
	for _, s := range condTexts(from) {
		if !have[s] {
			out = append(out, s)
		}
	}
	return out
}

func addUnique(list []string, items ...string) []string {
	for _, it := range items {
		found := false
		for _, x := range list {
			if x == it {
				found = true
			}
		}
		if !found {
			list = append(list, it)
		}
	}
	return list
}

// ratText prints a rational for messages.
func ratText(r *big.Rat) string { return r.RatString() }

// readError fills in a reading error, with its position when known.
func (r *Result) readError(err error) {
	r.Status, r.Message = "error", err.Error()
	if pe, ok := err.(*ParseError); ok {
		r.Message = pe.Msg
		r.ErrorPos = pe.Pos + 1
	}
}
