package web

import (
	"errors"
	"html/template"
	"net/http"
	"strings"
	"time"

	"mirage/internal/auth"
	"mirage/internal/model"
	"mirage/internal/store"
)

const shareCookie = "mirage_share"
const shareGrantTTL = 2 * time.Hour

func (s *Server) handleShareGet(w http.ResponseWriter, r *http.Request) {
	s.renderShare(w, r, false, "")
}

func (s *Server) handleSharePost(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.renderShare(w, r, true, "提交没读成。")
		return
	}
	token := r.PathValue("token")
	if !s.checkCSRF(r, nil, "", "/s/"+token) {
		s.renderShare(w, r, true, "表单过期了，刷新后再试。")
		return
	}
	if !s.shareTries.allow(clientIP(r)+"|"+token, s.now()) {
		s.renderShare(w, r, true, "试得太勤了，一个小时后再来。")
		return
	}
	link, err := s.store.ShareByToken(r.Context(), token)
	if err != nil {
		s.renderShareMissing(w, r)
		return
	}
	if reason := shareBlocked(link, s.now().Unix(), false); reason != "" {
		s.renderShare(w, r, true, reason)
		return
	}
	hash := ""
	if link.PasswordHash != nil {
		hash = *link.PasswordHash
	}
	if hash == "" || !auth.CheckPassword(hash, r.FormValue("password")) {
		s.renderShare(w, r, true, "密码不对。")
		return
	}
	ok, err := s.store.IncrementShareVisits(r.Context(), link.ID)
	if err != nil {
		s.render500(w, r)
		return
	}
	if !ok {
		s.renderShare(w, r, true, "这条链接的次数用完了。")
		return
	}
	exp := s.now().Add(shareGrantTTL).Unix()
	http.SetCookie(w, &http.Cookie{
		Name:     shareCookie,
		Value:    auth.SignShare(s.secret, token, exp),
		Path:     "/s/" + token,
		MaxAge:   int(shareGrantTTL / time.Second),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.secure(r),
	})
	http.Redirect(w, r, "/s/"+token, http.StatusSeeOther)
}

func (s *Server) renderShare(w http.ResponseWriter, r *http.Request, forceForm bool, msg string) {
	token := r.PathValue("token")
	link, err := s.store.ShareByToken(r.Context(), token)
	if errors.Is(err, store.ErrNotFound) {
		s.renderShareMissing(w, r)
		return
	}
	if err != nil {
		s.logger.Error("share", "err", err)
		s.render500(w, r)
		return
	}
	needsPass := link.PasswordHash != nil && *link.PasswordHash != ""
	granted := auth.ValidShareCookie(s.secret, cookieValue(r, shareCookie), token, s.now().Unix())
	if reason := shareBlocked(link, s.now().Unix(), granted); reason != "" && msg == "" {
		msg = reason
		forceForm = true
	}
	if needsPass && !granted {
		forceForm = true
	}
	if !needsPass && !granted && msg == "" {
		ok, err := s.store.IncrementShareVisits(r.Context(), link.ID)
		if err != nil {
			s.render500(w, r)
			return
		}
		if !ok {
			msg = "这条链接的次数用完了。"
			forceForm = true
		} else {
			exp := s.now().Add(shareGrantTTL).Unix()
			http.SetCookie(w, &http.Cookie{
				Name: shareCookie, Value: auth.SignShare(s.secret, token, exp),
				Path: "/s/" + token, MaxAge: int(shareGrantTTL / time.Second),
				HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: s.secure(r),
			})
			granted = true
		}
	}
	v := s.baseView(w, r, nil, "")
	v.Title = "分享"
	v.Error = msg
	v.Share = &shareView{NeedPass: forceForm || (needsPass && !granted), Token: token}
	if v.Share.NeedPass {
		s.render(w, r, http.StatusOK, "share-base", v)
		return
	}
	title, summary, html, err := s.shareBody(r, link)
	if err != nil {
		s.renderShareMissing(w, r)
		return
	}
	v.Title = title
	v.Share.Title = title
	v.Share.Summary = summary
	v.Share.HTML = template.HTML(html)
	v.Share.NeedPass = false
	s.render(w, r, http.StatusOK, "share-base", v)
}

func (s *Server) renderShareMissing(w http.ResponseWriter, r *http.Request) {
	v := s.baseView(w, r, nil, "")
	v.Title = "链接失效"
	v.Error = "这条分享链接不存在。"
	v.Share = &shareView{NeedPass: true}
	s.render(w, r, http.StatusNotFound, "share-base", v)
}

func shareBlocked(link model.ShareLink, now int64, granted bool) string {
	if link.Revoked {
		return "这条链接已经作废。"
	}
	if link.ExpiresAt != nil && *link.ExpiresAt <= now {
		return "这条链接过期了。"
	}
	// 次数限制的是「新的一次授权」。已经拿到 Cookie 的人继续看，不再占次数。
	if !granted && link.MaxVisits != nil && link.VisitCount >= *link.MaxVisits {
		return "这条链接的次数用完了。"
	}
	return ""
}

func (s *Server) shareBody(r *http.Request, link model.ShareLink) (title, summary, html string, err error) {
	switch link.TargetType {
	case "post":
		id := strings.TrimPrefix(link.TargetKey, "post:")
		n, convErr := parseID(id)
		if convErr != nil {
			return "", "", "", convErr
		}
		p, err := s.store.PostByID(r.Context(), n)
		if err != nil {
			return "", "", "", err
		}
		out, err := s.md.Render(p.BodyMD)
		if err != nil {
			return "", "", "", err
		}
		return p.Title, p.Summary, out.HTML, nil
	case "section":
		slug := strings.TrimPrefix(link.TargetKey, "section:")
		sec, err := s.store.SectionBySlug(r.Context(), slug)
		if err != nil {
			return "", "", "", err
		}
		out, err := s.md.Render(sec.IntroMD)
		if err != nil {
			return "", "", "", err
		}
		return sec.Title, sec.Summary, out.HTML, nil
	case "section_page":
		rest := strings.TrimPrefix(link.TargetKey, "section_page:")
		section, slug, ok := strings.Cut(rest, "/")
		if !ok {
			return "", "", "", store.ErrNotFound
		}
		p, err := s.store.SectionPage(r.Context(), section, slug)
		if err != nil {
			return "", "", "", err
		}
		out, err := s.md.Render(p.BodyMD)
		if err != nil {
			return "", "", "", err
		}
		return p.Title, p.Summary, out.HTML, nil
	default:
		return "", "", "", store.ErrNotFound
	}
}

func parseID(s string) (int64, error) {
	var n int64
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, store.ErrNotFound
		}
		n = n*10 + int64(c-'0')
	}
	if n <= 0 {
		return 0, store.ErrNotFound
	}
	return n, nil
}
