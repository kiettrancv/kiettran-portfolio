package admin

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"errors"
	"html/template"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"kiettran.site/portfolio/internal/auth"
	"kiettran.site/portfolio/internal/config"
	"kiettran.site/portfolio/internal/content"
	"kiettran.site/portfolio/internal/media"
)

//go:embed templates/*.html assets/*
var files embed.FS

type Panel struct {
	Mux         *http.ServeMux
	cfg         config.Config
	store       *content.Store
	auth        *auth.Service
	media       *media.Library
	log         *slog.Logger
	preview     func(http.ResponseWriter, *http.Request, content.Record)
	uploadSlots chan struct{}
}

type contextKey uint8

const sessionKey contextKey = 1
const loginCSRF = "portfolio-login-csrf"

func CSRF(r *http.Request) string {
	session, _ := r.Context().Value(sessionKey).(auth.Session)
	return session.CSRF
}

func New(cfg config.Config, store *content.Store, library *media.Library, logger *slog.Logger, preview func(http.ResponseWriter, *http.Request, content.Record)) *Panel {
	p := &Panel{Mux: http.NewServeMux(), cfg: cfg, store: store, auth: auth.New(store.DB, cfg.SessionTTL, cfg.Secure), media: library, log: logger, preview: preview, uploadSlots: make(chan struct{}, 1)}
	p.routes()
	return p
}

func (p *Panel) Mount(mux *http.ServeMux) {
	mux.Handle("GET /admin", p)
	mux.Handle("GET /admin/", p)
	mux.Handle("POST /admin/", p)
	assets, err := fs.Sub(files, "assets")
	if err != nil {
		panic(err)
	}
	mux.Handle("GET /cms-assets/", http.StripPrefix("/cms-assets/", http.FileServerFS(assets)))
}

func (p *Panel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow, noarchive")
	login := r.URL.Path == "/admin/login"
	var token string
	if !login {
		session, err := p.auth.Session(r.Context(), auth.Token(r))
		if err != nil {
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
				return
			}
			http.Error(w, "Sign in required.", http.StatusUnauthorized)
			return
		}
		token = session.CSRF
		r = r.WithContext(context.WithValue(r.Context(), sessionKey, session))
	}
	if r.Method == http.MethodPost {
		limit := int64(3 << 20)
		if login {
			// Allow a maximally percent-encoded credential and the CSRF field.
			limit = 8 << 10
		}
		multipart := strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data")
		if multipart {
			if r.URL.Path != "/admin/imports" && r.URL.Path != "/admin/media/upload" {
				http.Error(w, "This form does not accept files.", http.StatusUnsupportedMediaType)
				return
			}
			select {
			case p.uploadSlots <- struct{}{}:
				defer func() { <-p.uploadSlots }()
			default:
				http.Error(w, "An upload is in progress. Try again soon.", http.StatusServiceUnavailable)
				return
			}
			limit = p.cfg.MaxUpload*4 + (2 << 20)
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		var err error
		if multipart {
			err = r.ParseMultipartForm(1 << 20)
			if r.MultipartForm != nil {
				defer r.MultipartForm.RemoveAll()
			}
		} else {
			err = r.ParseForm()
		}
		if err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				http.Error(w, "Upload exceeds the request limit.", http.StatusRequestEntityTooLarge)
				return
			}
			http.Error(w, "Invalid form data.", http.StatusBadRequest)
			return
		}
		if login {
			if c, err := r.Cookie(loginCSRF); err == nil {
				token = c.Value
			}
		}
		if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(r.PostForm.Get("csrf"))) != 1 {
			p.RenderMessage(w, r, http.StatusForbidden, "Form expired", "Reload the page and submit the form again.")
			return
		}
	}
	p.Mux.ServeHTTP(w, r)
}

func (p *Panel) routes() {
	p.Mux.HandleFunc("GET /admin", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/admin/dashboard", http.StatusSeeOther)
	})
	p.Mux.HandleFunc("GET /admin/login", func(w http.ResponseWriter, r *http.Request) { p.renderLogin(w, r, http.StatusOK, "") })
	p.Mux.HandleFunc("POST /admin/login", p.login)
	p.Mux.HandleFunc("POST /admin/logout", p.logout)
	p.Mux.HandleFunc("GET /admin/dashboard", p.dashboard)
	p.Mux.HandleFunc("GET /admin/{kind}", p.entries)
	p.Mux.HandleFunc("GET /admin/new/{kind}", p.newRecord)
	p.Mux.HandleFunc("GET /admin/edit/{kind}/{id}", p.edit)
	p.Mux.HandleFunc("POST /admin/{kind}/save", p.save)
	p.Mux.HandleFunc("GET /admin/preview/{id}", p.previewRecord)
	p.Mux.HandleFunc("POST /admin/markdown-preview", p.markdown)
	p.Mux.HandleFunc("POST /admin/record-action/{kind}/{id}", p.action)
	p.Mux.HandleFunc("POST /admin/bulk/{kind}/publication", p.bulk)
	p.Mux.HandleFunc("GET /admin/revisions", p.revisions)
	p.Mux.HandleFunc("GET /admin/revisions/{id}", p.previewRevision)
	p.Mux.HandleFunc("POST /admin/revisions/{id}/restore", p.restore)
	p.Mux.HandleFunc("GET /admin/media", p.mediaList)
	p.Mux.HandleFunc("POST /admin/media/upload", p.mediaUpload)
	p.Mux.HandleFunc("GET /admin/media/{id}/file", func(w http.ResponseWriter, r *http.Request) { p.media.Serve(w, r, r.PathValue("id"), false) })
	p.Mux.HandleFunc("POST /admin/media/{id}/update", p.mediaUpdate)
	p.Mux.HandleFunc("GET /admin/security", p.security)
	p.Mux.HandleFunc("POST /admin/security/revoke", p.revoke)
	p.Mux.HandleFunc("GET /admin/backups", p.backups)
}

func (p *Panel) renderLogin(w http.ResponseWriter, r *http.Request, status int, message string) {
	token := rand.Text()
	http.SetCookie(w, &http.Cookie{Name: loginCSRF, Value: token, Path: "/admin/login", MaxAge: 600, Secure: p.cfg.Secure, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	p.renderShell(w, r, status, "Sign in", token, true, p.fragment("login", struct{ Token, Message string }{token, message}))
}

func (p *Panel) login(w http.ResponseWriter, r *http.Request) {
	token, err := p.auth.Authenticate(r.Context(), r.PostForm.Get("username"), r.PostForm.Get("password"), p.clientKey(r))
	if err != nil {
		if limited, ok := errors.AsType[*auth.RateLimitError](err); ok {
			seconds := int((limited.RetryAfter + time.Second - 1) / time.Second)
			w.Header().Set("Retry-After", strconv.Itoa(seconds))
			p.renderLogin(w, r, http.StatusTooManyRequests, "Too many sign-in attempts. Wait and try again.")
			return
		}
		p.renderLogin(w, r, http.StatusUnauthorized, "The username or password is incorrect.")
		return
	}
	http.SetCookie(w, p.auth.Cookie(token))
	http.SetCookie(w, &http.Cookie{Name: loginCSRF, Path: "/admin/login", MaxAge: -1, Secure: p.cfg.Secure, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	http.Redirect(w, r, "/admin/dashboard", http.StatusSeeOther)
}

func (p *Panel) logout(w http.ResponseWriter, r *http.Request) {
	if err := p.auth.Revoke(r.Context(), auth.Token(r)); err != nil {
		p.failed(w, r, err)
		return
	}
	cookie := p.auth.Cookie("")
	cookie.MaxAge = -1
	http.SetCookie(w, cookie)
	http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
}

func (p *Panel) revoke(w http.ResponseWriter, r *http.Request) {
	if err := p.auth.RevokeAll(r.Context()); err != nil {
		p.failed(w, r, err)
		return
	}
	cookie := p.auth.Cookie("")
	cookie.MaxAge = -1
	http.SetCookie(w, cookie)
	http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
}

func (p *Panel) clientKey(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return "unknown"
	}
	trusted := func(ip netip.Addr) bool {
		for _, prefix := range p.cfg.Proxies {
			if prefix.Contains(ip.Unmap().WithZone("")) {
				return true
			}
		}
		return false
	}
	if trusted(addr) {
		chain := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
		for i := len(chain) - 1; i >= 0; i-- {
			hop, err := netip.ParseAddr(strings.TrimSpace(chain[i]))
			if err != nil {
				break
			}
			addr = hop
			if !trusted(addr) {
				break
			}
		}
	}
	addr = addr.Unmap().WithZone("")
	if addr.Is6() {
		return netip.PrefixFrom(addr, 64).Masked().String()
	}
	return addr.String()
}

var templates = template.Must(template.New("admin").Funcs(template.FuncMap{
	"day":  func(t interface{ Format(string) string }) string { return t.Format("2006-01-02") },
	"size": func(size int64) string { return strconv.FormatInt((size+1023)/1024, 10) + " KiB" },
}).ParseFS(files, "templates/*.html"))

func (p *Panel) fragment(name string, data any) template.HTML {
	var buf bytes.Buffer
	if err := templates.ExecuteTemplate(&buf, name, data); err != nil {
		p.log.Error("admin template failed", "template", name, "error", err)
		return "<p>Could not render this view.</p>"
	}
	return template.HTML(buf.String())
}

func (p *Panel) render(w http.ResponseWriter, r *http.Request, status int, title, name string, data any) {
	p.Render(w, r, status, title, p.fragment(name, data))
}

func (p *Panel) Render(w http.ResponseWriter, r *http.Request, status int, title string, body template.HTML) {
	p.renderShell(w, r, status, title, CSRF(r), false, body)
}

func (p *Panel) RenderMessage(w http.ResponseWriter, r *http.Request, status int, title, message string) {
	p.render(w, r, status, title, "message", message)
}

func (p *Panel) renderShell(w http.ResponseWriter, r *http.Request, status int, title, csrf string, login bool, body template.HTML) {
	active := strings.Split(strings.TrimPrefix(r.URL.Path, "/admin/"), "/")[0]
	var buf bytes.Buffer
	err := templates.ExecuteTemplate(&buf, "shell", struct {
		Title, CSRF, Active string
		Login               bool
		Body                template.HTML
	}{title, csrf, active, login, body})
	if err != nil {
		http.Error(w, "Could not render this view.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	w.Write(buf.Bytes())
}

func (p *Panel) failed(w http.ResponseWriter, r *http.Request, err error) {
	p.log.Error("admin operation failed", "error", err)
	p.RenderMessage(w, r, http.StatusInternalServerError, "Operation failed", "The operation could not be completed. Check the application log for details.")
}

func (p *Panel) backups(w http.ResponseWriter, r *http.Request) {
	p.render(w, r, http.StatusOK, "Backups", "backups", p.backupFiles())
}

func (p *Panel) backupFiles() []string {
	files, _ := os.ReadDir(p.cfg.BackupDir)
	var archives []string
	for _, entry := range files {
		if !entry.IsDir() && (strings.HasSuffix(entry.Name(), ".tar.gz") || strings.HasSuffix(entry.Name(), ".tgz")) {
			archives = append(archives, filepath.Base(entry.Name()))
		}
	}
	return archives
}
