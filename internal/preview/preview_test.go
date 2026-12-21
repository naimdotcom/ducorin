package preview

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func newTestProxy(loggedIn bool, refused ...int) *Proxy {
	return &Proxy{
		LoggedIn:       func(*http.Request) bool { return loggedIn },
		Refused:        refused,
		PrivateCookies: []string{"ducorin_session"},
	}
}

func portOf(t *testing.T, rawURL string) string {
	t.Helper()
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	return parsed.Port()
}

func TestProxyNeedsLogin(t *testing.T) {
	recorder := httptest.NewRecorder()
	newTestProxy(false).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, OpenPath+"?port=3000", nil))
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestProxyRefusesDucorinsOwnPorts(t *testing.T) {
	proxy := newTestProxy(true, 7878, 7879)
	recorder := httptest.NewRecorder()
	proxy.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, OpenPath+"?port=7878", nil))
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("open 7878: status = %d", recorder.Code)
	}
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.AddCookie(&http.Cookie{Name: portCookie, Value: "7879"})
	recorder = httptest.NewRecorder()
	proxy.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("cookie 7879: status = %d", recorder.Code)
	}
}

func TestProxyForwardsWithoutDucorinsCookies(t *testing.T) {
	var gotCookie, gotHost, gotPath string
	devServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		gotCookie, gotHost, gotPath = request.Header.Get("Cookie"), request.Host, request.URL.Path
		fmt.Fprint(writer, "hello from dev")
	}))
	defer devServer.Close()
	port := portOf(t, devServer.URL)
	proxy := newTestProxy(true)

	open := httptest.NewRecorder()
	proxy.ServeHTTP(open, httptest.NewRequest(http.MethodGet, OpenPath+"?port="+port, nil))
	if open.Code != http.StatusSeeOther {
		t.Fatalf("open: status = %d", open.Code)
	}
	picked := open.Result().Cookies()
	if len(picked) != 1 || picked[0].Value != port || !picked[0].HttpOnly {
		t.Fatalf("port cookie = %+v", picked)
	}

	request := httptest.NewRequest(http.MethodGet, "/assets/app.js", nil)
	request.AddCookie(picked[0])
	request.AddCookie(&http.Cookie{Name: "ducorin_session", Value: "secret-token"})
	request.AddCookie(&http.Cookie{Name: "app", Value: "kept"})
	recorder := httptest.NewRecorder()
	proxy.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || recorder.Body.String() != "hello from dev" {
		t.Fatalf("forward: %d %q", recorder.Code, recorder.Body)
	}
	if strings.Contains(gotCookie, "secret-token") || strings.Contains(gotCookie, portCookie) || gotCookie != "app=kept" {
		t.Fatalf("dev server got cookies %q", gotCookie)
	}
	if gotHost != "localhost:"+port || gotPath != "/assets/app.js" {
		t.Fatalf("dev server got host %q path %q", gotHost, gotPath)
	}
	if recorder.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatal("referrer policy missing")
	}
}

func TestProxyCarriesWebSocketUpgrades(t *testing.T) {
	devServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Upgrade") != "websocket" {
			http.Error(writer, "want upgrade", http.StatusBadRequest)
			return
		}
		conn, buffered, err := http.NewResponseController(writer).Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		buffered.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")
		buffered.Flush()
		line, _ := buffered.ReadString('\n')
		buffered.WriteString("echo " + line)
		buffered.Flush()
	}))
	defer devServer.Close()
	port := portOf(t, devServer.URL)
	door := httptest.NewServer(newTestProxy(true))
	defer door.Close()

	conn, err := net.Dial("tcp", strings.TrimPrefix(door.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	fmt.Fprintf(conn, "GET /hmr HTTP/1.1\r\nHost: door\r\nCookie: %s=%s\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n", portCookie, port)
	reader := bufio.NewReader(conn)
	status, err := reader.ReadString('\n')
	if err != nil || !strings.Contains(status, "101") {
		t.Fatalf("status line %q, %v", status, err)
	}
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if line == "\r\n" {
			break
		}
	}
	fmt.Fprint(conn, "ping\n")
	if reply, err := reader.ReadString('\n'); err != nil || reply != "echo ping\n" {
		t.Fatalf("reply %q, %v", reply, err)
	}
}
