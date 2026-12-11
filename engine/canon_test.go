package engine

import "testing"

func TestCanon(t *testing.T) {
	cases := map[string]string{
		"3x + 2(x - 4) - x":            "4x - 8",
		"(x^2-1)/(x-1)":                "x + 1",
		"sqrt(8)":                      "2*sqrt(2)",
		"1/3":                          "1/3",
		"1/2 + 1/3":                    "5/6",
		"2^3^2":                        "512",
		"(x+1)^2":                      "x^2 + 2x + 1",
		"1/(x-1) + 1/(x+1)":            "2x/(x^2 - 1)",
		"x^2*x^3/x":                    "x^4",
		"sqrt(2)*sqrt(6)":              "2*sqrt(3)",
		"1/sqrt(2)":                    "sqrt(2)/2",
		"(2 + sqrt(8))/2":              "1 + sqrt(2)",
		"(3 + sqrt(5))/2":              "(3 + sqrt(5))/2",
		"x/2 + x/3":                    "5x/6",
		"sqrt(x)^2":                    "x",
		"2x*sin(x) + x^2*cos(x)":       "x^2*cos(x) + 2x*sin(x)",
		"ln(1) + ln(e) + log(100)":     "3",
		"-x - x":                       "-2x",
		"(x - 1)/(1 - x)":              "-1",
		"1/(2 - sqrt(3))":              "2 + sqrt(3)",
		"e^0 + sin(0) + cos(pi)":       "0",
		"x^(1/2)*x^(1/2)":              "x",
		"1/x^(1/2)":                    "1/sqrt(x)",
	}
	for in, want := range cases {
		e, err := Parse(in)
		if err != nil {
			t.Fatal(err)
		}
		c, err := Canon(e, CanonOpts{})
		if err != nil {
			t.Errorf("Canon(%q): %v", in, err)
			continue
		}
		if got := Plain(c); got != want {
			t.Errorf("Canon(%q) = %q, want %q", in, got, want)
		}
	}
	tidy := map[string]string{
		"5(2x+1)^4*2":   "10(2x + 1)^4",
		"3*(2x)":        "6x",
	}
	for in, want := range tidy {
		e, _ := Parse(in)
		c, err := Canon(e, CanonOpts{Tidy: true})
		if err != nil {
			t.Fatal(err)
		}
		if got := Plain(c); got != want {
			t.Errorf("Tidy(%q) = %q, want %q", in, got, want)
		}
	}
}
