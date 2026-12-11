"""Seeded problem generator.  Every problem is built backwards from a known answer.

A problem is a dict:
  {"id", "type": "simplify"|"solve"|"derive", "family", "problem", "var": "x",
   "answer": str            (simplify, derive)
   "solutions": [str, ...]  (solve; [] means no real solution)}
"""
import random
from fractions import Fraction as F

FAMILIES = {
    "simplify": ["simplify_polynomial", "simplify_product", "simplify_rational", "simplify_radical",
                 "simplify_fraction", "simplify_exponents", "simplify_add_fractions"],
    "solve": ["solve_linear", "solve_quadratic_factor", "solve_quadratic_formula", "solve_rational", "solve_sqrt"],
    "derive": ["derive_polynomial", "derive_power", "derive_product", "derive_quotient", "derive_chain",
               "derive_exp_log", "derive_trig"],
}
ALL_FAMILIES = [f for fs in FAMILIES.values() for f in fs]


# ------------------------------------------------------------------ text helpers

def q(x):
    """Fraction as text."""
    x = F(x)
    return str(x.numerator) if x.denominator == 1 else "%d/%d" % (x.numerator, x.denominator)


def qp(x):
    """Fraction as a factor (parenthesised if not a plain integer)."""
    x = F(x)
    return q(x) if x.denominator == 1 and x >= 0 else "(%s)" % q(x)


def poly(coeffs, v="x"):
    """coeffs low -> high, as 'a x^n + ...' text."""
    parts = []
    for n in range(len(coeffs) - 1, -1, -1):
        c = F(coeffs[n])
        if c == 0:
            continue
        mono = "" if n == 0 else (v if n == 1 else "%s^%d" % (v, n))
        a = abs(c)
        if mono == "":
            body = q(a)
        elif a == 1:
            body = mono
        elif a.denominator == 1:
            body = "%s%s" % (q(a), mono)
        else:
            body = "%s/%d" % (("%d%s" % (a.numerator, mono)) if a.numerator != 1 else mono, a.denominator)
        if not parts:
            parts.append(("-" if c < 0 else "") + body)
        else:
            parts.append(("- " if c < 0 else "+ ") + body)
    return " ".join(parts) if parts else "0"


def lin(a, b, v="x"):
    return poly([b, a], v)


def pmul(a, b):
    out = [F(0)] * (len(a) + len(b) - 1)
    for i, x in enumerate(a):
        for j, y in enumerate(b):
            out[i + j] += F(x) * F(y)
    return out


def padd(a, b):
    n = max(len(a), len(b))
    return [(F(a[i]) if i < len(a) else 0) + (F(b[i]) if i < len(b) else 0) for i in range(n)]


def nz(rng, lo, hi):
    while True:
        k = rng.randint(lo, hi)
        if k != 0:
            return k


def small_frac(rng, int_bias=0.75):
    if rng.random() < int_bias:
        return F(rng.randint(-9, 9))
    return F(nz(rng, -9, 9), rng.choice([2, 3, 4, 5]))


# ------------------------------------------------------------------ simplify

def simplify_polynomial(rng):
    deg = rng.choice([1, 2, 2])
    ans = [F(rng.randint(-9, 9)) for _ in range(deg)] + [F(nz(rng, -6, 6))]
    pieces, rest = [], list(ans)
    for _ in range(rng.choice([1, 2])):
        c = nz(rng, -5, 5)
        inner = [F(rng.randint(-6, 6)), F(nz(rng, -3, 3))]
        if deg == 2 and rng.random() < 0.4:
            inner = [F(0), F(rng.randint(-4, 4)), F(nz(rng, -2, 2))]
        pieces.append("%s(%s)" % (("-" if c == -1 else ("" if c == 1 else qp(c))), poly(inner)))
        rest = padd(rest, [-c * t for t in inner])
    text = " + ".join(pieces)
    # write the rest as separate monomials, splitting one like term in two
    terms = []
    for n, c in enumerate(rest):
        if c == 0:
            continue
        if n == 1 and rng.random() < 0.5:
            s = F(nz(rng, -4, 4))
            terms += [(n, s), (n, c - s)]
        else:
            terms.append((n, c))
    rng.shuffle(terms)
    for n, c in terms:
        if c == 0:
            continue
        mono = [F(0)] * n + [c]
        t = poly(mono)
        text += (" - " + t[1:]) if t.startswith("-") else (" + " + t)
    return text.replace("+ -", "- "), poly(ans)


def simplify_product(rng):
    a, b, c, d = nz(rng, -6, 6), nz(rng, -3, 3), nz(rng, -6, 6), rng.randint(-5, 5)
    # (x + a)(b x + c) + d x
    ans = padd(pmul([a, 1], [c, b]), [0, d])
    text = "(%s)(%s)" % (lin(1, a), lin(b, c))
    if d:
        text += (" - %s" % lin(-d, 0)) if d < 0 else (" + %s" % lin(d, 0))
    if rng.random() < 0.3:
        text = "(%s)^2 - %s" % (lin(1, a), poly([a * a]) if a * a else "0")
        ans = [0, 2 * a, 1]
    return text, poly(ans)


def simplify_rational(rng):
    r = nz(rng, -6, 6)
    kind = rng.random()
    if kind < 0.5:
        num, den = [F(nz(rng, -7, 7)), F(1)], [F(1)]
    else:
        p, s = nz(rng, -6, 6), nz(rng, -6, 6)
        while s == p or s == r or p == r:
            p, s = nz(rng, -6, 6), nz(rng, -6, 6)
        num, den = [F(p), F(1)], [F(s), F(1)]
    k = rng.choice([1, 1, 2, 3])
    N = pmul(pmul(num, [F(-r), F(1)]), [F(k)])
    D = pmul(pmul(den, [F(-r), F(1)]), [F(k)])
    text = "(%s)/(%s)" % (poly(N), poly(D))
    ans = poly(num) if len(den) == 1 else "(%s)/(%s)" % (poly(num), poly(den))
    return text, ans


def _sqf(rng):
    return rng.choice([2, 3, 5, 6, 7, 10])


def simplify_radical(rng):
    m = _sqf(rng)
    kind = rng.random()
    if kind < 0.4:
        k = rng.randint(2, 6)
        return "sqrt(%d)" % (k * k * m), "%d*sqrt(%d)" % (k, m)
    if kind < 0.8:
        k1, k2 = rng.randint(1, 5), rng.randint(1, 5)
        s = rng.choice([1, -1])
        tot = k1 + s * k2
        text = "sqrt(%d) %s sqrt(%d)" % (k1 * k1 * m, "+" if s > 0 else "-", k2 * k2 * m)
        ans = "0" if tot == 0 else ("%d*sqrt(%d)" % (tot, m))
        return text, ans
    a, b = rng.randint(2, 6), rng.randint(2, 6)
    # sqrt(a*m) * sqrt(b*m) = m*sqrt(ab) simplified
    n = a * b * m * m
    k, rest = 1, n
    for p in range(2, 50):
        while rest % (p * p) == 0:
            rest //= p * p
            k *= p
    ans = str(k) if rest == 1 else "%d*sqrt(%d)" % (k, rest)
    return "sqrt(%d)*sqrt(%d)" % (a * m, b * m), ans


def simplify_fraction(rng):
    a = b = F(1)
    while a.denominator == 1 or b.denominator == 1:
        a, b = F(nz(rng, -9, 9), rng.randint(2, 9)), F(nz(rng, -9, 9), rng.randint(2, 9))
    op = rng.choice("+-*/")
    val = {"+": a + b, "-": a - b, "*": a * b, "/": a / b}[op]
    return "%s %s %s" % (q(a), op, qp(b) if op in "*/" or b < 0 else q(b)), q(val)


def simplify_exponents(rng):
    a, b = rng.randint(1, 6), rng.randint(1, 6)
    c = rng.randint(1, a + b - 1)
    k = nz(rng, -5, 5)
    text = "%sx^%d * x^%d / x^%d" % ("" if k == 1 else ("-" if k == -1 else qp(k)), a, b, c)
    e = a + b - c
    return text, poly([0] * e + [k])


def simplify_add_fractions(rng):
    p, s = nz(rng, -5, 5), nz(rng, -5, 5)
    while s == p:
        s = nz(rng, -5, 5)
    a, b = nz(rng, -4, 4), nz(rng, -4, 4)
    text = "%d/(%s) %s %d/(%s)" % (a, lin(1, -p), "+" if b > 0 else "-", abs(b), lin(1, -s))
    num = padd(pmul([a], [-s, 1]), pmul([b], [-p, 1]))
    den = pmul([-p, 1], [-s, 1])
    return text, "(%s)/(%s)" % (poly(num), poly(den))


# ------------------------------------------------------------------ solve

def solve_linear(rng):
    r = small_frac(rng)
    a, b, c = nz(rng, -6, 6), rng.randint(-6, 6), rng.randint(-9, 9)
    d = rng.randint(-6, 6)
    while d == a:
        d = rng.randint(-6, 6)
    e = a * (r + b) + c - d * r
    left = ("%s(%s)" % ("" if a == 1 else ("-" if a == -1 else qp(a)), lin(1, b))) if b else lin(a, 0)
    if c:
        left += " + %s" % q(c) if c > 0 else " - %s" % q(-c)
    right = poly([e, d])
    return "%s = %s" % (left, right), [q(r)]


def solve_quadratic_factor(rng):
    r1 = small_frac(rng, 0.8)
    r2 = r1 if rng.random() < 0.1 else small_frac(rng, 0.8)
    k = rng.choice([1, 1, 2, -1, 3])
    P = pmul([-r1, 1], [-r2, 1])
    den = 1
    for c in P:
        den = den * c.denominator // _gcd(den, c.denominator)
    P = [c * den * k for c in P]
    # move part of the polynomial to the right side
    s, t = rng.randint(-5, 5), rng.randint(-9, 9)
    left = padd(P, [t, s])
    right = [F(t), F(s)]
    sols = sorted({r1, r2})
    return "%s = %s" % (poly(left), poly(right)), [q(x) for x in sols]


def solve_quadratic_formula(rng):
    if rng.random() < 0.15:
        a, b = nz(rng, 1, 4), rng.randint(-6, 6)
        c = (b * b) // (4 * a) + rng.randint(1, 6)
        return "%s = 0" % poly([c, b, a]), []
    m = _sqf(rng)
    p = F(rng.randint(-5, 5), rng.choice([1, 1, 2]))
    qq = F(rng.randint(1, 3), rng.choice([1, 1, 2]))
    # roots p +- qq*sqrt(m):  x^2 - 2p x + p^2 - qq^2 m
    P = [p * p - qq * qq * m, -2 * p, F(1)]
    den = 1
    for c in P:
        den = den * c.denominator // _gcd(den, c.denominator)
    P = [c * den for c in P]
    def root(sign):
        rad = "sqrt(%d)" % m if qq == 1 else ("%s*sqrt(%d)" % (q(qq), m))
        if qq.denominator != 1:
            rad = "%d*sqrt(%d)/%d" % (qq.numerator, m, qq.denominator) if qq.numerator != 1 else "sqrt(%d)/%d" % (m, qq.denominator)
        if p == 0:
            return ("-" if sign < 0 else "") + rad
        return "%s %s %s" % (q(p), "+" if sign > 0 else "-", rad)
    return "%s = 0" % poly(P), [root(1), root(-1)]


def solve_rational(rng):
    kind = rng.randint(0, 3)
    p = nz(rng, -6, 6)
    if kind == 0:
        a, b = nz(rng, -9, 9), nz(rng, -5, 5)
        return "%d/(%s) = %d" % (a, lin(1, -p), b), [q(p + F(a, b))]
    if kind == 1:
        a, c = nz(rng, -9, 9), nz(rng, -5, 5)
        d = nz(rng, -9, 9)
        while d == a:
            d = nz(rng, -9, 9)
        text = "%d/(%s) %s %d = %d/(%s)" % (a, lin(1, -p), "+" if c > 0 else "-", abs(c), d, lin(1, -p))
        return text, [q(p + F(d - a, c))]
    if kind == 2:
        return "x^2/(%s) = %d/(%s)" % (lin(1, -p), p * p, lin(1, -p)), [q(-p)]
    s = nz(rng, -6, 6)
    while s == p:
        s = nz(rng, -6, 6)
    return "1/(%s) + 1/(%s) = 0" % (lin(1, -p), lin(1, -s)), [q(F(p + s, 2))]


def solve_sqrt(rng):
    kind = rng.random()
    if kind < 0.2:
        a, b = nz(rng, -4, 4), rng.randint(-9, 9)
        c = rng.randint(-3, 6)
        sols = [q(F(c * c - b, a))] if c >= 0 else []
        return "sqrt(%s) = %d" % (lin(a, b), c), sols
    r = rng.randint(-4, 8)
    c = rng.randint(-r, 4)  # r + c >= 0
    a = nz(rng, -4, 6)
    b = (r + c) ** 2 - a * r
    other = (a - 2 * c) - r
    sols = {r}
    if other + c >= 0 and a * other + b >= 0:
        sols.add(other)
    text = "sqrt(%s) = %s" % (lin(a, b), lin(1, c))
    if rng.random() < 0.3:
        k = nz(rng, -5, 5)
        # sqrt(u) + k = x + c + k
        text = "sqrt(%s) %s %d = %s" % (lin(a, b), "+" if k > 0 else "-", abs(k), lin(1, c + k))
    return text, [q(s) for s in sorted(sols)]


# ------------------------------------------------------------------ derive

def derive_polynomial(rng):
    deg = rng.randint(1, 5)
    c = [F(rng.randint(-9, 9)) for _ in range(deg)] + [F(nz(rng, -9, 9))]
    d = [c[i] * i for i in range(1, len(c))]
    return poly(c), poly(d)


def derive_power(rng):
    a, b, n = nz(rng, -5, 5), nz(rng, -7, 7), rng.randint(2, 7)
    if rng.random() < 0.3:
        n = -rng.randint(1, 3)
        return "1/(%s)^%d" % (lin(a, b), -n), "%d/(%s)^%d" % (n * a, lin(a, b), 1 - n)
    return "(%s)^%d" % (lin(a, b), n), "%d(%s)^%d" % (n * a, lin(a, b), n - 1) if n > 2 else \
        "%d(%s)" % (n * a, lin(a, b))


def _inner_fn(rng):
    k = nz(rng, -4, 4)
    kx = lin(k, 0)
    return rng.choice([
        ("sin(%s)" % kx, "%s*cos(%s)" % (qp(k), kx)),
        ("cos(%s)" % kx, "%s*sin(%s)" % (qp(-k), kx)),
        ("e^(%s)" % kx, "%s*e^(%s)" % (qp(k), kx)),
        ("ln(x)", "1/x"),
    ])


def derive_product(rng):
    n = rng.randint(1, 4)
    g, dg = _inner_fn(rng)
    xn = "x" if n == 1 else "x^%d" % n
    dxn = "1" if n == 1 else ("%dx" % n if n == 2 else "%dx^%d" % (n, n - 1))
    return "%s*%s" % (xn, g), "%s*%s + %s*%s" % (dxn, g, xn, "(%s)" % dg)


def derive_quotient(rng):
    if rng.random() < 0.3:
        return "sin(x)/x", "(x*cos(x) - sin(x))/x^2"
    a, b, c, d = nz(rng, -5, 5), rng.randint(-6, 6), nz(rng, -5, 5), nz(rng, -6, 6)
    while a * d - b * c == 0:
        d = nz(rng, -6, 6)
    return "(%s)/(%s)" % (lin(a, b), lin(c, d)), "%d/(%s)^2" % (a * d - b * c, lin(c, d))


def derive_chain(rng):
    a, b = nz(rng, -4, 4), rng.randint(-5, 5)
    inner = [F(b), F(0), F(a)]  # a x^2 + b
    u, du = poly(inner), poly([0, 2 * a])
    kind = rng.randint(0, 3)
    if kind == 0:
        return "sin(%s)" % u, "(%s)*cos(%s)" % (du, u)
    if kind == 1:
        return "e^(%s)" % u, "(%s)*e^(%s)" % (du, u)
    if kind == 2:
        c = abs(b) + 1
        u2 = poly([F(c), F(0), F(abs(a))])
        return "sqrt(%s)" % u2, "(%s)/(2*sqrt(%s))" % (poly([0, 2 * abs(a)]), u2)
    c = abs(b) + 1
    u2 = poly([F(c), F(0), F(abs(a))])
    return "ln(%s)" % u2, "(%s)/(%s)" % (poly([0, 2 * abs(a)]), u2)


def derive_exp_log(rng):
    k = nz(rng, -5, 5)
    kind = rng.randint(0, 3)
    if kind == 0:
        return "e^(%s)" % lin(k, 0), "%s*e^(%s)" % (qp(k), lin(k, 0))
    if kind == 1:
        a, b = nz(rng, 1, 5), rng.randint(1, 6)
        return "ln(%s)" % lin(a, b), "%d/(%s)" % (a, lin(a, b))
    if kind == 2:
        return "log(x)", "1/(x*ln(10))"
    base = rng.choice([2, 3, 5])
    return "log(x, %d)" % base, "1/(x*ln(%d))" % base


def derive_trig(rng):
    k = nz(rng, -4, 4)
    kx = lin(k, 0)
    kind = rng.randint(0, 2)
    if kind == 0:
        return "sin(%s)" % kx, "%s*cos(%s)" % (qp(k), kx)
    if kind == 1:
        return "cos(%s)" % kx, "%s*sin(%s)" % (qp(-k), kx)
    return "tan(%s)" % kx, "%s/cos(%s)^2" % (q(k), kx)


def _gcd(a, b):
    while b:
        a, b = b, a % b
    return a


# ------------------------------------------------------------------ driver

def make(family, rng):
    fn = globals()[family]
    text, ans = fn(rng)
    typ = family.split("_")[0]
    p = {"type": typ, "family": family, "problem": text, "var": "x"}
    if typ == "solve":
        p["solutions"] = ans
    else:
        p["answer"] = ans
    return p


def generate(seed, count, families=None):
    """`count` problems, cycling through the families, fully determined by `seed`."""
    rng = random.Random(seed)
    fams = families or ALL_FAMILIES
    out = []
    for i in range(count):
        p = make(fams[i % len(fams)], rng)
        p["id"] = "%d-%d" % (seed, i)
        out.append(p)
    return out
