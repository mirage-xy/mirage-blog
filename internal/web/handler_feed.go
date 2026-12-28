package web

import (
	"encoding/json"
	"encoding/xml"
	"net/http"
	"time"

	"mirage/internal/store"
)

func (s *Server) handleRSS(w http.ResponseWriter, r *http.Request) {
	site := s.loadSettings(r)
	posts, err := s.store.ListPosts(r.Context(), store.ListPostsOptions{
		Status: "published", Visibility: "public", Page: 1, PerPage: 20,
	})
	if err != nil {
		s.render500(w, r)
		return
	}
	type item struct {
		Title   string   `xml:"title"`
		Link    string   `xml:"link"`
		GUID    string   `xml:"guid"`
		PubDate string   `xml:"pubDate"`
		Desc    string   `xml:"description"`
		Author  string   `xml:"author"`
		Cats    []string `xml:"category"`
	}
	type channel struct {
		XMLName xml.Name `xml:"channel"`
		Title   string   `xml:"title"`
		Link    string   `xml:"link"`
		Desc    string   `xml:"description"`
		Items   []item   `xml:"item"`
	}
	ch := channel{Title: site["site_title"], Link: site["site_url"], Desc: site["site_description"]}
	for _, p := range posts {
		pub := ""
		if p.PublishedAt != nil {
			pub = time.Unix(*p.PublishedAt, 0).UTC().Format(time.RFC1123Z)
		}
		ch.Items = append(ch.Items, item{
			Title: p.Title, Link: absolute(site["site_url"], "/blog/"+p.Slug+"/"),
			GUID: p.Slug, PubDate: pub, Desc: p.Summary, Author: site["site_author"],
			Cats: parseTagsJSON(p.Tags),
		})
	}
	w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write([]byte(xml.Header))
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	_ = enc.Encode(struct {
		XMLName xml.Name `xml:"rss"`
		Version string   `xml:"version,attr"`
		Channel channel  `xml:"channel"`
	}{Version: "2.0", Channel: ch})
}

func (s *Server) handleSitemap(w http.ResponseWriter, r *http.Request) {
	site := s.loadSettings(r)
	base := site["site_url"]
	var urls []string
	for _, p := range []string{"/", "/blog/", "/tags/", "/archive/", "/about/"} {
		urls = append(urls, absolute(base, p))
	}
	posts, err := s.store.ListPosts(r.Context(), store.ListPostsOptions{
		Status: "published", Visibility: "public", Page: 1, PerPage: 100,
	})
	if err != nil {
		s.render500(w, r)
		return
	}
	for _, p := range posts {
		urls = append(urls, absolute(base, "/blog/"+p.Slug+"/"))
	}
	sections, err := s.store.ListSections(r.Context())
	if err != nil {
		s.render500(w, r)
		return
	}
	for _, sec := range sections {
		if sec.Visibility != "public" || sec.Slug == "about" {
			continue
		}
		urls = append(urls, absolute(base, sectionHref(sec.Slug)))
		pages, err := s.store.ListSectionPages(r.Context(), sec.Slug, "public")
		if err != nil {
			continue
		}
		for _, page := range pages {
			urls = append(urls, absolute(base, "/"+sec.Slug+"/"+page.Slug+"/"))
		}
	}
	type loc struct {
		Loc string `xml:"loc"`
	}
	type set struct {
		XMLName xml.Name `xml:"urlset"`
		XMLNS   string   `xml:"xmlns,attr"`
		URLs    []loc    `xml:"url"`
	}
	out := set{XMLNS: "http://www.sitemaps.org/schemas/sitemap/0.9"}
	for _, u := range urls {
		out.URLs = append(out.URLs, loc{Loc: u})
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write([]byte(xml.Header))
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	_ = enc.Encode(out)
}

func (s *Server) handleRobots(w http.ResponseWriter, r *http.Request) {
	site := s.loadSettings(r)
	body := "User-agent: *\nAllow: /\nDisallow: /admin/\nDisallow: /s/\nSitemap: " +
		absolute(site["site_url"], "/sitemap.xml") + "\n"
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write([]byte(body))
}

func (s *Server) handleSearchIndex(w http.ResponseWriter, r *http.Request) {
	// 搜索索引只含公开已发布的文章，草稿和私密不进这份 JSON。
	posts, err := s.store.ListPosts(r.Context(), store.ListPostsOptions{
		Status: "published", Visibility: "public", Page: 1, PerPage: 100,
	})
	if err != nil {
		http.Error(w, "index failed", http.StatusInternalServerError)
		return
	}
	type row struct {
		Slug    string   `json:"slug"`
		Title   string   `json:"title"`
		Summary string   `json:"summary"`
		Text    string   `json:"text"`
		Tags    []string `json:"tags"`
	}
	var out []row
	for _, p := range posts {
		rendered, err := s.md.Render(p.BodyMD)
		text := p.BodyMD
		if err == nil {
			text = rendered.Plain
		}
		tags := parseTagsJSON(p.Tags)
		if tags == nil {
			tags = []string{}
		}
		out = append(out, row{Slug: p.Slug, Title: p.Title, Summary: p.Summary, Text: text, Tags: tags})
	}
	if out == nil {
		out = []row{}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_ = json.NewEncoder(w).Encode(out)
}
