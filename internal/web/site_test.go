package web

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mirage/internal/auth"
	"mirage/internal/model"
	"mirage/internal/store"
)

func newSite(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	if err := st.UpsertSection(context.Background(), model.Section{
		Slug: "notes", Title: "手记", Icon: "📓", Color: "#C26D7C",
		Visibility: "public", InNav: true, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	hash, err := auth.HashPassword("correct-horse")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateUser(context.Background(), model.User{
		Username: "owner", DisplayName: "Mirage", PasswordHash: hash,
		Role: "owner", Status: "active", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	pub := now
	if _, err := st.CreatePost(context.Background(), model.Post{
		Slug: "hello", Title: "公开的一篇", Summary: "摘要", BodyMD: "## 小标题\n\n正文",
		Section: "notes", Tags: `["Go"]`, Status: "published", Visibility: "public",
		ReadingMinutes: 1, PublishedAt: &pub, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreatePost(context.Background(), model.Post{
		Slug: "secret-draft", Title: "还没发", BodyMD: "草稿",
		Section: "notes", Tags: "[]", Status: "draft", Visibility: "public",
		ReadingMinutes: 1, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	srv, err := NewWith(Options{
		Logger: testLogger(), Store: st, Secret: []byte("test-secret"),
		SessionTTL: time.Hour, Dev: true, StaticDir: filepath.Join("..", "..", "static"),
		Now: func() time.Time { return time.Unix(now, 0) },
	})
	if err != nil {
		t.Fatal(err)
	}
	return srv, st
}

func TestHomeHidesDraftFromVisitor(t *testing.T) {
	srv, _ := newSite(t)
	addr := startServe(t, srv)

	resp, err := http.Get("http://" + addr + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	text := string(body)
	if !strings.Contains(text, "公开的一篇") || strings.Contains(text, "还没发") {
		t.Fatalf("首页内容不对: %s", text)
	}
	if strings.Contains(text, "theme-menu") {
		t.Fatal("访客页面不该出现配色入口")
	}

	draft, err := http.Get("http://" + addr + "/blog/secret-draft/")
	if err != nil {
		t.Fatal(err)
	}
	defer draft.Body.Close()
	if draft.StatusCode != http.StatusNotFound {
		t.Fatalf("草稿状态 = %d，想要 404", draft.StatusCode)
	}
}

func TestOwnerLoginSeesDraft(t *testing.T) {
	srv, _ := newSite(t)
	addr := startServe(t, srv)
	client := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}}

	loginPage, err := client.Get("http://" + addr + "/login/")
	if err != nil {
		t.Fatal(err)
	}
	defer loginPage.Body.Close()
	raw, _ := io.ReadAll(loginPage.Body)
	token := attr(string(raw), "csrf_token")
	if token == "" {
		t.Fatalf("登录页没有 csrf: %s", raw)
	}
	form := url.Values{}
	form.Set("username", "owner")
	form.Set("password", "correct-horse")
	form.Set("csrf_token", token)
	form.Set("next", "/blog/")
	req, _ := http.NewRequest(http.MethodPost, "http://"+addr+"/login/", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, c := range loginPage.Cookies() {
		req.AddCookie(c)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("登录状态 = %d", resp.StatusCode)
	}
	var session *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == "mirage_session" {
			session = c
		}
	}
	if session == nil {
		t.Fatal("登录后没有会话 Cookie")
	}

	blogReq, _ := http.NewRequest(http.MethodGet, "http://"+addr+"/blog/", nil)
	blogReq.AddCookie(session)
	blog, err := client.Do(blogReq)
	if err != nil {
		t.Fatal(err)
	}
	defer blog.Body.Close()
	body, _ := io.ReadAll(blog.Body)
	if !strings.Contains(string(body), "还没发") {
		t.Fatalf("站长列表里没有草稿: %s", body)
	}
}

func attr(html, name string) string {
	needle := `name="` + name + `" value="`
	i := strings.Index(html, needle)
	if i < 0 {
		return ""
	}
	rest := html[i+len(needle):]
	j := strings.Index(rest, `"`)
	if j < 0 {
		return ""
	}
	return rest[:j]
}
