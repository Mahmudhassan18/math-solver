#!/usr/bin/env python3
"""SymPy as an outside judge of the generator.

  .venv/bin/python sympy_check/verify.py [--seed 2026] [--count 2000]

For every generated problem SymPy must confirm the generator's answer, and must
reject several spoiled versions of it (answer + 1, answer * 2, a wrong or
missing or extra solution).  SymPy is only used here, never by the engine or
the checker.
"""
import argparse
import os
import sys

import sympy as sp
from sympy.parsing.sympy_parser import (parse_expr, standard_transformations,
                                        implicit_multiplication_application, convert_xor)

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
sys.path.insert(0, ROOT)
from generator import generate  # noqa: E402

X = sp.Symbol("x", real=True)
TRANSFORMS = standard_transformations + (implicit_multiplication_application, convert_xor)
LOCALS = {"x": X, "e": sp.E, "pi": sp.pi, "ln": sp.log, "sqrt": sp.sqrt, "sin": sp.sin, "cos": sp.cos,
          "tan": sp.tan, "log": lambda a, b=10: sp.log(a, b), "exp": sp.exp}


def P(s):
    return parse_expr(s, local_dict=LOCALS, transformations=TRANSFORMS)


def is_zero(expr):
    return sp.simplify(expr) == 0


def equal(a, b):
    return is_zero(a - b)


def truth_ok(p, answer=None, solutions=None):
    """Does SymPy agree that this answer is right for problem p?"""
    if p["type"] == "solve":
        L, R = p["problem"].split("=")
        sols = sp.solveset(sp.Eq(P(L), P(R)), X, domain=sp.S.Reals)
        if sols == sp.S.EmptySet:
            sols = []
        elif isinstance(sols, sp.FiniteSet):
            sols = list(sols)
        else:
            return False
        claimed = [P(s) for s in solutions]
        if len(claimed) != len(sols):
            return False
        used = set()
        for c in claimed:
            for i, s in enumerate(sols):
                if i not in used and equal(c, s):
                    used.add(i)
                    break
            else:
                return False
        return True
    f = P(p["problem"])
    target = sp.diff(f, X) if p["type"] == "derive" else f
    return equal(target, P(answer))


def spoiled(p):
    """Wrong variants of the right answer."""
    if p["type"] == "solve":
        s = p["solutions"]
        out = []
        if s:
            out.append(["(%s) + 1" % s[0]] + s[1:])
            out.append(s[:-1])
            out.append(s + ["(%s) + 7/3" % s[-1]])
        else:
            out.append(["0"])
            out.append(["1"])
        return [("solutions", v) for v in out]
    a = p["answer"]
    return [("answer", "(%s) + 1" % a), ("answer", "(%s) - x^3 - 1/7" % a)]


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--seed", type=int, default=2026)
    ap.add_argument("--count", type=int, default=2000)
    a = ap.parse_args()
    problems = generate(a.seed, a.count)
    confirmed = rejected = 0
    failures = []
    by_family = {}
    for p in problems:
        fam = by_family.setdefault(p["family"], [0, 0, 0])
        ok = truth_ok(p, p.get("answer"), p.get("solutions"))
        if ok:
            confirmed += 1
            fam[0] += 1
        else:
            failures.append(("answer not confirmed", p))
        for kind, val in spoiled(p):
            bad_ok = truth_ok(p, val if kind == "answer" else None, val if kind == "solutions" else None)
            if bad_ok:
                failures.append(("spoiled answer accepted: %r" % (val,), p))
            else:
                rejected += 1
                fam[1] += 1
            fam[2] += 1
    print("| family | answers confirmed | spoiled answers rejected |")
    print("|---|---:|---:|")
    for fam, (c, r, n) in by_family.items():
        total = sum(1 for p in problems if p["family"] == fam)
        print("| %s | %d / %d | %d / %d |" % (fam, c, total, r, n))
    print("\nSymPy %s: %d/%d answers confirmed, %d spoiled answers rejected, %d failures" % (
        sp.__version__, confirmed, len(problems), rejected, len(failures)))
    for why, p in failures[:20]:
        print("FAIL", why, p)
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
