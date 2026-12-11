package engine

import (
	"fmt"
	"math/big"
	"strings"
	"unicode"
)

// ParseError is a reader error with the position (0-based rune index) of the problem.
type ParseError struct {
	Pos int
	Msg string
}

func (p *ParseError) Error() string { return fmt.Sprintf("%s (at position %d)", p.Msg, p.Pos+1) }

type tokKind int

const (
	tNum tokKind = iota
	tVar
	tConst
	tFunc
	tOp
	tDeriv
	tEOF
)

type token struct {
	k    tokKind
	s    string
	num  *big.Rat
	pos  int
	text string
}

var funcNames = []string{"sqrt", "sin", "cos", "tan", "log", "ln", "exp"}

func isFuncName(s string) bool {
	for _, f := range funcNames {
		if f == s {
			return true
		}
	}
	return false
}

func describe(t token) string {
	switch t.k {
	case tEOF:
		return "end of input"
	case tNum:
		return "number " + t.text
	case tVar:
		return "variable " + t.s
	case tFunc:
		return "function " + t.s
	case tConst:
		return t.s
	}
	return "'" + t.s + "'"
}

func tokenize(src string) ([]token, error) {
	rs := []rune(src)
	var toks []token
	i := 0
	for i < len(rs) {
		c := rs[i]
		switch {
		case unicode.IsSpace(c):
			i++
		case unicode.IsDigit(c) || c == '.':
			start := i
			dots := 0
			for i < len(rs) && (unicode.IsDigit(rs[i]) || rs[i] == '.') {
				if rs[i] == '.' {
					dots++
				}
				i++
			}
			text := string(rs[start:i])
			if dots > 1 || text == "." {
				return nil, &ParseError{start, fmt.Sprintf("bad number %q", text)}
			}
			r, ok := new(big.Rat).SetString(text)
			if !ok {
				return nil, &ParseError{start, fmt.Sprintf("bad number %q", text)}
			}
			toks = append(toks, token{k: tNum, num: r, pos: start, text: text})
		case unicode.IsLetter(c):
			start := i
			for i < len(rs) && unicode.IsLetter(rs[i]) {
				i++
			}
			word := string(rs[start:i])
			// d/dx(...) derivative operator
			if word == "d" && i+2 < len(rs) && rs[i] == '/' && rs[i+1] == 'd' && unicode.IsLetter(rs[i+2]) &&
				(i+3 >= len(rs) || !unicode.IsLetter(rs[i+3])) {
				toks = append(toks, token{k: tDeriv, s: string(rs[i+2]), pos: start, text: "d/d" + string(rs[i+2])})
				i += 3
				continue
			}
			nextParen := false
			for j := i; j < len(rs); j++ {
				if !unicode.IsSpace(rs[j]) {
					nextParen = rs[j] == '('
					break
				}
			}
			pieces, err := splitWord(word, start, nextParen)
			if err != nil {
				return nil, err
			}
			toks = append(toks, pieces...)
		case c == '*' && i+1 < len(rs) && rs[i+1] == '*':
			toks = append(toks, token{k: tOp, s: "^", pos: i})
			i += 2
		case strings.ContainsRune("+-*/^(),", c):
			toks = append(toks, token{k: tOp, s: string(c), pos: i})
			i++
		case c == '=':
			return nil, &ParseError{i, "unexpected '=' (only one '=' is allowed, and only in equations to solve)"}
		case c == '|':
			return nil, &ParseError{i, "absolute value '|...|' is not supported"}
		case c == '[' || c == ']' || c == '{' || c == '}':
			return nil, &ParseError{i, fmt.Sprintf("use round brackets instead of '%c'", c)}
		default:
			return nil, &ParseError{i, fmt.Sprintf("unexpected character '%c'", c)}
		}
	}
	toks = append(toks, token{k: tEOF, pos: len(rs)})
	return toks, nil
}

// splitWord breaks a run of letters into function names, constants and
// single-letter variables (so "xy" is x*y and "xsin" is x*sin).
func splitWord(word string, start int, nextParen bool) ([]token, error) {
	if len(word) > 1 && nextParen && !isFuncName(word) {
		known := false
		for _, f := range funcNames {
			if strings.HasSuffix(word, f) {
				known = true
			}
		}
		if !known {
			return nil, &ParseError{start, fmt.Sprintf("unknown function '%s' (known: sqrt, ln, log, sin, cos, tan, exp)", word)}
		}
	}
	var out []token
	rs := []rune(word)
	i := 0
	for i < len(rs) {
		matched := false
		for _, name := range []string{"sqrt", "sin", "cos", "tan", "log", "exp", "ln", "pi"} {
			if strings.HasPrefix(string(rs[i:]), name) {
				if name == "pi" {
					out = append(out, token{k: tConst, s: "pi", pos: start + i})
				} else {
					out = append(out, token{k: tFunc, s: name, pos: start + i})
				}
				i += len(name)
				matched = true
				break
			}
		}
		if matched {
			continue
		}
		if rs[i] == 'e' {
			out = append(out, token{k: tConst, s: "e", pos: start + i})
		} else {
			out = append(out, token{k: tVar, s: string(rs[i]), pos: start + i})
		}
		i++
	}
	return out, nil
}

type parser struct {
	toks []token
	p    int
}

func (ps *parser) peek() token { return ps.toks[ps.p] }
func (ps *parser) next() token {
	t := ps.toks[ps.p]
	if t.k != tEOF {
		ps.p++
	}
	return t
}
func (ps *parser) isOp(s string) bool {
	t := ps.peek()
	return t.k == tOp && t.s == s
}

// Parse reads typed math into an expression tree that mirrors what was typed.
func Parse(src string) (*Expr, error) {
	if strings.TrimSpace(src) == "" {
		return nil, &ParseError{0, "empty input"}
	}
	toks, err := tokenize(src)
	if err != nil {
		return nil, err
	}
	ps := &parser{toks: toks}
	e, err := ps.sum()
	if err != nil {
		return nil, err
	}
	if t := ps.peek(); t.k != tEOF {
		if t.k == tOp && t.s == ")" {
			return nil, &ParseError{t.pos, "unmatched ')'"}
		}
		return nil, &ParseError{t.pos, "unexpected " + describe(t)}
	}
	return e, nil
}

// ParseEquation reads "L = R".
func ParseEquation(src string) (*Expr, *Expr, error) {
	parts := strings.Split(src, "=")
	if len(parts) != 2 {
		if len(parts) == 1 {
			return nil, nil, &ParseError{0, "an equation needs an '=' sign"}
		}
		return nil, nil, &ParseError{len(parts[0]) + len(parts[1]) + 1, "an equation can only have one '=' sign"}
	}
	l, err := Parse(parts[0])
	if err != nil {
		return nil, nil, err
	}
	r, err := Parse(parts[1])
	if err != nil {
		if pe, ok := err.(*ParseError); ok {
			pe.Pos += len([]rune(parts[0])) + 1
		}
		return nil, nil, err
	}
	return l, r, nil
}

func (ps *parser) sum() (*Expr, error) {
	first, err := ps.unary()
	if err != nil {
		return nil, err
	}
	terms := []*Expr{first}
	for ps.isOp("+") || ps.isOp("-") {
		op := ps.next()
		t, err := ps.term()
		if err != nil {
			return nil, err
		}
		if op.s == "-" {
			t = NegE(t)
		}
		terms = append(terms, t)
	}
	return AddE(terms...), nil
}

func startsPrimary(t token) bool {
	switch t.k {
	case tNum, tVar, tConst, tFunc, tDeriv:
		return true
	case tOp:
		return t.s == "("
	}
	return false
}

// term: products and quotients, including implicit multiplication.
func (ps *parser) term() (*Expr, error) {
	left, err := ps.unaryNoSum()
	if err != nil {
		return nil, err
	}
	return ps.termRest(left)
}

func (ps *parser) termRest(left *Expr) (*Expr, error) {
	for {
		t := ps.peek()
		switch {
		case t.k == tOp && t.s == "*":
			ps.next()
			r, err := ps.unaryNoSum()
			if err != nil {
				return nil, err
			}
			left = mulJoin(left, r)
		case t.k == tOp && t.s == "/":
			ps.next()
			r, err := ps.unaryNoSum()
			if err != nil {
				return nil, err
			}
			left = DivE(left, r)
		case startsPrimary(t):
			if t.k == tNum {
				return nil, &ParseError{t.pos, fmt.Sprintf("missing operator before the number %s", t.text)}
			}
			r, err := ps.power()
			if err != nil {
				return nil, err
			}
			left = mulJoin(left, r)
		default:
			return left, nil
		}
	}
}

func mulJoin(a, b *Expr) *Expr {
	if a.K == Mul {
		args := append(append([]*Expr{}, a.Args...), b)
		return MulE(args...)
	}
	return MulE(a, b)
}

// unary at the start of a sum: "-x*y" means -(x*y) as a term.
func (ps *parser) unary() (*Expr, error) {
	if ps.isOp("-") {
		ps.next()
		t, err := ps.term()
		if err != nil {
			return nil, err
		}
		return NegE(t), nil
	}
	if ps.isOp("+") {
		ps.next()
		return ps.term()
	}
	return ps.term()
}

// unaryNoSum: a signed factor (after * or / or ^).
func (ps *parser) unaryNoSum() (*Expr, error) {
	if ps.isOp("-") {
		ps.next()
		f, err := ps.unaryNoSum()
		if err != nil {
			return nil, err
		}
		return NegE(f), nil
	}
	if ps.isOp("+") {
		ps.next()
		return ps.unaryNoSum()
	}
	return ps.power()
}

func (ps *parser) power() (*Expr, error) {
	base, err := ps.primary()
	if err != nil {
		return nil, err
	}
	if !ps.isOp("^") {
		return base, nil
	}
	ps.next()
	// e^2x means e^(2x): a number followed directly by a variable joins the exponent.
	if base.K == Const && base.Name == "e" {
		save := ps.p
		neg := false
		if ps.isOp("-") {
			neg = true
			ps.next()
		}
		t := ps.peek()
		if t.k == tNum && ps.toks[ps.p+1].k == tVar {
			ps.next()
			v, err := ps.power()
			if err != nil {
				return nil, err
			}
			var ex *Expr = MulE(NumR(t.num), v)
			if neg {
				ex = NegE(ex)
			}
			return PowE(base, ex), nil
		}
		ps.p = save
	}
	exp, err := ps.unaryNoSum()
	if err != nil {
		return nil, err
	}
	return PowE(base, exp), nil
}

func (ps *parser) primary() (*Expr, error) {
	t := ps.next()
	switch t.k {
	case tNum:
		return NumR(t.num), nil
	case tVar:
		return VarE(t.s), nil
	case tConst:
		return ConstE(t.s), nil
	case tDeriv:
		if !ps.isOp("(") {
			return nil, &ParseError{ps.peek().pos, "expected '(' after " + t.text}
		}
		ps.next()
		a, err := ps.sum()
		if err != nil {
			return nil, err
		}
		if !ps.isOp(")") {
			return nil, &ParseError{ps.peek().pos, "missing ')'"}
		}
		ps.next()
		return DerivE(t.s, a), nil
	case tFunc:
		if !ps.isOp("(") {
			return nil, &ParseError{ps.peek().pos, fmt.Sprintf("expected '(' after %s, e.g. %s(x)", t.s, t.s)}
		}
		open := ps.next()
		var args []*Expr
		for {
			if ps.isOp(")") && len(args) == 0 {
				return nil, &ParseError{ps.peek().pos, fmt.Sprintf("%s() needs an argument", t.s)}
			}
			a, err := ps.sum()
			if err != nil {
				return nil, err
			}
			args = append(args, a)
			if ps.isOp(",") {
				ps.next()
				continue
			}
			break
		}
		if !ps.isOp(")") {
			if ps.peek().k == tEOF {
				return nil, &ParseError{open.pos, "missing ')' for this '('"}
			}
			return nil, &ParseError{ps.peek().pos, "expected ')' but found " + describe(ps.peek())}
		}
		ps.next()
		if t.s == "log" {
			if len(args) > 2 {
				return nil, &ParseError{t.pos, "log takes one or two arguments: log(x) or log(x, base)"}
			}
		} else if len(args) != 1 {
			return nil, &ParseError{t.pos, fmt.Sprintf("%s takes exactly one argument", t.s)}
		}
		if t.s == "exp" {
			return PowE(ConstE("e"), args[0]), nil
		}
		return FuncE(t.s, args...), nil
	case tOp:
		if t.s == "(" {
			a, err := ps.sum()
			if err != nil {
				return nil, err
			}
			if !ps.isOp(")") {
				if ps.peek().k == tEOF {
					return nil, &ParseError{t.pos, "missing ')' for this '('"}
				}
				return nil, &ParseError{ps.peek().pos, "expected ')' but found " + describe(ps.peek())}
			}
			ps.next()
			return a, nil
		}
		if t.s == ")" {
			return nil, &ParseError{t.pos, "unexpected ')' (missing something before it?)"}
		}
		return nil, &ParseError{t.pos, fmt.Sprintf("unexpected '%s' (missing a number or variable?)", t.s)}
	case tEOF:
		return nil, &ParseError{t.pos, "the expression ends too early"}
	}
	return nil, &ParseError{t.pos, "unexpected " + describe(t)}
}
