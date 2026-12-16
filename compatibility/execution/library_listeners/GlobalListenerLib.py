class GlobalListenerLib:
    """Global library with a v3 listener list."""

    ROBOT_LIBRARY_SCOPE = "GLOBAL"
    ROBOT_LISTENER_API_VERSION = 3

    def __init__(self):
        self.ROBOT_LIBRARY_LISTENER = [self]
        self.names = []

    def start_suite(self, data, result):
        self.names.append(data.name)

    def start_test(self, data, result):
        self.names.append(data.name)

    def names_should_be(self, *expected):
        assert self.names == list(expected), self.names
