import os
import subprocess
import sys
import unittest

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
VENV_PY = os.path.join(ROOT, ".venv", "bin", "python")


@unittest.skipUnless(os.path.exists(VENV_PY), "no .venv with SymPy (see README)")
class TestSympyJudge(unittest.TestCase):
    def test_generator_answers_confirmed_and_spoiled_rejected(self):
        r = subprocess.run([VENV_PY, os.path.join(ROOT, "sympy_check", "verify.py"), "--count", "190", "--seed", "5"],
                           capture_output=True, text=True)
        self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
        self.assertIn("190/190 answers confirmed", r.stdout)


if __name__ == "__main__":
    unittest.main()
