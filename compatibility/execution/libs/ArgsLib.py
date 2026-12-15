def pretty(*args, **kwargs):
    args = [a if isinstance(a, str) else f"{a} ({type(a).__name__})" for a in args]
    return ", ".join(args + [f"{k}:{v}" for k, v in sorted(kwargs.items())])


class ArgsLib:

    def positional_only(self, a, /, b="x"):
        return pretty(a, b)

    def named_only(self, *, kwo, other="default"):
        return pretty(kwo=kwo, other=other)

    def defaults_convert(self, a, b=2, **kwargs):
        return pretty(a, b, **kwargs)

    def all_kinds(self, a, b="b", *varargs, c, d="d", **kwargs):
        return pretty(a, b, *varargs, c=c, d=d, **kwargs)
