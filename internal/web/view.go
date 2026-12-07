package web

import (
	"encoding/json"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"mirage/internal/assets"
	"mirage/internal/auth"
	"mirage/internal/model"
	"mirage/internal/perm"
	"mirage/templates"
)

// 站点时区固定 UTC+8，每日配色和显示日期都按它算。
var shanghai = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return time.FixedZone("CST", 8*3600)
	}
	return loc
}()

var themeOrder = []string{"paper", "sky", "mint"}

var defaultSettings = map[string]string{
	"site_title":       "mirage wzy",
	"site_url":         "http://www.miragewzy.online",
	"site_subtitle":    "写点代码，记点坑",
	"site_description": "一个工程师的私人小站：技术笔记、踩坑记录和碎碎念。",
	"site_author":      "Mirage",
	"site_since":       "2026",
	"home_tags":        `["Go","Nginx","SQLite","踩坑"]`,
	"home_status":      "在写代码",
	"theme_today":      "auto",
}

// reservedSlugs 会和专用路由打架，不能拿来当板块 slug。
var reservedSlugs = map[string]bool{
	"blog": true, "tags": true, "archive": true, "about": true, "login": true,
	"logout": true, "admin": true, "api": true, "s": true, "files": true,
	"search": true, "assets": true, "healthz": true, "sitemap.xml": true,
	"rss.xml": true, "robots.txt": true, "search-index.json": true,
}

// View 是模板的全部输入。权限已经折成布尔字段，模板里不再判断角色。
type View struct {
	Body        string
	Title       string
	Description string
	Site        map[string]string
	Nav         []model.Section
	User        *model.User
	Theme       string
	Year        int
	Owner       bool
	ShowTools   bool
	Error       string
	Notice      string
	Next        string
	HomeTags    []string
	Freshness   string

	Sections []sectionCard
	Posts    []postCard
	Post     *postView
	Section  *sectionView
	Page     *pageView
	Tags     []tagCount
	Archive  []archiveGroup
	Pager    pager
	Form     formView
	Shares   []shareRow
	Counts   map[string]int
	Pages    []model.SectionPage
	Share    *shareView

	secret    []byte
	sessionID string
	anonID    string
	issuedAt  int64
}

// CSRFFields 是一个表单要带上的令牌。
type CSRFFields struct {
	Token string
	At    int64
	Anon  bool
}

// CSRF 按表单提交地址现算令牌。不同 action 的令牌不能混用。
func (v View) CSRF(action string) CSRFFields {
	if v.sessionID != "" {
		return CSRFFields{
			Token: auth.CSRFToken(v.secret, v.sessionID, action, v.issuedAt),
			At:    v.issuedAt,
		}
	}
	return CSRFFields{
		Token: auth.AnonCSRFToken(v.secret, v.anonID, action),
		Anon:  true,
	}
}

type postCard struct {
	ID           int64
	Slug         string
	Title        string
	Summary      string
	Section      string
	SectionTitle string
	Tags         []string
	Date         string
	Minutes      int
	Draft        bool
	Private      bool
	Href         string
}

type postView struct {
	postCard
	HTML    template.HTML
	TOC     templateTOC
	Prev    *postCard
	Next    *postCard
	Cover   string
	EditURL string
	ID      int64
}

type templateTOC struct {
	Items []tocItem
}

type tocItem struct {
	ID       string
	Text     string
	Children []tocItem
}

type sectionCard struct {
	Slug       string
	Title      string
	Icon       string
	Summary    string
	Color      string
	RGB        string
	CountLabel string
	Href       string
	Private    bool
}

type sectionView struct {
	sectionCard
	HTML  template.HTML
	Cover string
	Pages []model.SectionPage
	Posts []postCard
}

type pageView struct {
	Title   string
	Summary string
	HTML    template.HTML
	Section sectionCard
}

type tagCount struct {
	Name  string
	Count int
}

type archiveGroup struct {
	Label string
	Posts []postCard
}

type pager struct {
	Page    int
	PerPage int
	Total   int
	HasMore bool
	PrevURL string
	NextURL string
}

type formView struct {
	ID         int64
	Title      string
	Slug       string
	Summary    string
	Body       string
	Section    string
	Tags       string
	Cover      string
	Status     string
	Visibility string
	Published  string
	Icon       string
	Color      string
	Intro      string
	InNav      bool
	CountLabel string
	SortOrder  int
	TargetType string
	TargetKey  string
	Password   string
	Expires    string
	MaxVisits  string
	Fields     map[string]string
}

type shareRow struct {
	ID         int64
	Token      string
	URL        string
	TargetType string
	TargetKey  string
	HasPass    bool
	Expires    string
	MaxVisits  string
	Visits     int64
	Created    string
	Revoked    bool
}

type shareView struct {
	Title    string
	Summary  string
	HTML     template.HTML
	NeedPass bool
	Token    string
}

func parseTemplates(res *assets.Resolver) (*template.Template, error) {
	funcs := template.FuncMap{
		"asset": func(name string) string { return res.URL(name) },
		"add":   func(a, b int) int { return a + b },
		"href":  sectionHref,
	}
	return template.New("mirage").Funcs(funcs).ParseFS(templates.FS,
		"layouts/*.html", "pages/*.html", "partials/*.html", "admin/*.html")
}

func sectionHref(slug string) string {
	if slug == "about" {
		return "/about/"
	}
	return "/" + slug + "/"
}

func (s *Server) now() time.Time {
	if s.nowFn != nil {
		return s.nowFn()
	}
	return time.Now()
}

func (s *Server) currentUser(r *http.Request) (*model.User, string) {
	if s.store == nil {
		return nil, ""
	}
	c, err := r.Cookie("mirage_session")
	if err != nil || c.Value == "" {
		return nil, ""
	}
	u, err := s.store.SessionUser(r.Context(), c.Value, s.now().Unix())
	if err != nil {
		return nil, ""
	}
	return &u, c.Value
}

func (s *Server) loadSettings(r *http.Request) map[string]string {
	out := make(map[string]string, len(defaultSettings))
	for k, v := range defaultSettings {
		out[k] = v
	}
	if s.store == nil {
		return out
	}
	got, err := s.store.Settings(r.Context())
	if err != nil {
		s.logger.Error("load settings", "err", err)
		return out
	}
	for k, v := range got {
		out[k] = v
	}
	return out
}

func (s *Server) baseView(w http.ResponseWriter, r *http.Request, user *model.User, sid string) View {
	site := s.loadSettings(r)
	owner := perm.IsOwner(user)
	ownerCookie := cookieValue(r, "mirage_theme")
	if owner && r.URL.Query().Get("theme") == "auto" {
		ownerCookie = ""
	}
	theme := resolveTheme(s.now(), site["theme_today"], ownerCookie, r.URL.Query().Get("theme"), owner)
	if owner && validTheme(r.URL.Query().Get("theme")) {
		http.SetCookie(w, &http.Cookie{
			Name:     "mirage_theme",
			Value:    r.URL.Query().Get("theme"),
			Path:     "/",
			MaxAge:   86400 * 365,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   s.secure(r),
		})
	}
	var nav []model.Section
	if s.store != nil {
		sections, err := s.store.ListSections(r.Context())
		if err == nil {
			for _, sec := range sections {
				if !sec.InNav {
					continue
				}
				if !perm.Can(user, perm.ActionRead, perm.SectionResource(sec)) {
					continue
				}
				nav = append(nav, sec)
			}
		}
	}
	if owner && r.URL.Query().Get("theme") == "auto" {
		http.SetCookie(w, &http.Cookie{
			Name: "mirage_theme", Value: "", Path: "/", MaxAge: -1,
			HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: s.secure(r),
		})
	}
	return View{
		Site:      site,
		Nav:       nav,
		User:      user,
		Theme:     theme,
		HomeTags:  parseTagsJSON(site["home_tags"]),
		Year:      s.now().In(shanghai).Year(),
		Owner:     owner,
		secret:    s.secret,
		sessionID: sid,
		anonID:    s.ensureAnon(w, r),
		issuedAt:  s.now().Unix(),
	}
}

func resolveTheme(now time.Time, setting, ownerCookie, query string, owner bool) string {
	if owner {
		if validTheme(query) {
			return query
		}
		if validTheme(ownerCookie) {
			return ownerCookie
		}
	}
	if validTheme(setting) {
		return setting
	}
	epoch := time.Date(2026, 1, 1, 0, 0, 0, 0, shanghai)
	days := int(now.In(shanghai).Sub(epoch).Hours() / 24)
	if days < 0 {
		days = -days
	}
	return themeOrder[days%len(themeOrder)]
}

func validTheme(v string) bool {
	return v == "paper" || v == "sky" || v == "mint"
}

func cookieValue(r *http.Request, name string) string {
	c, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return c.Value
}

func (s *Server) ensureAnon(w http.ResponseWriter, r *http.Request) string {
	if id := cookieValue(r, "mirage_anon"); id != "" {
		return id
	}
	id, err := auth.NewID()
	if err != nil {
		return ""
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "mirage_anon",
		Value:    id,
		Path:     "/",
		MaxAge:   86400 * 365,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.secure(r),
	})
	return id
}

func (s *Server) secure(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, status int, layout string, v View) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(status)
	if s.tmpl == nil {
		http.Error(w, "template unavailable", http.StatusInternalServerError)
		return
	}
	if err := s.tmpl.ExecuteTemplate(w, layout, v); err != nil {
		s.logger.Error("render", "layout", layout, "err", err)
	}
}

func (s *Server) render404(w http.ResponseWriter, r *http.Request) {
	user, sid := s.currentUser(r)
	v := s.baseView(w, r, user, sid)
	v.Title = "找不到这一页"
	v.Body = "error-body"
	v.Error = "这个地址没有内容。"
	s.render(w, r, http.StatusNotFound, "base", v)
}

func (s *Server) render403(w http.ResponseWriter, r *http.Request) {
	user, sid := s.currentUser(r)
	v := s.baseView(w, r, user, sid)
	v.Title = "不能提交"
	v.Body = "error-body"
	v.Error = "表单已经过期，或者这次提交对不上当前页面。刷新后再试一次。"
	s.render(w, r, http.StatusForbidden, "base", v)
}

func (s *Server) render500(w http.ResponseWriter, r *http.Request) {
	user, sid := s.currentUser(r)
	v := s.baseView(w, r, user, sid)
	v.Title = "出错了"
	v.Body = "error-body"
	v.Error = "服务器没能完成这次请求。"
	s.render(w, r, http.StatusInternalServerError, "base", v)
}

func (s *Server) checkCSRF(r *http.Request, user *model.User, sid, action string) bool {
	token := r.FormValue("csrf_token")
	if sid != "" && user != nil {
		at, err := strconv.ParseInt(r.FormValue("csrf_at"), 10, 64)
		if err != nil {
			return false
		}
		return auth.ValidCSRF(s.secret, sid, action, token, at, s.now().Unix())
	}
	return auth.ValidAnonCSRF(s.secret, cookieValue(r, "mirage_anon"), action, token)
}

func (s *Server) requireOwner(w http.ResponseWriter, r *http.Request) (*model.User, string, bool) {
	user, sid := s.currentUser(r)
	if !perm.IsOwner(user) {
		next := r.URL.RequestURI()
		http.Redirect(w, r, "/login/?next="+url.QueryEscape(next), http.StatusSeeOther)
		return nil, "", false
	}
	return user, sid, true
}

func safeNext(raw string) string {
	if raw == "" || !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") || strings.Contains(raw, "\\") {
		return "/"
	}
	return raw
}

func formatDate(ts *int64) string {
	if ts == nil || *ts == 0 {
		return ""
	}
	t := time.Unix(*ts, 0).In(shanghai)
	weeks := []string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}
	return t.Format("2006-01-02 ") + weeks[t.Weekday()]
}

func formatShort(ts *int64) string {
	if ts == nil || *ts == 0 {
		return ""
	}
	return time.Unix(*ts, 0).In(shanghai).Format("01-02")
}

func formatClock(ts int64) string {
	if ts == 0 {
		return ""
	}
	return time.Unix(ts, 0).In(shanghai).Format("2006-01-02 15:04")
}

func relativeFrom(now time.Time, ts int64) string {
	d := now.Sub(time.Unix(ts, 0))
	if d < time.Minute {
		return "刚刚"
	}
	if d < time.Hour {
		return strconv.Itoa(int(d.Minutes())) + " 分钟前"
	}
	if d < 24*time.Hour {
		return strconv.Itoa(int(d.Hours())) + " 小时前"
	}
	return strconv.Itoa(int(d.Hours()/24)) + " 天前"
}

func parseTagsJSON(raw string) []string {
	var tags []string
	if err := json.Unmarshal([]byte(raw), &tags); err != nil {
		return nil
	}
	return tags
}

func tagsToJSON(raw string, maxItems, maxLen int) (string, error) {
	parts := strings.Split(raw, ",")
	var tags []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if len([]rune(p)) > maxLen {
			return "", errField("标签太长")
		}
		tags = append(tags, p)
		if len(tags) > maxItems {
			return "", errField("标签太多")
		}
	}
	if tags == nil {
		tags = []string{}
	}
	b, err := json.Marshal(tags)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

type fieldError struct{ msg string }

func (e fieldError) Error() string { return e.msg }

func errField(msg string) error { return fieldError{msg: msg} }

func hexRGB(color string) string {
	c := strings.TrimPrefix(strings.TrimSpace(color), "#")
	if len(c) != 6 {
		return "194,109,124"
	}
	n, err := strconv.ParseUint(c, 16, 32)
	if err != nil {
		return "194,109,124"
	}
	return strconv.FormatUint((n>>16)&0xff, 10) + "," +
		strconv.FormatUint((n>>8)&0xff, 10) + "," +
		strconv.FormatUint(n&0xff, 10)
}

func (s *Server) postCard(p model.Post, titles map[string]string) postCard {
	return postCard{
		ID:           p.ID,
		Slug:         p.Slug,
		Title:        p.Title,
		Summary:      p.Summary,
		Section:      p.Section,
		SectionTitle: titles[p.Section],
		Tags:         parseTagsJSON(p.Tags),
		Date:         formatShort(p.PublishedAt),
		Minutes:      p.ReadingMinutes,
		Draft:        p.Status != "published",
		Private:      p.Visibility != "public",
		Href:         "/blog/" + p.Slug + "/",
	}
}

func (s *Server) sectionTitles(r *http.Request) map[string]string {
	out := map[string]string{}
	sections, err := s.store.ListSections(r.Context())
	if err != nil {
		return out
	}
	for _, sec := range sections {
		out[sec.Slug] = sec.Title
	}
	return out
}

func newPager(page, perPage, total int, base string) pager {
	if page < 1 {
		page = 1
	}
	hasMore := page*perPage < total
	p := pager{Page: page, PerPage: perPage, Total: total, HasMore: hasMore}
	if page > 1 {
		p.PrevURL = base + "?page=" + strconv.Itoa(page-1)
	}
	if hasMore {
		p.NextURL = base + "?page=" + strconv.Itoa(page+1)
	}
	return p
}

func queryPage(r *http.Request) (page, perPage int) {
	page, _ = strconv.Atoi(r.URL.Query().Get("page"))
	perPage, _ = strconv.Atoi(r.URL.Query().Get("per_page"))
	if page < 1 {
		page = 1
	}
	if perPage <= 0 {
		perPage = 20
	}
	if perPage > 100 {
		perPage = 100
	}
	return page, perPage
}

func parseWhen(raw string) (*int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	t, err := time.ParseInLocation("2006-01-02 15:04", raw, shanghai)
	if err != nil {
		return nil, errField("时间格式是 YYYY-MM-DD HH:MM")
	}
	u := t.Unix()
	return &u, nil
}

func absolute(siteURL, path string) string {
	base := strings.TrimRight(siteURL, "/")
	if base == "" {
		return path
	}
	return base + path
}
