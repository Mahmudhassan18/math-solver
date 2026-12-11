package main

import "testing"

func TestRun(t *testing.T) {
	cases := []struct{ cmd, status, answer string }{
		{"solve sqrt(x+1) = x-1", "ok", "x = 3"},
		{"simplify (x^2-1)/(x-1)", "ok", "x + 1"},
		{"derive x^2", "ok", "2x"},
		{"Simplify 1/2 + 1/3", "ok", "5/6"},
		{"solve x^3 + x + 1 = 0", "refused", ""},
		{"simplify (x+1", "error", ""},
		{"integrate x", "error", ""},
		{"hello", "error", ""},
	}
	for _, c := range cases {
		r := run(c.cmd)
		if r.Status != c.status || r.Answer != c.answer {
			t.Errorf("run(%q) = %s %q (%s), want %s %q", c.cmd, r.Status, r.Answer, r.Message, c.status, c.answer)
		}
	}
}
