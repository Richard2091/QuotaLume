package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCodex(t *testing.T) {
	l, e := parseCodex([]byte(`{"rateLimitsByLimitId":{"codex":{"primary":{"usedPercent":14,"resetsAt":123,"windowDurationMins":300},"secondary":{"usedPercent":100,"windowDurationMins":10080}}}}`))
	if e != nil || len(l) != 2 || l[0] != (Limit{"5 小时", 86, 123}) || smallest(l).Left != 0 {
		t.Fatal(l, e)
	}
	l, e = parseCodex([]byte(`{"rateLimits":{"primary":{"usedPercent":0}}}`))
	if e != nil || l[0].Left != 100 {
		t.Fatal(l, e)
	}
}
func TestGemini(t *testing.T) {
	for _, s := range []string{`{"groups":[{"name":"Gemini Models","buckets":[{"window":"weekly","remaining_fraction":0.52,"reset_time":"2026-09-17T18:40:27Z"}]}]}`, `{"command":{"name":"usage","data":{"groups":[{"name":"Gemini","buckets":[{"window":"weekly","remainingFraction":0.52,"resetTime":"2026-09-17T18:40:27Z"}]}]}}}`} {
		l, e := parseAgy([]byte(s))
		if e != nil || len(l) != 1 || l[0].Left != 52 || l[0].Reset <= 0 || l[0].Name != "Gemini · 每周" {
			t.Fatal(l, e)
		}
	}
}
func TestUnknown(t *testing.T) {
	for _, p := range []func([]byte) ([]Limit, error){parseCodex, parseAgy} {
		for _, s := range []string{"{}", "not json", `{"groups":[{"buckets":[{}]}]}`, `{"rateLimits":{"primary":{}}}`} {
			if _, e := p([]byte(s)); e == nil {
				t.Fatal(s)
			}
		}
	}
}
func TestSchedule(t *testing.T) {
	for _, s := range []string{"", "06:00,11:00,16:00,21:00", "00:00"} {
		if !valid(s) {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"24:00", "6:00", "00:00,00:00", "01:02,02:03,03:04,04:05,05:06", "1:2;"} {
		if valid(s) {
			t.Fatal(s)
		}
	}
}
func TestAccessAndPersistence(t *testing.T) {
	dir := t.TempDir()
	c := Config{Profiles: []Profile{{"样例", "codex", dir}}, Interval: 30, Zone: "Asia/Shanghai"}
	s := &Server{file: filepath.Join(dir, "data")}
	s.setup(c, false)
	h := s.handler("test-only", "localhost:8787")
	for _, v := range []struct {
		host, pass, header string
		want               int
	}{
		{"example.org", "test-only", "1", 403}, {"localhost:8787", "", "1", 401}, {"localhost:8787", "test-only", "", 403}, {"localhost:8787", "test-only", "1", 204}} {
		r := httptest.NewRequest("POST", "http://"+v.host+"/schedule", strings.NewReader(`{"Index":0,"Binding":"`+s.Accounts[0].Binding+`","Schedule":"06:00"}`))
		if v.pass != "" {
			login := httptest.NewRequest("POST", "http://localhost:8787/login", strings.NewReader(`{"Username":"admin","Password":"test-only"}`))
			login.Header.Set("X-QuotaLume", "1")
			reply := httptest.NewRecorder()
			h.ServeHTTP(reply, login)
			r.AddCookie(reply.Result().Cookies()[0])
		}
		r.Header.Set("X-QuotaLume", v.header)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != v.want {
			t.Fatal(w.Code)
		}
	}
	next := &Server{file: s.file}
	next.setup(c, false)
	if next.Accounts[0].Schedule != "06:00" {
		t.Fatal("计划未持久化")
	}
	c.Profiles[0].Home = t.TempDir()
	next = &Server{file: s.file}
	next.setup(c, false)
	if next.Accounts[0].Schedule != "" {
		t.Fatal("账号目录变化后仍继承旧计划")
	}
}
func TestScheduledProbe(t *testing.T) {
	if os.PathSeparator != '/' {
		t.Skip("仅在类 Unix 系统执行模拟 CLI")
	}
	origCheck, origRecheck, origRetry := warmCheckWait, warmRecheckWait, warmRetryWait
	warmCheckWait, warmRecheckWait, warmRetryWait = 10*time.Millisecond, 10*time.Millisecond, 10*time.Millisecond
	t.Cleanup(func() {
		warmCheckWait, warmRecheckWait, warmRetryWait = origCheck, origRecheck, origRetry
	})
	dir := t.TempDir()
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	e := os.WriteFile(filepath.Join(dir, "agy"), []byte(`#!/bin/sh
if [ "$1" = usage ];then
 echo '{"groups":[{"name":"Gemini","buckets":[{"window":"weekly","remaining_fraction":0.52}]}]}'
elif [ "$1" = models ];then
 printf "gemini-4-hydrogen-low\tGemini Hydrogen (Low)\n"
else
 echo 42
fi
`), 0700)
	if e != nil {
		t.Fatal(e)
	}
	s := &Server{file: filepath.Join(dir, "state")}
	s.setup(Config{Profiles: []Profile{{"示例", "gemini", dir}}, Zone: "UTC", Interval: 30}, false)
	now := time.Now().UTC().Add(-time.Minute).Truncate(time.Minute).Add(slack)
	s.Accounts[0].Schedule = now.Format("15:04")
	s.tick(now)
	for i := 0; i < 150; i++ {
		time.Sleep(60 * time.Millisecond)
		s.Lock()
		busy := s.Accounts[0].Busy
		s.Unlock()
		if !busy {
			break
		}
	}
	s.tick(now)
	s.Lock()
	defer s.Unlock()
	b, _ := json.Marshal(s.State)
	if len(s.Events) != 1 || len(s.Accounts[0].History) != 2 || s.Accounts[0].Busy {
		t.Fatal(string(b))
	}
}
func TestCodexPipe(t *testing.T) {
	if os.PathSeparator != '/' {
		t.Skip("仅在类 Unix 系统执行模拟 CLI")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	e := os.WriteFile(filepath.Join(dir, "codex"), []byte(`#!/bin/sh
read -r init
echo '{"id":1,"result":{}}'
read -r ready
read -r request
case "$request" in
 *account/rateLimits/read*) echo '{"id":2,"result":{"rateLimits":{"primary":{"usedPercent":22}}}}';;
esac
read -r account
case "$account" in
 *account/read*) echo '{"id":3,"result":{"account":{"type":"chatgpt","planType":"promax"}}}';;
esac
`), 0700)
	if e != nil {
		t.Fatal(e)
	}
	var plan string
	var models []ModelOption
	l, e := probe(Profile{"样例", "codex", dir}, &plan, &models)
	if e != nil || len(l) != 1 || l[0].Left != 78 || plan != "Pro Max" {
		t.Fatal(l, e)
	}
}
