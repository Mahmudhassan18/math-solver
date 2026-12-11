# mathsolver

A step-by-step math solver written in Go, where every step is checked by a separate program.

The engine (Go, standard library only) reads typed math, then simplifies expressions, solves
equations in one variable, or takes derivatives. It writes out each change as its own step with a
short reason. An independent checker (Python, standard library only, sharing no code with the
engine) tests every step and the final answer. The checker uses exact arithmetic at many random
rational points, plus an exact analysis of where each expression is defined. A generator builds
problems from known answers, and SymPy is used only as an outside judge of those answers.

All math is exact. `1/3` stays `1/3`, `sqrt(8)` becomes `2*sqrt(2)`, and the quadratic formula
gives `1 ± sqrt(2)`. Answers never contain floats.

```
Problem:  solve sqrt(x+1) = x-1
Read as:  sqrt(x + 1) = x - 1
LaTeX:    \sqrt{x + 1} = x - 1

Steps:
  1. square both sides (this can add false solutions, so each one is checked at the end)   [checked]
       x + 1 = (x - 1)^2
  2. right side: expand (x - 1)^2   [checked]
       x + 1 = x^2 - 2x + 1
  3. move every term to the right side, then swap the sides   [checked]
       x^2 - 3x = 0
  4. factor out x   [checked]
       x(x - 3) = 0
  5. a product is 0 only when one of its factors is 0   [checked]
       x = 0   or   x - 3 = 0
  6. solve each equation   [checked]
       x = 0   or   x = 3
  7. check x = 0 in the original equation: the left side is 1 but the right side is -1, so it is a false solution; reject it   [checked]
       x = 3
  8. check x = 3 in the original equation: both sides equal 2   [checked]
       x = 3

Answer:   x = 3
LaTeX:    x = 3
Every step was verified by the independent checker.
```

## Layout

| folder | what it is | language |
|---|---|---|
| `engine/` | reader, printers (plain and LaTeX), simplifier, equation solver, derivatives | Go, standard library only |
| `cmd/mathsolver/` | command-line program | Go |
| `checker/` | independent checker: its own reader, exact numbers, domain analysis, step rules | Python 3, standard library only |
| `generator/` | seeded problem generator that builds each problem from a known answer | Python 3, standard library only |
| `sympy_check/` | `verify.py`: SymPy confirms the generator's answers and rejects spoiled ones | Python 3 + SymPy (the only place SymPy is used) |
| `scripts/run_suite.py` | runs about 2,000 generated problems through the engine and the checker | Python 3 |
| `tests/` | Python unit tests for the tools | Python 3 |

`go.mod` has no `require` lines. The engine builds and runs offline.

## Running it

Requires Go 1.24 or newer. Python 3 is needed only for the checker. Without it, the CLI still
solves problems and says that the steps were not checked.

```bash
go run ./cmd/mathsolver "solve sqrt(x+1) = x-1"
```

```bash
go run ./cmd/mathsolver "simplify (x^2-1)/(x-1)"
```

```bash
go run ./cmd/mathsolver "derive sin(x^2)"
```

Commands: `simplify EXPR`, `solve EQUATION`, `derive EXPR` (also `differentiate`, `diff`, or
`d/dx EXPR`). Flags:

- `--json` prints the result as JSON, including the steps in plain text and LaTeX.
- `--latex` shows LaTeX for every step.
- `--no-check` skips the checker.
- `--batch` reads JSON lines `{"id": ..., "cmd": ...}` from stdin and writes one JSON result per line.

Output:
- **Read as** shows how the input was understood, with every operation written out (for example,
  `1/2x` reads as `(1/2)*x`).
- Each step carries a reason and a mark: `[checked]`, `[not verified: …]` or `[CHECK FAILED: …]`.
- **Valid for** gives the conditions under which the answer holds (`x != 1`).
- Bad input gets an error message with a caret under the problem spot:

```
Problem:  simplify 2x +* 3
Error:    unexpected '*' (missing a number or variable?)
          2x +* 3
              ^
```

If the engine can't solve something, it says so and doesn't guess:

```
Problem:  solve x^3+x+1=0
No answer: I cannot solve this degree-3 equation exactly (no rational roots to factor out), and I will not guess
```

### What it reads

`x^2`, `x**2`, `2x`, `1/2x` (= `(1/2)*x`), `-x^2` (= `-(x^2)`), `2^3^2` (right-associative, = 512),
`sqrt()`, `ln()`, `log()` (base 10), `log(x, b)` (base b), `sin`, `cos`, `tan`, `exp()`, `e`, `pi`,
`e^2x` (= `e^(2x)`), implicit products like `2(x+1)(x-1)` and `x sin(x)`, and `d/dx(...)`.

### The checker by itself

```bash
python3 -m checker compare "(x^2-1)/(x-1)" "x+1"        # SAME when x != 1
```

```bash
python3 -m checker compare "ln(x)+ln(x-2)" "ln(x^2-2x)"  # SAME when x > 2
```

```bash
python3 -m checker compare "x+1" "x+2"                  # DIFFERENT (at x = 58/7)
```

```bash
go run ./cmd/mathsolver --json --no-check "solve 2x+1=5" | python3 -m checker steps
```

### The generator

```bash
python3 -m generator --seed 7 --count 5 --family solve_sqrt
```

The same seed always gives the same problems. Each problem is a JSON line with its true answer.

## Running the tests

Engine and CLI (Go):

```bash
go test ./...
```

Tools (checker, generator, independence checks, a small end-to-end suite run, and the SymPy judge
when `.venv` exists):

```bash
python3 -m unittest
```

The full run of 2,000 generated problems (`--count`, `--seed`, `--family` and
`--show-failures` are optional):

```bash
python3 scripts/run_suite.py
```

The SymPy judge, in a virtualenv at `.venv` (it's in `.gitignore`):

```bash
python3 -m venv .venv && .venv/bin/pip install sympy
```

```bash
.venv/bin/python sympy_check/verify.py --count 2000
```

## Latest results

`python3 scripts/run_suite.py` (seed 2026, 2,000 problems). A problem counts as **right** only if
every step is proven by the checker and the final answer matches the generator's known answer.
A step the checker can't prove counts as a wrong step.

| family | problems | right | wrong | refused | steps checked | wrong steps | avg engine ms |
|---|---:|---:|---:|---:|---:|---:|---:|
| simplify_polynomial | 106 | 106 | 0 | 0 | 245 | 0 | 0.57 |
| simplify_product | 106 | 106 | 0 | 0 | 212 | 0 | 0.37 |
| simplify_rational | 106 | 106 | 0 | 0 | 422 | 0 | 0.96 |
| simplify_radical | 106 | 106 | 0 | 0 | 195 | 0 | 0.11 |
| simplify_fraction | 106 | 106 | 0 | 0 | 106 | 0 | 0.06 |
| simplify_exponents | 105 | 105 | 0 | 0 | 210 | 0 | 0.60 |
| simplify_add_fractions | 105 | 105 | 0 | 0 | 669 | 0 | 2.45 |
| solve_linear | 105 | 105 | 0 | 0 | 478 | 0 | 0.25 |
| solve_quadratic_factor | 105 | 105 | 0 | 0 | 457 | 0 | 0.40 |
| solve_quadratic_formula | 105 | 105 | 0 | 0 | 499 | 0 | 0.61 |
| solve_rational | 105 | 105 | 0 | 0 | 678 | 0 | 0.35 |
| solve_sqrt | 105 | 105 | 0 | 0 | 779 | 0 | 0.43 |
| derive_polynomial | 105 | 105 | 0 | 0 | 914 | 0 | 0.59 |
| derive_power | 105 | 105 | 0 | 0 | 770 | 0 | 0.92 |
| derive_product | 105 | 105 | 0 | 0 | 652 | 0 | 0.44 |
| derive_quotient | 105 | 105 | 0 | 0 | 1073 | 0 | 1.22 |
| derive_chain | 105 | 105 | 0 | 0 | 611 | 0 | 0.53 |
| derive_exp_log | 105 | 105 | 0 | 0 | 301 | 0 | 0.15 |
| derive_trig | 105 | 105 | 0 | 0 | 423 | 0 | 0.21 |
| **total** | 2000 | 2000 | 0 | 0 | 9694 | 0 | 0.59 |

Engine wall time was 1.3 s for all 2,000 problems. Checking took 21.4 s.

**0 wrong steps, 0 wrong final answers, 0 refusals.**

SymPy judge (`sympy_check/verify.py --count 2000`, SymPy 1.14.0): **2000/2000 generator answers
confirmed, 4507/4507 spoiled answers rejected, 0 failures.**

## Decisions

Choices I made without being able to ask:

**Architecture**

1. **Checker in Python, not Go.** A second language makes accidental code sharing impossible. The
   checker has its own reader, number system, evaluator and domain analysis. `tests/test_robustness.py`
   checks that `checker/` and `generator/` import neither each other nor SymPy.
2. **JSON between engine and checker.** Each step is a JSON object with `from`, `to`, a rule name and
   a reason. Equation steps also carry a relation (`equiv` or `implies`) and any added assumptions.
   The checker verifies what each step claims. The CLI runs `python3 -m checker steps` on the result.
   It prints each step's status and never hides a failed check.

**The checker**

3. **How the checker decides.** It evaluates both sides at many random rational points (small and
   wide ranges), using exact numbers of the form `a + b*sqrt(m) + …` with rational `a, b`.
   Transcendental values (`ln`, `sin`, `e^x` at most points) use 70-digit decimals. These count as
   equal only if they agree to about 45 digits.
   - It finds where each side is defined (denominators, square roots, logarithms) and compares
     those domains exactly. For one variable, this uses real roots and Sturm sequences.
   - The verdict is SAME, DIFFERENT, `SAME when <conditions>`, or UNKNOWN.
   - It never says SAME after finding a point where the two sides differ, or where one side is
     defined and the other is not.
4. **"Unverified" is not "wrong".** The checker separates a step that is provably wrong (a point
   where the two sides differ) from one it can't prove, for example because of nested radicals or
   empty domains. The CLI shows both. The test suite counts both as failures.
5. **Equation steps follow explicit rules.** These are equivalent rewrite, multiply both sides,
   split a product, square both sides (`implies`, so false solutions must be rejected later), list
   roots, reject a candidate, state the domain, or a note. Rejecting a solution is a step, and the
   checker confirms that the rejected value really fails the original equation. Final solution
   sets are checked against the original equation, so no solution is missed or added. For
   polynomial and rational equations this is checked exactly.

**Output style**

6. **Standard forms.**
   - Simplify answers are expanded polynomials, or a reduced fraction with integer coefficients
     whose numerator and denominator are expanded or factored, whichever is simpler. Like terms
     are combined and radicals are simplified and rationalized.
   - Coefficients that are fractions print as `x/2` rather than `(1/2)x`.
   - Derivatives are tidied, but powers of sums such as `(2x + 1)^4` stay as they are, since that
     is how a teacher writes `10(2x + 1)^4`.
7. **Lost conditions are stated.** When a step changes the domain (cancelling `x - 1`, or
   `ln(a) + ln(b) = ln(ab)`), the step says so, as in "cancel the common factor x - 1, x != 1".
   The answer lists the conditions under "Valid for". Rational equations state their excluded
   values as a step.
8. **One change per step.** The simplifier applies the first matching rule, from the innermost
   part outward, in a fixed priority order: numbers, roots, function values, signs, monomials,
   fractions, expanding, distributing, like terms, adding fractions. The derivative engine applies
   one rule per step and names it. The chain rule names its inner part.

**Reading input**

9. **`1/2x` means `(1/2)*x`** as required. Similarly, `e^2x` means `e^(2x)`: when an exponent is a
   number directly followed by a variable, both belong to the exponent. This applies only to `e`: `2^3x` reads as `(2^3)*x`.
   `log` is base 10, and `log(x, b)` is base `b`. Words the reader doesn't know before `(` give an
   "unknown function" error, rather than being read as a product of letters.

**What it refuses**

10. **The solver refuses instead of guessing.** It handles one variable. It refuses:
    - equations with `ln`, trig functions, or the variable in an exponent;
    - square roots mixed with fractions;
    - polynomials of degree 3 or more that have no rational roots to factor out.

    If a degree-3+ polynomial has rational roots, it is factored and solved. Results like `1/0`
    or `ln(0)` are refused with a message rather than shown with steps.
11. **Floats appear only internally in the engine,** to detect undefined constants such as
    `ln(-1)`. All results and steps are exact. The engine's own candidate checks (for square-root
    equations) are exact first, then use 256-bit arithmetic for transcendental leftovers.

**Testing**

12. **The generator builds problems backwards from answers.** For example, it picks roots and then
    builds a factorable quadratic, or picks an extraneous root for a square-root equation, or a
    function whose derivative is known. 15% of the quadratic-formula problems have no real roots,
    and their expected answer is "no real solution". The 19 families are spread evenly across
    simplify, solve and derive.
13. **SymPy is a judge only.** `sympy_check/verify.py` checks each generator answer independently,
    using `simplify` and `solveset` over the reals. It also checks that spoiled answers are
    rejected: an answer plus 1, a changed polynomial, an extra, missing or shifted solution. Its
    unit test runs a smaller sample and is skipped when `.venv` is missing.
14. **Fuzzing, beyond the required tests.** During development I also fed the engine random exotic
    expressions (nested roots, functions of constants, `x/x` inside functions). The remaining
    issues were all steps the checker can't prove, never wrong ones. Most of these cases also
    print as `[not verified: …]` in the CLI.

**Scope**

15. **Not included, as asked:** integrals, limits, a web page, and "check my work". The CLI
    answers `integrate …` or `limit …` with a clear "not supported" message.
