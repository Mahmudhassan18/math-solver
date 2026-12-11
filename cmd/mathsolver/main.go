// Command mathsolver reads math and (for now) prints how it was read.
package main

import (
	"fmt"
	"os"
	"strings"

	"mathsolver/engine"
)

func main() {
	in := strings.Join(os.Args[1:], " ")
	e, err := engine.Parse(in)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	fmt.Println("Read as:", engine.Explicit(e))
	fmt.Println("Plain:  ", engine.Plain(e))
	fmt.Println("LaTeX:  ", engine.LaTeX(e))
}
