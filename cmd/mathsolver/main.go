// Command mathsolver solves math step by step.
//
//	mathsolver "simplify (x^2-1)/(x-1)"
//	mathsolver "solve sqrt(x+1) = x-1"
//	mathsolver "derive x^2*sin(x)"
//	mathsolver --json "..."     machine-readable result
//	mathsolver --batch          JSON lines in ({"id":..,"cmd":..}), JSON lines out
//	mathsolver --no-check "..." skip running the independent checker
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"mathsolver/engine"
)

func run(cmd string) engine.Result {
	start := time.Now()
	cmd = strings.TrimSpace(cmd)
	verb, rest := cmd, ""
	if i := strings.IndexAny(cmd, " \t"); i >= 0 {
		verb, rest = cmd[:i], strings.TrimSpace(cmd[i+1:])
	}
	var res engine.Result
	switch strings.ToLower(verb) {
	case "simplify":
		res = engine.Simplify(rest)
	case "solve":
		res = engine.Solve(rest)
	case "derive", "differentiate", "diff", "d/dx":
		res = engine.Derive(rest)
	case "integrate", "integral", "limit", "lim":
		res = engine.Result{Input: cmd, Status: "error", Steps: []engine.Step{}, Assume: []string{},
			Message: verb + " is not supported (only simplify, solve and derive)"}
	default:
		res = engine.Result{Input: cmd, Status: "error", Steps: []engine.Step{}, Assume: []string{},
			Message: "start with simplify, solve or derive, e.g. \"solve 2x + 3 = 7\""}
	}
	res.ElapsedMS = float64(time.Since(start).Microseconds()) / 1000
	return res
}

func main() {
	args := os.Args[1:]
	asJSON, batch, check, latex := false, false, true, false
	var words []string
	for _, a := range args {
		switch a {
		case "--json":
			asJSON = true
		case "--batch":
			batch = true
		case "--no-check":
			check = false
		case "--latex":
			latex = true
		case "-h", "--help":
			fmt.Println(usage)
			return
		default:
			words = append(words, a)
		}
	}
	if batch {
		runBatch()
		return
	}
	if len(words) == 0 {
		fmt.Println(usage)
		os.Exit(2)
	}
	res := run(strings.Join(words, " "))
	if asJSON {
		b, _ := json.MarshalIndent(res, "", "  ")
		fmt.Println(string(b))
	} else {
		var verdicts *checkOutput
		if check && res.Status == "ok" {
			verdicts = runChecker(res)
		}
		printHuman(res, verdicts, latex)
	}
	if res.Status == "error" {
		os.Exit(1)
	}
}

const usage = `usage: mathsolver [--json] [--latex] [--no-check] "simplify EXPR" | "solve EQUATION" | "derive EXPR"
       mathsolver --batch   (JSON lines {"id":..,"cmd":..} on stdin)`

func runBatch() {
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1<<20), 1<<20)
	out := bufio.NewWriter(os.Stdout)
	defer out.Flush()
	for in.Scan() {
		var req struct {
			ID  string `json:"id"`
			Cmd string `json:"cmd"`
		}
		if err := json.Unmarshal(in.Bytes(), &req); err != nil {
			continue
		}
		res := func() (r engine.Result) {
			defer func() {
				if p := recover(); p != nil {
					r = engine.Result{Input: req.Cmd, Status: "error", Message: fmt.Sprint("internal error: ", p),
						Steps: []engine.Step{}, Assume: []string{}}
				}
			}()
			return run(req.Cmd)
		}()
		b, _ := json.Marshal(struct {
			ID string `json:"id"`
			engine.Result
		}{req.ID, res})
		out.Write(b)
		out.WriteString("\n")
		out.Flush()
	}
}

type checkOutput struct {
	Steps []struct {
		OK     bool   `json:"ok"`
		Why    string `json:"why"`
		Status string `json:"status"`
	} `json:"steps"`
	Final *struct {
		OK  bool   `json:"ok"`
		Why string `json:"why"`
	} `json:"final"`
}

// findRoot locates the project folder that holds checker/ (for running the Python checker).
func findRoot() string {
	var starts []string
	if wd, err := os.Getwd(); err == nil {
		starts = append(starts, wd)
	}
	if exe, err := os.Executable(); err == nil {
		starts = append(starts, filepath.Dir(exe))
	}
	for _, s := range starts {
		for d := s; ; d = filepath.Dir(d) {
			if _, err := os.Stat(filepath.Join(d, "checker", "steps.py")); err == nil {
				return d
			}
			if filepath.Dir(d) == d {
				break
			}
		}
	}
	return ""
}

func runChecker(res engine.Result) *checkOutput {
	root := findRoot()
	py, err := exec.LookPath("python3")
	if root == "" || err != nil {
		return nil
	}
	b, _ := json.Marshal(res)
	c := exec.Command(py, "-m", "checker", "steps")
	c.Dir = root
	c.Stdin = strings.NewReader(string(b))
	out, _ := c.Output()
	var co checkOutput
	if json.Unmarshal(out, &co) != nil || len(co.Steps) != len(res.Steps) {
		return nil
	}
	return &co
}

func show(v any) string {
	if xs, ok := v.([]any); ok {
		var ss []string
		for _, x := range xs {
			ss = append(ss, fmt.Sprint(x))
		}
		v = ss
	}
	switch x := v.(type) {
	case string:
		return x
	case []string:
		if len(x) == 0 {
			return "(no equations left)"
		}
		return strings.Join(x, "   or   ")
	}
	return fmt.Sprint(v)
}

func printHuman(res engine.Result, ver *checkOutput, latex bool) {
	fmt.Printf("Problem:  %s\n", strings.TrimSpace(res.Type+" "+res.Input))
	if res.Status == "error" {
		fmt.Printf("Error:    %s\n", res.Message)
		if res.ErrorPos > 0 {
			fmt.Printf("          %s\n          %s^\n", res.Input, strings.Repeat(" ", res.ErrorPos-1))
		}
		return
	}
	fmt.Printf("Read as:  %s\n", res.ReadAs)
	fmt.Printf("LaTeX:    %s\n", res.ReadTeX)
	if len(res.Steps) > 0 {
		fmt.Println("\nSteps:")
		for i, s := range res.Steps {
			mark := ""
			if ver != nil {
				if ver.Steps[i].OK {
					mark = "   [checked]"
				} else if ver.Steps[i].Status == "unverified" {
					mark = "   [not verified: the checker could not prove this step (" + ver.Steps[i].Why + ")]"
				} else {
					mark = "   [CHECK FAILED: " + ver.Steps[i].Why + "]"
				}
			}
			fmt.Printf("%3d. %s%s\n", i+1, s.Reason, mark)
			fmt.Printf("       %s\n", show(s.To))
			if latex {
				fmt.Printf("       LaTeX: %s\n", show(s.ToTeX))
			}
		}
	}
	fmt.Println()
	if res.Status == "refused" {
		fmt.Printf("No answer: %s\n", res.Message)
		return
	}
	fmt.Printf("Answer:   %s\n", res.Answer)
	if res.AnswerTeX != "" {
		fmt.Printf("LaTeX:    %s\n", res.AnswerTeX)
	}
	if res.Type == "simplify" && len(res.Assume) > 0 {
		fmt.Printf("Valid for: %s\n", strings.Join(res.Assume, " and "))
	}
	if ver == nil {
		fmt.Println("(checker not run)")
	} else {
		ok := true
		for _, s := range ver.Steps {
			ok = ok && s.OK
		}
		if ver.Final != nil {
			ok = ok && ver.Final.OK
		}
		if ok {
			fmt.Println("Every step was verified by the independent checker.")
		} else {
			fmt.Println("WARNING: the checker rejected something above.")
		}
	}
}
