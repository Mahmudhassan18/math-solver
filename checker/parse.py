"""The checker's own reader for typed math (independent of the engine's reader).

AST nodes are tuples:
  ('num', Fraction) ('var', name) ('const', 'e'|'pi')
  ('add', [terms]) ('mul', [factors]) ('div', a, b) ('neg', a) ('pow', a, b)
  ('fn', name, [args])   name in sqrt, ln, log, sin, cos, tan
  ('d', var, a)          derivative d/dvar(a)
"""
from fractions import Fraction
import re

FUNCS = ("sqrt", "sin", "cos", "tan", "log", "exp", "ln")


class ReadError(ValueError):
    pass


_TOKEN = re.compile(r"\s*(?:(?P<num>\d+\.?\d*|\.\d+)|(?P<deriv>d/d[a-zA-Z](?![a-zA-Z]))|(?P<word>[a-zA-Z]+)|(?P<op>\*\*|[-+*/^(),]))")


def tokenize(s):
    pos, out = 0, []
    s = s.rstrip()
    while pos < len(s):
        m = _TOKEN.match(s, pos)
        if not m:
            raise ReadError("cannot read %r at position %d" % (s[pos:pos + 1], pos + 1))
        pos = m.end()
        if m.group("num"):
            out.append(("num", Fraction(m.group("num"))))
        elif m.group("deriv"):
            out.append(("deriv", m.group("deriv")[3]))
        elif m.group("word"):
            w = m.group("word")
            i = 0
            while i < len(w):
                for name in ("sqrt", "sin", "cos", "tan", "log", "exp", "ln", "pi"):
                    if w.startswith(name, i):
                        out.append(("const", "pi") if name == "pi" else ("fn", name))
                        i += len(name)
                        break
                else:
                    out.append(("const", "e") if w[i] == "e" else ("var", w[i]))
                    i += 1
        else:
            op = m.group("op")
            out.append(("op", "^" if op == "**" else op))
    out.append(("end", None))
    return out


class _P:
    def __init__(self, toks):
        self.t = toks
        self.i = 0

    def peek(self):
        return self.t[self.i]

    def take(self):
        tok = self.t[self.i]
        if tok[0] != "end":
            self.i += 1
        return tok

    def at(self, op):
        k, v = self.peek()
        return k == "op" and v == op

    def expect(self, op):
        if not self.at(op):
            raise ReadError("expected %r, found %r" % (op, self.peek()[1]))
        self.take()

    # expression := ['-'|'+'] term (('+'|'-') term)*
    def expression(self):
        terms = []
        if self.at("-"):
            self.take()
            terms.append(("neg", self.term()))
        else:
            if self.at("+"):
                self.take()
            terms.append(self.term())
        while self.at("+") or self.at("-"):
            op = self.take()[1]
            t = self.term()
            terms.append(("neg", t) if op == "-" else t)
        return terms[0] if len(terms) == 1 else ("add", terms)

    def term(self):
        node = self.signed()
        while True:
            k, v = self.peek()
            if k == "op" and v == "*":
                self.take()
                node = _mul(node, self.signed())
            elif k == "op" and v == "/":
                self.take()
                node = ("div", node, self.signed())
            elif k in ("var", "const", "fn", "deriv") or (k == "op" and v == "("):
                node = _mul(node, self.power())
            elif k == "num":
                raise ReadError("missing operator before a number")
            else:
                return node

    def signed(self):
        if self.at("-"):
            self.take()
            return ("neg", self.signed())
        if self.at("+"):
            self.take()
            return self.signed()
        return self.power()

    def power(self):
        base = self.atom()
        if not self.at("^"):
            return base
        self.take()
        if base == ("const", "e"):
            # e^2x reads as e^(2x)
            j = self.i
            neg = False
            if self.t[j] == ("op", "-"):
                neg, j = True, j + 1
            if self.t[j][0] == "num" and self.t[j + 1][0] == "var":
                self.i = j + 1
                coeff = ("num", self.t[j][1])
                ex = ("mul", [coeff, self.power()])
                return ("pow", base, ("neg", ex) if neg else ex)
        return ("pow", base, self.signed())

    def atom(self):
        k, v = self.take()
        if k == "num":
            return ("num", v)
        if k == "var":
            return ("var", v)
        if k == "const":
            return ("const", v)
        if k == "deriv":
            self.expect("(")
            a = self.expression()
            self.expect(")")
            return ("d", v, a)
        if k == "fn":
            self.expect("(")
            args = [self.expression()]
            while self.at(","):
                self.take()
                args.append(self.expression())
            self.expect(")")
            if v == "exp":
                return ("pow", ("const", "e"), args[0])
            if len(args) != 1 and not (v == "log" and len(args) == 2):
                raise ReadError("wrong number of arguments for " + v)
            return ("fn", v, args)
        if k == "op" and v == "(":
            a = self.expression()
            self.expect(")")
            return a
        raise ReadError("unexpected %r" % (v,))


def _mul(a, b):
    if a[0] == "mul":
        return ("mul", a[1] + [b])
    return ("mul", [a, b])


def read(s):
    """Read an expression string into an AST."""
    if not s or not s.strip():
        raise ReadError("empty expression")
    p = _P(tokenize(s))
    node = p.expression()
    if p.peek()[0] != "end":
        raise ReadError("unexpected %r" % (p.peek()[1],))
    return node


def read_equation(s):
    parts = s.split("=")
    if len(parts) != 2:
        raise ReadError("an equation needs exactly one '='")
    return read(parts[0]), read(parts[1])


RELATIONS = ("!=", ">=", "<=", ">", "<")


def read_condition(s):
    """Read 'a != b', 'a > b', ... into (expr, op) meaning expr op 0 with op in != >= >."""
    for op in RELATIONS:
        if op in s:
            left, right = s.split(op, 1)
            a, b = read(left), read(right)
            if op in ("<", "<="):
                return (("add", [b, ("neg", a)]), ">" if op == "<" else ">=")
            return (("add", [a, ("neg", b)]), op)
    raise ReadError("cannot read condition %r" % s)


def variables(node, acc=None):
    acc = set() if acc is None else acc
    if node[0] == "var":
        acc.add(node[1])
    elif node[0] in ("add", "mul"):
        for a in node[1]:
            variables(a, acc)
    elif node[0] in ("div", "pow"):
        variables(node[1], acc)
        variables(node[2], acc)
    elif node[0] == "neg":
        variables(node[1], acc)
    elif node[0] == "fn":
        for a in node[2]:
            variables(a, acc)
    elif node[0] == "d":
        acc.add(node[1])
        variables(node[2], acc)
    return acc


def show(node):
    """Unambiguous text for a node (fully parenthesised), used in messages and keys."""
    k = node[0]
    if k == "num":
        return str(node[1]) if node[1] >= 0 else "(%s)" % node[1]
    if k in ("var", "const"):
        return node[1]
    if k == "add":
        return "(" + " + ".join(show(a) for a in node[1]) + ")"
    if k == "mul":
        return "(" + "*".join(show(a) for a in node[1]) + ")"
    if k == "div":
        return "(%s/%s)" % (show(node[1]), show(node[2]))
    if k == "neg":
        return "(-%s)" % show(node[1])
    if k == "pow":
        return "(%s^%s)" % (show(node[1]), show(node[2]))
    if k == "fn":
        return "%s(%s)" % (node[1], ", ".join(show(a) for a in node[2]))
    if k == "d":
        return "d/d%s(%s)" % (node[1], show(node[2]))
    raise ValueError(node)
