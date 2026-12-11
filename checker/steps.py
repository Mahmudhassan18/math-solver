"""Verification of solver steps.

Expression steps (simplify, derivatives):
  {"kind": "expr", "from": A, "to": B, "assume": [...], "domain_of": F (optional)}
  valid iff compare(A, B) is SAME under assume (+ the domain of F if given).

Equation steps:
  {"kind": "eq", "rule": R, "from": [eqs], "to": [eqs], "relation": "equiv"|"implies",
   "assume": [...], "original": "L = R", "factor": m (rule mul), "adds": [...] (rule domain)}
  A list of equations means "eq1 or eq2 or ...".  Rules:
  same    each equation is replaced by a constant multiple of itself (rewritten)
  mul     both sides multiplied by the expression m, which is never 0 under assume
  split   zero-product: P = 0 becomes f1 = 0 or f2 = 0 ...
  square  both sides squared (relation must be implies)
  roots   a polynomial equation of degree <= 2 replaced by its complete list of roots
  reject  candidates removed because they fail the original equation or the excluded values
  domain  conditions added to assume; each must follow from the original equation's domain
  note    nothing changes
"""
from fractions import Fraction
import itertools

from .parse import read, read_condition, read_equation, variables
from .evaluate import evaluate, conditions, holds
from .values import Undefined, Inexact, Alg, compare_values, vsign
from .compare import compare, sample_points
from . import domain


class StepResult:
    """ok: verified.  Otherwise status says whether the step is shown to be 'wrong'
    or could only not be proven ('unverified')."""

    def __init__(self, ok, why="", status=None):
        self.ok = ok
        self.why = why
        self.status = status or ("ok" if ok else "wrong")

    def __bool__(self):
        return self.ok

    def __repr__(self):
        return "OK" if self.ok else "FAIL(%s)" % self.why


def _diff(eq):
    L, R = eq
    return ("add", [L, ("neg", R)])


def _eq_conds(eq):
    return conditions(eq[0]) + conditions(eq[1])


def _var_of(nodes):
    vs = set()
    for n in nodes:
        vs |= variables(n)
    vs = sorted(vs)
    return vs[0] if len(vs) == 1 else None


def check_step(step):
    try:
        if step.get("kind") == "expr":
            return _check_expr(step)
        return _check_eq(step)
    except (ValueError, KeyError, ZeroDivisionError) as e:
        return StepResult(False, "cannot check: %s" % e)


def _check_expr(step):
    asm = [read_condition(c) for c in step.get("assume", [])]
    if step.get("domain_of"):
        asm += conditions(read(step["domain_of"]))
    v = compare(step["from"], step["to"], asm)
    if v.kind == "SAME":
        return StepResult(True)
    return StepResult(False, str(v), "wrong" if v.kind == "DIFFERENT" else "unverified")


def proportional(f, g, asm, v):
    """True if g == c*f for some rational constant c != 0 on the region asm (domains equal there).
    Returns (ok, c)."""
    region = asm + conditions(f)
    c = None
    vars_ = [v] if v else []
    pts = sample_points(vars_, region + conditions(g), 777, 30) if vars_ else [{}]
    for env in pts:
        try:
            if not all(holds(cd, env) for cd in region):
                continue
            fv = evaluate(f, env)
            gv = evaluate(g, env)
        except (Undefined, Inexact):
            continue
        if not isinstance(fv, Alg) or not isinstance(gv, Alg):
            continue
        if fv.is_zero():
            continue
        ratio = gv * fv.inverse()
        if ratio.is_rational() and ratio.rational() != 0:
            c = ratio.rational()
            break
    if c is None:
        # values were not exact: try the common factors 1 and -1 directly
        for cand in (Fraction(1), Fraction(-1)):
            if compare(g, ("mul", [("num", cand), f]), region).kind == "SAME":
                return True, cand
        # f may be identically zero: then g must be too
        verdict = compare(g, ("num", Fraction(0)), region)
        fz = compare(f, ("num", Fraction(0)), region)
        return (verdict.kind == "SAME" and fz.kind == "SAME"), None
    verdict = compare(g, ("mul", [("num", c), f]), region)
    return verdict.kind == "SAME", c


def _check_eq(step):
    rule = step["rule"]
    asm = [read_condition(c) for c in step.get("assume", [])]
    frm = [read_equation(s) for s in step.get("from", [])]
    to = [read_equation(s) for s in step.get("to", [])]
    relation = step.get("relation", "equiv")
    allnodes = [n for eq in frm + to for n in eq]
    v = _var_of(allnodes) or step.get("var")
    if step.get("var"):
        v = step["var"]

    if rule == "note":
        if step.get("from") != step.get("to"):
            return StepResult(False, "a note step must not change the equations")
        return StepResult(True)

    if rule == "domain":
        orig = read_equation(step["original"])
        oc = _eq_conds(orig)
        for c in step.get("adds", []):
            if not domain.implied(read_condition(c), oc, v):
                return StepResult(False, "condition %s does not follow from the equation's domain" % c)
        if step.get("from") != step.get("to"):
            return StepResult(False, "a domain step must not change the equations")
        return StepResult(True)

    if rule == "same":
        if len(frm) != len(to):
            return StepResult(False, "number of equations changed")
        for f_eq, g_eq in zip(frm, to):
            region = asm + _eq_conds(f_eq)
            ok, _ = proportional(_diff(f_eq), _diff(g_eq), region, v)
            if not ok:
                return StepResult(False, "%s is not a rewrite of %s" % (_show_eq(g_eq), _show_eq(f_eq)))
            if relation == "equiv" and not _domain_not_smaller(f_eq, g_eq, asm, v):
                return StepResult(False, "the new equation is defined at points where the old one was not")
        return StepResult(True)

    if rule == "mul":
        if len(frm) != 1 or len(to) != 1:
            return StepResult(False, "mul needs one equation")
        m = read(step["factor"])
        f_eq, g_eq = frm[0], to[0]
        region = asm + _eq_conds(f_eq)
        ok, _ = proportional(("mul", [m, _diff(f_eq)]), _diff(g_eq), region, v)
        if not ok:
            return StepResult(False, "not the equation times %s" % step["factor"])
        if not domain.implied((m, "!="), region, v):
            return StepResult(False, "cannot show %s != 0" % step["factor"])
        if relation == "equiv" and not _domain_not_smaller(f_eq, g_eq, asm, v):
            return StepResult(False, "new solutions outside the domain are possible")
        return StepResult(True)

    if rule == "split":
        if len(frm) != 1 or not to:
            return StepResult(False, "split needs one equation")
        f_eq = frm[0]
        region = asm + _eq_conds(f_eq)
        factors = [_diff(e) for e in to]
        if len(factors) > 4:
            return StepResult(False, "too many factors")
        for exps in itertools.product([1, 2, 3], repeat=len(factors)):
            prod = ("mul", [fac if k == 1 else ("pow", fac, ("num", Fraction(k))) for fac, k in zip(factors, exps)])
            ok, _ = proportional(_diff(f_eq), prod, region, v)
            if ok:
                if relation == "equiv":
                    for g_eq in to:
                        if not _domain_not_smaller(f_eq, g_eq, asm, v):
                            return StepResult(False, "domain grows")
                return StepResult(True)
        return StepResult(False, "the product of the new equations is not the old equation")

    if rule == "square":
        if relation != "implies":
            return StepResult(False, "squaring is only an implication")
        f_eq, g_eq = frm[0], to[0]
        region = asm + _eq_conds(f_eq)
        sq = ("add", [("pow", f_eq[0], ("num", Fraction(2))), ("neg", ("pow", f_eq[1], ("num", Fraction(2))))])
        ok, _ = proportional(sq, _diff(g_eq), region, v)
        return StepResult(ok, "" if ok else "not the squared equation")

    if rule == "roots":
        return _check_roots(frm, to, v)

    if rule == "reject":
        orig = read_equation(step["original"])
        if not set(step["to"]) <= set(step["from"]):
            return StepResult(False, "reject may only remove candidates")
        for s in step["from"]:
            if s in step["to"]:
                continue
            L, R = read_equation(s)
            if L != ("var", v) or variables(R):
                return StepResult(False, "rejected item is not of the form %s = number" % v)
            if is_solution(orig, v, R, asm) is not False:
                return StepResult(False, "%s may be a real solution" % s)
        return StepResult(True)

    return StepResult(False, "unknown rule %r" % rule)


def _show_eq(eq):
    from .parse import show
    return "%s = %s" % (show(eq[0]), show(eq[1]))


def _domain_not_smaller(f_eq, g_eq, asm, v):
    """Every point allowed by assume where g_eq is defined must also be in f_eq's domain."""
    hyps = asm + _eq_conds(g_eq)
    return all(domain.implied(c, hyps, v) for c in _eq_conds(f_eq))


def is_solution(eq, v, value_node, asm=()):
    """True / False / None (unknown): does v = value solve eq and satisfy asm?"""
    try:
        val = evaluate(value_node, {})
    except Undefined:
        return False
    except Inexact:
        return None
    if not isinstance(val, Alg):
        return None

    def ev(node):
        return _eval_alg_at(node, v, val)
    try:
        for c in asm:
            cv = ev(c[0])
            s = vsign(cv)
            if (c[1] == "!=" and s == 0) or (c[1] == ">=" and s < 0) or (c[1] == ">" and s <= 0):
                return False
        lv, rv = ev(eq[0]), ev(eq[1])
    except Undefined:
        return False
    except Inexact:
        return None
    r = compare_values(lv, rv)
    return {"same": True, "different": False}.get(r)


def _eval_alg_at(node, v, val):
    """Evaluate node with v bound to an algebraic value (not just a rational)."""
    from .evaluate import evaluate as ev
    # substitute: build a constant AST for val
    return ev(_subst(node, v, _alg_node(val)), {})


def _alg_node(a):
    terms = []
    for m, c in a.c.items():
        t = ("num", c)
        if m != 1:
            t = ("mul", [t, ("fn", "sqrt", [("num", Fraction(m))])])
        terms.append(t)
    if not terms:
        return ("num", Fraction(0))
    return ("add", terms)


def _subst(node, v, r):
    k = node[0]
    if k == "var":
        return r if node[1] == v else node
    if k in ("num", "const"):
        return node
    if k in ("add", "mul"):
        return (k, [_subst(a, v, r) for a in node[1]])
    if k in ("div", "pow"):
        return (k, _subst(node[1], v, r), _subst(node[2], v, r))
    if k == "neg":
        return (k, _subst(node[1], v, r))
    if k == "fn":
        return (k, node[1], [_subst(a, v, r) for a in node[2]])
    if k == "d":
        # differentiate first, then substitute
        from .evaluate import derivative
        return _subst(derivative(node[2], node[1]), v, r)
    raise ValueError(node)


def _check_roots(frm, to, v):
    if len(frm) != 1:
        return StepResult(False, "roots needs one equation")
    f = _diff(frm[0])
    rf = domain.to_ratfunc(f, v)
    if rf is None or len(domain.ptrim(rf[1])) != 1:
        return StepResult(False, "not a polynomial equation")
    P = [c / rf[1][0] for c in domain.ptrim(rf[0])]
    roots = []
    for L, R in to:
        if L != ("var", v) or variables(R):
            return StepResult(False, "roots must be listed as %s = number" % v)
        try:
            val = evaluate(R, {})
        except Undefined:
            return StepResult(False, "a root is undefined")
        if not isinstance(val, Alg):
            return StepResult(False, "root is not an exact algebraic number")
        roots.append(val)
    for i in range(len(roots)):
        for j in range(i):
            if (roots[i] - roots[j]).is_zero():
                return StepResult(False, "repeated root listed twice")
    deg = len(P) - 1
    if deg < 0:
        return StepResult(False, "the equation holds for every %s" % v)

    def pval(x):
        s = Alg()
        for c in reversed(P):
            s = s * x + Alg.rat(c)
        return s
    for r in roots:
        if not pval(r).is_zero():
            return StepResult(False, "a listed root does not satisfy the equation")
    if deg == 0:
        return StepResult(not roots, "a nonzero constant equation has no roots")
    if deg == 1:
        return StepResult(len(roots) == 1, "a linear equation has exactly one root")
    if deg == 2:
        a, b, c = P[2], P[1], P[0]
        D = b * b - 4 * a * c
        want = 0 if D < 0 else (1 if D == 0 else 2)
        return StepResult(len(roots) == want, "expected %d real roots" % want)
    # higher degree: all roots rational -> deflate and confirm nothing real remains
    rest = P
    for r in roots:
        if not r.is_rational():
            return StepResult(False, "cannot confirm completeness")
        while True:
            q, rem = domain.pdivmod(rest, [-r.rational(), Fraction(1)])
            if rem:
                break
            rest = q
    rr = domain.real_roots(rest)
    if rr is None or rr:
        return StepResult(False, "roots missing")
    return StepResult(True)


def check_solutions(original, var, claimed, assume=()):
    """Final answer check: every claimed solution solves the original equation exactly."""
    eq = read_equation(original)
    asm = [read_condition(c) for c in assume]
    for s in claimed:
        r = is_solution(eq, var, read(s), asm)
        if r is not True:
            return StepResult(False, "%s = %s is not a solution" % (var, s))
    return StepResult(True)


def check_result(res):
    """Check every step of an engine result (dict).  Returns (list of StepResult, final StepResult|None)."""
    out = [check_step(s) for s in res.get("steps", [])]
    final = None
    if res.get("type") == "solve" and res.get("status") == "ok" and res.get("solutions") is not None \
            and not res.get("all_real"):
        final = check_solutions(res["equation"], res.get("var", "x"), res["solutions"], res.get("assume", []))
    return out, final
