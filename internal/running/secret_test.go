package running

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/samautomateai/gorobot/internal/pyexpr"
)

const secretSuite = `*** Variables ***
${ENVSEC: Secret}       %{GOROBOT_SECRET_TEST}
${JOINED: Secret}       a\=${ENVSEC}-${1}
${PLAIN: Secret}        no secret here
@{LIST: Secret}         ${ENVSEC}    =%{GOROBOT_SECRET_TEST}=    @{EMPTY}
&{DICT: Secret=Secret}  %{GOROBOT_SECRET_TEST}=${ENVSEC}    k\=%{GOROBOT_SECRET_TEST}=v${ENVSEC}
&{DICT2: Secret}        a=${ENVSEC}    &{EMPTY}
&{DICT3: str=int}       a=1

*** Test Cases ***
Scalars
    Should Be Equal    ${ENVSEC.value}    hidden
    Should Be Equal    ${JOINED.value}    a=hidden-1
    Should Be Equal    ${ENVSEC}    ${ENVSEC}
    Should Be Equal    ${CLI.value}    from cli
    Should Be Equal    ${NUM}    ${42}
    Variable Should Not Exist    ${PLAIN}

Collections
    Length Should Be    ${LIST}    2
    Should Be Equal    ${{$LIST[1].value}}    =hidden=
    Length Should Be    ${DICT}    2
    Should Be Equal    ${{$DICT2["a"].value}}    hidden
    Should Be Equal    ${DICT3}[a]    ${1}

VAR
    VAR    ${x: Secret}    pre%{GOROBOT_SECRET_TEST}
    Should Be Equal    ${x.value}    prehidden
    VAR    ${y: Secret | int}    ${42}
    Should Be Equal    ${y}    ${42}
    VAR    @{l: secret}    ${x}    ${ENVSEC}
    Length Should Be    ${l}    2
    VAR    &{d: secret}    k=${x}
    Should Be Equal    ${{$d["k"].value}}    prehidden
    VAR    ${s: str}    ${x}

Bad
    VAR    ${bad: Secret}    ${1}

Broken
    VAR    ${b: Secret}    ${broken
`

func TestSecretVariables(t *testing.T) {
	t.Setenv("GOROBOT_SECRET_TEST", "hidden")
	dir := t.TempDir()
	path := filepath.Join(dir, "secret.robot")
	if err := os.WriteFile(path, []byte(secretSuite), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Build([]string{path}, BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res := NewRunner(Options{Console: &buf, Variables: []string{"CLI: Secret:from cli", "NUM: int:42", "BAD: int:x", "WRONG: list[int, str]:x"}}).Run(s)
	want := map[string]string{
		"Scalars":     "PASS",
		"Collections": "PASS",
		"VAR":         "FAIL:Setting variable '${s: str}' failed: Value '<secret>' (Secret) cannot be converted to string.",
		"Bad":         "FAIL:Setting variable '${bad: Secret}' failed: Value must have type 'Secret', got integer.",
		"Broken":      "FAIL:Setting variable '${b: Secret}' failed: Variable '${broken' was not closed properly.",
	}
	for _, tr := range res.Tests {
		got := string(tr.Status)
		if tr.Status != PASS {
			got += ":" + tr.Message
		}
		if want[tr.Name] != got {
			t.Errorf("%s: got %q want %q", tr.Name, got, want[tr.Name])
		}
	}
}

func TestCLIVariable(t *testing.T) {
	name, v, err := cliVariable("X: Secret:value")
	if err != nil || name != "X" || pyexpr.Repr(v) != "Secret(value=<secret>)" {
		t.Fatalf("%v %v %v", name, v, err)
	}
	if _, _, err := cliVariable("X: int:bad"); err == nil || err.Error() != "Command line variable '${X: int}' got value 'bad' that cannot be converted to integer." {
		t.Fatalf("%v", err)
	}
	if _, _, err := cliVariable("X: list[int, str]:bad"); err == nil {
		t.Fatal("expected error")
	}
	if name, v, _ := cliVariable("PLAIN:a:b"); name != "PLAIN" || v != "a:b" {
		t.Fatalf("%v %v", name, v)
	}
}
