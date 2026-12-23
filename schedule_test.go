package main

import (
	"os"
	"path/filepath"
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
