package web

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"mirage/internal/auth"
	"mirage/internal/model"
	"mirage/internal/perm"
	"mirage/internal/render"
	"mirage/internal/store"
)

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func (s *Server) handleAdminHome(w http.ResponseWriter, r *http.Request) {
	user, sid, ok := s.requireOwner(w, r)
	if !ok {
		return
	}
	posts, err := s.store.CountPostsByStatus(r.Context(), "")
	if err != nil {
		s.render500(w, r)
		return
	}
	drafts, err := s.store.CountPostsByStatus(r.Context(), "draft")
	if err != nil {
		s.render500(w, r)
		return
	}
	shares, err := s.store.CountLiveShares(r.Context(), s.now().Unix())
	if err != nil {
		s.render500(w, r)
		return
	}
	recent, err := s.store.RecentPosts(r.Context(), 5)
	if err != nil {
		s.render500(w, r)
		return
	}
	v := s.adminView(w, r, user, sid)
	v.Body = "admin-home-body"
	v.Title = "后台"
	v.Counts = map[string]int{"posts": posts, "drafts": drafts, "shares": shares}
	titles := s.sectionTitles(r)
	for _, p := range recent {
		v.Posts = append(v.Posts, s.postCard(p, titles))
	}
	s.render(w, r, http.StatusOK, "admin-base", v)
}

func (s *Server) handleAdminPosts(w http.ResponseWriter, r *http.Request) {
	user, sid, ok := s.requireOwner(w, r)
	if !ok {
		return
	}
	page, perPage := queryPage(r)
	status := r.URL.Query().Get("status")
	posts, total, err := s.store.AdminPosts(r.Context(), status, r.URL.Query().Get("section"), r.URL.Query().Get("q"), page, perPage)
	if err != nil {
		s.logger.Error("admin posts", "err", err)
		s.render500(w, r)
		return
	}
	v := s.adminView(w, r, user, sid)
	v.Body = "admin-posts-body"
	v.Title = "文章"
	titles := s.sectionTitles(r)
	for _, p := range posts {
		card := s.postCard(p, titles)
		card.Date = formatClock(p.UpdatedAt)
		v.Posts = append(v.Posts, card)
	}
	v.Pager = newPager(page, perPage, total, "/admin/posts")
	s.render(w, r, http.StatusOK, "admin-base", v)
}

func (s *Server) handleAdminPostNew(w http.ResponseWriter, r *http.Request) {
	user, sid, ok := s.requireOwner(w, r)
	if !ok {
		return
	}
	v := s.adminView(w, r, user, sid)
	v.Body = "admin-post-form-body"
	v.Title = "新建文章"
	v.Form = formView{Status: "draft", Visibility: "public", Section: "notes"}
	s.attachSections(r, &v)
	s.render(w, r, http.StatusOK, "admin-base", v)
}

func (s *Server) handleAdminPostCreate(w http.ResponseWriter, r *http.Request) {
	user, sid, ok := s.requireOwner(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil || !s.checkCSRF(r, user, sid, "/admin/posts") {
		s.render403(w, r)
		return
	}
	p, err := s.postFromForm(r, user, 0)
	if err != nil {
		s.renderPostForm(w, r, user, sid, 0, err.Error())
		return
	}
	if _, err := s.store.CreatePost(r.Context(), p); errors.Is(err, store.ErrConflict) {
		s.renderPostForm(w, r, user, sid, 0, "这个 slug 已经有文章了。")
		return
	} else if err != nil {
		s.logger.Error("create post", "err", err)
		s.render500(w, r)
		return
	}
	http.Redirect(w, r, "/blog/"+p.Slug+"/", http.StatusSeeOther)
}

func (s *Server) handleAdminPostEdit(w http.ResponseWriter, r *http.Request) {
	user, sid, ok := s.requireOwner(w, r)
	if !ok {
		return
	}
	p, ok := s.loadAdminPost(w, r)
	if !ok {
		return
	}
	v := s.adminView(w, r, user, sid)
	v.Body = "admin-post-form-body"
	v.Title = "编辑文章"
	v.Form = formFromPost(p)
	s.attachSections(r, &v)
	s.render(w, r, http.StatusOK, "admin-base", v)
}

func (s *Server) handleAdminPostUpdate(w http.ResponseWriter, r *http.Request) {
	user, sid, ok := s.requireOwner(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		s.render404(w, r)
		return
	}
	if err := r.ParseForm(); err != nil || !s.checkCSRF(r, user, sid, "/admin/posts/"+r.PathValue("id")) {
		s.render403(w, r)
		return
	}
	existing, err := s.store.PostByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		s.render404(w, r)
		return
	}
	if err != nil {
		s.render500(w, r)
		return
	}
	if !perm.Can(user, perm.ActionWrite, perm.PostResource(existing)) {
		s.render403(w, r)
		return
	}
	p, err := s.postFromForm(r, user, id)
	if err != nil {
		s.renderPostForm(w, r, user, sid, id, err.Error())
		return
	}
	p.CreatedAt = existing.CreatedAt
	p.AuthorID = existing.AuthorID
	if err := s.store.UpdatePost(r.Context(), p); errors.Is(err, store.ErrConflict) {
		s.renderPostForm(w, r, user, sid, id, "这个 slug 已经有文章了。")
		return
	} else if err != nil {
		s.logger.Error("update post", "err", err)
		s.render500(w, r)
		return
	}
	http.Redirect(w, r, "/blog/"+p.Slug+"/", http.StatusSeeOther)
}

func (s *Server) handleAdminPostDelete(w http.ResponseWriter, r *http.Request) {
	user, sid, ok := s.requireOwner(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		s.render404(w, r)
		return
	}
	if err := r.ParseForm(); err != nil || !s.checkCSRF(r, user, sid, "/admin/posts/"+r.PathValue("id")+"/delete") {
		s.render403(w, r)
		return
	}
	if r.FormValue("confirm") != "yes" {
		http.Redirect(w, r, "/admin/posts/"+r.PathValue("id"), http.StatusSeeOther)
		return
	}
	p, err := s.store.PostByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		s.render404(w, r)
		return
	}
	if err != nil || !perm.Can(user, perm.ActionDelete, perm.PostResource(p)) {
		s.render403(w, r)
		return
	}
	if err := s.store.DeletePost(r.Context(), id); err != nil {
		s.logger.Error("delete post", "err", err)
		s.render500(w, r)
		return
	}
	http.Redirect(w, r, "/admin/posts", http.StatusSeeOther)
}

func (s *Server) handleAdminPostPublish(w http.ResponseWriter, r *http.Request) {
	user, sid, ok := s.requireOwner(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		s.render404(w, r)
		return
	}
	if err := r.ParseForm(); err != nil || !s.checkCSRF(r, user, sid, "/admin/posts/"+r.PathValue("id")+"/publish") {
		s.render403(w, r)
		return
	}
	p, err := s.store.PostByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		s.render404(w, r)
		return
	}
	if err != nil || !perm.Can(user, perm.ActionWrite, perm.PostResource(p)) {
		s.render403(w, r)
		return
	}
	next := "published"
	if p.Status == "published" {
		next = "draft"
	}
	if err := s.store.SetPostStatus(r.Context(), id, next, s.now().Unix()); err != nil {
		s.render500(w, r)
		return
	}
	http.Redirect(w, r, "/admin/posts", http.StatusSeeOther)
}

func (s *Server) handleAdminSections(w http.ResponseWriter, r *http.Request) {
	user, sid, ok := s.requireOwner(w, r)
	if !ok {
		return
	}
	v := s.adminView(w, r, user, sid)
	v.Body = "admin-sections-body"
	v.Title = "板块"
	s.attachSections(r, &v)
	v.Form = formView{Visibility: "public", InNav: true, Icon: "📁", Color: "#C26D7C"}
	s.render(w, r, http.StatusOK, "admin-base", v)
}

func (s *Server) handleAdminSectionSave(w http.ResponseWriter, r *http.Request) {
	user, sid, ok := s.requireOwner(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil || !s.checkCSRF(r, user, sid, "/admin/sections") {
		s.render403(w, r)
		return
	}
	slug := strings.TrimSpace(r.FormValue("slug"))
	if !slugPattern.MatchString(slug) || (reservedSlugs[slug] && slug != "about") {
		s.adminError(w, r, user, sid, "admin-sections-body", "板块地址不合法，或和系统路径撞了。")
		return
	}
	title := strings.TrimSpace(r.FormValue("title"))
	if title == "" || len([]rune(title)) > 100 {
		s.adminError(w, r, user, sid, "admin-sections-body", "板块标题不能空，也不要超过 100 字。")
		return
	}
	sortOrder, _ := strconv.Atoi(r.FormValue("sort_order"))
	now := s.now().Unix()
	sec := model.Section{
		Slug: slug, Title: title,
		Icon:       orDefault(r.FormValue("icon"), "📁"),
		Summary:    cut(r.FormValue("summary"), 200),
		Color:      orDefault(strings.TrimSpace(r.FormValue("color")), "#C26D7C"),
		IntroMD:    r.FormValue("intro_md"),
		Visibility: oneOf(r.FormValue("visibility"), "public", "public", "private"),
		InNav:      r.FormValue("in_nav") == "1",
		CountLabel: cut(r.FormValue("count_label"), 20),
		SortOrder:  sortOrder,
		CreatedAt:  now, UpdatedAt: now,
	}
	if err := s.store.UpsertSection(r.Context(), sec); err != nil {
		s.logger.Error("upsert section", "err", err)
		s.render500(w, r)
		return
	}
	http.Redirect(w, r, "/admin/sections", http.StatusSeeOther)
}

func (s *Server) handleAdminPages(w http.ResponseWriter, r *http.Request) {
	user, sid, ok := s.requireOwner(w, r)
	if !ok {
		return
	}
	slug := r.PathValue("slug")
	if _, err := s.store.SectionBySlug(r.Context(), slug); errors.Is(err, store.ErrNotFound) {
		s.render404(w, r)
		return
	} else if err != nil {
		s.render500(w, r)
		return
	}
	pages, err := s.store.ListSectionPages(r.Context(), slug, "")
	if err != nil {
		s.render500(w, r)
		return
	}
	v := s.adminView(w, r, user, sid)
	v.Body = "admin-pages-body"
	v.Title = "子页面"
	v.Pages = pages
	v.Form = formView{Section: slug, Visibility: "public", Icon: "📄"}
	s.render(w, r, http.StatusOK, "admin-base", v)
}

func (s *Server) handleAdminPageSave(w http.ResponseWriter, r *http.Request) {
	user, sid, ok := s.requireOwner(w, r)
	if !ok {
		return
	}
	section := r.PathValue("slug")
	if err := r.ParseForm(); err != nil || !s.checkCSRF(r, user, sid, "/admin/sections/"+section+"/pages") {
		s.render403(w, r)
		return
	}
	slug := strings.TrimSpace(r.FormValue("slug"))
	title := strings.TrimSpace(r.FormValue("title"))
	if !slugPattern.MatchString(slug) || title == "" {
		s.adminError(w, r, user, sid, "admin-pages-body", "子页面的地址或标题不合法。")
		return
	}
	sortOrder, _ := strconv.Atoi(r.FormValue("sort_order"))
	now := s.now().Unix()
	if err := s.store.UpsertSectionPage(r.Context(), model.SectionPage{
		Section: section, Slug: slug, Title: title,
		Icon:       orDefault(r.FormValue("icon"), "📄"),
		Summary:    cut(r.FormValue("summary"), 200),
		BodyMD:     r.FormValue("body_md"),
		Visibility: oneOf(r.FormValue("visibility"), "public", "public", "private"),
		SortOrder:  sortOrder, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		s.logger.Error("upsert page", "err", err)
		s.render500(w, r)
		return
	}
	http.Redirect(w, r, "/"+section+"/"+slug+"/", http.StatusSeeOther)
}

func (s *Server) handleAdminShares(w http.ResponseWriter, r *http.Request) {
	user, sid, ok := s.requireOwner(w, r)
	if !ok {
		return
	}
	page, perPage := queryPage(r)
	links, total, err := s.store.ListShares(r.Context(), page, perPage)
	if err != nil {
		s.render500(w, r)
		return
	}
	v := s.adminView(w, r, user, sid)
	v.Body = "admin-shares-body"
	v.Title = "分享"
	for _, link := range links {
		maxVisits := ""
		if link.MaxVisits != nil {
			maxVisits = strconv.FormatInt(*link.MaxVisits, 10)
		}
		expires := ""
		if link.ExpiresAt != nil {
			expires = formatClock(*link.ExpiresAt)
		}
		v.Shares = append(v.Shares, shareRow{
			ID: link.ID, Token: link.Token, URL: "/s/" + link.Token,
			TargetType: link.TargetType, TargetKey: link.TargetKey,
			HasPass: link.PasswordHash != nil && *link.PasswordHash != "",
			Expires: expires, MaxVisits: maxVisits, Visits: link.VisitCount,
			Created: formatClock(link.CreatedAt), Revoked: link.Revoked,
		})
	}
	v.Pager = newPager(page, perPage, total, "/admin/share")
	v.Form = formView{TargetType: "post"}
	s.render(w, r, http.StatusOK, "admin-base", v)
}

func (s *Server) handleAdminShareCreate(w http.ResponseWriter, r *http.Request) {
	user, sid, ok := s.requireOwner(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil || !s.checkCSRF(r, user, sid, "/admin/share") {
		s.render403(w, r)
		return
	}
	targetType := oneOf(r.FormValue("target_type"), "", "post", "section", "section_page")
	targetKey := strings.TrimSpace(r.FormValue("target_key"))
	if targetType == "" || !validTargetKey(targetType, targetKey) {
		s.adminError(w, r, user, sid, "admin-shares-body", "分享目标不对。文章用 post:数字，板块用 section:slug。")
		return
	}
	token, err := auth.NewID()
	if err != nil {
		s.render500(w, r)
		return
	}
	var pass *string
	if raw := r.FormValue("password"); raw != "" {
		hash, err := auth.HashPassword(raw)
		if err != nil {
			s.render500(w, r)
			return
		}
		pass = &hash
	}
	expires, err := parseWhen(r.FormValue("expires_at"))
	if err != nil {
		s.adminError(w, r, user, sid, "admin-shares-body", err.Error())
		return
	}
	var maxVisits *int64
	if raw := strings.TrimSpace(r.FormValue("max_visits")); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			s.adminError(w, r, user, sid, "admin-shares-body", "次数要是整数。")
			return
		}
		if n > 0 {
			maxVisits = &n
		}
	}
	uid := user.ID
	if _, err := s.store.CreateShare(r.Context(), model.ShareLink{
		Token: token, TargetType: targetType, TargetKey: targetKey,
		PasswordHash: pass, ExpiresAt: expires, MaxVisits: maxVisits,
		CreatedBy: &uid, CreatedAt: s.now().Unix(),
	}); err != nil {
		s.logger.Error("create share", "err", err)
		s.render500(w, r)
		return
	}
	http.Redirect(w, r, "/admin/share", http.StatusSeeOther)
}

func (s *Server) handleAdminShareRevoke(w http.ResponseWriter, r *http.Request) {
	user, sid, ok := s.requireOwner(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		s.render404(w, r)
		return
	}
	if err := r.ParseForm(); err != nil || !s.checkCSRF(r, user, sid, "/admin/share/"+r.PathValue("id")+"/revoke") {
		s.render403(w, r)
		return
	}
	if err := s.store.RevokeShare(r.Context(), id); errors.Is(err, store.ErrNotFound) {
		s.render404(w, r)
		return
	} else if err != nil {
		s.render500(w, r)
		return
	}
	http.Redirect(w, r, "/admin/share", http.StatusSeeOther)
}

func (s *Server) handleAdminSettings(w http.ResponseWriter, r *http.Request) {
	user, sid, ok := s.requireOwner(w, r)
	if !ok {
		return
	}
	v := s.adminView(w, r, user, sid)
	v.Body = "admin-settings-body"
	v.Title = "设置"
	v.Site["home_tags"] = strings.Join(parseTagsJSON(v.Site["home_tags"]), ", ")
	s.render(w, r, http.StatusOK, "admin-base", v)
}

func (s *Server) handleAdminSettingsSave(w http.ResponseWriter, r *http.Request) {
	user, sid, ok := s.requireOwner(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil || !s.checkCSRF(r, user, sid, "/admin/settings") {
		s.render403(w, r)
		return
	}
	keys := []string{"site_title", "site_subtitle", "site_description", "site_author", "site_since", "home_status", "site_url"}
	for _, key := range keys {
		value := strings.TrimSpace(r.FormValue(key))
		if key == "site_url" {
			value = strings.TrimRight(value, "/")
		}
		if err := s.store.SetSetting(r.Context(), key, value); err != nil {
			s.render500(w, r)
			return
		}
	}
	theme := r.FormValue("theme_today")
	if theme != "auto" && !validTheme(theme) {
		theme = "auto"
	}
	if err := s.store.SetSetting(r.Context(), "theme_today", theme); err != nil {
		s.render500(w, r)
		return
	}
	tags, err := tagsToJSON(r.FormValue("home_tags"), 10, 20)
	if err != nil {
		s.adminError(w, r, user, sid, "admin-settings-body", err.Error())
		return
	}
	if err := s.store.SetSetting(r.Context(), "home_tags", tags); err != nil {
		s.render500(w, r)
		return
	}
	current, next := r.FormValue("current_password"), r.FormValue("new_password")
	if current != "" || next != "" {
		if len(next) < 8 || !auth.CheckPassword(user.PasswordHash, current) {
			s.adminError(w, r, user, sid, "admin-settings-body", "改密码需要当前密码，新密码至少 8 位。")
			return
		}
		hash, err := auth.HashPassword(next)
		if err != nil {
			s.render500(w, r)
			return
		}
		if err := s.store.UpdatePassword(r.Context(), user.ID, hash, s.now().Unix()); err != nil {
			s.render500(w, r)
			return
		}
		if err := s.store.DeleteUserSessions(r.Context(), user.ID); err != nil {
			s.render500(w, r)
			return
		}
		http.SetCookie(w, s.sessionCookie(r, "", -1))
		http.Redirect(w, r, "/login/", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/admin/settings", http.StatusSeeOther)
}

func (s *Server) adminView(w http.ResponseWriter, r *http.Request, user *model.User, sid string) View {
	v := s.baseView(w, r, user, sid)
	return v
}

func (s *Server) attachSections(r *http.Request, v *View) {
	sections, err := s.store.ListSections(r.Context())
	if err != nil {
		return
	}
	for _, sec := range sections {
		v.Sections = append(v.Sections, sectionCardFrom(sec))
	}
}

func (s *Server) loadAdminPost(w http.ResponseWriter, r *http.Request) (model.Post, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		s.render404(w, r)
		return model.Post{}, false
	}
	p, err := s.store.PostByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		s.render404(w, r)
		return model.Post{}, false
	}
	if err != nil {
		s.render500(w, r)
		return model.Post{}, false
	}
	return p, true
}

func (s *Server) postFromForm(r *http.Request, user *model.User, id int64) (model.Post, error) {
	title := strings.TrimSpace(r.FormValue("title"))
	if title == "" || len([]rune(title)) > 200 {
		return model.Post{}, errField("标题不能空，也不要超过 200 字。")
	}
	slug := strings.TrimSpace(r.FormValue("slug"))
	if slug == "" {
		slug = slugify(title)
	}
	if !slugPattern.MatchString(slug) {
		return model.Post{}, errField("slug 只能是小写字母、数字和连字符。")
	}
	body := r.FormValue("body_md")
	if strings.TrimSpace(body) == "" {
		return model.Post{}, errField("正文不能空。")
	}
	summary := r.FormValue("summary")
	if len([]rune(summary)) > 500 {
		return model.Post{}, errField("摘要不要超过 500 字。")
	}
	tags, err := tagsToJSON(r.FormValue("tags"), 10, 30)
	if err != nil {
		return model.Post{}, err
	}
	published, err := parseWhen(r.FormValue("published_at"))
	if err != nil {
		return model.Post{}, err
	}
	status := oneOf(r.FormValue("status"), "draft", "draft", "published")
	if status == "published" && published == nil {
		now := s.now().Unix()
		published = &now
	}
	var cover *string
	if c := strings.TrimSpace(r.FormValue("cover")); c != "" {
		cover = &c
	}
	var author *int64
	if user != nil {
		author = &user.ID
	}
	now := s.now().Unix()
	return model.Post{
		ID: id, Slug: slug, Title: title, Summary: summary, BodyMD: body,
		Section:  orDefault(r.FormValue("section"), "notes"),
		AuthorID: author, Tags: tags, Cover: cover,
		Status:         status,
		Visibility:     oneOf(r.FormValue("visibility"), "public", "public", "private"),
		ReadingMinutes: render.ReadingMinutes(body),
		PublishedAt:    published,
		CreatedAt:      now, UpdatedAt: now,
	}, nil
}

func (s *Server) renderPostForm(w http.ResponseWriter, r *http.Request, user *model.User, sid string, id int64, msg string) {
	v := s.adminView(w, r, user, sid)
	v.Body = "admin-post-form-body"
	v.Title = "文章"
	v.Error = msg
	v.Form = formView{
		ID: id, Title: r.FormValue("title"), Slug: r.FormValue("slug"),
		Summary: r.FormValue("summary"), Body: r.FormValue("body_md"),
		Section: r.FormValue("section"), Tags: r.FormValue("tags"),
		Cover: r.FormValue("cover"), Status: r.FormValue("status"),
		Visibility: r.FormValue("visibility"), Published: r.FormValue("published_at"),
	}
	s.attachSections(r, &v)
	s.render(w, r, http.StatusBadRequest, "admin-base", v)
}

func (s *Server) adminError(w http.ResponseWriter, r *http.Request, user *model.User, sid, body, msg string) {
	v := s.adminView(w, r, user, sid)
	v.Body = body
	v.Title = "后台"
	v.Error = msg
	s.attachSections(r, &v)
	s.render(w, r, http.StatusBadRequest, "admin-base", v)
}

func formFromPost(p model.Post) formView {
	cover := ""
	if p.Cover != nil {
		cover = *p.Cover
	}
	published := ""
	if p.PublishedAt != nil {
		published = formatClock(*p.PublishedAt)
	}
	return formView{
		ID: p.ID, Title: p.Title, Slug: p.Slug, Summary: p.Summary, Body: p.BodyMD,
		Section: p.Section, Tags: strings.Join(parseTagsJSON(p.Tags), ", "),
		Cover: cover, Status: p.Status, Visibility: p.Visibility, Published: published,
	}
}

func oneOf(v, fallback string, allowed ...string) string {
	for _, a := range allowed {
		if v == a {
			return v
		}
	}
	return fallback
}

func orDefault(v, fallback string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return fallback
	}
	return v
}

func cut(v string, n int) string {
	r := []rune(strings.TrimSpace(v))
	if len(r) > n {
		return string(r[:n])
	}
	return string(r)
}

func slugify(title string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(title) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
			continue
		}
		if r == ' ' || r == '-' || r == '_' {
			if !prevDash && b.Len() > 0 {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "post"
	}
	return out
}

func validTargetKey(kind, key string) bool {
	prefix := kind + ":"
	if !strings.HasPrefix(key, prefix) || len(key) == len(prefix) {
		return false
	}
	rest := strings.TrimPrefix(key, prefix)
	switch kind {
	case "post":
		n, err := strconv.ParseInt(rest, 10, 64)
		return err == nil && n > 0
	default:
		return slugPattern.MatchString(rest) || strings.Contains(rest, "/")
	}
}
