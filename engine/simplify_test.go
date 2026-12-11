package engine

import (
	"strings"
	"testing"
)

func TestSimplify(t *testing.T) {
	cases := []struct{ in, want, cond string }{
		{"3x + 2(x - 4) - x", "4x - 8", ""},
		{"(x^2-1)/(x-1)", "x + 1", "x != 1"},
		{"sqrt(8) + sqrt(18)", "5*sqrt(2)", ""},
		{"1/2 + 1/3", "5/6", ""},
		{"2^3^2", "512", ""},
		{"1/(x-1) + 1/(x+1)", "2x/(x^2 - 1)", ""},
		{"5x^5 * x^3 / x^5", "5x^3", "x != 0"},
		{"(x+1)^2 - (x-1)^2", "4x", ""},
		{"sqrt(x)^2", "x", "x >= 0"},
		{"e^2x * e^x", "e^(3x)", ""},
	}
	for _, c := range cases {
		r := Simplify(c.in)
		if r.Status != "ok" || r.Answer != c.want {
			t.Errorf("Simplify(%q) = %q (%s %s), want %q", c.in, r.Answer, r.Status, r.Message, c.want)
		}
		if got := strings.Join(r.Assume, " and "); got != c.cond {
			t.Errorf("Simplify(%q) conditions %q, want %q", c.in, got, c.cond)
		}
		for i, s := range r.Steps {
			if s.Reason == "" {
				t.Errorf("Simplify(%q) step %d has no reason", c.in, i+1)
			}
			if i > 0 && r.Steps[i-1].To != s.From {
				t.Errorf("Simplify(%q) steps do not chain at %d", c.in, i+1)
			}
		}
	}
	for _, bad := range []string{"sqrt(-4)", "1/0", "0^0"} {
		if r := Simplify(bad); r.Status != "refused" {
			t.Errorf("Simplify(%q) should be refused, got %s", bad, r.Status)
		}
	}
	if r := Simplify("2 +"); r.Status != "error" {
		t.Errorf("parse errors should be reported")
	}
}

func TestCancelStepStatesCondition(t *testing.T) {
	r := Simplify("(x^2-1)/(x-1)")
	found := false
	for _, s := range r.Steps {
		if strings.HasPrefix(s.Reason, "cancel") && strings.Contains(s.Reason, "x != 1") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected a cancel step stating x != 1, got %+v", r.Steps)
	}
}
