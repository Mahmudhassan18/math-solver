package engine

import (
	"strings"
	"testing"
)

func TestDerive(t *testing.T) {
	cases := map[string]string{
		"x^2*sin(x)":  "x^2*cos(x) + 2x*sin(x)",
		"(2x+1)^5":    "10(2x + 1)^4",
		"ln(x)":       "1/x",
		"log(x)":      "1/(x*ln(10))",
		"sin(x)/x":    "(x*cos(x) - sin(x))/x^2",
		"e^(x^2)":     "2x*e^(x^2)",
		"tan(3x)":     "3/cos(3x)^2",
		"sqrt(x)":     "1/(2*sqrt(x))",
		"5":           "0",
		"3x^2 + 2x":   "6x + 2",
	}
	for in, want := range cases {
		r := Derive(in)
		if r.Status != "ok" || r.Answer != want {
			t.Errorf("Derive(%q) = %q (%s %s), want %q", in, r.Answer, r.Status, r.Message, want)
		}
	}
	if r := Derive("x^x"); r.Status != "refused" {
		t.Errorf("x^x should be refused")
	}
}

func TestChainRuleShowsInnerPart(t *testing.T) {
	r := Derive("sin(x^2 + 1)")
	if !strings.Contains(r.Steps[0].Reason, "chain rule") || !strings.Contains(r.Steps[0].Reason, "inner part u = x^2 + 1") {
		t.Errorf("first step should name the chain rule and inner part, got %q", r.Steps[0].Reason)
	}
	r = Derive("x^3*cos(x)")
	if !strings.HasPrefix(r.Steps[0].Reason, "product rule") {
		t.Errorf("expected product rule, got %q", r.Steps[0].Reason)
	}
}
