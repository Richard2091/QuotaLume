package main

import (
	"crypto/sha256"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"
)

//go:embed web/*
var assets embed.FS

type Profile struct{ Name, Provider, Home string }
type Config struct {
	Profiles []Profile
	Interval int
	Zone     string
}
type Sample struct {
	At     int64
	Limits []Limit
}
type Event struct {
	At                int64
	Owner, Name, Text string
}
type Account struct {
	Owner                                      string
	Plan                                       string
	Group                                      string
	Managed, Disabled                          bool
	Model                                      string
	Models                                     []ModelOption
	RetryAt                                    int64
	Binding                                    string
	Name, Provider, Schedule, LastRun, Problem string
	Checked                                    int64
	History                                    []Sample
	Busy                                       bool
}
type State struct {
	Accounts []Account
	Events   []Event
	Users    []User
	Invites  []Invite
	Demo     bool
	Zone     string
	Interval int
}
type Server struct {
	sync.Mutex
	State
	config     Config
	file       string
	zone       *time.Location
	gate       chan struct{}
	version    int64
	oauth      *oauthSession
	tickCursor int
}

func (s *Server) save() error {
	if s.Demo {
		return nil
	}
	b, e := json.Marshal(s.State)
	if e != nil {
		return e
	}
	if e = os.WriteFile(s.file+".tmp", b, 0600); e != nil {
		return e
	}
	return os.Rename(s.file+".tmp", s.file)
}
func (s *Server) event(a *Account, text string) {
	owner := a.Owner
	if owner == "" {
		owner = "admin"
	}
	s.Events = append([]Event{{time.Now().Unix(), owner, a.Name, text}}, s.Events...)
	if len(s.Events) > 1000 {
		s.Events = s.Events[:1000]
	}
}
func (a *Account) record(t int64, l []Limit) {
	a.History = append(a.History, Sample{t, l})
	if len(a.History) > 672 {
		a.History = a.History[len(a.History)-672:]
	}
}
func smallest(l []Limit) Limit {
	x := l[0]
	for _, v := range l[1:] {
		if v.Left < x.Left {
			x = v
		}
	}
	return x
}
var (
	warmCheckWait   = 6 * time.Second
	warmRecheckWait = 15 * time.Second
	warmRetryWait   = 10 * time.Second
)

func checkActivated(before, after []Limit, now int64) (bool, string) {
	prev := make(map[string]Limit, len(before))
	for _, x := range before {
		if short(x) {
			prev[x.Name] = x
		}
	}
	for _, y := range after {
		if !short(y) {
			continue
		}
		x, ok := prev[y.Name]
		if !ok && y.Reset > now {
			return true, fmt.Sprintf("%s 已激活，重置时间 %d", y.Name, y.Reset)
		}
		if ok && y.Reset > x.Reset && y.Reset > now {
			return true, fmt.Sprintf("%s 重置时间变化 %d → %d", y.Name, x.Reset, y.Reset)
		}
		if ok && y.Reset > now && y.Left < x.Left {
			return true, fmt.Sprintf("%s 已激活，剩余 %d%%", y.Name, y.Left)
		}
	}
	return false, ""
}

func compare(before, after []Limit) string {
	if ok, detail := checkActivated(before, after, time.Now().Unix()); ok {
		return "预热完成，" + detail
	}
	return "预热完成，未观察到重置时间推迟"
}

func runWarmup(before []Limit, probeFn func() ([]Limit, error), warmFn func() (string, error)) ([]Limit, error, string) {
	note, werr := warmFn()
	if werr != nil {
		time.Sleep(warmRetryWait)
		note, werr = warmFn()
		if werr != nil {
			return before, nil, "预热失败（已重试 1 次），请检查命令行工具及登录状态"
		}
		time.Sleep(warmRetryWait)
		after, perr := probeFn()
		if perr != nil {
			return before, perr, "重试预热已执行，复查失败" + note
		}
		if ok, detail := checkActivated(before, after, time.Now().Unix()); ok {
			return after, nil, "重试预热完成，" + detail + note
		}
		return after, nil, "重试预热已执行，未观察到 5 小时窗口激活" + note
	}

	time.Sleep(warmCheckWait)
	after, perr := probeFn()
	if perr == nil {
		if ok, detail := checkActivated(before, after, time.Now().Unix()); ok {
			return after, nil, "预热完成，" + detail + note
		}
	}

	// 官方统计可能有延迟：先做一次延迟复查，仍未激活才补发第 2 次预热。
	time.Sleep(warmRecheckWait)
	after2, perr2 := probeFn()
	if perr2 == nil {
		after = after2
		if ok, detail := checkActivated(before, after2, time.Now().Unix()); ok {
			return after2, nil, "预热完成（延迟复查确认），" + detail + note
		}
	}

	note2, werr2 := warmFn()
	if werr2 != nil {
		if len(after) == 0 {
			after = before
		}
		return after, perr2, "首次预热未观察到窗口激活，补发预热失败" + note
	}
	time.Sleep(warmRetryWait)
	after3, perr3 := probeFn()
	if perr3 != nil {
		if len(after) == 0 {
			after = before
		}
		return after, perr3, "补发预热已执行，复查失败" + note2
	}
	if ok, detail := checkActivated(before, after3, time.Now().Unix()); ok {
		return after3, nil, "首次未激活，补发预热成功，" + detail + note2
	}
	return after3, nil, "补发预热已执行，仍未观察到 5 小时窗口激活" + note2
}
func (s *Server) start(i int, slot time.Time) bool {
	if i < 0 || i >= len(s.Accounts) {
		return false
	}
	a := &s.Accounts[i]
	if a.Busy {
		return false
	}
	scheduled := !slot.IsZero()
	if a.Disabled || s.oauthActiveLocked(a.Binding) {
		return false
	}
	s.version++
	binding := a.Binding
	provider := a.Provider
	warmModel := a.Model
	oldStatus := alert(*a)
	p := s.config.Profiles[i]
	models := slices.Clone(a.Models)
	var demoLimits []Limit
	if s.Demo && len(a.History) > 0 {
		demoLimits = slices.Clone(a.History[len(a.History)-1].Limits)
	}
	a.Busy = true
	go func() {
		s.gate <- struct{}{}
		defer func() { <-s.gate }()
		var l []Limit
		var err error
		var plan string
		msg := "额度采集成功"
		if s.Demo {
			time.Sleep(650 * time.Millisecond)
			l = demoLimits
			models = demoModels(provider)
			msg = "演示数据已刷新"
		} else {
			l, err = probe(p, &plan, &models)
			if scheduled {
				s.Lock()
				acc := s.accountByBindingLocked(binding)
				if acc == nil {
					s.Unlock()
					return
				}
				if err != nil {
					acc.RetryAt = time.Now().Unix() + 90
					msg = "预热前查询失败，未发起对话"
				} else {
					msg, acc.RetryAt = decide(l, time.Now(), slot)
					if acc.RetryAt == 0 {
						acc.LastRun = slot.Format("2006-01-02 15:04")
					}
				}
				if s.save() != nil {
					msg = "状态无法写入，跳过预热"
				}
				s.Unlock()
				if msg == "" {
					if warmModel == "" && len(models) > 0 {
						warmModel = pickLowestModel(p.Provider, models)
					}
					before := l
					s.Lock()
					if acc := s.accountByBindingLocked(binding); acc != nil {
						acc.record(time.Now().Unix(), before)
					}
					s.Unlock()
					var after []Limit
					after, err, msg = runWarmup(
						before,
						func() ([]Limit, error) { return probe(p, &plan, &models) },
						func() (string, error) { return warm(p, warmModel) },
					)
					if after != nil {
						l = after
					} else if err == nil {
						l = before
					}
				}
			}
		}
		s.Lock()
		defer s.Unlock()
		acc := s.accountByBindingLocked(binding)
		if acc == nil {
			return
		}
		s.version++
		acc.Busy = false
		acc.Checked = time.Now().Unix()
		acc.Problem = ""
		if err != nil {
			acc.Problem = "采集失败，请检查工具版本和登录状态"
			if msg == "额度采集成功" {
				msg = acc.Problem
			}
		} else {
			if !s.Demo {
				acc.Plan = plan
			}
			if len(models) > 0 {
				acc.Models = models
				if acc.Model == "" {
					acc.Model = pickLowestModel(acc.Provider, models)
				}
			}
			acc.record(acc.Checked, l)
		}
		s.event(acc, msg)
		if status := alert(*acc); !s.Demo && os.Getenv("QL_SMTP_HOST") != "" && status != oldStatus && !(oldStatus == "" && status == "正常") {
			go func(snapshot Account) {
				if notify(snapshot, status) != nil {
					log.Print("邮件发送失败，请检查邮件配置")
				}
			}(*acc)
		}
		if s.save() != nil {
			acc.Problem = "状态写入失败"
			log.Print(acc.Problem)
		}
	}()
	return true
}
func (s *Server) handler(password, host string) http.Handler {
	auth := logins{sessions: make(map[string]sessionInfo)}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; object-src 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		fail := func(n int) { http.Error(w, http.StatusText(n), n) }
		if r.Host != host && r.Host != strings.Replace(host, "127.0.0.1", "localhost", 1) {
			fail(403)
			return
		}
		who := actor{Username: "admin", Admin: true}
		if password != "" {
			var ok bool
			who, ok = auth.allow(w, r, password, s)
			if !ok {
				return
			}
		}
		if s.handleAdmin(w, r, who, &auth) {
			return
		}
		if r.Method == "GET" {
			if s.handleOAuth(w, r, who) {
				return
			}
			if r.URL.Path == "/state" {
				view := s.buildStateView(who)
				s.Lock()
				ver := s.version
				s.Unlock()
				w.Header().Set("Content-Type", "application/json")
				tag := fmt.Sprintf("\"%s-%d\"", who.Username, ver)
				w.Header().Set("ETag", tag)
				if r.Header.Get("If-None-Match") == tag {
					w.WriteHeader(304)
					return
				}
				json.NewEncoder(w).Encode(view)
				return
			}
			path := r.URL.Path
			if path == "/" {
				path = "/index.html"
			}
			b, e := assets.ReadFile("web" + path)
			if e != nil {
				fail(404)
				return
			}
			w.Header().Set("Content-Type", map[string]string{".html": "text/html; charset=utf-8", ".css": "text/css", ".js": "text/javascript", ".svg": "image/svg+xml"}[filepath.Ext(path)])
			w.Write(b)
			return
		}
		if r.Method != "POST" || r.Header.Get("X-QuotaLume") != "1" {
			fail(403)
			return
		}
		if r.URL.Path == "/password" {
			var req struct{ OldPassword, NewPassword string }
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req) != nil {
				http.Error(w, "请求参数无效", 400)
				return
			}
			code, msg := s.changeOwnPassword(who.Username, req.OldPassword, req.NewPassword)
			if code != 204 {
				http.Error(w, msg, code)
				return
			}
			auth.revokeOthers(who.Username, auth.currentSessionID(r))
			w.WriteHeader(204)
			return
		}
		if s.handleOAuth(w, r, who) {
			return
		}
		var req request
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req) != nil || req.Index == nil {
			fail(400)
			return
		}
		s.Lock()
		defer s.Unlock()
		if r.URL.Path == "/add" || r.URL.Path == "/account" || r.URL.Path == "/remove" {
			code, msg := s.manageAs(r.URL.Path, req, who)
			if code != 204 && msg != "" {
				http.Error(w, msg, code)
				return
			}
			w.WriteHeader(code)
			return
		}
		i := s.findAccountIndexLocked(req.Binding, *req.Index)
		if i < 0 {
			fail(404)
			return
		}
		a := &s.Accounts[i]
		owner := a.Owner
		if owner == "" {
			owner = "admin"
		}
		if owner != who.Username {
			fail(403)
			return
		}
		if req.Binding != a.Binding || a.Busy {
			fail(409)
			return
		}
		switch r.URL.Path {
		case "/refresh":
			if !s.Demo && time.Now().Unix()-a.Checked < 60 {
				fail(429)
				return
			}
			if !s.start(i, time.Time{}) {
				fail(409)
				return
			}
		case "/schedule":
			sched := normalizeSchedule(req.Schedule)
			if !valid(sched) || (!who.Admin && !validUserSchedule(sched)) {
				fail(400)
				return
			}
			if req.SetModel && req.Model != "" && !modelID.MatchString(req.Model) {
				fail(400)
				return
			}
			old := a.Schedule
			oldModel := a.Model
			s.version++
			a.Schedule = sched
			if req.SetModel {
				a.Model = req.Model
			}
			a.RetryAt = 0
			if s.save() != nil {
				a.Schedule = old
				a.Model = oldModel
				fail(500)
				return
			}
		case "/models":
			if s.oauthActiveLocked(a.Binding) {
				fail(409)
				return
			}
			binding := a.Binding
			var models []ModelOption
			if s.Demo {
				models = demoModels(a.Provider)
			} else {
				p := s.config.Profiles[i]
				s.Unlock()
				list, merr := listModels(p)
				s.Lock()
				if merr != nil || len(list) == 0 {
					http.Error(w, "获取模型列表失败，请确认账号已完成登录", 502)
					return
				}
				models = list
			}
			acc := s.accountByBindingLocked(binding)
			if acc == nil {
				fail(409)
				return
			}
			acc.Models = models
			found := false
			for _, m := range models {
				if m.ID == acc.Model {
					found = true
					break
				}
			}
			if acc.Model == "" || !found {
				acc.Model = pickLowestModel(acc.Provider, models)
			}
			s.version++
			if s.save() != nil {
				fail(500)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"Models": acc.Models, "Model": acc.Model})
			return
		default:
			fail(404)
			return
		}
		w.WriteHeader(204)
	})
}
func (s *Server) setup(c Config, demo bool) {
	s.version = time.Now().UnixNano()
	s.config = c
	s.Accounts = []Account{}
	s.gate = make(chan struct{}, 2)
	zone, e := time.LoadLocation(c.Zone)
	if e != nil || c.Zone == "" || c.Interval < 5 {
		log.Fatal("时区错误或采集间隔小于五分钟")
	}
	s.zone = zone
	s.Zone = c.Zone
	s.Interval = c.Interval
	s.Demo = demo
	var old State
	if !demo {
		b, e := os.ReadFile(s.file)
		if e == nil {
			if json.Unmarshal(b, &old) != nil || old.Demo {
				log.Fatal("状态文件异常")
			}
			for i := range old.Events {
				if old.Events[i].Owner == "" {
					old.Events[i].Owner = "admin"
				}
			}
			s.Events = old.Events
			for i := range old.Users {
				if old.Users[i].MaxAccounts <= 0 || old.Users[i].MaxAccounts > maxUserQuota {
					old.Users[i].MaxAccounts = defaultUserQuota
				}
			}
			s.Users = old.Users
			s.Invites = old.Invites
		} else if !os.IsNotExist(e) {
			log.Fatal(e)
		}
	}
	homes := map[string]bool{}
	bindings := map[string]bool{}
	for i, p := range c.Profiles {
		if p.Name == "" || (p.Provider != "codex" && p.Provider != "gemini") {
			log.Fatal("请检查账号名称和平台")
		}
		a := Account{Owner: "admin", Name: p.Name, Provider: p.Provider}
		if demo {
			a.Binding = fmt.Sprintf("%032x", i+1)
			a.Managed = true
			s.seed(&a, i)
		} else {
			h, e := filepath.EvalSymlinks(p.Home)
			if e != nil || !filepath.IsAbs(h) || homes[h] {
				log.Fatal("账号需要独立且已存在的绝对目录")
			}
			homes[h] = true
			a.Binding = fmt.Sprintf("%x", sha256.Sum256([]byte(h)))
			for _, prev := range old.Accounts {
				if prev.Name == a.Name && prev.Provider == a.Provider && prev.Binding == a.Binding && valid(prev.Schedule) {
					a = prev
					a.Owner = "admin"
					a.Busy = false
				}
			}
		}
		s.Accounts = append(s.Accounts, a)
	}
	for _, a := range old.Accounts {
		if !a.Managed {
			continue
		}
		if !managedID.MatchString(a.Binding) || a.Name == "" || bindings[a.Binding] || !valid(a.Schedule) {
			log.Fatal("托管账号配置冲突")
		}
		if a.Owner == "" {
			a.Owner = "admin"
		}
		bindings[a.Binding] = true
		a.Busy = false
		s.Accounts = append(s.Accounts, a)
		s.config.Profiles = append(s.config.Profiles, Profile{a.Name, a.Provider, s.home(a.Binding)})
	}
}
func (s *Server) seed(a *Account, i int) {
	now := time.Now().Unix()
	a.Plan = []string{"Plus", "Google AI Pro", "Pro", "Google AI Ultra"}[i]
	a.Group = []string{"工作", "工作", "个人", "个人"}[i]
	a.Checked = now - int64(30+i*65)
	if i == 0 {
		a.Schedule = defaultWarmupCron
	}
	a.Models = demoModels(a.Provider)
	a.Model = pickLowestModel(a.Provider, a.Models)
	for j := 24; j >= 0; j-- {
		at := a.Checked - int64(j*3600)
		v := min(100, []int{86, 72, 38, 94}[i]+(j*3+i)%13-i)
		label := ""
		if a.Provider == "gemini" {
			label = "Gemini · "
		}
		a.record(at, []Limit{{label + "5 小时", v, now + int64([]int{2460, 4980, 8100, 12660}[i])}, {label + "每周", min(100, []int{64, 88, 57, 82}[i]+j/3), now + 145000 + int64(i*72000)}})
	}
	s.Events = append(s.Events, Event{a.Checked, "admin", a.Name, "额度采集成功"})
}
func main() {
	demo := flag.Bool("demo", false, "使用虚构数据")
	port := flag.Int("port", 8787, "回环端口")
	file := flag.String("config", "config.json", "配置文件")
	flag.Parse()
	c := Config{Interval: 30, Zone: "Asia/Shanghai"}
	if *demo {
		c.Profiles = []Profile{{"晨光工作室", "codex", ""}, {"星轨实验室", "gemini", ""}, {"个人开发", "codex", ""}, {"设计空间", "gemini", ""}}
	} else {
		b, e := os.ReadFile(*file)
		if e != nil || json.Unmarshal(b, &c) != nil || c.Profiles == nil {
			log.Fatal("请检查配置文件，或使用 -demo 预览")
		}
	}
	if !*demo && len(os.Getenv("QL_PASSWORD")) < 12 {
		log.Fatal("真实模式需要至少 12 字节的 QL_PASSWORD")
	}
	addr := fmt.Sprintf("127.0.0.1:%d", *port)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatal(err)
	}
	s := &Server{file: *file + ".state"}
	s.setup(c, *demo)
	go func() {
		for {
			s.tick(time.Now())
			time.Sleep(time.Second)
		}
	}()
	log.Print("http://" + addr)
	srv := http.Server{Addr: addr, Handler: s.handler(os.Getenv("QL_PASSWORD"), addr), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second}
	log.Fatal(srv.Serve(listener))
}
