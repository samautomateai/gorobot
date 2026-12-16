package stdlibs

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/samautomateai/gorobot/internal/running"
)

func xmlrpcResponse(value string) string {
	return `<?xml version="1.0"?><methodResponse><params><param><value>` + value + `</value></param></params></methodResponse>`
}

func remoteServer() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		req := string(body)
		switch {
		case strings.Contains(req, "<methodName>get_keyword_names<"):
			io.WriteString(w, xmlrpcResponse(`<array><data><value><string>Echo Remote</string></value><value><string>Fail Remote</string></value><value><string>Fault Remote</string></value></data></array>`))
		case strings.Contains(req, "<methodName>get_keyword_arguments<") && strings.Contains(req, "Echo Remote"):
			io.WriteString(w, xmlrpcResponse(`<array><data><value><string>value</string></value><value><string>extra=x</string></value><value><string>*rest</string></value></data></array>`))
		case strings.Contains(req, "<methodName>get_keyword_arguments<"):
			io.WriteString(w, `<?xml version="1.0"?><methodResponse><fault><value><struct><member><name>faultString</name><value><string>no args</string></value></member></struct></value></fault></methodResponse>`)
		case strings.Contains(req, "<methodName>get_keyword_documentation<"):
			io.WriteString(w, xmlrpcResponse(`<string>doc</string>`))
		case strings.Contains(req, "Fault Remote"):
			io.WriteString(w, `<?xml version="1.0"?><methodResponse><fault><value><struct><member><name>faultString</name><value><string>server exploded</string></value></member></struct></value></fault></methodResponse>`)
		case strings.Contains(req, "Fail Remote"):
			io.WriteString(w, xmlrpcResponse(`<struct><member><name>status</name><value><string>FAIL</string></value></member><member><name>error</name><value><string>remote failure</string></value></member><member><name>continuable</name><value><boolean>1</boolean></value></member></struct>`))
		default:
			io.WriteString(w, xmlrpcResponse(`<struct><member><name>status</name><value><string>PASS</string></value></member><member><name>output</name><value><string>logged line</string></value></member><member><name>return</name><value><array><data><value><int>1</int></value><value><boolean>1</boolean></value><value><double>1.5</double></value><value><base64>YQ==</base64></value><value><nil/></value><value>plain</value><value><i8>9</i8></value></data></array></value></member></struct>`))
		}
	}))
}

func TestRemoteLibrary(t *testing.T) {
	srv := remoteServer()
	defer srv.Close()
	dir := t.TempDir()
	src := `*** Settings ***
Library    Remote    ` + srv.URL + `    timeout=5s    AS    R1
Library    Remote    uri=` + strings.TrimPrefix(srv.URL, "http://") + `    10s    AS    R2

*** Test Cases ***
Remote Calls
    ${r}=    R1.Echo Remote    a    y    ${True}    ${{[1, {'k': 2}]}}    ${{b'x'}}    ${None}    ${3000000000}
    Should Be Equal    ${r}[0]    ${1}
    Should Be Equal    ${r}[2]    ${1.5}
    ${r2}=    R2.Echo Remote    a    extra=z
    Run Keyword And Expect Error    remote failure    R1.Fail Remote
    Run Keyword And Expect Error    *server exploded*    R1.Fault Remote
`
	p := filepath.Join(dir, "r.robot")
	if err := writeTestFile(p, src); err != nil {
		t.Fatal(err)
	}
	for name, tr := range run(t, p) {
		if tr.Status != running.PASS {
			t.Errorf("%s: %s", name, tr.Message)
		}
	}
	bad := filepath.Join(dir, "bad.robot")
	writeTestFile(bad, "*** Settings ***\nLibrary    Remote    http://127.0.0.1:1    timeout=1s\nLibrary    Remote    x    timeout=bad\nLibrary    Remote    x    bad\n*** Test Cases ***\nT\n    No Operation\n")
	run(t, bad)
	if _, err := parseResponse([]byte("<x/>")); err == nil {
		t.Fatal("invalid response accepted")
	}
	if _, err := parseResponse([]byte("<methodResponse><fault><value><string>x</string></value></fault></methodResponse>")); err == nil {
		t.Fatal("fault accepted")
	}
	if v, err := parseResponse([]byte("<methodResponse><params></params></methodResponse>")); err != nil || v != nil {
		t.Fatal("empty params")
	}
	if _, err := parseResponse([]byte("not xml")); err == nil {
		t.Fatal("garbage accepted")
	}
}
