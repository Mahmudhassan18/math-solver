import unittest

from generator import generate, ALL_FAMILIES
from checker.compare import compare
from checker.steps import check_solutions
from checker.parse import read
from checker.evaluate import conditions


class TestGenerator(unittest.TestCase):
    def test_seeded(self):
        self.assertEqual(generate(42, 50), generate(42, 50))
        self.assertNotEqual(generate(42, 50), generate(43, 50))

    def test_all_families(self):
        fams = {p["family"] for p in generate(3, 3 * len(ALL_FAMILIES))}
        self.assertEqual(fams, set(ALL_FAMILIES))

    def test_answers_are_right(self):
        """The checker agrees with every generated answer."""
        for p in generate(11, 210):
            if p["type"] == "solve":
                self.assertTrue(check_solutions(p["problem"], "x", p["solutions"]), p)
            else:
                a = p["problem"] if p["type"] == "simplify" else "d/dx(%s)" % p["problem"]
                v = compare(a, p["answer"], conditions(read(p["problem"])))
                self.assertEqual(v.kind, "SAME", (p, str(v)))


if __name__ == "__main__":
    unittest.main()
