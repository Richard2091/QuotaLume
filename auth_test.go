package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLogin(t *testing.T) {
	s := &Server{}
	h := s.handler("sample-only", "localhost")
	var cookie *http.Cookie
	call := func(method, path, pass string, want int) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://localhost"+path, strings.NewReader(`{"Username":"admin","Password":"`+pass+`"}`))
		r.Header.Set("X-QuotaLume", "1")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want || w.Header().Get("WWW-Authenticate") != "" {
			t.Fatal(path, w.Code)
		}
		return w
	}
	call("GET", "/", "", 303)
	call("GET", "/state", "", 401)
	call("POST", "/login", "bad", 401)
	cookie = call("POST", "/login", "sample-only", 204).Result().Cookies()[0]
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatal("会话属性错误")
	}
	call("GET", "/state", "", 200)
	call("POST", "/logout", "", 204)
	call("GET", "/state", "", 401)
	for range 10 {
		call("POST", "/login", "bad", 401)
	}
	call("POST", "/login", "bad", 429)
}
func TestPlan(t *testing.T) {
	for b, want := range map[string]string{`{"account":{"planType":"plus"}}`: "Plus", `{"rateLimits":{"planType":"pro"}}`: "Pro", `{"command":{"data":{"tier":"Google AI Ultra"}}}`: "Google AI Ultra", `{"tier":"unknown","name":"Pro"}`: ""} {
		if planName([]byte(b)) != want {
			t.Fatal(b)
		}
	}
}
