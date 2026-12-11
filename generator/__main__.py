"""python3 -m generator [--seed N] [--count N] [--family NAME]  -> JSON lines"""
import argparse
import json

from .gen import generate, ALL_FAMILIES


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--seed", type=int, default=1)
    ap.add_argument("--count", type=int, default=20)
    ap.add_argument("--family", choices=ALL_FAMILIES, action="append")
    a = ap.parse_args()
    for p in generate(a.seed, a.count, a.family):
        print(json.dumps(p))


if __name__ == "__main__":
    main()
