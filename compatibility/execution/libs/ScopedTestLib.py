"""TEST scoped library for library scope parity checks."""


class ScopedTestLib:
    ROBOT_LIBRARY_SCOPE = "TEST"
    instances = 0

    def __init__(self):
        type(self).instances += 1
        self.calls = 0

    def count(self):
        self.calls += 1
        return f"{type(self).instances}:{self.calls}"
