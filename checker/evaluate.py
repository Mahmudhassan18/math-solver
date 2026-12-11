"""Evaluation at a point, symbolic derivatives and domain conditions for the checker."""
from decimal import Decimal, localcontext
from fractions import Fraction

from .values import Alg, Undefined, Inexact, alg_sqrt, dpi, dsin, dcos, to_dec, vsign, PREC

ZERO = ("num", Fraction(0))
ONE = ("num", Fraction(1))


def num(q):
    return ("num", Fraction(q))


# ---------------------------------------------------------------- evaluation

def evaluate(node, env):
    """Value of node at env (dict var -> Fraction).  Alg when exact, Decimal otherwise.
    Raises Undefined outside the domain, Inexact when a value cannot be computed reliably."""
    try:
        return _evaluate(node, env)
    except (ArithmeticError, OverflowError) as e:
        if isinstance(e, ZeroDivisionError):
            raise Undefined("division by zero")
        raise Inexact("number too large: %s" % type(e).__name__)


def _evaluate(node, env):
    k = node[0]
    if k == "num":
        return Alg.rat(node[1])
    if k == "var":
        return Alg.of(env[node[1]])
    if k == "const":
        return Decimal(1).exp() if node[1] == "e" else dpi()
    if k == "add":
        acc = Alg()
        for a in node[1]:
            acc = _add(acc, evaluate(a, env))
        return acc
    if k == "mul":
        acc = Alg.rat(1)
        for a in node[1]:
            acc = _mul(acc, evaluate(a, env))
        return acc
    if k == "neg":
        v = evaluate(node[1], env)
        return -v
    if k == "div":
        a, b = evaluate(node[1], env), evaluate(node[2], env)
        if vsign(b) == 0:
            raise Undefined("division by zero")
        return _mul(a, _inv(b))
    if k == "pow":
        return _pow(node[1], node[2], env)
    if k == "fn":
        return _fn(node[1], [evaluate(a, env) for a in node[2]])
    if k == "d":
        evaluate(node[2], env)  # the function itself must be defined here
        return evaluate(derivative(node[2], node[1]), env)
    raise ValueError(node)


def _add(a, b):
    if isinstance(a, Alg) and isinstance(b, Alg):
        return a + b
    return to_dec(a) + to_dec(b)


def _mul(a, b):
    if (isinstance(a, Alg) and a.is_zero()) or (isinstance(b, Alg) and b.is_zero()):
        return Alg()
    if isinstance(a, Alg) and isinstance(b, Alg):
        try:
            return a * b
        except Inexact:
            pass
    return to_dec(a) * to_dec(b)


def _inv(b):
    if isinstance(b, Alg):
        try:
            return b.inverse()
        except Inexact:
            b = to_dec(b)
    return 1 / b


def _const_exponent(node):
    """Exponent as a Fraction if it is a plain rational constant, else None."""
    try:
        v = evaluate(node, {})
    except (KeyError, Undefined, Inexact):
        return None
    if isinstance(v, Alg) and v.is_rational():
        return v.rational()
    return None


def _pow(bn, en, env):
    b = evaluate(bn, env)
    q = _const_exponent(en)
    if q is not None:
        s = vsign(b)
        if q.denominator == 1:
            n = q.numerator
            if s == 0 and n <= 0:
                raise Undefined("0 to a power <= 0")
            if n < 0:
                b, n = _inv(b), -n
            return _ipow(b, n)
        if q.denominator % 2 == 0:
            if s < 0:
                raise Undefined("even root of a negative number")
            if s == 0:
                if q < 0:
                    raise Undefined("0 to a negative power")
                return Alg()
            if q.denominator == 2 and isinstance(b, Alg):
                r = alg_sqrt(b)
                if r is not None:
                    return _pow_signed(r, q.numerator)
            return (to_dec(b).ln() * Decimal(q.numerator) / Decimal(q.denominator)).exp()
        # odd root: real valued
        if s == 0:
            if q < 0:
                raise Undefined("0 to a negative power")
            return Alg()
        mag = (abs(to_dec(b)).ln() * Decimal(q.numerator) / Decimal(q.denominator)).exp()
        neg = s < 0 and q.numerator % 2 == 1
        return -mag if neg else mag
    # non-constant (or irrational) exponent: base must be positive
    e = evaluate(en, env)
    if bn == ("const", "e"):
        if isinstance(e, Alg) and e.is_zero():
            return Alg.rat(1)
        return to_dec(e).exp()
    if vsign(b) <= 0:
        raise Undefined("power with a variable exponent needs a positive base")
    return (to_dec(e) * to_dec(b).ln()).exp()


def _pow_signed(b, n):
    if n < 0:
        return _ipow(_inv(b), -n)
    return _ipow(b, n)


def _ipow(b, n):
    r = Alg.rat(1)
    while n:
        if n & 1:
            r = _mul(r, b)
        b = _mul(b, b)
        n >>= 1
    return r


def _fn(name, args):
    a = args[0]
    if name == "sqrt":
        if vsign(a) < 0:
            raise Undefined("square root of a negative number")
        if isinstance(a, Alg):
            r = alg_sqrt(a)
            if r is not None:
                return r
        return to_dec(a).sqrt()
    if name in ("ln", "log"):
        if vsign(a) <= 0:
            raise Undefined("log of a number <= 0")
        if len(args) == 2:
            base = args[1]
            if vsign(base) <= 0:
                raise Undefined("log base <= 0")
            if isinstance(base, Alg) and (base - Alg.rat(1)).is_zero():
                raise Undefined("log base 1")
            exact = _exact_log(a, base)
            if exact is not None:
                return exact
            return to_dec(a).ln() / to_dec(base).ln()
        if isinstance(a, Alg) and (a - Alg.rat(1)).is_zero():
            return Alg()
        if name == "log":
            exact = _exact_log(a, Alg.rat(10))
            if exact is not None:
                return exact
            return to_dec(a).log10()
        return to_dec(a).ln()
    if name in ("sin", "tan") and isinstance(a, Alg) and a.is_zero():
        return Alg()
    if name == "cos" and isinstance(a, Alg) and a.is_zero():
        return Alg.rat(1)
    d = to_dec(a)
    if name == "sin":
        return dsin(d)
    if name == "cos":
        return dcos(d)
    if name == "tan":
        c = dcos(d)
        if abs(c) < Decimal(10) ** (-(PREC - 25)):
            raise Undefined("tan undefined")
        return dsin(d) / c
    raise ValueError(name)


def _exact_log(a, base):
    if not (isinstance(a, Alg) and isinstance(base, Alg) and a.is_rational() and base.is_rational()):
        return None
    x, b = a.rational(), base.rational()
    if b == 1:
        return None
    for k in range(-12, 13):
        try:
            if b ** k == x:
                return Alg.rat(k)
        except ZeroDivisionError:
            pass
    return None


# ---------------------------------------------------------------- derivative

def _is_const(node, v):
    from .parse import variables
    return v not in variables(node)


def derivative(node, v):
    """Symbolic derivative (unsimplified but correct)."""
    k = node[0]
    if _is_const(node, v) and k != "d":
        return ZERO
    if k == "var":
        return ONE
    if k == "add":
        return ("add", [derivative(a, v) for a in node[1]])
    if k == "neg":
        return ("neg", derivative(node[1], v))
    if k == "mul":
        fs = node[1]
        terms = []
        for i in range(len(fs)):
            if _is_const(fs[i], v):
                continue
            terms.append(("mul", fs[:i] + [derivative(fs[i], v)] + fs[i + 1:]))
        return ("add", terms) if terms else ZERO
    if k == "div":
        a, b = node[1], node[2]
        if _is_const(b, v):
            return ("div", derivative(a, v), b)
        return ("div", ("add", [("mul", [derivative(a, v), b]), ("neg", ("mul", [a, derivative(b, v)]))]),
                ("pow", b, num(2)))
    if k == "pow":
        b, e = node[1], node[2]
        if _is_const(e, v):
            q = _const_exponent(e)
            if q == 1:
                return derivative(b, v)
            if q == 0:
                return ZERO
            return ("mul", [e, ("pow", b, ("add", [e, num(-1)])), derivative(b, v)])
        if b == ("const", "e"):
            return ("mul", [node, derivative(e, v)])
        if _is_const(b, v):
            return ("mul", [node, ("fn", "ln", [b]), derivative(e, v)])
        # general u^w = e^(w ln u)
        return ("mul", [node, ("add", [("mul", [derivative(e, v), ("fn", "ln", [b])]),
                                       ("div", ("mul", [e, derivative(b, v)]), b)])])
    if k == "fn":
        name, args = node[1], node[2]
        u = args[0]
        du = derivative(u, v)
        if name == "sqrt":
            return ("div", du, ("mul", [num(2), node]))
        if name == "ln":
            return ("div", du, u)
        if name == "log":
            base = args[1] if len(args) == 2 else num(10)
            if not _is_const(base, v):
                return derivative(("div", ("fn", "ln", [u]), ("fn", "ln", [base])), v)
            return ("div", du, ("mul", [u, ("fn", "ln", [base])]))
        if name == "sin":
            return ("mul", [("fn", "cos", [u]), du])
        if name == "cos":
            return ("neg", ("mul", [("fn", "sin", [u]), du]))
        if name == "tan":
            return ("div", du, ("pow", ("fn", "cos", [u]), num(2)))
    if k == "d":
        return derivative(derivative(node[2], node[1]), v)
    raise ValueError("cannot differentiate %r" % (node,))


# ---------------------------------------------------------------- domain conditions

def conditions(node):
    """List of (expr, op) with op in '!=', '>=', '>' meaning expr op 0, describing where node is defined."""
    out = []
    _cond(node, out)
    seen, res = set(), []
    from .parse import show
    atoms = []
    for c in out:
        atoms.extend(atomize(c))
    for c in atoms:
        key = (show(c[0]), c[1])
        if key not in seen:
            seen.add(key)
            res.append(c)
    return res


def _nonzero_const(node):
    try:
        v = evaluate(node, {})
        return vsign(v) != 0
    except (KeyError, Undefined, Inexact):
        return False


def atomize(cond):
    """Split a condition into simpler equivalent ones (valid inside the expression's domain):
    c*u != 0 -> u != 0, u^n != 0 -> u != 0, sqrt(u) != 0 -> u != 0, e^u != 0 -> true, sqrt(u) >= 0 -> true."""
    expr, op = cond
    k = expr[0]
    if op == "!=":
        if k == "add":
            common = _common_factors(expr[1])
            if common is not None:
                out = []
                for f in common[0]:
                    out.extend(atomize((f, "!=")))
                return out + atomize((common[1], "!="))
        if k == "mul":
            out = []
            for f in expr[1]:
                out.extend(atomize((f, "!=")))
            return out
        if k == "neg":
            return atomize((expr[1], "!="))
        if k == "div":
            return atomize((expr[1], "!="))
        if k == "pow":
            if expr[1] == ("const", "e"):
                return []
            q = _const_exponent(expr[2])
            if q is not None and q > 0:
                return atomize((expr[1], "!="))
            if q is not None and q < 0:
                return []
        if k == "fn" and expr[1] == "sqrt":
            return atomize((expr[2][0], "!="))
        if k in ("num", "const") or (not _has_var(expr) and _nonzero_const(expr)):
            return [] if _nonzero_const(expr) else [cond]
    if op in (">=", ">") and k == "pow" and expr[1] != ("const", "e"):
        q = _const_exponent(expr[2])
        if q is not None and q.denominator == 1 and q > 0:
            if q.numerator % 2 == 0:
                return [] if op == ">=" else atomize((expr[1], "!="))
            return atomize((expr[1], op))
    if op == ">=":
        if k == "fn" and expr[1] == "sqrt":
            return []
        if k == "pow" and expr[1] == ("const", "e"):
            return []
    if op == ">":
        if k == "pow" and expr[1] == ("const", "e"):
            return []
        if k == "fn" and expr[1] == "sqrt":
            return atomize((expr[2][0], ">"))
    return [cond]


def _term_factors(t):
    if t[0] == "neg":
        return [("num", Fraction(-1))] + _term_factors(t[1])
    if t[0] == "mul":
        out = []
        for f in t[1]:
            out.extend(_term_factors(f))
        return out
    return [t]


def _common_factors(terms):
    """For a sum whose terms share factors: (shared factors, sum of the rest), else None.
    a*b + a*c = a*(b + c) is an identity, so this keeps the zero set exactly."""
    from .parse import show
    lists = [_term_factors(t) for t in terms]
    first = lists[0]
    common = []
    rest = [list(l) for l in lists]
    for f in first:
        if f[0] == "num":
            continue
        key = show(f)
        if all(any(show(g) == key for g in r) for r in rest):
            common.append(f)
            for r in rest:
                for i, g in enumerate(r):
                    if show(g) == key:
                        del r[i]
                        break
    if not common:
        return None
    parts = [("mul", r) if len(r) > 1 else (r[0] if r else ("num", Fraction(1))) for r in rest]
    return common, ("add", parts)


def _has_var(node):
    from .parse import variables
    return bool(variables(node))


def _cond(node, out):
    k = node[0]
    if k in ("add", "mul"):
        for a in node[1]:
            _cond(a, out)
    elif k == "neg":
        _cond(node[1], out)
    elif k == "div":
        _cond(node[1], out)
        _cond(node[2], out)
        out.append((node[2], "!="))
    elif k == "pow":
        b, e = node[1], node[2]
        _cond(b, out)
        _cond(e, out)
        q = _const_exponent(e)
        if q is not None:
            if q.denominator == 1:
                if q.numerator <= 0:
                    out.append((b, "!="))
            elif q.denominator % 2 == 0:
                out.append((b, ">" if q < 0 else ">="))
            elif q < 0:
                out.append((b, "!="))
        elif b != ("const", "e"):
            out.append((b, ">"))
    elif k == "fn":
        for a in node[2]:
            _cond(a, out)
        u = node[2][0]
        if node[1] == "sqrt":
            out.append((u, ">="))
        elif node[1] in ("ln", "log"):
            out.append((u, ">"))
            if len(node[2]) == 2:
                out.append((node[2][1], ">"))
                out.append((("add", [node[2][1], num(-1)]), "!="))
        elif node[1] == "tan":
            out.append((("fn", "cos", [u]), "!="))
    elif k == "d":
        _cond(node[2], out)
        _cond(derivative(node[2], node[1]), out)


def holds(cond, env):
    """Whether condition (expr, op) holds at env; undefined expression counts as False."""
    expr, op = cond
    try:
        s = vsign(evaluate(expr, env))
    except Undefined:
        return False
    if op == "!=":
        return s != 0
    if op == ">=":
        return s >= 0
    return s > 0
