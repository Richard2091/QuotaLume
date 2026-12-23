package main

import (
	"crypto/rand"
	"encoding/hex"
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
	for _, a := range s.Accounts {
		if a.Busy {
			return 409
		}
	}
	i := *r.Index
	r.Name = strings.TrimSpace(r.Name)
	if path != "/add" && (i < 0 || i >= len(s.Accounts) || r.Binding != s.Accounts[i].Binding) {
		return 409
	}
	if path != "/remove" {
		if len(r.Group) > 96 || r.Name == "" || len(r.Name) > 100 || strings.ContainsAny(r.Name, "\r\n") || (r.Model != "" && !modelID.MatchString(r.Model)) {
			return 400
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
			return 400
		}
		var key [16]byte
		if _, e := rand.Read(key[:]); e != nil {
			return 500
		}
		id := hex.EncodeToString(key[:])
		home := s.home(id)
		if !s.Demo {
			if os.MkdirAll(filepath.Dir(home), 0700) != nil || os.Mkdir(home, 0700) != nil {
				return 500
			}
			if os.MkdirAll(filepath.Join(home, ".codex"), 0700) != nil || os.MkdirAll(filepath.Join(home, ".config"), 0700) != nil {
				os.RemoveAll(home)
				return 500
			}
			created = home
		}
		a := Account{Name: r.Name, Provider: r.Provider, Binding: id, Managed: true, Disabled: true, Group: r.Group, Model: r.Model, Schedule: defaultWarmupCron}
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
			return 400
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
		if s.oauthActiveLocked("") {
			return 409
		}
		if !a.Managed || r.Name != a.Name {
			return 400
		}
		if r.Purge && !s.Demo {
			remove = s.home(a.Binding)
		}
		s.Accounts = slices.Delete(s.Accounts, i, i+1)
		s.config.Profiles = slices.Delete(s.config.Profiles, i, i+1)
		s.event(&a, "已移除账号")
	default:
		return 404
	}
	if s.save() != nil {
		s.State = old
		s.config.Profiles = profiles
		if created != "" {
			os.RemoveAll(created)
		}
		return 500
	}
	s.version++
	if remove != "" {
		root, err := os.OpenRoot(filepath.Dir(remove))
		if err != nil {
			return 507
		}
		defer root.Close()
		if root.RemoveAll(filepath.Base(remove)) != nil {
			return 507
		}
	}
	return 204
}
