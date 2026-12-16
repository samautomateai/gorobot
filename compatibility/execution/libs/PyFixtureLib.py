"""Keyword library used by the Python provider parity fixture."""
from robot.api import logger
from robot.api.deco import keyword, not_keyword
from robot.libraries.BuiltIn import BuiltIn


class PyFixtureLib:
    ROBOT_LIBRARY_SCOPE = "SUITE"

    def __init__(self, prefix="pre"):
        self.prefix = prefix
        self.items = []

    def add_numbers(self, a: int, b: int = 2):
        """Adds two integers."""
        return a + b

    def join_values(self, *values, sep="-"):
        return sep.join(str(v) for v in values)

    def describe(self, name, **options):
        return "%s:%s" % (name, ",".join("%s=%s" % kv for kv in sorted(options.items())))

    def with_prefix(self, text):
        return self.prefix + text

    def remember(self, item):
        self.items.append(item)
        return len(self.items)

    def log_things(self):
        logger.info("info message")
        logger.warn("warning message")
        print("printed line")
        print("*DEBUG* debug line")

    def fail_with(self, message):
        raise AssertionError(message)

    def raise_value_error(self):
        raise ValueError("bad value")

    def return_structures(self):
        return {"list": [1, 2, (3, 4)], "none": None, "flag": True, "float": 1.5}

    def make_object(self):
        return Thing("x")

    def use_object(self, thing):
        return thing.name

    def is_true(self, flag: bool):
        return flag

    @keyword("Custom Named Keyword")
    def _hidden_impl(self, value):
        return "custom:" + value

    @not_keyword
    def helper(self):
        return "not exposed"

    def call_other_python_keyword(self):
        return BuiltIn().run_keyword("Add Numbers", "40")

    def call_builtin(self, value):
        BuiltIn().log("from python via builtin")
        return BuiltIn().get_variable_value("${FROM_SUITE}") + value


class Thing:
    def __init__(self, name):
        self.name = name

    def __str__(self):
        return "Thing(%s)" % self.name
