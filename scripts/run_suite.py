#!/usr/bin/env python3
"""Run generated problems through the engine and verify everything with the checker.

  python3 scripts/run_suite.py [--count 2000] [--seed 2026] [--jobs N] [--family NAME] [--show-failures]

For every problem: each step must be verified by the checker, and the final
answer must match the generator's known answer.  Prints a table of
right / wrong / refused per problem family, plus average engine time.
Exit code 1 if anything is wrong.
"""
import argparse
import json
import multiprocessing
import os
import subprocess
import sys
import time

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
sys.path.insert(0, ROOT)

from generator import generate, ALL_FAMILIES  # noqa: E402
from checker.steps import check_step, check_solutions  # noqa: E402
from checker.compare import compare  # noqa: E402
from checker.parse import read  # noqa: E402
from checker.evaluate import conditions  # noqa: E402

BIN = os.path.join(ROOT, "build", "mathsolver")


def build():
    subprocess.run(["go", "build", "-o", BIN, "./cmd/mathsolver"], cwd=ROOT, check=True)


def run_engine(problems):
    lines = "".join(json.dumps({"id": p["id"], "cmd": "%s %s" % (p["type"], p["problem"])}) + "\n"
                    for p in problems)
    out = subprocess.run([BIN, "--batch"], input=lines, capture_output=True, text=True, check=True).stdout
    res = {}
    for line in out.splitlines():
        r = json.loads(line)
        res[r["id"]] = r
    return res


def same_solution_sets(got, want):
    if len(got) != len(want):
        return False
    used = set()
    for g in got:
        for i, w in enumerate(want):
            if i not in used and compare(g, w).kind == "SAME":
                used.add(i)
                break
        else:
            return False
    return True


def judge(args):
    p, r = args
    out = {"id": p["id"], "family": p["family"], "ms": r.get("elapsed_ms", 0), "bad_steps": 0, "why": ""}
    if r["status"] != "ok":
        out["verdict"] = "refused"
        out["why"] = r.get("message", "")
        return out
    for i, s in enumerate(r["steps"]):
        v = check_step(s)
        if not v:
            out["bad_steps"] += 1
            if not out["why"]:
                out["why"] = "step %d (%s): %s" % (i + 1, s["reason"], v.why)
    try:
        if p["type"] == "solve":
            if r.get("all_real"):
                ok, why = False, "claims every number is a solution"
            else:
                fin = check_solutions(r["equation"], r.get("var", "x"), r["solutions"], r.get("assume", []))
                ok = bool(fin) and same_solution_sets(r["solutions"], p["solutions"])
                why = "" if ok else "solutions %s, expected %s %s" % (r["solutions"], p["solutions"], fin.why)
        else:
            v = compare(r["answer"], p["answer"], conditions(read(p["problem"])))
            ok = v.kind == "SAME"
            why = "" if ok else "answer %s vs expected %s: %s" % (r["answer"], p["answer"], v)
    except Exception as e:  # noqa: BLE001
        ok, why = False, "checker error: %s" % e
    out["answer_ok"] = ok
    if not ok and not out["why"]:
        out["why"] = why
    out["verdict"] = "right" if ok and out["bad_steps"] == 0 else "wrong"
    return out


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--count", type=int, default=2000)
    ap.add_argument("--seed", type=int, default=2026)
    ap.add_argument("--jobs", type=int, default=os.cpu_count() or 2)
    ap.add_argument("--family", action="append", choices=ALL_FAMILIES)
    ap.add_argument("--show-failures", action="store_true")
    ap.add_argument("--no-build", action="store_true")
    a = ap.parse_args()
    if not a.no_build:
        build()
    problems = generate(a.seed, a.count, a.family)
    t0 = time.time()
    results = run_engine(problems)
    t_engine = time.time() - t0
    work = [(p, results[p["id"]]) for p in problems]
    with multiprocessing.Pool(a.jobs) as pool:
        judged = pool.map(judge, work, chunksize=8)
    fams = a.family or ALL_FAMILIES
    rows = []
    tot = {"n": 0, "right": 0, "wrong": 0, "refused": 0, "bad_steps": 0, "steps": 0, "ms": 0.0}
    by_id = {p["id"]: p for p in problems}
    for fam in fams:
        js = [j for j in judged if j["family"] == fam]
        if not js:
            continue
        row = {"family": fam, "n": len(js)}
        for k in ("right", "wrong", "refused"):
            row[k] = sum(1 for j in js if j["verdict"] == k)
        row["bad_steps"] = sum(j["bad_steps"] for j in js)
        row["steps"] = sum(len(results[j["id"]]["steps"]) for j in js)
        row["ms"] = sum(j["ms"] for j in js) / len(js)
        rows.append(row)
        for k in ("n", "right", "wrong", "refused", "bad_steps", "steps"):
            tot[k] += row[k]
        tot["ms"] += row["ms"] * len(js)
    print("| family | problems | right | wrong | refused | steps checked | wrong steps | avg engine ms |")
    print("|---|---:|---:|---:|---:|---:|---:|---:|")
    for r in rows:
        print("| %s | %d | %d | %d | %d | %d | %d | %.2f |" % (r["family"], r["n"], r["right"], r["wrong"],
                                                            r["refused"], r["steps"], r["bad_steps"], r["ms"]))
    print("| **total** | %d | %d | %d | %d | %d | %d | %.2f |" % (tot["n"], tot["right"], tot["wrong"], tot["refused"],
                                                                  tot["steps"], tot["bad_steps"],
                                                                  tot["ms"] / max(1, tot["n"])))
    print("\nseed %d, engine wall time %.1fs for %d problems, checking took %.1fs" % (
        a.seed, t_engine, len(problems), time.time() - t0 - t_engine))
    bad = [j for j in judged if j["verdict"] != "right"]
    if a.show_failures:
        for j in bad:
            print("%-8s %-26s %s\n         -> %s" % (j["verdict"], j["family"], by_id[j["id"]]["problem"], j["why"]))
    return 1 if tot["wrong"] else 0


if __name__ == "__main__":
    sys.exit(main())
