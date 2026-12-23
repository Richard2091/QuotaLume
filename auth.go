package main

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"
)

type sessionInfo struct {
	Username string
	Admin    bool
	Expires  time.Time
}

type logins struct {
	sync.Mutex
	sessions map[string]sessionInfo
	failures int
	reset    time.Time
}

func (l *logins) revokeUser(username string) {
	l.Lock()
	defer l.Unlock()
	for k, v := range l.sessions {
		if strings.EqualFold(v.Username, username) {
			delete(l.sessions, k)
		}
	}
}

func (l *logins) revokeOthers(username, keepID string) {
	l.Lock()
	defer l.Unlock()
	for k, v := range l.sessions {
		if k != keepID && strings.EqualFold(v.Username, username) {
			delete(l.sessions, k)
		}
	}
}

func (l *logins) sessionName(r *http.Request) (string, bool) {
	secure := r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
	name := "ql_session"
	if secure {
		name = "__Host-ql_session"
	}
	return name, secure
}

func (l *logins) issueSessionLocked(w http.ResponseWriter, name string, secure bool, oldID string, a actor, now time.Time) {
	delete(l.sessions, oldID)
	if len(l.sessions) >= 128 {
		var oldest string
		for k, v := range l.sessions {
			if oldest == "" || v.Expires.Before(l.sessions[oldest].Expires) {
				oldest = k
			}
		}
		delete(l.sessions, oldest)
	}
	key := rand.Text() + rand.Text()
	l.sessions[key] = sessionInfo{Username: a.Username, Admin: a.Admin, Expires: now.Add(12 * time.Hour)}
	http.SetCookie(w, &http.Cookie{Name: name, Value: key, Path: "/", MaxAge: 43200, HttpOnly: true, Secure: secure, SameSite: http.SameSiteStrictMode})
}

func (l *logins) currentSessionID(r *http.Request) string {
	name, _ := l.sessionName(r)
	if c, e := r.Cookie(name); e == nil {
		return c.Value
	}
	return ""
}

func (l *logins) allow(w http.ResponseWriter, r *http.Request, adminPassword string, s *Server) (actor, bool) {
	path := r.URL.Path
	now := time.Now()
	name, secure := l.sessionName(r)
	clearCookie := func() {
		http.SetCookie(w, &http.Cookie{Name: name, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: secure, SameSite: http.SameSiteStrictMode})
	}
	l.Lock()
	for id, sess := range l.sessions {
		if !now.Before(sess.Expires) {
			delete(l.sessions, id)
		}
	}
	var id string
	if c, e := r.Cookie(name); e == nil {
		id = c.Value
	}
	sess, signed := l.sessions[id]
	if r.Method == "POST" && (path == "/login" || path == "/logout" || path == "/register") {
		if r.Header.Get("X-QuotaLume") != "1" {
			l.Unlock()
			w.WriteHeader(403)
			return actor{}, false
		}
		if path == "/logout" {
			delete(l.sessions, id)
			l.Unlock()
			clearCookie()
			w.WriteHeader(204)
			return actor{}, false
		}
		if !now.Before(l.reset) {
			l.reset = now.Add(time.Minute)
			l.failures = 0
		}
		if l.failures >= 10 {
			l.Unlock()
			w.WriteHeader(429)
			return actor{}, false
		}
		if path == "/register" {
			var reg struct{ Username, Password, InviteCode string }
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&reg) != nil {
				l.failures++
				l.Unlock()
				http.Error(w, "请求参数无效", 400)
				return actor{}, false
			}
			l.Unlock()
			a, code, msg := s.registerWithInvite(reg.Username, reg.Password, reg.InviteCode)
			l.Lock()
			if code != 204 {
				l.failures++
				l.Unlock()
				http.Error(w, msg, code)
				return actor{}, false
			}
			l.failures = 0
			l.issueSessionLocked(w, name, secure, id, a, now)
			l.Unlock()
			w.WriteHeader(204)
			return actor{}, false
		}
		var login struct{ Username, Password string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&login) != nil {
			l.failures++
			l.Unlock()
			w.WriteHeader(401)
			return actor{}, false
		}
		l.Unlock()
		a, ok := s.authenticateUser(login.Username, login.Password, adminPassword)
		l.Lock()
		if !ok {
			l.failures++
			l.Unlock()
			w.WriteHeader(401)
			return actor{}, false
		}
		l.failures = 0
		l.issueSessionLocked(w, name, secure, id, a, now)
		l.Unlock()
		w.WriteHeader(204)
		return actor{}, false
	}
	l.Unlock()

	if r.Method == "GET" {
		if path == "/style.css" || path == "/login.js" || path == "/favicon.svg" {
			return actor{}, true
		}
		if path == "/login" || path == "/login.html" {
			if signed {
				http.Redirect(w, r, "/", 303)
				return actor{}, false
			}
			r.URL.Path = "/login.html"
			return actor{}, true
		}
		if !signed && (path == "/" || path == "/index.html") {
			http.Redirect(w, r, "/login", 303)
			return actor{}, false
		}
	}
	if !signed {
		w.WriteHeader(401)
		return actor{}, false
	}
	if !sess.Admin {
		s.Lock()
		allowed := s.isUserAllowedLocked(sess.Username)
		s.Unlock()
		if !allowed {
			l.revokeUser(sess.Username)
			clearCookie()
			w.WriteHeader(401)
			return actor{}, false
		}
	}
	return actor{Username: sess.Username, Admin: sess.Admin}, true
}
