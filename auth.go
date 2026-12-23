package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

type logins struct {
	sync.Mutex
	sessions map[string]time.Time
	failures int
	reset    time.Time
}

func (l *logins) allow(w http.ResponseWriter, r *http.Request, password string) bool {
	path := r.URL.Path
	now := time.Now()
	secure := r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
	name := "ql_session"
	if secure {
		name = "__Host-ql_session"
	}
	cookie := func(value string, age int) {
		http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: age, HttpOnly: true, Secure: secure, SameSite: http.SameSiteStrictMode})
	}
	l.Lock()
	defer l.Unlock()
	for id, t := range l.sessions {
		if !now.Before(t) {
			delete(l.sessions, id)
		}
	}
	var id string
	if c, e := r.Cookie(name); e == nil {
		id = c.Value
	}
	_, signed := l.sessions[id]
	if r.Method == "POST" && (path == "/login" || path == "/logout") {
		if r.Header.Get("X-QuotaLume") != "1" {
			w.WriteHeader(403)
			return false
		}
		if path == "/logout" {
			delete(l.sessions, id)
			cookie("", -1)
			w.WriteHeader(204)
			return false
		}
		if !now.Before(l.reset) {
			l.reset = now.Add(time.Minute)
			l.failures = 0
		}
		if l.failures >= 10 {
			w.WriteHeader(429)
			return false
		}
		var login struct{ Username, Password string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&login) != nil || subtle.ConstantTimeCompare([]byte(login.Password), []byte(password)) != 1 || login.Username != "admin" {
			l.failures++
			w.WriteHeader(401)
			return false
		}
		l.failures = 0
		delete(l.sessions, id)
		if len(l.sessions) >= 64 {
			var oldest string
			for k, t := range l.sessions {
				if oldest == "" || t.Before(l.sessions[oldest]) {
					oldest = k
				}
			}
			delete(l.sessions, oldest)
		}
		key := rand.Text() + rand.Text()
		l.sessions[key] = now.Add(12 * time.Hour)
		cookie(key, 43200)
		w.WriteHeader(204)
		return false
	}
	if r.Method == "GET" {
		if path == "/style.css" || path == "/login.js" || path == "/favicon.svg" {
			return true
		}
		if path == "/login" || path == "/login.html" {
			if signed {
				http.Redirect(w, r, "/", 303)
				return false
			}
			r.URL.Path = "/login.html"
			return true
		}
		if !signed && (path == "/" || path == "/index.html") {
			http.Redirect(w, r, "/login", 303)
			return false
		}
	}
	if !signed {
		w.WriteHeader(401)
	}
	return signed
}
