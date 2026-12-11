import unittest
from fractions import Fraction

from checker.compare import compare
from checker.parse import read, ReadError
from checker.steps import check_step
from checker.values import Alg
from checker import domain


def verdict(a, b, assume=()):
    return str(compare(a, b, list(assume)))


class TestRead(unittest.TestCase):
    def test_conventions(self):
        from checker.evaluate import evaluate
        self.assertEqual(evaluate(read("2^3^2"), {}).rational(), 512)
        self.assertEqual(evaluate(read("1/2x"), {"x": Fraction(4)}).rational(), 2)
        self.assertEqual(evaluate(read("-x^2"), {"x": Fraction(3)}).rational(), -9)
        self.assertEqual(read("e^2x"), read("e^(2x)"))
        self.assertEqual(read("x**2"), read("x^2"))

    def test_errors(self):
        for bad in ["", "(x", "2 3", "x $ 1", "sin(x, y)"]:
            with self.assertRaises(ReadError):
                read(bad)


class TestAlg(unittest.TestCase):
    def test_radicals(self):
        r2 = Alg({2: Fraction(1)})
        self.assertTrue((r2 * r2 - Alg.rat(2)).is_zero())
        x = Alg({1: Fraction(1), 2: Fraction(1), 3: Fraction(2)})
        self.assertTrue((x * x.inverse() - Alg.rat(1)).is_zero())
        self.assertEqual(Alg({1: Fraction(1), 2: Fraction(-1)}).sign(), -1)


class TestCompare(unittest.TestCase):
    def test_same(self):
        self.assertEqual(verdict("(x+1)^2", "x^2+2x+1"), "SAME")
        self.assertEqual(verdict("sqrt(8)", "2*sqrt(2)"), "SAME")
        self.assertEqual(verdict("1/(x-1)+1/(x+1)", "2x/(x^2-1)"), "SAME")
        self.assertEqual(verdict("sin(x)^2+cos(x)^2", "1"), "SAME")
        self.assertEqual(verdict("d/dx(x^2*sin(x))", "2x*sin(x)+x^2*cos(x)"), "SAME")
        self.assertEqual(verdict("log(x, 2)", "ln(x)/ln(2)"), "SAME")

    def test_conditions(self):
        self.assertEqual(verdict("(x^2-1)/(x-1)", "x+1"), "SAME when x != 1")
        self.assertEqual(verdict("ln(x)+ln(x-2)", "ln(x^2-2x)"), "SAME when x > 2")
        self.assertEqual(verdict("sqrt(x)^2", "x"), "SAME when x >= 0")
        self.assertEqual(verdict("(x^2-1)/(x-1)", "x+1", ["x != 1"]), "SAME")
        self.assertEqual(verdict("x^2/x^2", "1"), "SAME when x != 0")

    def test_different(self):
        for a, b in [("(x+1)^2", "x^2+1"), ("1/3", "0.333"), ("sqrt(x^2)", "x"),
                     ("2*sqrt(2)", "sqrt(2)*2.0001"), ("e^x", "1 + x + x^2/2 + x^3/6"),
                     ("ln(x)+ln(x-2)", "ln(x^2+2x)"), ("sin(2x)", "2sin(x)")]:
            self.assertTrue(verdict(a, b).startswith("DIFFERENT"), (a, b, verdict(a, b)))

    def test_never_same_for_tiny_difference(self):
        self.assertTrue(verdict("x", "x + 1/10^30").startswith("DIFFERENT"))
        self.assertTrue(verdict("pi", "355/113").startswith("DIFFERENT"))


class TestDomain(unittest.TestCase):
    def test_real_roots(self):
        P = [Fraction(c) for c in (-6, 11, -6, 1)]  # (x-1)(x-2)(x-3)
        self.assertEqual(domain.real_roots(P), [1, 2, 3])
        self.assertIsNone(domain.real_roots([Fraction(-2), Fraction(0), Fraction(1)]))
        self.assertEqual(domain.real_roots([Fraction(2), Fraction(0), Fraction(1)]), [])


class TestSteps(unittest.TestCase):
    def eq(self, rule, frm, to, **kw):
        return bool(check_step(dict(kind="eq", rule=rule, **{"from": frm, "to": to}, **kw)))

    def test_rules(self):
        self.assertTrue(self.eq("same", ["2x+3 = 7"], ["2x = 4"]))
        self.assertFalse(self.eq("same", ["2x = 4"], ["x = 3"]))
        self.assertTrue(self.eq("square", ["sqrt(x+1) = x-1"], ["x + 1 = (x-1)^2"], relation="implies"))
        self.assertFalse(self.eq("square", ["sqrt(x+1) = x-1"], ["x + 1 = (x-1)^2"], relation="equiv"))
        self.assertTrue(self.eq("split", ["x(x - 3) = 0"], ["x = 0", "x - 3 = 0"]))
        self.assertTrue(self.eq("roots", ["x^2 - 2x - 1 = 0"], ["x = 1 + sqrt(2)", "x = 1 - sqrt(2)"]))
        self.assertFalse(self.eq("roots", ["x^2 - 2x - 1 = 0"], ["x = 1 + sqrt(2)"]))
        self.assertTrue(self.eq("roots", ["x^2 + 1 = 0"], []))
        self.assertTrue(self.eq("reject", ["x = 0", "x = 3"], ["x = 3"], original="sqrt(x+1) = x-1"))
        self.assertFalse(self.eq("reject", ["x = 0", "x = 3"], ["x = 0"], original="sqrt(x+1) = x-1"))
        self.assertTrue(self.eq("mul", ["1/(x-1) + 2 = 3/(x-1)"], ["1 + 2(x-1) = 3"], factor="x-1",
                                assume=["x != 1"]))

    def test_expr_steps(self):
        ok = check_step({"kind": "expr", "from": "(x-1)(x+1)/(x-1)", "to": "x+1", "assume": ["x != 1"]})
        self.assertTrue(ok)
        bad = check_step({"kind": "expr", "from": "(x-1)(x+1)/(x-1)", "to": "x+1", "assume": []})
        self.assertFalse(bad)
        d = check_step({"kind": "expr", "from": "d/dx(ln(x))", "to": "1/x", "domain_of": "ln(x)"})
        self.assertTrue(d)


if __name__ == "__main__":
    unittest.main()
