package web

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"adediiji.uk/uos-pike-textile-dss/internal/money"
	"adediiji.uk/uos-pike-textile-dss/internal/service"
	"adediiji.uk/uos-pike-textile-dss/internal/user"
	"adediiji.uk/uos-pike-textile-dss/internal/utils"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static
var staticFS embed.FS

type Config struct {
	Secret []byte
	Secure bool
}

type Server struct {
	svc   *service.Service
	cfg   Config
	log   *slog.Logger
	pages map[string]*template.Template
	mux   *http.ServeMux
}

type crumb struct {
	Label string
	URL   string
}

type view struct {
	Title  string
	User   *user.User
	Crumbs []crumb
	Toast  string
	Body   any
}

func New(svc *service.Service, cfg Config) (*Server, error) {
	if len(cfg.Secret) < 16 {
		return nil, fmt.Errorf("web: session secret must be at least 16 bytes")
	}
	s := &Server{svc: svc, cfg: cfg, log: slog.Default(), pages: map[string]*template.Template{}, mux: http.NewServeMux()}
	if err := s.buildTemplates(); err != nil {
		return nil, err
	}
	s.routes()
	return s, nil
}

func (s *Server) Handler() http.Handler {
	var h http.Handler = s.mux
	h = http.NewCrossOriginProtection().Handler(h)
	return s.logRequests(h)
}

func (s *Server) routes() {
	static, _ := fs.Sub(staticFS, "static")
	s.mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { fmt.Fprintln(w, "ok") })
	s.mux.HandleFunc("GET /swatch.svg", s.swatchSVG)
	s.mux.HandleFunc("GET /strip.svg", s.stripSVG)

	s.mux.HandleFunc("GET /login", s.loginPage)
	s.mux.HandleFunc("POST /login", s.login)
	s.mux.HandleFunc("POST /logout", s.logout)
	s.mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/quotes", http.StatusSeeOther) })

	s.mux.HandleFunc("GET /quotes", s.auth(s.quoteList))
	s.mux.HandleFunc("POST /quotes", s.auth(s.quoteNew))
	s.mux.HandleFunc("GET /quotes/{id}", s.auth(s.quoteShow))
	s.mux.HandleFunc("POST /quotes/{id}", s.auth(s.quoteSave))
	s.mux.HandleFunc("GET /quotes/{id}/compare", s.auth(s.compare))
	s.mux.HandleFunc("POST /quotes/{id}/select", s.auth(s.selectOption))
	s.mux.HandleFunc("POST /quotes/{id}/approve", s.auth(s.approve))
	s.mux.HandleFunc("POST /quotes/{id}/issue", s.auth(s.issue))
	s.mux.HandleFunc("POST /quotes/{id}/respond", s.auth(s.respond))
	s.mux.HandleFunc("POST /quotes/{id}/revise", s.auth(s.revise))

	s.mux.HandleFunc("GET /api/colours", s.auth(s.apiColours))
	s.mux.HandleFunc("POST /api/quotes/{id}/check", s.auth(s.apiCheck))
	s.mux.HandleFunc("GET /api/quotes/{id}/evaluation", s.auth(s.apiEvaluation))
}

var toasts = map[string]string{
	"saved":    "Draft saved.",
	"issued":   "Quote issued.",
	"accepted": "Quote marked as accepted.",
	"rejected": "Quote marked as rejected.",
	"approved": "Margin approved. The designer can now issue the quote.",
}

func (svr *Server) render(w http.ResponseWriter, r *http.Request, name string, status int, view view) {
	if view.User == nil {
		view.User = userFrom(r.Context())
	}
	if view.Toast == "" {
		view.Toast = toasts[r.URL.Query().Get("f")]
	}
	t, ok := svr.pages[name]
	if !ok {
		http.Error(w, "missing template "+name, http.StatusInternalServerError)
		return
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "layout", view); err != nil {
		svr.log.Error("render", "template", name, "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, status int, msg string) {
	s.render(w, r, "error.html", status, view{Title: "Problem", Body: struct {
		Status  int
		Message string
	}{status, msg}})
}

func (svr *Server) buildTemplates() error {
	funcs := template.FuncMap{
		"money":  func(p money.Pence) string { return p.String() },
		"moneyi": func(v int64) string { return money.Pence(v).String() },
		"neg":    func(p money.Pence) money.Pence { return -p },
		"date": func(t time.Time) string {
			if t.IsZero() {
				return ""
			}
			return t.Format(utils.DateFmt)
		},
		"iso": func(t time.Time) string {
			if t.IsZero() {
				return ""
			}
			return t.Format("2006-01-02")
		},
		"pct":   func(bps int64) string { return fmt.Sprintf("%.1f%%", float64(bps)/100) },
		"kg":    func(v float64) string { return fmt.Sprintf("%.2f kg", v) },
		"inc":   func(i int) int { return i + 1 },
		"upper": strings.ToUpper,
		"sub":   func(a, b int) int { return a - b },
		"pickData": func(v compareView, c cardView) pick {
			return pick{Card: c, QuoteID: v.Q.ID, CanSelect: v.CanSelect, Breakdown: v.ShowBreakdown, Suggestions: v.ShowSuggestions, Mode: v.Mode}
		},
	}
	entries, err := fs.Glob(templateFS, "templates/*.html")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := strings.TrimPrefix(entry, "templates/")
		if name == "layout.html" {
			continue
		}
		t, err := template.New(name).Funcs(funcs).ParseFS(templateFS, "templates/layout.html", entry)
		if err != nil {
			return fmt.Errorf("web: %s: %w", name, err)
		}
		svr.pages[name] = t
	}
	return nil
}

type ctxKey struct{}

func userFrom(ctx context.Context) *user.User {
	u, _ := ctx.Value(ctxKey{}).(*user.User)
	return u
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: 200}
		next.ServeHTTP(sw, r)
		if strings.HasPrefix(r.URL.Path, "/static/") {
			return
		}
		attrs := []any{"method", r.Method, "path", r.URL.Path, "status", sw.status, "ms", time.Since(start).Milliseconds()}
		if u := userFrom(r.Context()); u != nil {
			attrs = append(attrs, "user", u.ID, "role", u.Role)
		}
		s.log.Info("request", attrs...)
	})
}
