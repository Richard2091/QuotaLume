package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

type request struct {
	Index                                           *int
	Group, Binding, Name, Provider, Schedule, Model string
	Disabled, Purge, SetModel                       bool
}

var managedID = regexp.MustCompile("^[0-9a-f]{32}$")
var modelID = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_./:-]{0,95}$")

func (s *Server) home(id string) string {
	if !managedID.MatchString(id) {
		panic("账号编号无效")
	}
	path, _ := filepath.Abs(filepath.Join(filepath.Dir(s.file), "profiles", id))
	return path
}

func (s *Server) manage(path string, r request) int {
	code, _ := s.manageAs(path, r, actor{Username: "admin", Admin: true})
	return code
}

func (s *Server) manageAs(path string, r request, who actor) (int, string) {
	if who.Username == "" {
		who = actor{Username: "admin", Admin: true}
	}
	i := -1
	if path != "/add" {
		fallback := -1
		if r.Index != nil {
			fallback = *r.Index
		}
		i = s.findAccountIndexLocked(r.Binding, fallback)
		if i < 0 || r.Binding != s.Accounts[i].Binding {
			return 409, "有任务正在执行或账号已变化，请稍后重试"
		}
		owner := s.Accounts[i].Owner
		if owner == "" {
			owner = "admin"
		}
		if owner != who.Username {
			return 403, "无权操作其他用户的账号"
		}
		if s.Accounts[i].Busy {
			return 409, "该账号正在执行任务，请稍后重试"
		}
	}
	r.Name = strings.TrimSpace(r.Name)
	if path != "/remove" {
		if len(r.Group) > 96 || r.Name == "" || len(r.Name) > 100 || strings.ContainsAny(r.Name, "\r\n") || (r.Model != "" && !modelID.MatchString(r.Model)) {
			return 400, "请核对账号名称和模型标识"
		}
	}
	old := s.State
	profiles := s.config.Profiles
	s.Accounts = slices.Clone(s.Accounts)
	s.config.Profiles = slices.Clone(profiles)
	created, remove := "", ""
	switch path {
	case "/add":
		if r.Provider != "codex" && r.Provider != "gemini" {
			return 400, "不支持的平台"
		}
		if !who.Admin {
			u := s.findUserLocked(who.Username)
			if u == nil || u.Disabled {
				return 403, "当前用户不可添加账号"
			}
			if s.countUserAccountsLocked(who.Username) >= u.MaxAccounts {
				return 403, fmt.Sprintf("已达到账号数量上限（最多 %d 个），请联系管理员调整配额", u.MaxAccounts)
			}
		}
		var key [16]byte
		if _, e := rand.Read(key[:]); e != nil {
			return 500, "生成账号编号失败"
		}
		id := hex.EncodeToString(key[:])
		home := s.home(id)
		if !s.Demo {
			if os.MkdirAll(filepath.Dir(home), 0700) != nil || os.Mkdir(home, 0700) != nil {
				return 500, "创建账号目录失败"
			}
			if os.MkdirAll(filepath.Join(home, ".codex"), 0700) != nil || os.MkdirAll(filepath.Join(home, ".config"), 0700) != nil {
				os.RemoveAll(home)
				return 500, "创建账号配置目录失败"
			}
			created = home
		}
		a := Account{Name: r.Name, Provider: r.Provider, Owner: who.Username, Binding: id, Managed: true, Disabled: true, Group: r.Group, Model: r.Model, Schedule: defaultWarmupCron}
		if s.Demo {
			a.Models = demoModels(r.Provider)
			if a.Model == "" {
				a.Model = pickLowestModel(r.Provider, a.Models)
			}
		}
		s.Accounts = append(s.Accounts, a)
		s.config.Profiles = append(s.config.Profiles, Profile{r.Name, r.Provider, home})
		s.event(&a, "已新增，待完成官方登录并启用")
	case "/account":
		a := &s.Accounts[i]
		if !a.Managed && a.Name != r.Name {
			return 400, "静态配置账号不支持改名"
		}
		if a.Disabled && !r.Disabled {
			a.Checked = 0
			a.LastRun = time.Now().In(s.zone).Format("2006-01-02 15:04")
		}
		a.Name = r.Name
		a.Disabled = r.Disabled
		a.Group = r.Group
		if r.SetModel || r.Model != "" {
			a.Model = r.Model
		}
		s.config.Profiles[i].Name = a.Name
		s.event(a, "账号设置已更新")
	case "/remove":
		a := s.Accounts[i]
		if s.oauthActiveLocked(r.Binding) {
			return 409, "该账号正在进行 OAuth 登录，请先取消后再移除"
		}
		if !a.Managed || r.Name != a.Name {
			return 400, "账号名称不匹配或不支持移除"
		}
		if r.Purge && !s.Demo {
			remove = s.home(a.Binding)
		}
		s.Accounts = slices.Delete(s.Accounts, i, i+1)
		s.config.Profiles = slices.Delete(s.config.Profiles, i, i+1)
		s.event(&a, "已移除账号")
	default:
		return 404, "未知操作"
	}
	if s.save() != nil {
		s.State = old
		s.config.Profiles = profiles
		if created != "" {
			os.RemoveAll(created)
		}
		return 500, "保存失败，请稍后重试"
	}
	s.version++
	if remove != "" {
		root, err := os.OpenRoot(filepath.Dir(remove))
		if err != nil {
			return 507, "账号已移除，目录清理未完成"
		}
		defer root.Close()
		if root.RemoveAll(filepath.Base(remove)) != nil {
			return 507, "账号已移除，目录清理未完成"
		}
	}
	return 204, ""
}
