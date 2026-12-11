"""compare(A, B): SAME, DIFFERENT, SAME_WHEN <condition> or UNKNOWN."""
import random
from fractions import Fraction

from .parse import read, read_condition, variables, show
from .evaluate import evaluate, conditions, holds
from .values import Undefined, Inexact, compare_values
from . import domain

MIN_POINTS = 12


class Verdict:
    def __init__(self, kind, condition="", detail=""):
        self.kind = kind          # SAME, DIFFERENT, SAME_WHEN, UNKNOWN
        self.condition = condition
        self.detail = detail

    def __str__(self):
        if self.kind == "SAME_WHEN":
            return "SAME when " + self.condition
        if self.detail:
            return "%s (%s)" % (self.kind, self.detail)
        return self.kind

    def __repr__(self):
        return "Verdict(%s)" % self


def _as_node(x):
    return read(x) if isinstance(x, str) else x


def _as_cond(c):
    return read_condition(c) if isinstance(c, str) else c


def _rand_point(rng, lo=None, hi=None):
    """A random rational strictly between lo and hi (Fractions or exact Alg numbers)."""
    from .values import Alg
    if isinstance(lo, Alg) or isinstance(hi, Alg):
        alo = None if lo is None else domain._approx(lo)
        ahi = None if hi is None else domain._approx(hi)
        for _ in range(40):
            y = _rand_point(rng, alo, ahi)
            if (lo is None or Alg.of(y) > lo) and (hi is None or Alg.of(y) < hi):
                return y
        mid = (alo if alo is not None else ahi - 1) if ahi is None or alo is None else (alo + ahi) / 2
        return mid
    den = rng.choice([1, 1, 2, 3, 4, 5, 7, 11])
    if lo is None and hi is None:
        lo, hi = Fraction(-9), Fraction(9)
    elif lo is None:
        lo = hi - 9
    elif hi is None:
        hi = lo + 9
    width = hi - lo
    for _ in range(20):
        t = Fraction(rng.randint(1, 97), 98)
        x = lo + width * t
        # round to a small denominator inside the interval when possible
        y = Fraction(round(x * den), den)
        if lo < y < hi:
            return y
    return lo + width * Fraction(rng.randint(1, 97), 98)


def sample_points(vars_, conds, seed, count=40):
    """Random points (dicts) concentrated inside the region where conds hold."""
    rng = random.Random(seed)
    pts = []
    if len(vars_) == 1:
        v = vars_[0]
        rs = domain.solve_set(conds, v)
        if rs is not None:
            ranges = rs.sample_ranges()
            if ranges:
                for i in range(count):
                    lo, hi = ranges[i % len(ranges)]
                    pts.append({v: _rand_point(rng, lo, hi)})
                return pts
        for _ in range(count):
            pts.append({v: _rand_point(rng)})
        return pts
    for _ in range(count):
        pts.append({v: _rand_point(rng) for v in vars_})
    return pts


def compare(a, b, assume=(), seed=12345):
    """Compare two expressions (strings or ASTs) as real functions.

    SAME: equal wherever defined and defined at the same points (under assume).
    SAME_WHEN c: equal on the common domain, but domains differ; c describes it.
    DIFFERENT: a point where both are defined and the values differ.
    UNKNOWN: could not decide."""
    try:
        A, B = _as_node(a), _as_node(b)
        asm = [_as_cond(c) for c in assume]
    except ValueError as e:
        return Verdict("UNKNOWN", detail="cannot read: %s" % e)
    vars_ = sorted(variables(A) | variables(B) | set().union(*[variables(c[0]) for c in asm] or [set()]))
    ca, cb = conditions(A), conditions(B)
    if not vars_:
        return _compare_constants(A, B)
    v1 = vars_[0] if len(vars_) == 1 else None

    agree, unknown = 0, 0
    tried = 0
    for round_ in range(3):
        pts = sample_points(vars_, asm + ca + cb, seed + round_, count=40 if round_ == 0 else 80)
        if round_ == 2:
            # also try plain random points, near and far, in case the region analysis failed
            pts = sample_points(vars_, [], seed + 99, count=40)
            rng = random.Random(seed + 7)
            for _ in range(60):
                mag = Fraction(rng.choice([1, -1]) * rng.randint(10, 3000), rng.choice([1, 3, 7]))
                pts.append({v: mag + Fraction(rng.randint(0, 99), 100) for v in vars_})
        for env in pts:
            tried += 1
            try:
                if not all(holds(c, env) for c in asm):
                    continue
                try:
                    va = evaluate(A, env)
                except Undefined:
                    va = None
                try:
                    vb = evaluate(B, env)
                except Undefined:
                    vb = None
            except Inexact:
                unknown += 1
                continue
            if va is None or vb is None:
                continue
            r = compare_values(va, vb)
            if r == "different":
                where = ", ".join("%s = %s" % (k, env[k]) for k in sorted(env))
                return Verdict("DIFFERENT", detail="at %s" % where)
            if r == "unknown":
                unknown += 1
            else:
                agree += 1
        if agree >= MIN_POINTS:
            break
    if agree < MIN_POINTS:
        return Verdict("UNKNOWN", detail="only %d test points in the common domain" % agree)
    if unknown > agree // 4:
        return Verdict("UNKNOWN", detail="numerically inconclusive")

    # domains
    if v1 is not None:
        sa = domain.same_set(asm + ca, asm + cb, v1)
        if sa is True:
            return Verdict("SAME")
        rs = domain.solve_set(asm + ca + cb, v1)
        if sa is False and rs is not None:
            text = rs.render(v1)
            if rs.is_empty():
                return Verdict("UNKNOWN", detail="no common domain")
            return Verdict("SAME_WHEN", text or "always")
    # conservative: SAME only if each side's conditions are implied by the other's
    ok = all(domain.implied(c, asm + cb, v1) for c in ca) and all(domain.implied(c, asm + ca, v1) for c in cb)
    if ok:
        return Verdict("SAME")
    missing = [c for c in ca + cb if not domain.implied(c, asm, v1)]
    return Verdict("SAME_WHEN", " and ".join(_cond_text(c) for c in missing))


def _cond_text(c):
    return "%s %s 0" % (show(c[0]), c[1])


def _compare_constants(A, B):
    try:
        try:
            va = evaluate(A, {})
        except Undefined:
            va = None
        try:
            vb = evaluate(B, {})
        except Undefined:
            vb = None
    except Inexact:
        return Verdict("UNKNOWN", detail="numerically inconclusive")
    if va is None and vb is None:
        return Verdict("SAME", detail="both undefined")
    if va is None or vb is None:
        return Verdict("DIFFERENT", detail="one side is undefined")
    r = compare_values(va, vb)
    return Verdict({"same": "SAME", "different": "DIFFERENT"}.get(r, "UNKNOWN"))
