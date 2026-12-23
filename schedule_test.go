package main

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestClock(t *testing.T) {
	slot := time.Date(2026, 2, 3, 11, 0, 0, 0, time.UTC)
	a := Account{Schedule: "06:00,11:00"}
	for _, offset := range []int{-3, 0, 11, 12, 58, 90, 600, 601} {
		now := slot.Add(time.Duration(offset) * time.Second)
		if due(a, now).Equal(slot) != (offset >= 12 && offset <= 600) {
			t.Fatal(offset)
		}
		if (boundary(now, 30) >= slot.Unix()) != (offset >= 12) {
			t.Fatal("采集边界", offset)
		}
	}
	a.LastRun = "2026-02-03 11:00"
	if !due(a, slot.Add(time.Minute)).IsZero() {
		t.Fatal("重复")
	}
	now := slot.Add(slack)
	if _, retry := decide([]Limit{{"5 小时", 0, slot.Unix() + 20}}, now, slot); retry != slot.Unix()+32 {
		t.Fatal(retry)
	}
	if reason, _ := decide([]Limit{{"5 小时", 85, slot.Unix() + 3600}}, now, slot); reason == "" {
		t.Fatal("已有活动窗口")
	}
	if msg, _ := decide([]Limit{{"5 小时", 100, 0}, {"每周", 80, slot.Unix() + 7200}}, now, slot); msg != "" {
		t.Fatal(msg)
	}
}
func TestManaged(t *testing.T) {
	dir := t.TempDir()
	c := Config{Profiles: []Profile{}, Zone: "UTC", Interval: 30}
	s := &Server{file: filepath.Join(dir, "app.state")}
	s.setup(c, false)
	i := 0
	r := request{Index: &i, Provider: "codex", Name: "新账号"}
	if s.manage("/add", r) != 204 || !s.Accounts[0].Disabled {
		t.Fatal("创建")
	}
	r.Binding = s.Accounts[0].Binding
	if s.manage("/add", r) != 204 || len(s.Accounts) != 2 || s.Accounts[1].Binding == s.Accounts[0].Binding {
		t.Fatal("允许重复昵称")
	}
	r.Name = "测试"
	if s.manage("/account", r) != 204 {
		t.Fatal("改名")
	}
	x := &Server{file: s.file}
	x.setup(c, false)
	if len(x.Accounts) != 2 || x.Accounts[0].Name != "测试" || x.Accounts[1].Name != "新账号" {
		t.Fatal("恢复")
	}
	// 移除第二个重复昵称测试账号后继续验证单账号移除与清理
	one := 1
	r2 := request{Index: &one, Binding: x.Accounts[1].Binding, Name: x.Accounts[1].Name, Purge: true}
	if x.manage("/remove", r2) != 204 {
		t.Fatal("移除第二个账号")
	}
	if x.manage("/remove", r) != 204 {
		t.Fatal("移除")
	}
	if _, e := os.Stat(x.home(r.Binding)); e != nil {
		t.Fatal(e)
	}
	if x.manage("/add", r) != 204 {
		t.Fatal("新增")
	}
	if x.manage("/remove", r) != 409 {
		t.Fatal("过期编号")
	}
	r.Binding = x.Accounts[0].Binding
	r.Purge = true
	if x.manage("/remove", r) != 204 {
		t.Fatal("清理")
	}
	if _, e := os.Stat(x.home(r.Binding)); !os.IsNotExist(e) {
		t.Fatal(e)
	}
}

func TestCronScheduleAndValidation(t *testing.T) {
	for _, expr := range []string{"", "06:00,16:00", "0 6,11,16,21 * * *", "0 6,16 * * *", "30 8 * * 1-5", "0 */5 * * *", "15 0 1 * *", "0 9 * * 0", "0 9 * * 7"} {
		if !valid(expr) {
			t.Fatalf("expected valid schedule: %q", expr)
		}
	}
	for _, hr := range []int{6, 11, 16, 21} {
		ts := time.Date(2026, 12, 23, hr, 0, 12, 0, time.UTC)
		if due(Account{Schedule: "0 6,11,16,21 * * *"}, ts).IsZero() {
			t.Fatalf("expected default cron due at %02d:00", hr)
		}
	}
	for _, expr := range []string{"* * * * *", "*/2 * * * *", "60 6 * * *", "0 24 * * *", "0 6 * *", "bad cron"} {
		if valid(expr) {
			t.Fatalf("expected invalid schedule: %q", expr)
		}
	}
	// 2026-12-23 is Wednesday (Weekday = 3); 2026-12-27 is Sunday (Weekday = 0)
	wed := time.Date(2026, 12, 23, 8, 30, 12, 0, time.UTC)
	sun := time.Date(2026, 12, 27, 8, 30, 12, 0, time.UTC)
	a := Account{Schedule: "30 8 * * 1-5"}
	if due(a, wed).IsZero() {
		t.Fatal("expected weekday cron due on Wednesday")
	}
	if !due(a, sun).IsZero() {
		t.Fatal("expected weekday cron skipped on Sunday")
	}
	if normalizeSchedule(" 0   6,16\t* * * ") != "0 6,16 * * *" {
		t.Fatal("cron whitespace normalization failed")
	}
	if due(Account{Schedule: "0 6,16 * * *"}, time.Date(2026, 12, 23, 16, 0, 11, 0, time.UTC)); !due(Account{Schedule: "0 6,16 * * *"}, time.Date(2026, 12, 23, 16, 0, 11, 0, time.UTC)).IsZero() {
		t.Fatal("cron should respect slack before trigger")
	}
	if due(Account{Schedule: "0 6,16 * * *"}, time.Date(2026, 12, 23, 16, 0, 12, 0, time.UTC)).IsZero() {
		t.Fatal("cron should trigger at slack boundary")
	}
}

func TestModelParsingAndLowestPick(t *testing.T) {
	codexJSON := `{"data":[
		{"id":"gpt-6.3-astra","displayName":"GPT-6.3-Astra","hidden":false},
		{"id":"gpt-6.2-sol","displayName":"GPT-6.2-Sol","hidden":false},
		{"id":"gpt-6-luna","displayName":"GPT-6-Luna","hidden":false},
		{"id":"gpt-5.6-luna","displayName":"GPT-5.6-Luna","hidden":false},
		{"id":"hidden-mini","displayName":"Hidden Mini","hidden":true}
	]}`
	cm := parseCodexModels([]byte(codexJSON))
	if len(cm) != 4 {
		t.Fatalf("expected 4 visible codex models, got %d: %+v", len(cm), cm)
	}
	if got := pickLowestModel("codex", cm); got != "gpt-5.6-luna" {
		t.Fatalf("expected gpt-5.6-luna, got %q", got)
	}

	agyOut := "Fetching available models...\n" +
		"gemini-4-neon-high\tGemini Neon (High)\n" +
		"gemini-4-carbon-medium\tGemini Carbon (Medium)\n" +
		"gemini-4-hydrogen-high\tGemini Hydrogen (High)\n" +
		"gemini-4-hydrogen-low\tGemini Hydrogen (Low)\n" +
		"claude-sonnet-5-5-low\tClaude Sonnet 5.5 (Low)\n"
	am := parseAgyModels([]byte(agyOut))
	if len(am) != 5 {
		t.Fatalf("expected 5 agy models, got %d: %+v", len(am), am)
	}
	if got := pickLowestModel("gemini", am); got != "gemini-4-hydrogen-low" {
		t.Fatalf("expected gemini-4-hydrogen-low, got %q", got)
	}
}

func TestDefaultCronModelsAndScheduleModelUpdate(t *testing.T) {
	dir := t.TempDir()
	s := &Server{file: filepath.Join(dir, "state")}
	s.setup(Config{Profiles: []Profile{}, Interval: 30, Zone: "Asia/Shanghai"}, false)
	neg := -1
	if s.manage("/add", request{Index: &neg, Name: "测试号", Provider: "codex"}) != 204 {
		t.Fatal("add failed")
	}
	if s.Accounts[0].Schedule != defaultWarmupCron || s.Accounts[0].Model != "" {
		t.Fatalf("unexpected defaults: schedule=%q model=%q", s.Accounts[0].Schedule, s.Accounts[0].Model)
	}

	h := s.handler("test-secret-123", "localhost:8787")
	ck := loginTestCookie(t, h, "test-secret-123")
	b0 := s.Accounts[0].Binding

	// Save cron + model via /schedule
	r := httptest.NewRequest("POST", "http://localhost:8787/schedule", strings.NewReader(`{"Index":0,"Binding":"`+b0+`","Schedule":"0 7,19 * * *","Model":"gpt-5.6-luna","SetModel":true}`))
	r.AddCookie(ck)
	r.Header.Set("X-QuotaLume", "1")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 204 || s.Accounts[0].Schedule != "0 7,19 * * *" || s.Accounts[0].Model != "gpt-5.6-luna" {
		t.Fatalf("schedule update failed: code=%d sched=%q model=%q", w.Code, s.Accounts[0].Schedule, s.Accounts[0].Model)
	}

	// Updating account settings without SetModel must preserve Model
	r = httptest.NewRequest("POST", "http://localhost:8787/account", strings.NewReader(`{"Index":0,"Binding":"`+b0+`","Name":"测试号2","Group":"工作","Disabled":false}`))
	r.AddCookie(ck)
	r.Header.Set("X-QuotaLume", "1")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 204 || s.Accounts[0].Model != "gpt-5.6-luna" {
		t.Fatalf("account update cleared model: code=%d model=%q", w.Code, s.Accounts[0].Model)
	}

	// Demo /models endpoint returns list and auto-picks lowest
	ds := &Server{file: filepath.Join(dir, "demo")}
	ds.setup(Config{Profiles: []Profile{{"演示", "gemini", ""}}, Interval: 30, Zone: "Asia/Shanghai"}, true)
	ds.Accounts[0].Model = ""
	dh := ds.handler("test-secret-123", "localhost:8787")
	dck := loginTestCookie(t, dh, "test-secret-123")
	r = httptest.NewRequest("POST", "http://localhost:8787/models", strings.NewReader(`{"Index":0,"Binding":"`+ds.Accounts[0].Binding+`"}`))
	r.AddCookie(dck)
	r.Header.Set("X-QuotaLume", "1")
	w = httptest.NewRecorder()
	dh.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("models failed: %d %s", w.Code, w.Body.String())
	}
	var resp struct {
		Models []ModelOption
		Model  string
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil || len(resp.Models) == 0 || resp.Model != "gemini-4-hydrogen-low" {
		t.Fatalf("unexpected models resp: %+v err=%v", resp, err)
	}
}

func TestRunWarmupRetryAndDecide(t *testing.T) {
	origCheck, origRecheck, origRetry := warmCheckWait, warmRecheckWait, warmRetryWait
	warmCheckWait, warmRecheckWait, warmRetryWait = time.Millisecond, time.Millisecond, time.Millisecond
	t.Cleanup(func() {
		warmCheckWait, warmRecheckWait, warmRetryWait = origCheck, origRecheck, origRetry
	})

	now := time.Now().Unix()
	before := []Limit{{Name: "5 小时", Left: 100, Reset: now - 10}}
	activated := []Limit{{Name: "5 小时", Left: 99, Reset: now + 5*3600}}

	// 1. Activates on first attempt & first probe
	wCalls, pCalls := 0, 0
	_, err, msg := runWarmup(before, func() ([]Limit, error) {
		pCalls++
		return activated, nil
	}, func() (string, error) {
		wCalls++
		return "", nil
	})
	if err != nil || wCalls != 1 || pCalls != 1 || !strings.Contains(msg, "预热完成") {
		t.Fatalf("case1 failed: err=%v w=%d p=%d msg=%q", err, wCalls, pCalls, msg)
	}

	// 2. Stats lag: first probe unchanged, second delayed probe activated (no extra warm)
	wCalls, pCalls = 0, 0
	_, err, msg = runWarmup(before, func() ([]Limit, error) {
		pCalls++
		if pCalls == 1 {
			return before, nil
		}
		return activated, nil
	}, func() (string, error) {
		wCalls++
		return "", nil
	})
	if err != nil || wCalls != 1 || pCalls != 2 || !strings.Contains(msg, "延迟复查确认") {
		t.Fatalf("case2 failed: err=%v w=%d p=%d msg=%q", err, wCalls, pCalls, msg)
	}

	// 3. First warm not activated after two probes -> triggers 2nd warm -> activates on 3rd probe
	wCalls, pCalls = 0, 0
	_, err, msg = runWarmup(before, func() ([]Limit, error) {
		pCalls++
		if pCalls < 3 {
			return before, nil
		}
		return activated, nil
	}, func() (string, error) {
		wCalls++
		return "", nil
	})
	if err != nil || wCalls != 2 || pCalls != 3 || !strings.Contains(msg, "补发预热成功") {
		t.Fatalf("case3 failed: err=%v w=%d p=%d msg=%q", err, wCalls, pCalls, msg)
	}

	// 4. First warm errors -> retries once -> activates
	wCalls, pCalls = 0, 0
	_, err, msg = runWarmup(before, func() ([]Limit, error) {
		pCalls++
		return activated, nil
	}, func() (string, error) {
		wCalls++
		if wCalls == 1 {
			return "", errors.New("boom")
		}
		return "", nil
	})
	if err != nil || wCalls != 2 || pCalls != 1 || !strings.Contains(msg, "重试预热完成") {
		t.Fatalf("case4 failed: err=%v w=%d p=%d msg=%q", err, wCalls, pCalls, msg)
	}

	// 5. Never activates -> hard cap of 2 warmups
	wCalls, pCalls = 0, 0
	_, err, msg = runWarmup(before, func() ([]Limit, error) {
		pCalls++
		return before, nil
	}, func() (string, error) {
		wCalls++
		return "", nil
	})
	if err != nil || wCalls != 2 || pCalls != 3 || !strings.Contains(msg, "仍未观察到") {
		t.Fatalf("case5 failed: err=%v w=%d p=%d msg=%q", err, wCalls, pCalls, msg)
	}

	// decide(): skip if Reset is < 5h-60s ahead even when Left still rounds to 100
	slot := time.Now().Truncate(time.Minute)
	if reason, _ := decide([]Limit{{Name: "5 小时", Left: 100, Reset: slot.Unix() + 4*3600 + 50*60}}, slot, slot); reason == "" {
		t.Fatal("expected skip when 5h countdown already started with 100% left")
	}
	if reason, _ := decide([]Limit{{Name: "5 小时", Left: 100, Reset: 0}}, slot, slot); reason != "" {
		t.Fatalf("expected allow when Reset==0, got %q", reason)
	}
	if reason, _ := decide([]Limit{{Name: "5 小时", Left: 100, Reset: slot.Unix() + 5*3600}}, slot, slot); reason != "" {
		t.Fatalf("expected allow when Reset==5h ahead, got %q", reason)
	}
}
