"""Command line for the checker.

  python3 -m checker compare "A" "B" [--assume "x != 1" ...]
  python3 -m checker steps < result.json      (an engine result, as printed by mathsolver --json)
"""
import json
import sys

from .compare import compare
from .steps import check_result


def main(argv):
    if len(argv) >= 3 and argv[0] == "compare":
        assume = []
        rest = argv[3:]
        while rest:
            if rest[0] == "--assume" and len(rest) > 1:
                assume.append(rest[1])
                rest = rest[2:]
            else:
                print("unknown argument %r" % rest[0], file=sys.stderr)
                return 2
        print(compare(argv[1], argv[2], assume))
        return 0
    if argv and argv[0] == "steps":
        res = json.load(sys.stdin)
        steps, final = check_result(res)
        out = {"steps": [{"ok": s.ok, "why": s.why, "status": s.status} for s in steps],
               "final": None if final is None else {"ok": final.ok, "why": final.why}}
        print(json.dumps(out))
        return 0 if all(steps) and (final is None or final) else 1
    print(__doc__)
    return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
