class ListenerLib:
    """Test scoped library that is also its own listener (API v2)."""

    ROBOT_LISTENER_API_VERSION = 2
    ROBOT_LIBRARY_SCOPE = "TEST"
    events = []

    def __init__(self):
        self.ROBOT_LIBRARY_LISTENER = self

    def _start_suite(self, name, attrs):
        ListenerLib.events.append("start suite " + name)

    def _start_test(self, name, attrs):
        ListenerLib.events.append("start " + name)

    def endTest(self, name, attrs):
        ListenerLib.events.append("end " + name)

    def _start_keyword(self, name, attrs):
        ListenerLib.events.append("kw " + name)

    def _close(self):
        ListenerLib.events.append("close")

    def events_should_be(self, *expected):
        assert ListenerLib.events == list(expected), "\n".join(ListenerLib.events)
