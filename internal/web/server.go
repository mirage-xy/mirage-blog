// Package web 是 HTTP 层：路由、中间件、handler。
package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"mirage/internal/assets"
	"mirage/internal/render"
	"mirage/internal/store"
)

// shutdownTimeout 是优雅退出的上限：等在途请求做完，超时就强关。
const shutdownTimeout = 5 * time.Second

// Options 是组装 HTTP 服务需要的依赖。Store 为空时只提供 /healthz，给骨架测试用。
type Options struct {
	Addr       string
	Logger     *slog.Logger
	Store      *store.Store
	Secret     []byte
	SessionTTL time.Duration
	Dev        bool
	StaticDir  string
	Now        func() time.Time
}

// Server 持有 HTTP 服务。生命周期放在 Serve 里而不是 main 里，测试才能自己起 listener 验证退出。
type Server struct {
	httpServer *http.Server
	mux        *http.ServeMux
	logger     *slog.Logger
	store      *store.Store
	secret     []byte
	sessionTTL time.Duration
	dev        bool
	staticDir  string
	nowFn      func() time.Time
	tmpl       *template.Template
	md         *render.Markdown
	assets     *assets.Resolver
	shareTries *attemptLimiter
}

// New 组装只有 /healthz 的服务，保持骨架测试不用开数据库。
func New(addr string, logger *slog.Logger) *Server {
	s, err := NewWith(Options{Addr: addr, Logger: logger})
	if err != nil {
		panic(err)
	}
	return s
}

// NewWith 组装完整站点。有数据库却解析不了模板时返回错误，调用方拒绝启动。
func NewWith(opt Options) (*Server, error) {
	if opt.Logger == nil {
		opt.Logger = slog.Default()
	}
	if opt.SessionTTL <= 0 {
		opt.SessionTTL = 168 * time.Hour
	}
	if opt.StaticDir == "" {
		opt.StaticDir = "static"
	}
	s := &Server{
		mux:        http.NewServeMux(),
		logger:     opt.Logger,
		store:      opt.Store,
		secret:     opt.Secret,
		sessionTTL: opt.SessionTTL,
		dev:        opt.Dev,
		staticDir:  opt.StaticDir,
		nowFn:      opt.Now,
		md:         render.New(),
		shareTries: newAttemptLimiter(10, time.Hour),
	}
	manifest := opt.StaticDir + "/public/manifest.json"
	resolver, err := assets.New(opt.Dev, manifest)
	if err != nil {
		opt.Logger.Error("asset resolver", "err", err)
		resolver, _ = assets.New(true, "")
	}
	s.assets = resolver
	if opt.Store != nil {
		tmpl, err := parseTemplates(s.assets)
		if err != nil {
			return nil, err
		}
		s.tmpl = tmpl
	}
	s.routes()
	handler := chain(s.mux, s.recoverMW, s.logMW, s.securityMW)
	if s.dev {
		// /assets/ 不能注册进 ServeMux：它和 /{section}/{page}/ 会冲突。
		// 开发模式在进路由之前把静态文件接走，生产环境交给 Nginx。
		handler = s.staticFiles(handler)
	}
	s.httpServer = &http.Server{
		Addr:              opt.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	return s, nil
}

// routes 注册路由。具体路径放在通配路径前面，读起来不绕；
// Go 1.22 的 ServeMux 按最具体的模式匹配，顺序不影响结果。
func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.handleHealthz)
	if s.store == nil || s.tmpl == nil {
		return
	}
	s.mux.HandleFunc("GET /{$}", s.handleHome)
	// 末尾用 {$} 钉死整段路径。只写 /blog/ 会被当成前缀，和板块通配冲突。
	s.mux.HandleFunc("GET /blog/{$}", s.handleBlog)
	s.mux.HandleFunc("GET /blog/{slug}/{$}", s.handlePost)
	s.mux.HandleFunc("GET /tags/{$}", s.handleTags)
	s.mux.HandleFunc("GET /tags/{tag}/{$}", s.handleTag)
	s.mux.HandleFunc("GET /archive/{$}", s.handleArchive)
	s.mux.HandleFunc("GET /about/{$}", s.handleAbout)
	s.mux.HandleFunc("GET /search/{$}", s.handleSearch)
	s.mux.HandleFunc("GET /login/{$}", s.handleLoginGet)
	s.mux.HandleFunc("POST /login/{$}", s.handleLoginPost)
	s.mux.HandleFunc("POST /logout/{$}", s.handleLogout)
	s.mux.HandleFunc("GET /api/me", s.handleMe)
	s.mux.HandleFunc("GET /rss.xml", s.handleRSS)
	s.mux.HandleFunc("GET /sitemap.xml", s.handleSitemap)
	s.mux.HandleFunc("GET /robots.txt", s.handleRobots)
	s.mux.HandleFunc("GET /search-index.json", s.handleSearchIndex)
	s.mux.HandleFunc("GET /s/{token}", s.handleShareGet)
	s.mux.HandleFunc("POST /s/{token}", s.handleSharePost)
	s.mux.HandleFunc("GET /admin/{$}", s.handleAdminHome)
	s.mux.HandleFunc("GET /admin/posts", s.handleAdminPosts)
	s.mux.HandleFunc("GET /admin/posts/new", s.handleAdminPostNew)
	s.mux.HandleFunc("POST /admin/posts", s.handleAdminPostCreate)
	s.mux.HandleFunc("GET /admin/posts/{id}", s.handleAdminPostEdit)
	s.mux.HandleFunc("POST /admin/posts/{id}", s.handleAdminPostUpdate)
	s.mux.HandleFunc("POST /admin/posts/{id}/delete", s.handleAdminPostDelete)
	s.mux.HandleFunc("POST /admin/posts/{id}/publish", s.handleAdminPostPublish)
	s.mux.HandleFunc("GET /admin/sections", s.handleAdminSections)
	s.mux.HandleFunc("POST /admin/sections", s.handleAdminSectionSave)
	s.mux.HandleFunc("GET /admin/sections/{slug}/pages", s.handleAdminPages)
	s.mux.HandleFunc("POST /admin/sections/{slug}/pages", s.handleAdminPageSave)
	s.mux.HandleFunc("GET /admin/share", s.handleAdminShares)
	s.mux.HandleFunc("POST /admin/share", s.handleAdminShareCreate)
	s.mux.HandleFunc("POST /admin/share/{id}/revoke", s.handleAdminShareRevoke)
	s.mux.HandleFunc("GET /admin/settings", s.handleAdminSettings)
	s.mux.HandleFunc("POST /admin/settings", s.handleAdminSettingsSave)
	s.mux.HandleFunc("GET /{section}/{$}", s.handleSection)
	s.mux.HandleFunc("GET /{section}/{page}/{$}", s.handleSectionPage)
}

func (s *Server) staticFiles(next http.Handler) http.Handler {
	dir := s.staticDir + "/src"
	files := http.StripPrefix("/assets/", http.FileServer(http.Dir(dir)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/assets/") {
			files.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if err := json.NewEncoder(w).Encode(map[string]string{"status": "ok"}); err != nil {
		s.logger.Error("write healthz response", "err", err)
	}
}

// Serve 在 ln 上提供服务。ctx 取消后停止接收新请求，等在途请求做完再返回。
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	if s.store != nil {
		go s.purgeSessions(ctx)
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- s.httpServer.Serve(ln) }()

	select {
	case err := <-serveErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve: %w", err)
		}
		return nil
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := s.httpServer.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	s.logger.Info("server stopped")
	return nil
}

// purgeSessions 每小时清一次过期会话。登录时也会顺手清。
func (s *Server) purgeSessions(ctx context.Context) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.store.PurgeExpiredSessions(ctx, s.now().Unix()); err != nil && ctx.Err() == nil {
				s.logger.Error("purge sessions", "err", err)
			}
		}
	}
}
