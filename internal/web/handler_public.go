package web

import (
	"errors"
	"html/template"
	"net/http"
	"sort"

	"mirage/internal/model"
	"mirage/internal/perm"
	"mirage/internal/render"
	"mirage/internal/store"
)

func (s *Server) handleHome(w http.ResponseWriter, r *http.Request) {
	user, sid := s.currentUser(r)
	v := s.baseView(w, r, user, sid)
	v.Body = "home-body"
	v.Title = v.Site["site_title"]
	v.Description = v.Site["site_description"]

	status, vis := perm.ReadFilter(user)
	sections, err := s.store.ListSections(r.Context())
	if err != nil {
		s.logger.Error("home sections", "err", err)
		s.render500(w, r)
		return
	}
	for _, sec := range sections {
		if !perm.Can(user, perm.ActionRead, perm.SectionResource(sec)) {
			continue
		}
		v.Sections = append(v.Sections, sectionCardFrom(sec))
	}
	posts, err := s.store.ListPosts(r.Context(), store.ListPostsOptions{
		Status: status, Visibility: vis, Page: 1, PerPage: 5,
	})
	if err != nil {
		s.logger.Error("home posts", "err", err)
		s.render500(w, r)
		return
	}
	titles := s.sectionTitles(r)
	if len(posts) > 0 && posts[0].PublishedAt != nil {
		v.Freshness = relativeFrom(s.now(), *posts[0].PublishedAt)
	}
	for _, p := range posts {
		card := s.postCard(p, titles)
		if user != nil {
			card.Draft = p.Status != "published"
			card.Private = p.Visibility != "public"
		}
		v.Posts = append(v.Posts, card)
	}
	v.Tags = tagCounts(postsAll(s, r, status, vis))
	s.render(w, r, http.StatusOK, "base", v)
}

func postsAll(s *Server, r *http.Request, status, vis string) []model.Post {
	posts, err := s.store.ListPosts(r.Context(), store.ListPostsOptions{
		Status: status, Visibility: vis, Page: 1, PerPage: 100,
	})
	if err != nil {
		return nil
	}
	return posts
}

func (s *Server) handleBlog(w http.ResponseWriter, r *http.Request) {
	user, sid := s.currentUser(r)
	status, vis := perm.ReadFilter(user)
	page, perPage := queryPage(r)
	posts, err := s.store.ListPosts(r.Context(), store.ListPostsOptions{
		Status: status, Visibility: vis, Page: page, PerPage: perPage,
	})
	if err != nil {
		s.logger.Error("blog", "err", err)
		s.render500(w, r)
		return
	}
	total, err := s.store.CountPosts(r.Context(), store.ListPostsOptions{Status: status, Visibility: vis})
	if err != nil {
		s.logger.Error("blog count", "err", err)
		s.render500(w, r)
		return
	}
	v := s.baseView(w, r, user, sid)
	v.Body = "list-body"
	v.Title = "手记"
	titles := s.sectionTitles(r)
	for _, p := range posts {
		v.Posts = append(v.Posts, s.postCard(p, titles))
	}
	v.Pager = newPager(page, perPage, total, "/blog/")
	s.render(w, r, http.StatusOK, "base", v)
}

func (s *Server) handlePost(w http.ResponseWriter, r *http.Request) {
	user, sid := s.currentUser(r)
	slug := r.PathValue("slug")
	p, err := s.store.PostBySlug(r.Context(), slug)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.render404(w, r)
			return
		}
		s.logger.Error("post", "err", err)
		s.render500(w, r)
		return
	}
	if !perm.Can(user, perm.ActionRead, perm.PostResource(p)) {
		s.render404(w, r)
		return
	}
	rendered, err := s.md.Render(p.BodyMD)
	if err != nil {
		s.logger.Error("render post", "err", err)
		s.render500(w, r)
		return
	}
	titles := s.sectionTitles(r)
	card := s.postCard(p, titles)
	card.Date = formatDate(p.PublishedAt)
	view := postView{
		postCard: card,
		HTML:     template.HTML(rendered.HTML),
		TOC:      toTOC(rendered.TOC),
		ID:       p.ID,
		EditURL:  "/admin/posts/" + itoa(p.ID),
	}
	if p.Cover != nil {
		view.Cover = *p.Cover
	}
	if newer, older, err := s.store.AdjacentPosts(r.Context(), p); err == nil {
		if newer != nil {
			c := s.postCard(*newer, titles)
			view.Prev = &c
		}
		if older != nil {
			c := s.postCard(*older, titles)
			view.Next = &c
		}
	}
	v := s.baseView(w, r, user, sid)
	v.Body = "post-body"
	v.Title = p.Title
	v.Description = p.Summary
	v.Post = &view
	v.ShowTools = perm.Can(user, perm.ActionWrite, perm.PostResource(p))
	s.render(w, r, http.StatusOK, "base", v)
}

func (s *Server) handleSection(w http.ResponseWriter, r *http.Request) {
	s.renderSection(w, r, r.PathValue("section"))
}

func (s *Server) handleAbout(w http.ResponseWriter, r *http.Request) {
	s.renderSection(w, r, "about")
}

func (s *Server) renderSection(w http.ResponseWriter, r *http.Request, slug string) {
	user, sid := s.currentUser(r)
	sec, err := s.store.SectionBySlug(r.Context(), slug)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.render404(w, r)
			return
		}
		s.logger.Error("section", "err", err)
		s.render500(w, r)
		return
	}
	if !perm.Can(user, perm.ActionRead, perm.SectionResource(sec)) {
		s.render404(w, r)
		return
	}
	rendered, err := s.md.Render(sec.IntroMD)
	if err != nil {
		s.logger.Error("render section", "err", err)
		s.render500(w, r)
		return
	}
	_, pageVis := perm.ReadFilter(user)
	pages, err := s.store.ListSectionPages(r.Context(), slug, pageVis)
	if err != nil {
		s.logger.Error("section pages", "err", err)
		s.render500(w, r)
		return
	}
	status, vis := perm.ReadFilter(user)
	posts, err := s.store.ListPosts(r.Context(), store.ListPostsOptions{
		Section: slug, Status: status, Visibility: vis, Page: 1, PerPage: 50,
	})
	if err != nil {
		s.logger.Error("section posts", "err", err)
		s.render500(w, r)
		return
	}
	sv := sectionView{sectionCard: sectionCardFrom(sec), HTML: template.HTML(rendered.HTML), Pages: pages}
	if sec.Cover != nil {
		sv.Cover = *sec.Cover
	}
	titles := s.sectionTitles(r)
	for _, p := range posts {
		sv.Posts = append(sv.Posts, s.postCard(p, titles))
	}
	v := s.baseView(w, r, user, sid)
	v.Body = "section-body"
	v.Title = sec.Title
	v.Description = sec.Summary
	v.Section = &sv
	v.ShowTools = perm.Can(user, perm.ActionAdmin, perm.SectionResource(sec))
	s.render(w, r, http.StatusOK, "base", v)
}

func (s *Server) handleSectionPage(w http.ResponseWriter, r *http.Request) {
	user, sid := s.currentUser(r)
	section := r.PathValue("section")
	slug := r.PathValue("page")
	sec, err := s.store.SectionBySlug(r.Context(), section)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.render404(w, r)
			return
		}
		s.logger.Error("section page parent", "err", err)
		s.render500(w, r)
		return
	}
	if !perm.Can(user, perm.ActionRead, perm.SectionResource(sec)) {
		s.render404(w, r)
		return
	}
	p, err := s.store.SectionPage(r.Context(), section, slug)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.render404(w, r)
			return
		}
		s.logger.Error("section page", "err", err)
		s.render500(w, r)
		return
	}
	if !perm.Can(user, perm.ActionRead, perm.PageResource(p)) {
		s.render404(w, r)
		return
	}
	rendered, err := s.md.Render(p.BodyMD)
	if err != nil {
		s.logger.Error("render page", "err", err)
		s.render500(w, r)
		return
	}
	v := s.baseView(w, r, user, sid)
	v.Body = "page-body"
	v.Title = p.Title
	v.Description = p.Summary
	v.Page = &pageView{
		Title:   p.Title,
		Summary: p.Summary,
		HTML:    template.HTML(rendered.HTML),
		Section: sectionCardFrom(sec),
	}
	s.render(w, r, http.StatusOK, "base", v)
}

func (s *Server) handleTags(w http.ResponseWriter, r *http.Request) {
	user, sid := s.currentUser(r)
	status, vis := perm.ReadFilter(user)
	v := s.baseView(w, r, user, sid)
	v.Body = "tags-body"
	v.Title = "标签"
	v.Tags = tagCounts(postsAll(s, r, status, vis))
	s.render(w, r, http.StatusOK, "base", v)
}

func (s *Server) handleTag(w http.ResponseWriter, r *http.Request) {
	user, sid := s.currentUser(r)
	tag := r.PathValue("tag")
	status, vis := perm.ReadFilter(user)
	page, perPage := queryPage(r)
	posts, total, err := s.store.ListPostsByTag(r.Context(), tag, status, vis, page, perPage)
	if err != nil {
		s.logger.Error("tag", "err", err)
		s.render500(w, r)
		return
	}
	v := s.baseView(w, r, user, sid)
	v.Body = "list-body"
	v.Title = tag
	titles := s.sectionTitles(r)
	for _, p := range posts {
		v.Posts = append(v.Posts, s.postCard(p, titles))
	}
	v.Pager = newPager(page, perPage, total, "/tags/"+tag+"/")
	s.render(w, r, http.StatusOK, "base", v)
}

func (s *Server) handleArchive(w http.ResponseWriter, r *http.Request) {
	user, sid := s.currentUser(r)
	status, vis := perm.ReadFilter(user)
	posts, err := s.store.ListPosts(r.Context(), store.ListPostsOptions{
		Status: status, Visibility: vis, Page: 1, PerPage: 100,
	})
	if err != nil {
		s.logger.Error("archive", "err", err)
		s.render500(w, r)
		return
	}
	titles := s.sectionTitles(r)
	groups := map[string]*archiveGroup{}
	var order []string
	for _, p := range posts {
		label := "未标日期"
		if p.PublishedAt != nil {
			label = formatYearMonth(*p.PublishedAt)
		}
		g, ok := groups[label]
		if !ok {
			g = &archiveGroup{Label: label}
			groups[label] = g
			order = append(order, label)
		}
		g.Posts = append(g.Posts, s.postCard(p, titles))
	}
	v := s.baseView(w, r, user, sid)
	v.Body = "archive-body"
	v.Title = "归档"
	for _, label := range order {
		v.Archive = append(v.Archive, *groups[label])
	}
	s.render(w, r, http.StatusOK, "base", v)
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	user, sid := s.currentUser(r)
	v := s.baseView(w, r, user, sid)
	v.Body = "search-body"
	v.Title = "搜索"
	s.render(w, r, http.StatusOK, "base", v)
}

func sectionCardFrom(sec model.Section) sectionCard {
	return sectionCard{
		Slug:       sec.Slug,
		Title:      sec.Title,
		Icon:       sec.Icon,
		Summary:    sec.Summary,
		Color:      sec.Color,
		RGB:        hexRGB(sec.Color),
		CountLabel: sec.CountLabel,
		Href:       sectionHref(sec.Slug),
		Private:    sec.Visibility != "public",
	}
}

func toTOC(in []render.Heading) templateTOC {
	var items []tocItem
	for _, h := range in {
		item := tocItem{ID: h.ID, Text: h.Text}
		for _, c := range h.Children {
			item.Children = append(item.Children, tocItem{ID: c.ID, Text: c.Text})
		}
		items = append(items, item)
	}
	return templateTOC{Items: items}
}

func tagCounts(posts []model.Post) []tagCount {
	counts := map[string]int{}
	for _, p := range posts {
		if p.Status != "published" || p.Visibility != "public" {
			continue
		}
		for _, tag := range parseTagsJSON(p.Tags) {
			counts[tag]++
		}
	}
	var out []tagCount
	for name, n := range counts {
		out = append(out, tagCount{Name: name, Count: n})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count == out[j].Count {
			return out[i].Name < out[j].Name
		}
		return out[i].Count > out[j].Count
	})
	return out
}

func formatYearMonth(ts int64) string {
	return timeUnix(ts).Format("2006-01")
}

func itoa(n int64) string {
	return strconvFormat(n)
}
