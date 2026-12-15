package running

import (
	"testing"

	"github.com/samautomateai/gorobot/internal/pybridge"
)

const listenerLib = `
class ListenerLib:
    ROBOT_LISTENER_API_VERSION = 2
    ROBOT_LIBRARY_SCOPE = "TEST"
    events = []

    def __init__(self):
        self.ROBOT_LIBRARY_LISTENER = self

    def _start_test(self, name, attrs):
        ListenerLib.events.append("start " + name)

    def endTest(self, name, attrs):
        ListenerLib.events.append("end " + name)

    def _start_keyword(self, name, attrs):
        ListenerLib.events.append("kw " + name)

    def log_message(self, msg):
        ListenerLib.events.append("log " + msg["message"])

    def _close(self):
        ListenerLib.events.append("close")

    def events_should_be(self, *expected):
        assert ListenerLib.events == list(expected), ListenerLib.events
`

const brokenListenerLib = `
class BrokenListenerLib:
    ROBOT_LIBRARY_LISTENER = "NoSuchListenerModule"

    def broken_keyword(self):
        pass
`

const globalListenerLib = `
class GlobalListenerLib:
    ROBOT_LIBRARY_SCOPE = "GLOBAL"
    ROBOT_LISTENER_API_VERSION = 3

    def __init__(self):
        self.ROBOT_LIBRARY_LISTENER = [self]
        self.names = []

    def start_suite(self, data, result):
        self.names.append(data.name)

    def suite_names(self):
        return self.names
`

func TestLibraryListeners(t *testing.T) {
	if pybridge.Executable() == "" {
		t.Skip("no Python interpreter")
	}
	got := runSource(t, `*** Settings ***
Library    ListenerLib.py
Library    BrokenListenerLib.py
Library    GlobalListenerLib.py

*** Test Cases ***
First
    Log    hello
    Events Should Be    start First    kw BuiltIn.Log    log hello    kw ListenerLib.Events Should Be

Second
    Events Should Be    start First    kw BuiltIn.Log    log hello    kw ListenerLib.Events Should Be    end First    close    start Second    kw ListenerLib.Events Should Be
    ${names} =    Suite Names
    Should Be Equal    ${names}    ${{['Suite']}}
    Broken Keyword
    ${old} =    Set Log Level    DEBUG
    Reset Log Level
`, Options{}, map[string]string{
		"ListenerLib.py":       listenerLib,
		"BrokenListenerLib.py": brokenListenerLib,
		"GlobalListenerLib.py": globalListenerLib,
	})
	for name, tr := range got {
		if tr.Status != PASS {
			t.Errorf("%s: %s %q", name, tr.Status, tr.Message)
		}
	}
	if len(got) != 2 {
		t.Errorf("got %d tests", len(got))
	}
}
