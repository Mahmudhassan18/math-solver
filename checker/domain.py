"""Exact one-variable reasoning about conditions such as x - 1 != 0 or x^2 - 2x > 0.

A condition expression that is a rational function of one variable can only
change sign at a root of its numerator or denominator.  If every such root is
rational (or the leftover factors have no real roots), testing each root and
one point in each gap between roots decides every question exactly.  When that
is not possible, functions here return None and callers stay conservative.
"""
from fractions import Fraction
from math import gcd

from .evaluate import holds, evaluate
from .values import Undefined, Inexact, Alg


# ------------------------------------------------------------ polynomials (lists of Fractions, low -> high)

def ptrim(p):
    p = list(p)
    while p and p[-1] == 0:
        p.pop()
    return p


def padd(a, b):
    n = max(len(a), len(b))
    return ptrim([(a[i] if i < len(a) else 0) + (b[i] if i < len(b) else 0) for i in range(n)])


def pmul(a, b):
    if not a or not b:
        return []
    out = [Fraction(0)] * (len(a) + len(b) - 1)
    for i, x in enumerate(a):
        if x:
            for j, y in enumerate(b):
                out[i + j] += x * y
    return ptrim(out)


def pneg(a):
    return [-x for x in a]


def pdivmod(a, b):
    a, b = ptrim(a), ptrim(b)
    q = [Fraction(0)] * max(0, len(a) - len(b) + 1)
    r = list(a)
    while len(r) >= len(b) and r:
        c = r[-1] / b[-1]
        d = len(r) - len(b)
        q[d] = c
        for i, y in enumerate(b):
            r[i + d] -= c * y
        r = ptrim(r)
    return ptrim(q), r


def peval(p, x):
    s = Fraction(0)
    for c in reversed(p):
        s = s * x + c
    return s


def to_ratfunc(node, v):
    """node as (P, Q) polynomials in v, or None if it is not a rational function of v."""
    k = node[0]
    if k == "num":
        return [node[1]], [Fraction(1)]
    if k == "var":
        return ([Fraction(0), Fraction(1)], [Fraction(1)]) if node[1] == v else None
    from .parse import variables
    if v not in variables(node):
        # a constant: fine if it is an exact (possibly irrational) algebraic number
        try:
            val = evaluate(node, {})
        except (Undefined, Inexact, KeyError):
            return None
        if not isinstance(val, Alg):
            return None
        c = val.rational() if val.is_rational() else val
        return ([c] if c != 0 else []), [Fraction(1)]
    if k == "add":
        P, Q = [], [Fraction(1)]
        for a in node[1]:
            r = to_ratfunc(a, v)
            if r is None:
                return None
            P, Q = padd(pmul(P, r[1]), pmul(r[0], Q)), pmul(Q, r[1])
        return P, Q
    if k == "mul":
        P, Q = [Fraction(1)], [Fraction(1)]
        for a in node[1]:
            r = to_ratfunc(a, v)
            if r is None:
                return None
            P, Q = pmul(P, r[0]), pmul(Q, r[1])
        return P, Q
    if k == "neg":
        r = to_ratfunc(node[1], v)
        return None if r is None else (pneg(r[0]), r[1])
    if k == "div":
        a, b = to_ratfunc(node[1], v), to_ratfunc(node[2], v)
        if a is None or b is None or not b[0]:
            return None
        return pmul(a[0], b[1]), pmul(a[1], b[0])
    if k == "pow":
        e = node[2]
        if e[0] == "num" and e[1].denominator == 1 and abs(e[1]) <= 12:
            r = to_ratfunc(node[1], v)
            if r is None:
                return None
            n = int(e[1])
            P, Q = (r[0], r[1]) if n >= 0 else (r[1], r[0])
            if not P:
                return None
            RP, RQ = [Fraction(1)], [Fraction(1)]
            for _ in range(abs(n)):
                RP, RQ = pmul(RP, P), pmul(RQ, Q)
            return RP, RQ
        return None
    return None


def _divisors(n, limit=10 ** 12):
    n = abs(n)
    if n == 0 or n > limit:
        return None
    small, large = [], []
    i = 1
    while i * i <= n:
        if n % i == 0:
            small.append(i)
            if i * i != n:
                large.append(n // i)
        i += 1
        if i > 10 ** 6:
            return None
    return small + large[::-1]


def _sturm_count(p):
    """Number of distinct real roots of polynomial p."""
    p = ptrim(p)
    if len(p) <= 1:
        return 0
    dp = ptrim([i * c for i, c in enumerate(p)][1:])
    seq = [p, dp]
    while len(seq[-1]) > 1:
        _, r = pdivmod(seq[-2], seq[-1])
        if not r:
            break
        seq.append(pneg(r))

    def changes(signs):
        signs = [s for s in signs if s != 0]
        return sum(1 for a, b in zip(signs, signs[1:]) if a != b)

    def at_inf(sgn):
        out = []
        for q in seq:
            lead = q[-1]
            deg = len(q) - 1
            s = 1 if lead > 0 else -1
            if sgn < 0 and deg % 2 == 1:
                s = -s
            out.append(s)
        return out
    return changes(at_inf(-1)) - changes(at_inf(1))


def real_roots(p):
    """All real roots of p, as a sorted list of Fractions, or None if some real root is irrational."""
    p = ptrim(p)
    if not p:
        return None
    if len(p) == 1:
        return []
    if any(isinstance(c, Alg) for c in p):
        lead = p[-1]
        q = [c / lead for c in p]
        q = [Alg.of(c) for c in q]
        if all(c.is_rational() for c in q):
            return real_roots([c.rational() for c in q])
        if q[0].is_zero():
            rest = real_roots(q[1:])
            return None if rest is None else sorted(set([Fraction(0)] + list(rest)))
        if len(q) == 2:
            r = -q[0]
            return [r.rational() if r.is_rational() else r]
        if len(q) == 3:
            from .values import alg_sqrt
            b, c = q[1], q[0]
            D = b * b - 4 * c
            sgn = D.sign()
            if sgn < 0:
                return []
            if sgn == 0:
                r = -b / 2
                return [r.rational() if r.is_rational() else r]
            sq = alg_sqrt(D) if D.is_rational() else None
            if sq is None:
                return None
            out = [(-b - sq) / 2, (-b + sq) / 2]
            return [r.rational() if r.is_rational() else r for r in out]
        return None
    den = 1
    for c in p:
        den = den * c.denominator // gcd(den, c.denominator)
    ip = [int(c * den) for c in p]
    roots = set()
    while ip and ip[0] == 0:
        roots.add(Fraction(0))
        ip = ip[1:]
    if len(ip) > 1:
        ps, qs = _divisors(ip[0]), _divisors(ip[-1])
        if ps is None or qs is None:
            return None
        rest = [Fraction(c) for c in ip]
        for a in ps:
            for b in qs:
                for cand in (Fraction(a, b), Fraction(-a, b)):
                    if cand in roots:
                        continue
                    while len(rest) > 1 and peval(rest, cand) == 0:
                        roots.add(cand)
                        rest, _ = pdivmod(rest, [-cand, Fraction(1)])
        if _sturm_count(rest) != 0:
            return None
    return sorted(roots)


# ------------------------------------------------------------ sets of reals given by conditions

def critical_points(conds, v):
    from .parse import variables
    pts = set()
    for expr, _ in conds:
        if v not in variables(expr):
            continue  # constant condition: same truth value everywhere
        r = to_ratfunc(expr, v)
        if r is None:
            return None
        for poly in r:
            if len(ptrim(poly)) > 1:
                rr = real_roots(poly)
                if rr is None:
                    return None
                pts.update(rr)
    return sorted(pts)


def test_points(pts):
    """[(point, kind)] with kind 'pt' for a critical point or 'gap' for a gap representative,
    in increasing order; gaps are labelled by index."""
    if not pts:
        return [(Fraction(0), "gap")]
    out = [(pts[0] - 1, "gap")]
    for i, p in enumerate(pts):
        out.append((p, "pt"))
        if i + 1 < len(pts):
            out.append(((p + pts[i + 1]) / 2, "gap"))
    out.append((pts[-1] + 1, "gap"))
    return out


def all_hold(conds, v, x):
    env = {v: x}
    try:
        return all(holds(c, env) for c in conds)
    except Inexact:
        raise


class RealSet:
    """Union of pieces over the sorted critical points: pieces[i] is (lo, hi, kind, inside)."""

    def __init__(self, pts, inside):
        self.pts = pts
        self.inside = inside  # list of bools aligned with test_points(pts)

    def is_all(self):
        return all(self.inside)

    def is_empty(self):
        return not any(self.inside)

    def sample_ranges(self):
        """Open intervals (lo, hi) with None for infinity that lie inside the set."""
        tp = test_points(self.pts)
        out = []
        for idx, ((x, kind), ins) in enumerate(zip(tp, self.inside)):
            if kind == "gap" and ins:
                lo = tp[idx - 1][0] if idx > 0 else None
                hi = tp[idx + 1][0] if idx + 1 < len(tp) else None
                out.append((lo, hi))
        return out

    def render(self, v="x"):
        tp = test_points(self.pts)
        if all(self.inside):
            return ""
        if all(ins for (x, k), ins in zip(tp, self.inside) if k == "gap"):
            excl = [x for (x, k), ins in zip(tp, self.inside) if k == "pt" and not ins]
            return " and ".join("%s != %s" % (v, _fmt(x)) for x in excl)
        # merge runs into intervals; remember punctures
        intervals = []  # [lo, lo_closed, hi, hi_closed]
        cur = None
        for idx, ((x, kind), ins) in enumerate(zip(tp, self.inside)):
            if ins:
                if cur is None:
                    if kind == "pt":
                        cur = [x, True, x, True]
                    else:
                        lo = tp[idx - 1][0] if idx > 0 else None
                        cur = [lo, False, None, False]
                if kind == "pt":
                    cur[2], cur[3] = x, True
                else:
                    cur[2] = tp[idx + 1][0] if idx + 1 < len(tp) else None
                    cur[3] = False
            else:
                if cur is not None:
                    intervals.append(cur)
                    cur = None
        if cur is not None:
            intervals.append(cur)
        # merge intervals separated by a single excluded point
        merged, punct = [], []
        for iv in intervals:
            if merged and merged[-1][2] is not None and iv[0] is not None and merged[-1][2] == iv[0] \
                    and not merged[-1][3] and not iv[1]:
                punct.append(iv[0])
                merged[-1][2], merged[-1][3] = iv[2], iv[3]
            else:
                merged.append(list(iv))
        parts = [_fmt_interval(iv, v) for iv in merged]
        text = " or ".join(parts)
        if punct:
            if len(merged) == 1:
                text += " and " + " and ".join("%s != %s" % (v, _fmt(p)) for p in punct)
            else:
                # fall back to listing the unmerged intervals
                text = " or ".join(_fmt_interval(iv, v) for iv in intervals)
        return text


def _fmt(q):
    return str(q)


def _approx(q):
    """A Fraction close to q (an Alg or Fraction)."""
    if isinstance(q, Alg):
        if q.is_rational():
            return q.rational()
        return Fraction(q.to_decimal(40)).limit_denominator(10 ** 12)
    return q


def _fmt_interval(iv, v):
    lo, lc, hi, hc = iv
    if lo is not None and hi is not None and lo == hi:
        return "%s = %s" % (v, _fmt(lo))
    if lo is None and hi is None:
        return "%s is any real number" % v
    if lo is None:
        return "%s %s %s" % (v, "<=" if hc else "<", _fmt(hi))
    if hi is None:
        return "%s %s %s" % (v, ">=" if lc else ">", _fmt(lo))
    return "%s %s %s %s %s" % (_fmt(lo), "<=" if lc else "<", v, "<=" if hc else "<", _fmt(hi))


def solve_set(conds, v, extra_pts=()):
    """RealSet of points where all conds hold, or None if not decidable exactly."""
    pts = critical_points(conds, v)
    if pts is None:
        return None
    pts = sorted(set(pts) | set(extra_pts))
    try:
        inside = [all_hold(conds, v, x) for x, _ in test_points(pts)]
    except Inexact:
        return None
    return RealSet(pts, inside)


def implied(cond, hyps, v):
    """True if cond holds wherever all hyps hold (exactly decided); False if not or unknown."""
    from .parse import show
    from .evaluate import atomize
    hatoms = [a for h in hyps for a in atomize(h)]
    hkeys = {(show(h[0]), h[1]) for h in hatoms}
    atoms = atomize(cond)
    todo = [a for a in atoms if (show(a[0]), a[1]) not in hkeys]
    if not todo:
        return True
    if v is None:
        return False
    rational_hyps = [h for h in hatoms if critical_points([h], v) is not None]
    return all(_implied_rational(a, rational_hyps, v) or _same_numerator(a, hatoms, v)
               or _same_as_hyp(a, hatoms) for a in todo)


def _proportional(p, q):
    p, q = ptrim(list(p)), ptrim(list(q))
    if len(p) != len(q) or not p or p[-1] == 0:
        return False
    c = q[-1] / p[-1]
    return all(c * a == b for a, b in zip(p, q))


def _same_numerator(cond, hyps, v):
    """N/D != 0 follows from a hypothesis H != 0 whose numerator is c*N (c a nonzero constant):
    H != 0 forces its numerator, hence N, to be nonzero."""
    if cond[1] != "!=":
        return False
    r = to_ratfunc(cond[0], v)
    if r is None:
        return False
    for h in hyps:
        if h[1] != "!=":
            continue
        rh = to_ratfunc(h[0], v)
        if rh is not None and _proportional(r[0], rh[0]):
            return True
    return False


_depth = [0]


def _same_as_hyp(cond, hyps):
    """cond is implied if some hypothesis states the same relation about an equal expression
    (equal as functions, with the same domain), e.g. sin(x*(-4)) > 0 and sin(-4x) > 0."""
    if _depth[0] > 3:
        return False
    from .compare import compare
    _depth[0] += 1
    try:
        for h in hyps:
            if h[1] == cond[1] and compare(cond[0], h[0]).kind == "SAME":
                return True
        if cond[1] == "!=":
            return _product_of_hyps(cond[0], [h[0] for h in hyps if h[1] == "!="], hyps)
    finally:
        _depth[0] -= 1
    return False


def _product_of_hyps(expr, factors, hyps):
    """expr != 0 follows if expr equals c * (product of some hypothesis factors) for a constant c != 0."""
    import itertools
    from .compare import compare, sample_points
    from .parse import variables
    from .values import Alg, to_dec
    factors = factors[:5]
    vs = sorted(variables(expr))
    pts = sample_points(vs, list(hyps), 4242, 12) if vs else [{}]
    for size in range(1, len(factors) + 1):
        for combo in itertools.combinations(factors, size):
            prod = combo[0] if size == 1 else ("mul", list(combo))
            c = None
            for env in pts:
                try:
                    a, b = evaluate(expr, env), evaluate(prod, env)
                    if isinstance(a, Alg) and isinstance(b, Alg):
                        if b.is_zero():
                            continue
                        r = a / b
                        if not r.is_rational():
                            break
                        c = r.rational()
                    else:
                        db = to_dec(b)
                        if db == 0:
                            continue
                        c = Fraction(to_dec(a) / db).limit_denominator(10000)
                    break
                except (Undefined, Inexact, ZeroDivisionError):
                    continue
            if c is None or c == 0:
                continue
            if compare(expr, ("mul", [("num", c), prod])).kind == "SAME":
                return True
    return False


def _implied_rational(cond, hyps, v):
    pts = critical_points(list(hyps) + [cond], v)
    if pts is None:
        return False
    try:
        for x, _ in test_points(pts):
            if all_hold(hyps, v, x) and not all_hold([cond], v, x):
                return False
    except Inexact:
        return False
    return True


def same_set(conds_a, conds_b, v):
    """True / False if decided exactly, None if unknown."""
    pts = critical_points(list(conds_a) + list(conds_b), v)
    if pts is None:
        return None
    try:
        for x, _ in test_points(pts):
            if all_hold(conds_a, v, x) != all_hold(conds_b, v, x):
                return False
    except Inexact:
        return None
    return True
