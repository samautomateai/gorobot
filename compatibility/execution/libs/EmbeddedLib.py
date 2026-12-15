from robot.api.deco import keyword


class EmbeddedLib:
    ROBOT_AUTO_KEYWORDS = False

    @keyword("Library adds ${a} and ${b}")
    def add(self, a, b):
        return int(a) + int(b)

    @keyword("Library greets ${name}")
    def greet(self, name, punctuation="!"):
        return f"Hello {name}{punctuation}"

    @keyword("Library needs ${x} and ${y}")
    def too_few(self, x):
        return x

    @keyword("Library typed ${n: int}")
    def typed(self, n):
        return n

    @keyword
    def plain_keyword(self):
        return "plain"

    @property
    def not_a_keyword(self):
        raise SystemExit("properties must not be accessed")

    def camelCaseName(self):
        return "not auto"
