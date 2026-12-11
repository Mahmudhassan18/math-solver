"""Checker edge cases found by fuzzing, the wrong/unverified split, code independence,
and a small end-to-end run of the suite script."""
import ast
import os
import subprocess
import sys
import unittest

from checker.compare import compare
from checker.steps import check_step

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))


def step(a, b, assume=()):
    return check_step({"kind": "expr", "rule": "t", "reason": "t", "from": a, "to": b,
                       "assume": list(assume)})


class TestEdgeCases(unittest.TestCase):
    def test_conditions_with_radical_coefficients(self):
        a = "(1/(2*sqrt(2*sqrt(2)/x - x)))*((0*x - 2*sqrt(2))/x^2 - 1)"
        b = "(1/(2*sqrt((-x^2 + 2*sqrt(2))/x)))*((0*x - 2*sqrt(2))/x^2 - 1)"
        self.assertEqual(compare(a, b).kind, "SAME")

    def test_factored_denominator(self):
        a = "(2/7 + x/2)/((sqrt(2) + x)*ln(x))"
        b = "(2/7 + x/2)/(sqrt(2)*ln(x) + x*ln(x))"
        self.assertEqual(compare(a, b).kind, "SAME")

    def test_never_same_when_different(self):
        for a, b in [("sqrt(x^2)", "x"), ("ln(x^2)", "2ln(x)"), ("x/x", "1 + 0*sqrt(x)"),
                     ("(x+1)^2", "x^2 + 1"), ("sin(x)^2 + cos(x)^2", "1 + x/10^30")]:
            self.assertNotEqual(compare(a, b).kind, "SAME", (a, b))

    def test_wrong_versus_unverified(self):
        self.assertEqual(step("2x + 3x", "6x").status, "wrong")
        self.assertEqual(step("2x + 3x", "5x").status, "ok")
        self.assertEqual(step("x^2/x", "x", ["x != 0"]).status, "ok")
        # a lost condition that is not declared is not accepted
        self.assertNotEqual(step("x^2/x", "x").status, "ok")


class TestIndependence(unittest.TestCase):
    def imports(self, folder):
        names = set()
        for dirpath, _, files in os.walk(os.path.join(ROOT, folder)):
            for f in files:
                if f.endswith(".py"):
                    tree = ast.parse(open(os.path.join(dirpath, f)).read())
                    for node in ast.walk(tree):
                        if isinstance(node, ast.Import):
                            names.update(a.name.split(".")[0] for a in node.names)
                        elif isinstance(node, ast.ImportFrom) and node.level == 0:
                            names.add(node.module.split(".")[0])
        return names

    def test_checker_and_generator_share_nothing(self):
        self.assertFalse({"generator", "sympy", "sympy_check"} & self.imports("checker"))
        self.assertFalse({"checker", "sympy", "sympy_check"} & self.imports("generator"))

    def test_engine_is_stdlib_only(self):
        mod = open(os.path.join(ROOT, "go.mod")).read()
        self.assertNotIn("require", mod)


class TestSuiteScript(unittest.TestCase):
    def test_small_run(self):
        r = subprocess.run([sys.executable, os.path.join(ROOT, "scripts", "run_suite.py"),
                            "--count", "60", "--seed", "11"], capture_output=True, text=True,
                           cwd=ROOT, timeout=600)
        self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
        self.assertIn("| **total** |", r.stdout)


if __name__ == "__main__":
    unittest.main()
