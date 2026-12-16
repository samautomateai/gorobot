def pretty(*args, **kwargs):
    args = [a if isinstance(a, str) else f"{a} ({type(a).__name__})" for a in args]
    return ", ".join(args + [f"{k}:{v}" for k, v in sorted(kwargs.items())])


class DynamicArgs:

    def get_keyword_names(self):
        return ["dynamic keyword", "dynamic positional only"]

    def get_keyword_arguments(self, name):
        if name == "dynamic keyword":
            return ["a", ("b", 2), "*rest", "**kw"]
        return ["x", "/", "y=default"]

    def run_keyword(self, name, args, kwargs):
        return f"{name}: {pretty(*args, **kwargs)}"
