package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

type oauthView struct {
	Active     bool   `json:"Active"`
	ID         string `json:"ID,omitempty"`
	Binding    string `json:"Binding,omitempty"`
	Provider   string `json:"Provider,omitempty"`
	Mode       string `json:"Mode,omitempty"`
	Status     string `json:"Status,omitempty"`
	AuthURL    string `json:"AuthURL,omitempty"`
	UserCode   string `json:"UserCode,omitempty"`
	Message    string `json:"Message,omitempty"`
	NeedsInput bool   `json:"NeedsInput"`
	ExpiresAt  int64  `json:"ExpiresAt,omitempty"`
}

type oauthSession struct {
	id          string
	owner       string
	binding     string
	provider    string
	mode        string
	status      string
	authURL     string
	userCode    string
	message     string
	needsInput  bool
	expiresAt   int64
	callbackURL *url.URL
	cancel      context.CancelFunc
	stdin       io.WriteCloser
	done        chan struct{}
	demo        bool
	demoCancel  context.CancelFunc
}

func (o *oauthSession) isActive() bool {
	if o == nil {
		return false
	}
	return o.status == "starting" || o.status == "ready" || o.status == "submitting"
}

func (o *oauthSession) view() oauthView {
	if o == nil {
		return oauthView{}
	}
	return oauthView{
		Active:     o.isActive(),
		ID:         o.id,
		Binding:    o.binding,
		Provider:   o.provider,
		Mode:       o.mode,
		Status:     o.status,
		AuthURL:    o.authURL,
		UserCode:   o.userCode,
		Message:    o.message,
		NeedsInput: o.needsInput,
		ExpiresAt:  o.expiresAt,
	}
}

var (
	ansiRe       = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)
	urlRe        = regexp.MustCompile(`https://[^\s"'<>]+`)
	deviceCodeRe = regexp.MustCompile(`\b[A-Z0-9]{4,5}-[A-Z0-9]{4,5}\b`)
)

func stripANSI(s string) string {
	return ansiRe.ReplaceAllString(s, "")
}

func cleanURL(raw string) string {
	return strings.TrimRight(raw, ".,;:!?)]}\"'")
}

func parseLoopbackCallback(raw string) (*url.URL, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" {
		return nil, false
	}
	h := u.Hostname()
	if h != "127.0.0.1" && h != "localhost" {
		return nil, false
	}
	port := u.Port()
	if port == "" {
		return nil, false
	}
	if u.Path == "" {
		u.Path = "/"
	}
	return u, true
}

func extractOAuth(provider, mode, text string) (authURL, userCode string, callbackURL *url.URL, ok bool) {
	clean := stripANSI(text)
	urls := urlRe.FindAllString(clean, -1)
	switch {
	case provider == "gemini":
		var fallback string
		for _, raw := range urls {
			u := cleanURL(raw)
			if strings.Contains(u, "accounts.google.com") {
				return u, "", nil, true
			}
			if fallback == "" {
				fallback = u
			}
		}
		if fallback != "" {
			return fallback, "", nil, true
		}
		return "", "", nil, false

	case provider == "codex" && mode == "device":
		for _, raw := range urls {
			u := cleanURL(raw)
			if strings.Contains(u, "/device") {
				authURL = u
				break
			}
			if authURL == "" {
				authURL = u
			}
		}
		if m := deviceCodeRe.FindString(clean); m != "" {
			userCode = m
		}
		if authURL != "" && userCode != "" {
			return authURL, userCode, nil, true
		}
		return authURL, userCode, nil, false

	case provider == "codex" && mode == "oauth":
		for _, raw := range urls {
			u := cleanURL(raw)
			parsed, err := url.Parse(u)
			if err != nil {
				continue
			}
			redir := parsed.Query().Get("redirect_uri")
			if redir == "" {
				continue
			}
			cb, valid := parseLoopbackCallback(redir)
			if valid {
				return u, "", cb, true
			}
		}
		return "", "", nil, false
	}
	return "", "", nil, false
}

func validateCodexCallback(raw string, expected *url.URL) (string, bool) {
	if expected == nil {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" {
		return "", false
	}
	h := u.Hostname()
	if h != "127.0.0.1" && h != "localhost" {
		return "", false
	}
	if u.Port() != expected.Port() || u.Path != expected.Path {
		return "", false
	}
	if u.RawQuery == "" {
		return "", false
	}
	q := u.Query()
	if q.Get("code") == "" && q.Get("error") == "" {
		return "", false
	}
	return "http://127.0.0.1:" + expected.Port() + expected.Path + "?" + u.RawQuery, true
}

func (s *Server) oauthActive(binding string) bool {
	s.Lock()
	defer s.Unlock()
	if !s.oauth.isActive() {
		return false
	}
	return binding == "" || s.oauth.binding == binding
}

func (s *Server) oauthActiveLocked(binding string) bool {
	if !s.oauth.isActive() {
		return false
	}
	return binding == "" || s.oauth.binding == binding
}

func (s *Server) oauthStatus(who actor, binding string) oauthView {
	s.Lock()
	defer s.Unlock()
	if s.oauth == nil || s.oauth.owner != who.Username {
		return oauthView{}
	}
	if binding != "" && s.oauth.binding != binding {
		return oauthView{}
	}
	return s.oauth.view()
}

func (s *Server) cancelOAuthLocked(id string) chan struct{} {
	o := s.oauth
	if o == nil || !o.isActive() {
		return nil
	}
	if id != "" && o.id != id {
		return nil
	}
	o.status = "canceled"
	o.message = "登录已取消"
	o.authURL = ""
	o.userCode = ""
	o.callbackURL = nil
	o.needsInput = false
	if o.demoCancel != nil {
		o.demoCancel()
	}
	if o.cancel != nil {
		o.cancel()
	}
	if o.stdin != nil {
		_ = o.stdin.Close()
		o.stdin = nil
	}
	return o.done
}

func waitDone(done chan struct{}, d time.Duration) {
	if done == nil {
		return
	}
	select {
	case <-done:
	case <-time.After(d):
	}
}

func (s *Server) cancelOAuth(who actor, id string) {
	s.Lock()
	var done chan struct{}
	if s.oauth != nil && s.oauth.owner == who.Username {
		done = s.cancelOAuthLocked(id)
	}
	s.Unlock()
	waitDone(done, 3*time.Second)
}

func (s *Server) accountByBindingLocked(binding string) *Account {
	for i := range s.Accounts {
		if s.Accounts[i].Binding == binding {
			return &s.Accounts[i]
		}
	}
	return nil
}

func (s *Server) startOAuth(index int, binding, mode string) (oauthView, int, string) {
	return s.startOAuthAs(actor{Username: "admin", Admin: true}, index, binding, mode)
}

func (s *Server) startOAuthAs(who actor, index int, binding, mode string) (oauthView, int, string) {
	if mode == "" {
		mode = "oauth"
	}
	s.Lock()
	resolvedIdx := s.findAccountIndexLocked(binding, index)
	if resolvedIdx < 0 {
		s.Unlock()
		return oauthView{}, 400, "账号不存在"
	}
	a := s.Accounts[resolvedIdx]
	if a.Binding != binding {
		s.Unlock()
		return oauthView{}, 409, "账号已变化，请刷新后重试"
	}
	owner := a.Owner
	if owner == "" {
		owner = "admin"
	}
	if owner != who.Username {
		s.Unlock()
		return oauthView{}, 403, "无权操作其他用户的账号"
	}
	if !a.Managed {
		s.Unlock()
		return oauthView{}, 400, "仅托管账号支持网页登录"
	}
	if a.Busy {
		s.Unlock()
		return oauthView{}, 409, "该账号正在执行任务，请稍后重试"
	}
	if a.Provider == "gemini" && mode != "oauth" {
		s.Unlock()
		return oauthView{}, 400, "Antigravity 仅支持 OAuth 链接登录"
	}
	if a.Provider == "codex" && mode != "oauth" && mode != "device" {
		s.Unlock()
		return oauthView{}, 400, "不支持的登录方式"
	}
	if s.oauth != nil && s.oauth.isActive() && s.oauth.owner != who.Username {
		s.Unlock()
		return oauthView{}, 409, "当前有其他用户正在进行 OAuth 登录，请稍后重试"
	}
	prevDone := s.cancelOAuthLocked("")
	s.Unlock()

	waitDone(prevDone, 3*time.Second)

	var key [16]byte
	if _, err := rand.Read(key[:]); err != nil {
		return oauthView{}, 500, "无法生成会话编号"
	}
	sessID := hex.EncodeToString(key[:])
	expiresAt := time.Now().Add(10 * time.Minute).Unix()

	if s.Demo {
		demoCtx, demoCancel := context.WithCancel(context.Background())
		sess := &oauthSession{
			id:         sessID,
			owner:      who.Username,
			binding:    a.Binding,
			provider:   a.Provider,
			mode:       mode,
			status:     "ready",
			needsInput: mode == "oauth",
			expiresAt:  expiresAt,
			done:       make(chan struct{}),
			demo:       true,
			demoCancel: demoCancel,
		}
		if a.Provider == "gemini" {
			sess.authURL = "https://accounts.google.com/o/oauth2/auth?demo=1&state=" + sessID[:12]
			sess.message = "已生成演示 OAuth 链接，提交任意非空内容即可完成演示登录"
		} else if mode == "device" {
			sess.authURL = "https://auth.openai.com/codex/device?demo=1"
			sess.userCode = "DEMO-12345"
			sess.message = "演示设备码已生成，将在 3 秒后自动完成"
		} else {
			sess.authURL = "https://auth.openai.com/oauth/authorize?demo=1&redirect_uri=http%3A%2F%2F127.0.0.1%3A1455%2Fauth%2Fcallback&state=" + sessID[:12]
			cb, _ := url.Parse("http://127.0.0.1:1455/auth/callback")
			sess.callbackURL = cb
			sess.message = "已生成演示 OAuth 链接，粘贴 http://localhost:1455/auth/callback?code=demo 即可完成"
		}
		s.Lock()
		s.oauth = sess
		v := sess.view()
		s.Unlock()

		if mode == "device" {
			go func() {
				defer close(sess.done)
				select {
				case <-demoCtx.Done():
					return
				case <-time.After(3 * time.Second):
				}
				s.Lock()
				if s.oauth == sess && sess.isActive() {
					sess.status = "succeeded"
					sess.message = "演示模式已完成设备码登录"
					sess.authURL = ""
					sess.userCode = ""
					if acc := s.accountByBindingLocked(sess.binding); acc != nil {
						acc.Problem = ""
						s.event(acc, "演示模式完成官方登录")
					}
					s.version++
				}
				s.Unlock()
			}()
		} else {
			close(sess.done)
		}
		return v, 200, ""
	}

	s.Lock()
	curIdx := s.findAccountIndexLocked(binding, index)
	if curIdx < 0 || curIdx >= len(s.config.Profiles) || s.Accounts[curIdx].Binding != binding {
		s.Unlock()
		return oauthView{}, 409, "账号已变化，请刷新后重试"
	}
	p := s.config.Profiles[curIdx]
	s.Unlock()

	if err := os.MkdirAll(filepath.Join(p.Home, ".codex"), 0700); err != nil {
		return oauthView{}, 500, "无法准备账号目录"
	}
	if err := os.MkdirAll(filepath.Join(p.Home, ".config"), 0700); err != nil {
		return oauthView{}, 500, "无法准备配置目录"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	var args []string
	switch {
	case a.Provider == "gemini":
		args = []string{"login", "--no-browser"}
	case mode == "device":
		args = []string{"login", "--device-auth"}
	default:
		args = []string{"login"}
	}
	cmd := command(ctx, p, args...)
	if a.Provider == "codex" && mode == "oauth" {
		cmd.Env = append(cmd.Env, "BROWSER=false")
	}

	var stdin io.WriteCloser
	var err error
	if a.Provider == "gemini" {
		stdin, err = cmd.StdinPipe()
		if err != nil {
			cancel()
			return oauthView{}, 500, "无法创建登录输入通道"
		}
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		if stdin != nil {
			_ = stdin.Close()
		}
		cancel()
		return oauthView{}, 500, "无法读取登录输出"
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		if stdin != nil {
			_ = stdin.Close()
		}
		cancel()
		return oauthView{}, 500, "无法读取登录错误输出"
	}

	sess := &oauthSession{
		id:         sessID,
		owner:      who.Username,
		binding:    a.Binding,
		provider:   a.Provider,
		mode:       mode,
		status:     "starting",
		needsInput: mode == "oauth",
		expiresAt:  expiresAt,
		cancel:     cancel,
		stdin:      stdin,
		done:       make(chan struct{}),
	}
	if err := cmd.Start(); err != nil {
		if stdin != nil {
			_ = stdin.Close()
		}
		cancel()
		return oauthView{}, 500, "启动官方登录工具失败，请确认已安装对应 CLI"
	}

	s.Lock()
	s.oauth = sess
	s.Unlock()

	readyCh := make(chan struct{})
	var readyOnce sync.Once
	markReady := func() { readyOnce.Do(func() { close(readyCh) }) }

	var bufMu sync.Mutex
	var accBuf strings.Builder
	const maxBuf = 32 * 1024

	readPipe := func(r io.Reader) {
		tmp := make([]byte, 4096)
		for {
			n, rerr := r.Read(tmp)
			if n > 0 {
				bufMu.Lock()
				if accBuf.Len() < maxBuf {
					take := min(n, maxBuf-accBuf.Len())
					accBuf.Write(tmp[:take])
				}
				snapshot := accBuf.String()
				bufMu.Unlock()

				authURL, userCode, cb, ok := extractOAuth(sess.provider, sess.mode, snapshot)
				s.Lock()
				if s.oauth == sess && sess.status == "starting" {
					if authURL != "" {
						sess.authURL = authURL
					}
					if userCode != "" {
						sess.userCode = userCode
					}
					if cb != nil {
						sess.callbackURL = cb
					}
					if ok {
						sess.status = "ready"
						switch {
						case sess.provider == "gemini":
							sess.message = "已生成 OAuth 链接，请在干净浏览器中登录后粘贴授权码或完整回调 URL"
						case sess.mode == "device":
							sess.message = "已生成设备码，请在干净浏览器中打开链接并输入一次性代码"
						default:
							sess.message = "已生成 OAuth 链接，请在干净浏览器中登录后粘贴完整回调 URL"
						}
						markReady()
					}
				}
				s.Unlock()
			}
			if rerr != nil {
				return
			}
		}
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); readPipe(stdout) }()
	go func() { defer wg.Done(); readPipe(stderr) }()

	go func() {
		defer close(sess.done)
		defer cancel()
		wg.Wait()
		waitErr := cmd.Wait()
		s.Lock()
		defer s.Unlock()
		if sess.stdin != nil {
			_ = sess.stdin.Close()
			sess.stdin = nil
		}
		if waitErr == nil && sess.status != "canceled" {
			// 登录成功后自动拉取可用模型并默认选择最低消耗模型（失败不阻塞登录成功状态）。
			s.Unlock()
			fetchedModels, fetchErr := listModels(p)
			s.Lock()
			if sess.stdin != nil {
				_ = sess.stdin.Close()
				sess.stdin = nil
			}
			sess.status = "succeeded"
			sess.message = "官方登录成功"
			sess.authURL = ""
			sess.userCode = ""
			sess.callbackURL = nil
			sess.needsInput = false
			if acc := s.accountByBindingLocked(sess.binding); acc != nil {
				acc.Problem = ""
				note := "网页完成官方登录"
				if fetchErr == nil && len(fetchedModels) > 0 {
					acc.Models = fetchedModels
					if acc.Model == "" {
						acc.Model = pickLowestModel(acc.Provider, fetchedModels)
					}
					if acc.Model != "" {
						note += "；已自动选取预热模型 " + acc.Model
					}
				}
				s.event(acc, note)
				s.version++
				_ = s.save()
			}
		} else if sess.status != "canceled" {
			sess.status = "failed"
			sess.authURL = ""
			sess.userCode = ""
			sess.callbackURL = nil
			sess.needsInput = false
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				sess.message = "登录已超时，请重新生成链接"
			} else {
				sess.message = "官方登录未完成或失败，请重试"
			}
		}
		markReady()
	}()

	select {
	case <-readyCh:
	case <-time.After(12 * time.Second):
	}

	s.Lock()
	defer s.Unlock()
	if sess.status == "starting" {
		sess.message = "正在等待官方登录工具返回链接，请稍候"
	}
	v := sess.view()
	return v, 200, ""
}

func (s *Server) submitOAuth(id, binding, input string) (oauthView, int, string) {
	return s.submitOAuthAs(actor{Username: "admin", Admin: true}, id, binding, input)
}

func (s *Server) submitOAuthAs(who actor, id, binding, input string) (oauthView, int, string) {
	input = strings.TrimSpace(input)
	if input == "" {
		return oauthView{}, 400, "请输入授权码或完整回调 URL"
	}
	if len(input) > 4096 || strings.ContainsAny(input, "\r\n\x00") {
		return oauthView{}, 400, "输入内容无效或过长"
	}

	s.Lock()
	sess := s.oauth
	if sess == nil || sess.id != id || sess.binding != binding || sess.status != "ready" || !sess.needsInput {
		s.Unlock()
		return oauthView{}, 409, "当前登录会话已失效，请重新生成链接"
	}
	if sess.owner != who.Username {
		s.Unlock()
		return oauthView{}, 403, "无权操作其他用户的登录会话"
	}

	if sess.demo {
		if sess.provider == "codex" && sess.mode == "oauth" {
			if _, ok := validateCodexCallback(input, sess.callbackURL); !ok {
				port := "1455"
				path := "/auth/callback"
				if sess.callbackURL != nil {
					port = sess.callbackURL.Port()
					path = sess.callbackURL.Path
				}
				s.Unlock()
				return oauthView{}, 400, "请粘贴完整的 http://localhost:" + port + path + "?... 回调地址"
			}
		}
		sess.status = "succeeded"
		sess.message = "演示模式已完成官方登录"
		sess.authURL = ""
		sess.userCode = ""
		sess.needsInput = false
		if acc := s.accountByBindingLocked(sess.binding); acc != nil {
			acc.Problem = ""
			s.event(acc, "演示模式完成官方登录")
		}
		s.version++
		v := sess.view()
		s.Unlock()
		return v, 200, ""
	}

	if sess.provider == "gemini" {
		if sess.stdin == nil {
			s.Unlock()
			return oauthView{}, 409, "登录输入通道已关闭，请重新生成链接"
		}
		stdin := sess.stdin
		sess.stdin = nil
		done := sess.done
		sess.status = "submitting"
		sess.message = "已提交授权码，正在完成官方登录"
		s.Unlock()

		_, werr := io.WriteString(stdin, input+"\n")
		_ = stdin.Close()
		if werr != nil {
			s.Lock()
			if s.oauth == sess && sess.status == "submitting" {
				sess.status = "failed"
				sess.message = "无法提交授权码，请重新生成链接"
			}
			v := sess.view()
			s.Unlock()
			return v, 200, ""
		}

		waitDone(done, 8*time.Second)
		s.Lock()
		v := sess.view()
		s.Unlock()
		return v, 200, ""
	}

	// Codex standard OAuth loopback callback replay (strict SSRF guard)
	target, ok := validateCodexCallback(input, sess.callbackURL)
	if !ok {
		port := "1455"
		path := "/auth/callback"
		if sess.callbackURL != nil {
			port = sess.callbackURL.Port()
			path = sess.callbackURL.Path
		}
		s.Unlock()
		return oauthView{}, 400, "请粘贴完整的 http://localhost:" + port + path + "?... 回调地址"
	}
	port := sess.callbackURL.Port()
	done := sess.done
	sess.status = "submitting"
	sess.message = "已提交回调地址，正在换取凭据"
	s.Unlock()

	client := http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return http.ErrUseLastResponse
			}
			h := req.URL.Hostname()
			if req.URL.Scheme != "http" || (h != "127.0.0.1" && h != "localhost") || req.URL.Port() != port {
				return http.ErrUseLastResponse
			}
			req.URL.Host = "127.0.0.1:" + port
			return nil
		},
	}
	resp, err := client.Get(target)
	if err != nil {
		s.Lock()
		if s.oauth == sess && sess.status == "submitting" {
			sess.status = "failed"
			sess.message = "本地回调监听已关闭，请重新生成链接"
		}
		v := sess.view()
		s.Unlock()
		return v, 200, ""
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()

	if resp.StatusCode >= 400 {
		s.Lock()
		if s.oauth == sess && sess.status == "submitting" {
			sess.status = "ready"
			sess.message = "已生成 OAuth 链接，请在干净浏览器中登录后粘贴完整回调 URL"
		}
		s.Unlock()
		return oauthView{}, 400, "回调校验未通过（可能链接已过期或已使用），请重新生成链接后再试"
	}

	waitDone(done, 8*time.Second)
	s.Lock()
	v := sess.view()
	s.Unlock()
	return v, 200, ""
}

func (s *Server) handleOAuth(w http.ResponseWriter, r *http.Request, who actor) bool {
	if r.Method == "GET" && r.URL.Path == "/oauth/status" {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(s.oauthStatus(who, r.URL.Query().Get("binding")))
		return true
	}
	if r.Method != "POST" {
		return false
	}
	switch r.URL.Path {
	case "/oauth/start":
		if r.Header.Get("X-QuotaLume") != "1" {
			http.Error(w, http.StatusText(403), 403)
			return true
		}
		var req struct {
			Index   *int
			Binding string
			Mode    string
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req) != nil || req.Index == nil {
			http.Error(w, "请求参数无效", 400)
			return true
		}
		v, code, msg := s.startOAuthAs(who, *req.Index, req.Binding, req.Mode)
		if code != 200 {
			http.Error(w, msg, code)
			return true
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
		return true

	case "/oauth/submit":
		if r.Header.Get("X-QuotaLume") != "1" {
			http.Error(w, http.StatusText(403), 403)
			return true
		}
		var req struct {
			ID      string
			Binding string
			Input   string
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req) != nil || req.ID == "" {
			http.Error(w, "请求参数无效或内容过长", 400)
			return true
		}
		v, code, msg := s.submitOAuthAs(who, req.ID, req.Binding, req.Input)
		if code != 200 {
			http.Error(w, msg, code)
			return true
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
		return true

	case "/oauth/cancel":
		if r.Header.Get("X-QuotaLume") != "1" {
			http.Error(w, http.StatusText(403), 403)
			return true
		}
		var req struct {
			ID string
		}
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req)
		s.cancelOAuth(who, req.ID)
		w.WriteHeader(204)
		return true
	}
	return false
}
