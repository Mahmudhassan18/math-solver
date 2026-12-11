package engine

import (
	"strings"
	"testing"
)

func TestSolve(t *testing.T) {
	cases := []struct{ in, want string }{
		{"2x + 3 = 7", "2"},
		{"x^2 - 5x + 6 = 0", "2|3"},
		{"x^2 - 2x - 1 = 0", "1 + sqrt(2)|1 - sqrt(2)"},
		{"x^2 + 1 = 0", ""},
		{"sqrt(x+1) = x-1", "3"},
		{"1/(x-1) + 2 = 3/(x-1)", "2"},
		{"x^2/(x-2) = 4/(x-2)", "-2"},
		{"6x^2 + x - 2 = 0", "-2/3|1/2"},
		{"sqrt(x) = -2", ""},
	}
	for _, c := range cases {
		r := Solve(c.in)
		if r.Status != "ok" {
			t.Errorf("Solve(%q): %s %s", c.in, r.Status, r.Message)
			continue
		}
		if got := strings.Join(r.Solutions, "|"); got != c.want {
			t.Errorf("Solve(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestSolveRefusesInsteadOfGuessing(t *testing.T) {
	for _, in := range []string{"x^3 + x + 1 = 0", "ln(x) = 1", "x + y = 2", "sin(x) = 0"} {
		if r := Solve(in); r.Status != "refused" {
			t.Errorf("Solve(%q) should refuse, got %s %v", in, r.Status, r.Solutions)
		}
	}
}

func TestSqrtRejectsFalseSolutionAsStep(t *testing.T) {
	r := Solve("sqrt(x+1) = x-1")
	found := false
	for _, s := range r.Steps {
		if s.Rule == "reject" && strings.Contains(s.Reason, "x = 0") && strings.Contains(s.Reason, "false solution") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected a step rejecting x = 0")
	}
}

func TestRationalStatesExcludedValues(t *testing.T) {
	r := Solve("1/(x-1) + 2 = 3/(x-1)")
	if len(r.Steps) == 0 || r.Steps[0].Rule != "domain" || !strings.Contains(r.Steps[0].Reason, "x != 1") {
		t.Errorf("first step should state x != 1, got %+v", r.Steps)
	}
}
