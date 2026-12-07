package web

import (
	"encoding/json"
	"net/http"
	"time"

	"mirage/internal/auth"
	"mirage/internal/perm"
	"mirage/internal/store"
)

func (s *Server) handleLoginGet(w http.ResponseWriter, r *http.Request) {
	user, sid := s.currentUser(r)
	if perm.IsOwner(user) {
		http.Redirect(w, r, safeNext(r.URL.Query().Get("next")), http.StatusSeeOther)
		return
	}
	v := s.baseView(w, r, user, sid)
	v.Body = "login-body"
	v.Title = "登录"
	v.Next = safeNext(r.URL.Query().Get("next"))
	s.render(w, r, http.StatusOK, "base", v)
}

func (s *Server) handleLoginPost(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.render403(w, r)
		return
	}
	action := "/login/"
	if !s.checkCSRF(r, nil, "", action) {
		s.render403(w, r)
		return
	}
	if len(s.secret) == 0 {
		s.logger.Error("login without secret")
		s.render500(w, r)
		return
	}
	username := r.FormValue("username")
	password := r.FormValue("password")
	u, err := s.store.UserByUsername(r.Context(), username)
	hash := ""
	if err == nil {
		hash = u.PasswordHash
	}
	if !auth.CheckPassword(hash, password) || err != nil || !perm.IsOwner(&u) {
		user, sid := s.currentUser(r)
		v := s.baseView(w, r, user, sid)
		v.Body = "login-body"
		v.Title = "登录"
		v.Error = "用户名或密码不对。"
		v.Next = safeNext(r.FormValue("next"))
		s.render(w, r, http.StatusOK, "base", v)
		return
	}
	if err := s.store.PurgeExpiredSessions(r.Context(), s.now().Unix()); err != nil {
		s.logger.Error("purge sessions", "err", err)
	}
	id, err := auth.NewID()
	if err != nil {
		s.render500(w, r)
		return
	}
	expires := s.now().Add(s.sessionTTL).Unix()
	if err := s.store.CreateSession(r.Context(), store.Session{ID: id, UserID: u.ID, ExpiresAt: expires}, r.UserAgent(), clientIP(r), s.now().Unix()); err != nil {
		s.logger.Error("create session", "err", err)
		s.render500(w, r)
		return
	}
	if err := s.store.TouchLogin(r.Context(), u.ID, s.now().Unix()); err != nil {
		s.logger.Error("touch login", "err", err)
	}
	http.SetCookie(w, s.sessionCookie(r, id, int(s.sessionTTL/time.Second)))
	http.Redirect(w, r, safeNext(r.FormValue("next")), http.StatusSeeOther)
}

func (s *Server) sessionCookie(r *http.Request, id string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     "mirage_session",
		Value:    id,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.secure(r),
	}
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.render403(w, r)
		return
	}
	user, sid := s.currentUser(r)
	if !s.checkCSRF(r, user, sid, "/logout/") {
		s.render403(w, r)
		return
	}
	if sid != "" {
		if err := s.store.DeleteSession(r.Context(), sid); err != nil {
			s.logger.Error("delete session", "err", err)
		}
	}
	c := s.sessionCookie(r, "", -1)
	c.Value = ""
	http.SetCookie(w, c)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	user, _ := s.currentUser(r)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	if user == nil {
		_ = json.NewEncoder(w).Encode(map[string]any{"user": nil})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"user": map[string]any{
			"username":     user.Username,
			"display_name": user.DisplayName,
			"role":         user.Role,
		},
	})
}
