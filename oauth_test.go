package main

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestExtractOAuthOutputs(t *testing.T) {
	codexDevice := "Welcome to Codex [v\x1b[90m0.180.0\x1b[0m]\n" +
		"1. Open this link in your browser and sign in to your account\n" +
		"   \x1b[94mhttps://auth.openai.com/codex/device\x1b[0m\n" +
		"2. Enter this one-time code \x1b[90m(expires in 15 minutes)\x1b[0m\n" +
		"   \x1b[94mHT3J-LE09E\x1b[0m\n"
	u, code, cb, ok := extractOAuth("codex", "device", codexDevice)
	if !ok || u != "https://auth.openai.com/codex/device" || code != "HT3J-LE09E" || cb != nil {
		t.Fatalf("codex device parse mismatch: ok=%v u=%q code=%q cb=%v", ok, u, code, cb)
	}
	if strings.Contains(u, "\x1b") || strings.Contains(code, "\x1b") {
		t.Fatal("ANSI escape leaked")
	}

	codexOAuth := "Starting local login server on http://localhost:1455.\n" +
		"https://auth.openai.com/oauth/authorize?response_type=code&client_id=app_EMoamEEZ73f0CkXaXp7hrann&redirect_uri=http%3A%2F%2F127.0.0.1%3A1455%2Fauth%2Fcallback&state=abc123\n"
	u, code, cb, ok = extractOAuth("codex", "oauth", codexOAuth)
	if !ok || !strings.HasPrefix(u, "https://auth.openai.com/oauth/authorize?") || code != "" || cb == nil || cb.Port() != "1455" || cb.Path != "/auth/callback" {
		t.Fatalf("codex oauth parse mismatch: ok=%v u=%q cb=%v", ok, u, cb)
	}

	agyOut := "Open this URL in a browser to sign in with Google:\n\n" +
		"  https://accounts.google.com/o/oauth2/auth?access_type=offline&redirect_uri=https%3A%2F%2Fantigravity.google%2Foauth-callback&state=xyz\n\n" +
		"Paste the authorization code (or full callback URL) and press Enter:"
	u, code, cb, ok = extractOAuth("gemini", "oauth", agyOut)
	if !ok || !strings.HasPrefix(u, "https://accounts.google.com/o/oauth2/auth?") || code != "" || cb != nil {
		t.Fatalf("agy oauth parse mismatch: ok=%v u=%q", ok, u)
	}
}

func TestValidateCodexCallbackSSRF(t *testing.T) {
	expected, _ := url.Parse("http://127.0.0.1:1455/auth/callback")
	validCases := []string{
		"http://localhost:1455/auth/callback?code=abc&state=123",
		"http://127.0.0.1:1455/auth/callback?error=access_denied&state=123",
	}
	for _, raw := range validCases {
		got, ok := validateCodexCallback(raw, expected)
		if !ok || !strings.HasPrefix(got, "http://127.0.0.1:1455/auth/callback?") {
			t.Fatalf("expected valid callback for %q, got ok=%v target=%q", raw, ok, got)
		}
	}
	badCases := []string{
		"http://evil.com:1455/auth/callback?code=abc",
		"http://127.0.0.1:18109/auth/callback?code=abc",
		"http://127.0.0.1:1455/other?code=abc",
		"https://127.0.0.1:1455/auth/callback?code=abc",
		"http://127.0.0.1:1455/auth/callback",
		"http://127.0.0.1:1455/auth/callback?state=onlystate",
		"not-a-url",
	}
	for _, raw := range badCases {
		if got, ok := validateCodexCallback(raw, expected); ok {
			t.Fatalf("expected rejected callback for %q, got %q", raw, got)
		}
	}
}

func loginTestCookie(t *testing.T, h http.Handler, password string) *http.Cookie {
	t.Helper()
	r := httptest.NewRequest("POST", "http://localhost:8787/login", strings.NewReader(`{"Username":"admin","Password":"`+password+`"}`))
	r.Header.Set("X-QuotaLume", "1")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 204 {
		t.Fatalf("login failed: %d", w.Code)
	}
	return w.Result().Cookies()[0]
}

func TestOAuthAuthGuardsAndDemoFlow(t *testing.T) {
	s := &Server{file: filepath.Join(t.TempDir(), "state")}
	s.setup(Config{
		Profiles: []Profile{{"演示GPT", "codex", ""}, {"演示AGY", "gemini", ""}},
		Interval: 30,
		Zone:     "Asia/Shanghai",
	}, true)
	h := s.handler("test-secret-123", "localhost:8787")

	// Unauthenticated
	for _, req := range []*http.Request{
		httptest.NewRequest("GET", "http://localhost:8787/oauth/status", nil),
		httptest.NewRequest("POST", "http://localhost:8787/oauth/start", strings.NewReader(`{}`)),
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != 401 {
			t.Fatalf("expected 401 for %s %s, got %d", req.Method, req.URL.Path, w.Code)
		}
	}

	ck := loginTestCookie(t, h, "test-secret-123")

	// Missing X-QuotaLume CSRF header
	r := httptest.NewRequest("POST", "http://localhost:8787/oauth/start", strings.NewReader(`{"Index":0}`))
	r.AddCookie(ck)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatalf("expected 403 without X-QuotaLume, got %d", w.Code)
	}

	// Start Codex demo OAuth
	b0 := s.Accounts[0].Binding
	r = httptest.NewRequest("POST", "http://localhost:8787/oauth/start", strings.NewReader(`{"Index":0,"Binding":"`+b0+`","Mode":"oauth"}`))
	r.AddCookie(ck)
	r.Header.Set("X-QuotaLume", "1")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("start codex failed: %d %s", w.Code, w.Body.String())
	}
	var v oauthView
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || !v.Active || v.Status != "ready" || !v.NeedsInput {
		t.Fatalf("unexpected view: %+v err=%v", v, err)
	}

	// /remove blocked while OAuth active
	r = httptest.NewRequest("POST", "http://localhost:8787/remove", strings.NewReader(`{"Index":0,"Binding":"`+b0+`","Name":"演示GPT"}`))
	r.AddCookie(ck)
	r.Header.Set("X-QuotaLume", "1")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 409 {
		t.Fatalf("expected 409 removing during active oauth, got %d", w.Code)
	}

	// Oversized submit body rejected
	huge := `{"ID":"` + v.ID + `","Binding":"` + b0 + `","Input":"` + strings.Repeat("a", 9000) + `"}`
	r = httptest.NewRequest("POST", "http://localhost:8787/oauth/submit", strings.NewReader(huge))
	r.AddCookie(ck)
	r.Header.Set("X-QuotaLume", "1")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 400 {
		t.Fatalf("expected 400 for oversized body, got %d", w.Code)
	}

	// Invalid SSRF callback rejected
	r = httptest.NewRequest("POST", "http://localhost:8787/oauth/submit", strings.NewReader(`{"ID":"`+v.ID+`","Binding":"`+b0+`","Input":"http://127.0.0.1:18109/state?code=bad"}`))
	r.AddCookie(ck)
	r.Header.Set("X-QuotaLume", "1")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 400 {
		t.Fatalf("expected 400 for invalid callback, got %d", w.Code)
	}

	// Newline injection rejected
	r = httptest.NewRequest("POST", "http://localhost:8787/oauth/submit", strings.NewReader(`{"ID":"`+v.ID+`","Binding":"`+b0+`","Input":"http://localhost:1455/auth/callback?code=a\nb"}`))
	r.AddCookie(ck)
	r.Header.Set("X-QuotaLume", "1")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 400 {
		t.Fatalf("expected 400 for newline injection, got %d", w.Code)
	}

	// Valid submit succeeds
	r = httptest.NewRequest("POST", "http://localhost:8787/oauth/submit", strings.NewReader(`{"ID":"`+v.ID+`","Binding":"`+b0+`","Input":"http://localhost:1455/auth/callback?code=demo123&state=s"}`))
	r.AddCookie(ck)
	r.Header.Set("X-QuotaLume", "1")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("submit failed: %d %s", w.Code, w.Body.String())
	}
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || v.Status != "succeeded" || v.Active {
		t.Fatalf("expected succeeded view: %+v err=%v", v, err)
	}

	// Status endpoint returns succeeded
	r = httptest.NewRequest("GET", "http://localhost:8787/oauth/status?binding="+b0, nil)
	r.AddCookie(ck)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("status failed: %d", w.Code)
	}

	// Device mode start + cancel
	r = httptest.NewRequest("POST", "http://localhost:8787/oauth/start", strings.NewReader(`{"Index":0,"Binding":"`+b0+`","Mode":"device"}`))
	r.AddCookie(ck)
	r.Header.Set("X-QuotaLume", "1")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("start device failed: %d", w.Code)
	}
	var vd oauthView
	if err := json.Unmarshal(w.Body.Bytes(), &vd); err != nil || vd.UserCode != "DEMO-12345" || vd.NeedsInput {
		t.Fatalf("unexpected device view: %+v", vd)
	}
	r = httptest.NewRequest("POST", "http://localhost:8787/oauth/cancel", strings.NewReader(`{"ID":"`+vd.ID+`"}`))
	r.AddCookie(ck)
	r.Header.Set("X-QuotaLume", "1")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 204 {
		t.Fatalf("cancel failed: %d", w.Code)
	}
	if s.oauthActive(b0) {
		t.Fatal("session still active after cancel")
	}
}

func TestOAuthMockCLIsUnix(t *testing.T) {
	if os.PathSeparator != '/' {
		t.Skip("仅在类 Unix 系统执行模拟 CLI")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir+":/usr/bin:/bin")

	agyScript := `#!/bin/sh
if [ "$1" = "models" ]; then
  printf "Fetching available models...\n"
  printf "gemini-4-hydrogen-low\tGemini Hydrogen (Low)\n"
  exit 0
fi
echo "Open this URL in a browser to sign in with Google:"
echo "  https://accounts.google.com/o/oauth2/auth?state=mock"
printf "Paste the authorization code (or full callback URL) and press Enter:"
IFS= read -r code
[ "$code" = "secret-agy-code-xyz" ] || exit 1
exit 0
`
	if err := os.WriteFile(filepath.Join(dir, "agy"), []byte(agyScript), 0700); err != nil {
		t.Fatal(err)
	}

	codexScript := `#!/bin/sh
if [ "$1" = "app-server" ]; then
  read -r init
  echo '{"id":1,"result":{}}'
  read -r ready
  read -r req
  case "$req" in
    *model/list*) echo '{"id":2,"result":{"data":[{"id":"gpt-5.6-luna","displayName":"GPT-5.6-Luna","hidden":false}]}}';;
  esac
  exit 0
fi
if [ "$2" = "--device-auth" ]; then
  printf "Open \033[94mhttps://auth.openai.com/codex/device\033[0m\n"
  printf "Code \033[94mABCD-12345\033[0m\n"
  sleep 2
  exit 0
fi
python3 - <<'PY'
import http.server, sys
class H(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path.startswith("/auth/callback?code=cb-secret"):
            self.send_response(302)
            self.send_header("Location", f"http://localhost:{self.server.server_address[1]}/success?ok=1")
            self.end_headers()
            return
        if self.path.startswith("/success?ok=1"):
            self.send_response(200)
            self.end_headers()
            self.wfile.write(b"ok")
            self.server.done = True
            return
        self.send_response(400)
        self.end_headers()
    def log_message(self, *a): pass
s = http.server.HTTPServer(("127.0.0.1", 0), H)
s.done = False
port = s.server_address[1]
sys.stderr.write(f"https://auth.openai.com/oauth/authorize?redirect_uri=http%3A%2F%2F127.0.0.1%3A{port}%2Fauth%2Fcallback&state=s\n")
sys.stderr.flush()
for _ in range(3):
    s.handle_request()
    if s.done:
        break
sys.exit(0 if s.done else 1)
PY
`
	if err := os.WriteFile(filepath.Join(dir, "codex"), []byte(codexScript), 0700); err != nil {
		t.Fatal(err)
	}

	s := &Server{file: filepath.Join(dir, "config.json.state")}
	s.setup(Config{Profiles: []Profile{}, Interval: 30, Zone: "UTC"}, false)

	idxNeg := -1
	if code := s.manage("/add", request{Index: &idxNeg, Name: "agy-acc", Provider: "gemini"}); code != 204 {
		t.Fatalf("add agy failed: %d", code)
	}
	if code := s.manage("/add", request{Index: &idxNeg, Name: "codex-acc", Provider: "codex"}); code != 204 {
		t.Fatalf("add codex failed: %d", code)
	}

	// agy stdin code flow
	v, code, msg := s.startOAuth(0, s.Accounts[0].Binding, "oauth")
	if code != 200 || v.Status != "ready" || !strings.HasPrefix(v.AuthURL, "https://accounts.google.com/o/oauth2/auth") {
		t.Fatalf("agy start failed: code=%d msg=%s v=%+v", code, msg, v)
	}
	v, code, msg = s.submitOAuth(v.ID, s.Accounts[0].Binding, "secret-agy-code-xyz")
	if code != 200 || v.Status != "succeeded" {
		t.Fatalf("agy submit failed: code=%d msg=%s v=%+v", code, msg, v)
	}
	if s.Accounts[0].Model != "gemini-4-hydrogen-low" {
		t.Fatalf("expected auto-picked agy model gemini-4-hydrogen-low, got %q", s.Accounts[0].Model)
	}
	for _, ev := range s.Events {
		if strings.Contains(ev.Text, "secret-agy-code-xyz") {
			t.Fatal("secret code leaked into events")
		}
	}

	// codex loopback callback replay flow
	v, code, msg = s.startOAuth(1, s.Accounts[1].Binding, "oauth")
	if code != 200 || v.Status != "ready" || !strings.HasPrefix(v.AuthURL, "https://auth.openai.com/oauth/authorize") {
		t.Fatalf("codex oauth start failed: code=%d msg=%s v=%+v", code, msg, v)
	}
	parsed, _ := url.Parse(v.AuthURL)
	cb, _ := url.Parse(parsed.Query().Get("redirect_uri"))
	v, code, msg = s.submitOAuth(v.ID, s.Accounts[1].Binding, "http://localhost:"+cb.Port()+"/auth/callback?code=cb-secret&state=s")
	if code != 200 || v.Status != "succeeded" {
		t.Fatalf("codex oauth submit failed: code=%d msg=%s v=%+v", code, msg, v)
	}
	if s.Accounts[1].Model != "gpt-5.6-luna" {
		t.Fatalf("expected auto-picked codex model gpt-5.6-luna, got %q", s.Accounts[1].Model)
	}

	// codex device auth ANSI stripping flow
	v, code, msg = s.startOAuth(1, s.Accounts[1].Binding, "device")
	if code != 200 || v.Status != "ready" || v.UserCode != "ABCD-12345" || v.AuthURL != "https://auth.openai.com/codex/device" {
		t.Fatalf("codex device start failed: code=%d msg=%s v=%+v", code, msg, v)
	}
	time.Sleep(100 * time.Millisecond)
	s.cancelOAuth(actor{Username: "admin", Admin: true}, v.ID)
}

func TestCodexCallbackRedirectsAndErrors(t *testing.T) {
	// 1. Follow same-port loopback redirect (/auth/callback -> http://localhost:<port>/success)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	var gotSuccess atomic.Bool
	var gotBadRedirect atomic.Bool

	mux := http.NewServeMux()
	mux.HandleFunc("/auth/callback", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("code") {
		case "ok":
			http.Redirect(w, r, "http://localhost:"+strings.Split(ln.Addr().String(), ":")[1]+"/success?ok=1", http.StatusFound)
		case "ext":
			http.Redirect(w, r, "http://127.0.0.1:18109/should-not-follow", http.StatusFound)
		default:
			http.Error(w, "invalid", http.StatusBadRequest)
		}
	})
	mux.HandleFunc("/success", func(w http.ResponseWriter, r *http.Request) {
		gotSuccess.Store(true)
		w.WriteHeader(200)
	})
	mux.HandleFunc("/should-not-follow", func(w http.ResponseWriter, r *http.Request) {
		gotBadRedirect.Store(true)
		w.WriteHeader(200)
	})
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	defer srv.Close()

	cbURL, _ := url.Parse("http://127.0.0.1:" + strings.Split(ln.Addr().String(), ":")[1] + "/auth/callback")
	_ = port

	newSess := func() (*Server, *oauthSession) {
		done := make(chan struct{})
		close(done)
		s := &Server{file: filepath.Join(t.TempDir(), "state")}
		s.Accounts = []Account{{Name: "gpt", Provider: "codex", Binding: "0123456789abcdef0123456789abcdef", Managed: true, Disabled: true}}
		sess := &oauthSession{
			id:          "sess1",
			owner:       "admin",
			binding:     s.Accounts[0].Binding,
			provider:    "codex",
			mode:        "oauth",
			status:      "ready",
			needsInput:  true,
			callbackURL: cbURL,
			done:        done,
		}
		s.oauth = sess
		return s, sess
	}

	// Same-port redirect followed
	s, sess := newSess()
	if _, code, msg := s.submitOAuth(sess.id, sess.binding, "http://localhost:"+cbURL.Port()+"/auth/callback?code=ok&state=1"); code != 200 {
		t.Fatalf("expected 200, got %d %s", code, msg)
	}
	if !gotSuccess.Load() {
		t.Fatal("expected same-port /success redirect to be followed")
	}

	// External / cross-port redirect NOT followed
	s, sess = newSess()
	if _, code, msg := s.submitOAuth(sess.id, sess.binding, "http://localhost:"+cbURL.Port()+"/auth/callback?code=ext&state=1"); code != 200 {
		t.Fatalf("expected 200 without following cross-port redirect, got %d %s", code, msg)
	}
	if gotBadRedirect.Load() {
		t.Fatal("cross-port redirect must not be followed")
	}

	// >=400 callback response returns 400 and restores session to ready (not stuck in submitting)
	s, sess = newSess()
	if _, code, _ := s.submitOAuth(sess.id, sess.binding, "http://localhost:"+cbURL.Port()+"/auth/callback?code=bad&state=1"); code != 400 {
		t.Fatalf("expected 400 on bad callback, got %d", code)
	}
	if sess.status != "ready" {
		t.Fatalf("expected session reverted to ready, got %s", sess.status)
	}
}
