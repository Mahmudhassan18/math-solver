"""Exact numbers for the checker.

Alg is an exact element of Q(sqrt(2), sqrt(3), sqrt(5), ...): a dict mapping a
squarefree integer m to a rational coefficient of sqrt(m).  Square roots of
distinct squarefree integers are linearly independent over Q, so equality and
zero tests on Alg are exact.

Values that cannot stay exact (e, pi, ln, sin, ...) become Approx: a Decimal
computed with PREC digits.  Comparisons involving Approx use tolerances and can
answer "unknown".
"""
from decimal import Decimal, getcontext, localcontext
from fractions import Fraction
from math import isqrt

PREC = 70
getcontext().prec = PREC


class Undefined(Exception):
    """The expression is not defined (as a real number) at this point."""


class Inexact(Exception):
    pass


_small_primes = []


def _primes(limit=20000):
    if _small_primes:
        return _small_primes
    sieve = bytearray([1]) * (limit + 1)
    sieve[0:2] = b"\x00\x00"
    for i in range(2, isqrt(limit) + 1):
        if sieve[i]:
            sieve[i * i::i] = bytearray(len(sieve[i * i::i]))
    _small_primes.extend(i for i in range(limit + 1) if sieve[i])
    return _small_primes


def square_split(n):
    """n > 0 integer -> (k, m) with n = k^2 * m and m squarefree.  Raises Inexact if too big."""
    k, m = 1, 1
    for p in _primes():
        if p * p > n:
            break
        if n % p == 0:
            e = 0
            while n % p == 0:
                n //= p
                e += 1
            k *= p ** (e // 2)
            if e % 2:
                m *= p
    if n > 1:
        r = isqrt(n)
        if r * r == n:
            k *= r
        elif n > 20000 ** 2 and n > 10 ** 14:
            raise Inexact("number too large to factor")
        else:
            m *= n
    return k, m


def _smallest_prime(m):
    for p in _primes():
        if m % p == 0:
            return p
        if p * p > m:
            return m
    return m


class Alg:
    __slots__ = ("c",)

    def __init__(self, c=None):
        self.c = {m: v for m, v in (c or {}).items() if v != 0}

    @staticmethod
    def rat(q):
        return Alg({1: Fraction(q)})

    @staticmethod
    def of(x):
        return x if isinstance(x, Alg) else Alg.rat(x)

    # --- number-like behaviour so polynomials can have Alg coefficients ---
    def __radd__(self, o):
        return Alg.of(o) + self

    def __rsub__(self, o):
        return Alg.of(o) - self

    def __rmul__(self, o):
        return Alg.of(o) * self

    def __truediv__(self, o):
        return self * Alg.of(o).inverse()

    def __rtruediv__(self, o):
        return Alg.of(o) * self.inverse()

    def __eq__(self, o):
        if isinstance(o, (int, Fraction, Alg)):
            return (self - Alg.of(o)).is_zero()
        return NotImplemented

    def __ne__(self, o):
        r = self.__eq__(o)
        return r if r is NotImplemented else not r

    def __hash__(self):
        if self.is_rational():
            return hash(self.rational())
        return hash(frozenset(self.c.items()))

    def __lt__(self, o):
        return (self - Alg.of(o)).sign() < 0

    def __gt__(self, o):
        return (self - Alg.of(o)).sign() > 0

    def __le__(self, o):
        return not self.__gt__(o)

    def __ge__(self, o):
        return not self.__lt__(o)

    def __bool__(self):
        return not self.is_zero()

    def __str__(self):
        if self.is_rational():
            return str(self.rational())
        parts = []
        for m in sorted(self.c):
            c = self.c[m]
            if m == 1:
                parts.append(str(c))
            else:
                r = "sqrt(%d)" % m
                if c.denominator != 1:
                    r = "%s*%s/%d" % (c.numerator, r, c.denominator) if c.numerator != 1 else "%s/%d" % (r, c.denominator)
                elif c != 1:
                    r = "%s*%s" % (c.numerator, r)
                parts.append(r)
        return " + ".join(parts).replace("+ -", "- ")

    def is_zero(self):
        return not self.c

    def is_rational(self):
        return all(m == 1 for m in self.c)

    def rational(self):
        return self.c.get(1, Fraction(0))

    def __add__(self, o):
        o = Alg.of(o)
        c = dict(self.c)
        for m, v in o.c.items():
            c[m] = c.get(m, 0) + v
        return Alg(c)

    def __neg__(self):
        return Alg({m: -v for m, v in self.c.items()})

    def __sub__(self, o):
        return self + (-Alg.of(o))

    def __mul__(self, o):
        o = Alg.of(o)
        c = {}
        for m1, v1 in self.c.items():
            for m2, v2 in o.c.items():
                g = _gcd(m1, m2)
                m = (m1 // g) * (m2 // g)
                c[m] = c.get(m, 0) + v1 * v2 * g
        if len(c) > 256:
            raise Inexact("too many radicals")
        return Alg(c)

    def inverse(self):
        if self.is_zero():
            raise Undefined("division by zero")
        if self.is_rational():
            return Alg.rat(1 / self.rational())
        big = max(self.c)
        p = _smallest_prime(big)
        a = Alg({m: v for m, v in self.c.items() if m % p})
        b = Alg({m // p: v for m, v in self.c.items() if m % p == 0})
        # (a + b sqrt p)^-1 = (a - b sqrt p) / (a^2 - p b^2)
        conj = a - b * Alg({p: Fraction(1)})
        den = a * a - b * b * Alg.rat(p)
        return conj * den.inverse()

    def to_decimal(self, prec=PREC):
        with localcontext() as ctx:
            ctx.prec = prec + 10
            s = Decimal(0)
            for m, v in self.c.items():
                term = Decimal(v.numerator) / Decimal(v.denominator)
                if m != 1:
                    term *= Decimal(m).sqrt()
                s += term
            return +s

    def sign(self):
        if self.is_zero():
            return 0
        if self.is_rational():
            return 1 if self.rational() > 0 else -1
        for prec in (PREC, 200, 600):
            d = self.to_decimal(prec)
            if abs(d) > Decimal(10) ** (-(prec - 20)):
                return 1 if d > 0 else -1
        raise Inexact("cannot decide sign")

    def __repr__(self):
        return "Alg(%r)" % self.c


def _gcd(a, b):
    while b:
        a, b = b, a % b
    return a


def alg_sqrt(a):
    """Exact square root of a rational Alg, or None if a is not rational."""
    if not a.is_rational():
        return None
    q = a.rational()
    if q < 0:
        raise Undefined("square root of a negative number")
    if q == 0:
        return Alg()
    n = q.numerator * q.denominator
    k, m = square_split(n)
    return Alg({m: Fraction(k, q.denominator)})


# ---------- approximate transcendental values ----------

_pi_cache = {}


def dpi(prec=PREC):
    if prec in _pi_cache:
        return _pi_cache[prec]
    with localcontext() as ctx:
        ctx.prec = prec + 10

        def arctan_inv(n):
            x = Decimal(1) / n
            x2 = x * x
            s, t, k = x, x, 1
            eps = Decimal(10) ** (-(prec + 8))
            while True:
                t *= -x2
                term = t / (2 * k + 1)
                if abs(term) < eps:
                    break
                s += term
                k += 1
            return s
        v = 4 * (4 * arctan_inv(5) - arctan_inv(239))
    _pi_cache[prec] = +v
    return _pi_cache[prec]


def dsin(x):
    with localcontext() as ctx:
        ctx.prec = PREC + 20
        pi = dpi(PREC + 20)
        two_pi = 2 * pi
        x = x - two_pi * (x / two_pi).to_integral_value()
        s, t, k = x, x, 1
        eps = Decimal(10) ** (-(PREC + 15))
        while abs(t) > eps:
            t = -t * x * x / ((2 * k) * (2 * k + 1))
            s += t
            k += 1
    return +s


def dcos(x):
    with localcontext() as ctx:
        ctx.prec = PREC + 20
        pi = dpi(PREC + 20)
        return dsin(x + pi / 2)


def to_dec(v):
    return v.to_decimal() if isinstance(v, Alg) else v


def dsign(d):
    """Sign of an approximate value; raises Inexact if too close to zero to tell."""
    if abs(d) < Decimal(10) ** (-(PREC - 25)):
        raise Inexact("value too close to zero")
    return 1 if d > 0 else -1


def vsign(v):
    return v.sign() if isinstance(v, Alg) else dsign(v)


def compare_values(a, b):
    """'same', 'different' or 'unknown'."""
    if isinstance(a, Alg) and isinstance(b, Alg):
        return "same" if (a - b).is_zero() else "different"
    da, db = to_dec(a), to_dec(b)
    scale = max(Decimal(1), abs(da), abs(db))
    diff = abs(da - db) / scale
    if diff < Decimal(10) ** (-(PREC - 25)):
        return "same"
    if diff > Decimal(10) ** (-(PREC // 3)):
        return "different"
    return "unknown"
