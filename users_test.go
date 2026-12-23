package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func doJSONReq(h http.Handler, method, path string, ck *http.Cookie, body string) *httptest.ResponseRecorder {
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, "http://localhost:8787"+path, nil)
	} else {
		r = httptest.NewRequest(method, "http://localhost:8787"+path, strings.NewReader(body))
	}
	r.Header.Set("X-QuotaLume", "1")
	if ck != nil {
		r.AddCookie(ck)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestPasswordHash(t *testing.T) {
	hash, err := hashPassword("my-strong-pass")
	if err != nil {
		t.Fatal(err)
	}
	if !verifyPassword("my-strong-pass", hash) {
		t.Fatal("expected valid password match")
	}
	if verifyPassword("wrong-pass", hash) {
		t.Fatal("expected wrong password rejected")
	}
	if verifyPassword("my-strong-pass", "bad-format") {
		t.Fatal("expected malformed hash rejected")
	}
}

func TestMultiUserInviteIsolationAndAdmin(t *testing.T) {
	dir := t.TempDir()
	s := &Server{file: filepath.Join(dir, "config.json.state")}
	s.setup(Config{Profiles: []Profile{}, Interval: 30, Zone: "Asia/Shanghai"}, false)
	h := s.handler("admin-secret-123", "localhost:8787")

	// Admin login and add one admin-owned account
	adminCk := loginTestCookie(t, h, "admin-secret-123")
	if w := doJSONReq(h, "POST", "/add", adminCk, `{"Index":-1,"Name":"管理员大号","Provider":"codex"}`); w.Code != 204 {
		t.Fatalf("admin add failed: %d %s", w.Code, w.Body.String())
	}
	adminBinding := s.Accounts[0].Binding

	// Admin creates an invite (default quota 3)
	w := doJSONReq(h, "POST", "/admin/invite", adminCk, `{"MaxAccounts":0,"Note":"测试用户"}`)
	if w.Code != 200 {
		t.Fatalf("create invite failed: %d %s", w.Code, w.Body.String())
	}
	var inv Invite
	if err := json.Unmarshal(w.Body.Bytes(), &inv); err != nil || !strings.HasPrefix(inv.Code, "QL-") || inv.MaxAccounts != 3 {
		t.Fatalf("unexpected invite: %+v err=%v", inv, err)
	}

	// Reserved username "admin" rejected
	if w := doJSONReq(h, "POST", "/register", nil, `{"Username":"admin","Password":"password123","InviteCode":"`+inv.Code+`"}`); w.Code != 400 {
		t.Fatalf("expected 400 for reserved admin, got %d", w.Code)
	}

	// Register alice with invite
	w = doJSONReq(h, "POST", "/register", nil, `{"Username":"alice","Password":"password123","InviteCode":"`+inv.Code+`"}`)
	if w.Code != 204 {
		t.Fatalf("register alice failed: %d %s", w.Code, w.Body.String())
	}
	aliceCk := w.Result().Cookies()[0]

	// Reusing invite rejected
	if w := doJSONReq(h, "POST", "/register", nil, `{"Username":"bob","Password":"password123","InviteCode":"`+inv.Code+`"}`); w.Code != 400 {
		t.Fatalf("expected 400 reusing invite, got %d", w.Code)
	}

	// Alice /state must NOT see admin's account or PasswordHash/Invites
	w = doJSONReq(h, "GET", "/state", aliceCk, "")
	if w.Code != 200 {
		t.Fatalf("alice state failed: %d", w.Code)
	}
	rawState := w.Body.String()
	if strings.Contains(rawState, "管理员大号") || strings.Contains(rawState, "PasswordHash") || strings.Contains(rawState, "Invites") {
		t.Fatalf("tenant leak in /state: %s", rawState)
	}

	// Alice cannot access admin endpoints
	if w := doJSONReq(h, "GET", "/admin/overview", aliceCk, ""); w.Code != 403 {
		t.Fatalf("expected 403 for alice /admin/overview, got %d", w.Code)
	}
	if w := doJSONReq(h, "POST", "/admin/invite", aliceCk, `{"MaxAccounts":3}`); w.Code != 403 {
		t.Fatalf("expected 403 for alice /admin/invite, got %d", w.Code)
	}

	// Alice cannot touch admin's account
	for _, tc := range []struct{ path, body string }{
		{"/refresh", `{"Index":0,"Binding":"` + adminBinding + `"}`},
		{"/schedule", `{"Index":0,"Binding":"` + adminBinding + `","Schedule":"0 6 * * *"}`},
		{"/models", `{"Index":0,"Binding":"` + adminBinding + `"}`},
		{"/account", `{"Index":0,"Binding":"` + adminBinding + `","Name":"hijack"}`},
		{"/remove", `{"Index":0,"Binding":"` + adminBinding + `","Name":"管理员大号","Purge":true}`},
		{"/oauth/start", `{"Index":0,"Binding":"` + adminBinding + `","Mode":"oauth"}`},
	} {
		if w := doJSONReq(h, "POST", tc.path, aliceCk, tc.body); w.Code != 403 {
			t.Fatalf("expected 403 for alice %s, got %d %s", tc.path, w.Code, w.Body.String())
		}
	}

	// Alice quota enforcement: 3 allowed, 4th rejected
	for i := range 3 {
		if w := doJSONReq(h, "POST", "/add", aliceCk, `{"Index":-1,"Name":"alice-acc","Provider":"codex"}`); w.Code != 204 {
			t.Fatalf("alice add #%d failed: %d %s", i+1, w.Code, w.Body.String())
		}
	}
	if w := doJSONReq(h, "POST", "/add", aliceCk, `{"Index":-1,"Name":"alice-4","Provider":"codex"}`); w.Code != 403 {
		t.Fatalf("expected 403 exceeding quota, got %d %s", w.Code, w.Body.String())
	}

	// Alice cron frequency cap: >6/day rejected, 4/day allowed
	var aliceState stateView
	_ = json.Unmarshal(doJSONReq(h, "GET", "/state", aliceCk, "").Body.Bytes(), &aliceState)
	if len(aliceState.Accounts) != 3 {
		t.Fatalf("expected 3 alice accounts, got %d", len(aliceState.Accounts))
	}
	ab := aliceState.Accounts[0].Binding
	if w := doJSONReq(h, "POST", "/schedule", aliceCk, `{"Index":0,"Binding":"`+ab+`","Schedule":"0 * * * *"}`); w.Code != 400 {
		t.Fatalf("expected 400 for 24/day cron by regular user, got %d", w.Code)
	}
	if w := doJSONReq(h, "POST", "/schedule", aliceCk, `{"Index":0,"Binding":"`+ab+`","Schedule":"0 6,11,16,21 * * *"}`); w.Code != 204 {
		t.Fatalf("expected 204 for 4/day cron, got %d", w.Code)
	}

	// Admin raises alice quota to 4 -> 4th succeeds
	if w := doJSONReq(h, "POST", "/admin/user/update", adminCk, `{"Username":"alice","MaxAccounts":4}`); w.Code != 204 {
		t.Fatalf("admin raise quota failed: %d %s", w.Code, w.Body.String())
	}
	if w := doJSONReq(h, "POST", "/add", aliceCk, `{"Index":-1,"Name":"alice-4","Provider":"gemini"}`); w.Code != 204 {
		t.Fatalf("alice 4th add after quota raise failed: %d %s", w.Code, w.Body.String())
	}

	// Admin freezes alice -> alice cookie becomes 401 and her accounts are disabled
	if w := doJSONReq(h, "POST", "/admin/user/update", adminCk, `{"Username":"alice","Disabled":true}`); w.Code != 204 {
		t.Fatalf("admin freeze failed: %d", w.Code)
	}
	if w := doJSONReq(h, "GET", "/state", aliceCk, ""); w.Code != 401 {
		t.Fatalf("expected 401 for frozen user, got %d", w.Code)
	}

	// Admin unfreezes alice & resets password -> MustChangePass true -> self change clears it
	if w := doJSONReq(h, "POST", "/admin/user/update", adminCk, `{"Username":"alice","Disabled":false}`); w.Code != 204 {
		t.Fatalf("admin unfreeze failed: %d", w.Code)
	}
	w = doJSONReq(h, "POST", "/admin/user/reset-password", adminCk, `{"Username":"alice"}`)
	if w.Code != 200 {
		t.Fatalf("reset password failed: %d", w.Code)
	}
	var resetResp struct{ Password string }
	_ = json.Unmarshal(w.Body.Bytes(), &resetResp)
	if len(resetResp.Password) < 8 {
		t.Fatalf("unexpected temp password: %q", resetResp.Password)
	}
	w = doJSONReq(h, "POST", "/login", nil, `{"Username":"alice","Password":"`+resetResp.Password+`"}`)
	if w.Code != 204 {
		t.Fatalf("alice login with temp password failed: %d", w.Code)
	}
	aliceCk = w.Result().Cookies()[0]
	_ = json.Unmarshal(doJSONReq(h, "GET", "/state", aliceCk, "").Body.Bytes(), &aliceState)
	if !aliceState.MustChangePass {
		t.Fatal("expected MustChangePass true after admin reset")
	}
	if w := doJSONReq(h, "POST", "/password", aliceCk, `{"OldPassword":"`+resetResp.Password+`","NewPassword":"new-alice-pass-99"}`); w.Code != 204 {
		t.Fatalf("self password change failed: %d %s", w.Code, w.Body.String())
	}
	_ = json.Unmarshal(doJSONReq(h, "GET", "/state", aliceCk, "").Body.Bytes(), &aliceState)
	if aliceState.MustChangePass {
		t.Fatal("expected MustChangePass cleared after change")
	}

	// Record alice profile dir, delete alice via admin -> profile dir purged & admin account intact
	aliceDir := s.home(ab)
	if _, err := os.Stat(aliceDir); err != nil {
		t.Fatalf("expected alice dir to exist before delete: %v", err)
	}
	if w := doJSONReq(h, "POST", "/admin/user/delete", adminCk, `{"Username":"alice"}`); w.Code != 204 {
		t.Fatalf("admin delete user failed: %d %s", w.Code, w.Body.String())
	}
	if _, err := os.Stat(aliceDir); !os.IsNotExist(err) {
		t.Fatalf("expected alice profile dir purged, err=%v", err)
	}
	if len(s.Accounts) != 1 || s.Accounts[0].Binding != adminBinding {
		t.Fatalf("expected only admin account remaining, got %+v", s.Accounts)
	}
}

func TestOAuthCrossUserIsolation(t *testing.T) {
	dir := t.TempDir()
	s := &Server{file: filepath.Join(dir, "state")}
	s.setup(Config{Profiles: []Profile{{"管理员", "codex", ""}}, Interval: 30, Zone: "Asia/Shanghai"}, true)
	hash, _ := hashPassword("alicepass123")
	s.Users = []User{{Username: "alice", PasswordHash: hash, MaxAccounts: 3}}
	s.Accounts = append(s.Accounts, Account{Owner: "alice", Name: "alice号", Provider: "codex", Binding: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Managed: true, Disabled: true})
	s.config.Profiles = append(s.config.Profiles, Profile{"alice号", "codex", ""})

	admin := actor{Username: "admin", Admin: true}
	alice := actor{Username: "alice", Admin: false}

	// Admin starts OAuth
	v, code, msg := s.startOAuthAs(admin, 0, s.Accounts[0].Binding, "oauth")
	if code != 200 || !v.Active {
		t.Fatalf("admin start oauth failed: %d %s", code, msg)
	}
	// Alice cannot start OAuth while admin session is active (409) and does NOT cancel admin
	if _, code, _ := s.startOAuthAs(alice, 1, s.Accounts[1].Binding, "oauth"); code != 409 {
		t.Fatalf("expected 409 cross-user oauth collision, got %d", code)
	}
	// Alice cannot see admin's oauth status or cancel it
	if got := s.oauthStatus(alice, ""); got.Active {
		t.Fatal("alice must not see admin oauth session")
	}
	s.cancelOAuth(alice, v.ID)
	if !s.oauthActive(s.Accounts[0].Binding) {
		t.Fatal("alice must not cancel admin oauth session")
	}
	s.cancelOAuth(admin, v.ID)
}

func TestLegacyOwnerMigration(t *testing.T) {
	dir := t.TempDir()
	stateFile := filepath.Join(dir, "config.json.state")
	legacy := `{"Accounts":[{"Name":"旧账号","Provider":"codex","Binding":"0123456789abcdef0123456789abcdef","Managed":true,"Disabled":false}],"Events":[{"At":1,"Name":"旧账号","Text":"旧事件"}]}`
	if err := os.WriteFile(stateFile, []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	s := &Server{file: stateFile}
	s.setup(Config{Profiles: []Profile{}, Interval: 30, Zone: "Asia/Shanghai"}, false)
	if len(s.Accounts) != 1 || s.Accounts[0].Owner != "admin" {
		t.Fatalf("expected migrated account owner=admin, got %+v", s.Accounts)
	}
	if len(s.Events) != 1 || s.Events[0].Owner != "admin" {
		t.Fatalf("expected migrated event owner=admin, got %+v", s.Events)
	}
}
