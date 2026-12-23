package main

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	defaultUserQuota = 3
	maxUserQuota     = 50
	pbkdf2Iterations = 210000
	userMaxCronRuns  = 6
)

type actor struct {
	Username string
	Admin    bool
}

type User struct {
	Username       string
	PasswordHash   string
	MaxAccounts    int
	Disabled       bool
	MustChangePass bool
	CreatedAt      int64
	LastActiveAt   int64
}

type Invite struct {
	Code        string
	MaxAccounts int
	Note        string
	CreatedAt   int64
	UsedBy      string
	UsedAt      int64
	Revoked     bool
}

type stateView struct {
	Accounts       []Account
	Events         []Event
	Demo           bool
	Zone           string
	Interval       int
	User           string
	Admin          bool
	MaxAccounts    int
	MustChangePass bool
}

type adminUserView struct {
	Username       string
	MaxAccounts    int
	Disabled       bool
	MustChangePass bool
	CreatedAt      int64
	LastActiveAt   int64
	AccountCount   int
	ActiveCount    int
	ProblemCount   int
}

type adminAccountView struct {
	Binding  string
	Owner    string
	Name     string
	Provider string
	Plan     string
	Group    string
	Schedule string
	Model    string
	Disabled bool
	Busy     bool
	Checked  int64
	Problem  string
}

type adminOverview struct {
	Users    []adminUserView
	Invites  []Invite
	Accounts []adminAccountView
}

var usernameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{2,31}$`)

func validUsername(name string) bool {
	if !usernameRe.MatchString(name) {
		return false
	}
	return !strings.EqualFold(name, "admin")
}

func validPassword(pass string) bool {
	return len(pass) >= 8 && len(pass) <= 128
}

func hashPassword(password string) (string, error) {
	var salt [16]byte
	if _, err := rand.Read(salt[:]); err != nil {
		return "", err
	}
	dk, err := pbkdf2.Key(sha256.New, password, salt[:], pbkdf2Iterations, 32)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", pbkdf2Iterations, hex.EncodeToString(salt[:]), hex.EncodeToString(dk)), nil
}

func verifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter < 10000 || iter > 2000000 {
		return false
	}
	salt, err := hex.DecodeString(parts[2])
	if err != nil || len(salt) == 0 {
		return false
	}
	want, err := hex.DecodeString(parts[3])
	if err != nil || len(want) != 32 {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, iter, len(want))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1
}

func generateInviteCode() (string, error) {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	hx := strings.ToUpper(hex.EncodeToString(b[:]))
	return "QL-" + hx[0:4] + "-" + hx[4:8] + "-" + hx[8:12], nil
}

func generateTempPassword() (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789"
	var raw [12]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	out := make([]byte, len(raw))
	for i, v := range raw {
		out[i] = alphabet[int(v)%len(alphabet)]
	}
	return string(out), nil
}

func (s *Server) findUserLocked(username string) *User {
	for i := range s.Users {
		if strings.EqualFold(s.Users[i].Username, username) {
			return &s.Users[i]
		}
	}
	return nil
}

func (s *Server) countUserAccountsLocked(username string) int {
	n := 0
	for _, a := range s.Accounts {
		if a.Owner == username {
			n++
		}
	}
	return n
}

func (s *Server) findAccountIndexLocked(binding string, fallbackIdx int) int {
	if binding != "" {
		for i := range s.Accounts {
			if s.Accounts[i].Binding == binding {
				return i
			}
		}
		return -1
	}
	if fallbackIdx >= 0 && fallbackIdx < len(s.Accounts) {
		return fallbackIdx
	}
	return -1
}

func (s *Server) isUserAllowedLocked(username string) bool {
	if username == "admin" {
		return true
	}
	u := s.findUserLocked(username)
	return u != nil && !u.Disabled
}

func (s *Server) authenticateUser(username, password, adminPassword string) (actor, bool) {
	username = strings.TrimSpace(username)
	if username == "admin" {
		if adminPassword == "" || subtle.ConstantTimeCompare([]byte(password), []byte(adminPassword)) != 1 {
			return actor{}, false
		}
		return actor{Username: "admin", Admin: true}, true
	}
	s.Lock()
	defer s.Unlock()
	u := s.findUserLocked(username)
	if u == nil || u.Disabled || !verifyPassword(password, u.PasswordHash) {
		return actor{}, false
	}
	u.LastActiveAt = time.Now().Unix()
	_ = s.save()
	return actor{Username: u.Username, Admin: false}, true
}

func (s *Server) registerWithInvite(username, password, inviteCode string) (actor, int, string) {
	username = strings.TrimSpace(username)
	code := strings.ToUpper(strings.TrimSpace(inviteCode))
	if !validUsername(username) {
		return actor{}, 400, "用户名需为 3-32 位字母/数字/._-，不能使用保留名 admin"
	}
	if !validPassword(password) {
		return actor{}, 400, "密码长度需为 8-128 字符"
	}
	if code == "" {
		return actor{}, 400, "请输入一次性邀请码"
	}
	hash, err := hashPassword(password)
	if err != nil {
		return actor{}, 500, "注册失败，请稍后重试"
	}

	s.Lock()
	defer s.Unlock()
	if s.findUserLocked(username) != nil {
		return actor{}, 409, "该用户名已被注册"
	}
	var inv *Invite
	for i := range s.Invites {
		if strings.EqualFold(s.Invites[i].Code, code) {
			inv = &s.Invites[i]
			break
		}
	}
	if inv == nil || inv.Revoked || inv.UsedBy != "" {
		return actor{}, 400, "邀请码无效、已使用或已作废"
	}
	quota := inv.MaxAccounts
	if quota <= 0 || quota > maxUserQuota {
		quota = defaultUserQuota
	}
	now := time.Now().Unix()
	oldUsers := slices.Clone(s.Users)
	oldInv := *inv
	inv.UsedBy = username
	inv.UsedAt = now
	s.Users = append(s.Users, User{
		Username:     username,
		PasswordHash: hash,
		MaxAccounts:  quota,
		CreatedAt:    now,
		LastActiveAt: now,
	})
	if s.save() != nil {
		s.Users = oldUsers
		*inv = oldInv
		return actor{}, 500, "保存账号失败，请稍后重试"
	}
	s.version++
	return actor{Username: username, Admin: false}, 204, ""
}

func (s *Server) changeOwnPassword(username, oldPass, newPass string) (int, string) {
	if username == "admin" {
		return 400, "管理员密码通过服务器环境配置管理"
	}
	if !validPassword(newPass) {
		return 400, "新密码长度需为 8-128 字符"
	}
	hash, err := hashPassword(newPass)
	if err != nil {
		return 500, "修改失败，请稍后重试"
	}
	s.Lock()
	defer s.Unlock()
	u := s.findUserLocked(username)
	if u == nil || u.Disabled {
		return 401, "账号已失效"
	}
	if !verifyPassword(oldPass, u.PasswordHash) {
		return 400, "当前密码不正确"
	}
	oldHash, oldMust := u.PasswordHash, u.MustChangePass
	u.PasswordHash = hash
	u.MustChangePass = false
	u.LastActiveAt = time.Now().Unix()
	if s.save() != nil {
		u.PasswordHash = oldHash
		u.MustChangePass = oldMust
		return 500, "保存失败，请稍后重试"
	}
	s.version++
	return 204, ""
}

func (s *Server) buildStateView(who actor) stateView {
	s.Lock()
	defer s.Unlock()
	accs := make([]Account, 0)
	for _, a := range s.Accounts {
		owner := a.Owner
		if owner == "" {
			owner = "admin"
		}
		if owner == who.Username {
			accs = append(accs, a)
		}
	}
	evs := make([]Event, 0)
	for _, e := range s.Events {
		owner := e.Owner
		if owner == "" {
			owner = "admin"
		}
		if owner == who.Username {
			evs = append(evs, e)
			if len(evs) >= 200 {
				break
			}
		}
	}
	maxAcc := 0
	mustChange := false
	if !who.Admin {
		if u := s.findUserLocked(who.Username); u != nil {
			maxAcc = u.MaxAccounts
			mustChange = u.MustChangePass
		}
	}
	return stateView{
		Accounts:       accs,
		Events:         evs,
		Demo:           s.Demo,
		Zone:           s.Zone,
		Interval:       s.Interval,
		User:           who.Username,
		Admin:          who.Admin,
		MaxAccounts:    maxAcc,
		MustChangePass: mustChange,
	}
}

func (s *Server) buildAdminOverview() adminOverview {
	s.Lock()
	defer s.Unlock()
	users := make([]adminUserView, 0, len(s.Users))
	for _, u := range s.Users {
		uv := adminUserView{
			Username:       u.Username,
			MaxAccounts:    u.MaxAccounts,
			Disabled:       u.Disabled,
			MustChangePass: u.MustChangePass,
			CreatedAt:      u.CreatedAt,
			LastActiveAt:   u.LastActiveAt,
		}
		for _, a := range s.Accounts {
			if a.Owner != u.Username {
				continue
			}
			uv.AccountCount++
			if !a.Disabled {
				uv.ActiveCount++
			}
			if a.Problem != "" {
				uv.ProblemCount++
			}
		}
		users = append(users, uv)
	}
	invs := make([]Invite, len(s.Invites))
	copy(invs, s.Invites)
	slices.Reverse(invs)

	accs := make([]adminAccountView, 0)
	for _, a := range s.Accounts {
		if a.Owner == "" || a.Owner == "admin" {
			continue
		}
		accs = append(accs, adminAccountView{
			Binding:  a.Binding,
			Owner:    a.Owner,
			Name:     a.Name,
			Provider: a.Provider,
			Plan:     a.Plan,
			Group:    a.Group,
			Schedule: a.Schedule,
			Model:    a.Model,
			Disabled: a.Disabled,
			Busy:     a.Busy,
			Checked:  a.Checked,
			Problem:  a.Problem,
		})
	}
	return adminOverview{Users: users, Invites: invs, Accounts: accs}
}

func (s *Server) adminCreateInvite(maxAccounts int, note string) (Invite, int, string) {
	if maxAccounts == 0 {
		maxAccounts = defaultUserQuota
	}
	if maxAccounts < 1 || maxAccounts > maxUserQuota {
		return Invite{}, 400, fmt.Sprintf("配额需在 1-%d 之间", maxUserQuota)
	}
	note = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(note, "\r", ""), "\n", ""))
	if utf8.RuneCountInString(note) > 48 {
		return Invite{}, 400, "备注最多 48 字"
	}
	code, err := generateInviteCode()
	if err != nil {
		return Invite{}, 500, "生成邀请码失败"
	}
	inv := Invite{
		Code:        code,
		MaxAccounts: maxAccounts,
		Note:        note,
		CreatedAt:   time.Now().Unix(),
	}
	s.Lock()
	defer s.Unlock()
	old := slices.Clone(s.Invites)
	s.Invites = append(s.Invites, inv)
	if s.save() != nil {
		s.Invites = old
		return Invite{}, 500, "保存失败"
	}
	s.version++
	return inv, 200, ""
}

func (s *Server) adminRevokeInvite(code string) int {
	code = strings.TrimSpace(code)
	s.Lock()
	defer s.Unlock()
	for i := range s.Invites {
		if strings.EqualFold(s.Invites[i].Code, code) {
			if s.Invites[i].UsedBy != "" {
				return 409
			}
			old := s.Invites[i].Revoked
			s.Invites[i].Revoked = true
			if s.save() != nil {
				s.Invites[i].Revoked = old
				return 500
			}
			s.version++
			return 204
		}
	}
	return 404
}

func (s *Server) adminUpdateUser(username string, maxAccounts *int, disabled *bool, revokeSessions func(string)) (int, string) {
	var cancelDone chan struct{}
	s.Lock()
	u := s.findUserLocked(username)
	if u == nil {
		s.Unlock()
		return 404, "用户不存在"
	}
	oldUser := *u
	oldAccounts := slices.Clone(s.Accounts)
	oldEvents := slices.Clone(s.Events)
	if maxAccounts != nil {
		if *maxAccounts < 1 || *maxAccounts > maxUserQuota {
			s.Unlock()
			return 400, fmt.Sprintf("配额需在 1-%d 之间", maxUserQuota)
		}
		u.MaxAccounts = *maxAccounts
	}
	freezing := false
	if disabled != nil {
		freezing = !u.Disabled && *disabled
		u.Disabled = *disabled
	}
	if freezing {
		if s.oauth != nil && s.oauth.owner == u.Username && s.oauth.isActive() {
			cancelDone = s.cancelOAuthLocked(s.oauth.id)
		}
		for i := range s.Accounts {
			if s.Accounts[i].Owner == u.Username && !s.Accounts[i].Disabled {
				s.Accounts[i].Disabled = true
				s.event(&s.Accounts[i], "管理员已冻结账号并暂停采集")
			}
		}
	}
	if s.save() != nil {
		*u = oldUser
		s.Accounts = oldAccounts
		s.Events = oldEvents
		s.Unlock()
		return 500, "保存失败"
	}
	s.version++
	uname := u.Username
	s.Unlock()
	if freezing && revokeSessions != nil {
		revokeSessions(uname)
	}
	waitDone(cancelDone, 3*time.Second)
	return 204, ""
}

func (s *Server) adminResetPassword(username string, revokeSessions func(string)) (string, int, string) {
	tempPass, err := generateTempPassword()
	if err != nil {
		return "", 500, "生成临时密码失败"
	}
	hash, err := hashPassword(tempPass)
	if err != nil {
		return "", 500, "加密密码失败"
	}
	s.Lock()
	u := s.findUserLocked(username)
	if u == nil {
		s.Unlock()
		return "", 404, "用户不存在"
	}
	oldHash, oldMust := u.PasswordHash, u.MustChangePass
	u.PasswordHash = hash
	u.MustChangePass = true
	if s.save() != nil {
		u.PasswordHash = oldHash
		u.MustChangePass = oldMust
		s.Unlock()
		return "", 500, "保存失败"
	}
	s.version++
	uname := u.Username
	s.Unlock()
	if revokeSessions != nil {
		revokeSessions(uname)
	}
	return tempPass, 200, ""
}

func (s *Server) adminDeleteUser(username string, revokeSessions func(string)) (int, string) {
	s.Lock()
	uIdx := -1
	for i := range s.Users {
		if strings.EqualFold(s.Users[i].Username, username) {
			uIdx = i
			break
		}
	}
	if uIdx < 0 {
		s.Unlock()
		return 404, "用户不存在"
	}
	uname := s.Users[uIdx].Username
	var cancelDone chan struct{}
	if s.oauth != nil && s.oauth.owner == uname && s.oauth.isActive() {
		cancelDone = s.cancelOAuthLocked(s.oauth.id)
	}
	for _, a := range s.Accounts {
		if a.Owner == uname && a.Busy {
			s.Unlock()
			waitDone(cancelDone, 3*time.Second)
			return 409, "该用户有账号正在执行任务，请先冻结并稍后重试"
		}
	}
	oldState := s.State
	oldProfiles := slices.Clone(s.config.Profiles)
	var removeDirs []string
	newAccs := make([]Account, 0, len(s.Accounts))
	newProfiles := make([]Profile, 0, len(s.config.Profiles))
	for i, a := range s.Accounts {
		if a.Owner == uname {
			if a.Managed && !s.Demo && managedID.MatchString(a.Binding) {
				removeDirs = append(removeDirs, s.home(a.Binding))
			}
			continue
		}
		newAccs = append(newAccs, a)
		if i < len(s.config.Profiles) {
			newProfiles = append(newProfiles, s.config.Profiles[i])
		}
	}
	newEvents := make([]Event, 0, len(s.Events))
	for _, e := range s.Events {
		if e.Owner != uname {
			newEvents = append(newEvents, e)
		}
	}
	s.Accounts = newAccs
	s.config.Profiles = newProfiles
	s.Events = newEvents
	s.Users = slices.Delete(slices.Clone(s.Users), uIdx, uIdx+1)
	if s.save() != nil {
		s.State = oldState
		s.config.Profiles = oldProfiles
		s.Unlock()
		return 500, "删除失败"
	}
	s.version++
	s.Unlock()

	if revokeSessions != nil {
		revokeSessions(uname)
	}
	waitDone(cancelDone, 3*time.Second)
	for _, dir := range removeDirs {
		if root, err := os.OpenRoot(filepath.Dir(dir)); err == nil {
			_ = root.RemoveAll(filepath.Base(dir))
			_ = root.Close()
		}
	}
	return 204, ""
}

func (s *Server) adminAccountAction(binding, action string) (int, string) {
	var cancelDone chan struct{}
	var removeDir string
	s.Lock()
	i := s.findAccountIndexLocked(binding, -1)
	if i < 0 {
		s.Unlock()
		return 404, "账号不存在"
	}
	a := &s.Accounts[i]
	if a.Owner == "" || a.Owner == "admin" {
		s.Unlock()
		return 400, "管理员自己的账号请在总览中管理"
	}
	switch action {
	case "pause":
		if a.Disabled {
			s.Unlock()
			return 204, ""
		}
		a.Disabled = true
		s.event(a, "管理员已暂停此账号")
		if s.save() != nil {
			a.Disabled = false
			s.Unlock()
			return 500, "保存失败"
		}
		s.version++
		s.Unlock()
		return 204, ""
	case "resume":
		if u := s.findUserLocked(a.Owner); u != nil && u.Disabled {
			s.Unlock()
			return 400, "所属用户已冻结，请先解冻该用户"
		}
		a.Disabled = false
		a.Checked = 0
		s.event(a, "管理员已恢复此账号")
		if s.save() != nil {
			a.Disabled = true
			s.Unlock()
			return 500, "保存失败"
		}
		s.version++
		s.Unlock()
		return 204, ""
	case "remove":
		if a.Busy {
			s.Unlock()
			return 409, "该账号正在执行任务，请稍后重试"
		}
		if s.oauth != nil && s.oauth.binding == binding && s.oauth.isActive() {
			cancelDone = s.cancelOAuthLocked(s.oauth.id)
		}
		oldState := s.State
		oldProfiles := slices.Clone(s.config.Profiles)
		removed := *a
		if removed.Managed && !s.Demo && managedID.MatchString(removed.Binding) {
			removeDir = s.home(removed.Binding)
		}
		s.Accounts = slices.Delete(slices.Clone(s.Accounts), i, i+1)
		if i < len(s.config.Profiles) {
			s.config.Profiles = slices.Delete(slices.Clone(s.config.Profiles), i, i+1)
		}
		s.event(&removed, "管理员已移除此账号并清理登录目录")
		if s.save() != nil {
			s.State = oldState
			s.config.Profiles = oldProfiles
			s.Unlock()
			return 500, "移除失败"
		}
		s.version++
		s.Unlock()
		waitDone(cancelDone, 3*time.Second)
		if removeDir != "" {
			if root, err := os.OpenRoot(filepath.Dir(removeDir)); err == nil {
				_ = root.RemoveAll(filepath.Base(removeDir))
				_ = root.Close()
			}
		}
		return 204, ""
	default:
		s.Unlock()
		return 400, "未知操作"
	}
}

func (s *Server) handleAdmin(w http.ResponseWriter, r *http.Request, who actor, auth *logins) bool {
	if !strings.HasPrefix(r.URL.Path, "/admin/") {
		return false
	}
	if !who.Admin {
		http.Error(w, http.StatusText(403), 403)
		return true
	}
	if r.Method == "GET" && r.URL.Path == "/admin/overview" {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(s.buildAdminOverview())
		return true
	}
	if r.Method != "POST" || r.Header.Get("X-QuotaLume") != "1" {
		http.Error(w, http.StatusText(403), 403)
		return true
	}
	revokeFn := func(u string) {
		if auth != nil {
			auth.revokeUser(u)
		}
	}
	switch r.URL.Path {
	case "/admin/invite":
		var req struct {
			MaxAccounts int
			Note        string
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req) != nil {
			http.Error(w, "请求参数无效", 400)
			return true
		}
		inv, code, msg := s.adminCreateInvite(req.MaxAccounts, req.Note)
		if code != 200 {
			http.Error(w, msg, code)
			return true
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(inv)
		return true

	case "/admin/invite/revoke":
		var req struct{ Code string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req) != nil || req.Code == "" {
			http.Error(w, "请求参数无效", 400)
			return true
		}
		w.WriteHeader(s.adminRevokeInvite(req.Code))
		return true

	case "/admin/user/update":
		var req struct {
			Username    string
			MaxAccounts *int
			Disabled    *bool
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req) != nil || req.Username == "" {
			http.Error(w, "请求参数无效", 400)
			return true
		}
		code, msg := s.adminUpdateUser(req.Username, req.MaxAccounts, req.Disabled, revokeFn)
		if code != 204 {
			http.Error(w, msg, code)
			return true
		}
		w.WriteHeader(204)
		return true

	case "/admin/user/reset-password":
		var req struct{ Username string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req) != nil || req.Username == "" {
			http.Error(w, "请求参数无效", 400)
			return true
		}
		tempPass, code, msg := s.adminResetPassword(req.Username, revokeFn)
		if code != 200 {
			http.Error(w, msg, code)
			return true
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"Password": tempPass})
		return true

	case "/admin/user/delete":
		var req struct{ Username string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req) != nil || req.Username == "" {
			http.Error(w, "请求参数无效", 400)
			return true
		}
		code, msg := s.adminDeleteUser(req.Username, revokeFn)
		if code != 204 {
			http.Error(w, msg, code)
			return true
		}
		w.WriteHeader(204)
		return true

	case "/admin/account/action":
		var req struct {
			Binding string
			Action  string
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req) != nil || req.Binding == "" {
			http.Error(w, "请求参数无效", 400)
			return true
		}
		code, msg := s.adminAccountAction(req.Binding, req.Action)
		if code != 204 {
			http.Error(w, msg, code)
			return true
		}
		w.WriteHeader(204)
		return true
	}
	http.Error(w, http.StatusText(404), 404)
	return true
}
