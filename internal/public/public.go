package public

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/xml"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"regexp"
	"strings"
	"time"

	"kiettran.site/portfolio/internal/content"
	"kiettran.site/portfolio/internal/media"
)

//go:embed assets templates
var files embed.FS

var publicTemplates = template.Must(template.New("portfolio").Funcs(template.FuncMap{
	"markdown":   content.Markdown,
	"csv":        split,
	"contactURL": contactURL,
}).ParseFS(files, "templates/*.html"))

var assetRoot, staticAssets = assets()
var mediaID = regexp.MustCompile("^[0-9a-f]{32}$")

type server struct {
	store   *content.Store
	media   *media.Library
	baseURL string
}

func assets() (string, fs.FS) {
	static, err := fs.Sub(files, "assets")
	if err != nil {
		panic(err)
	}
	entries, err := fs.ReadDir(static, ".")
	if err != nil {
		panic(err)
	}
	hash := sha256.New()
	for _, entry := range entries {
		data, err := fs.ReadFile(static, entry.Name())
		if err != nil {
			panic(err)
		}
		hash.Write([]byte(entry.Name()))
		hash.Write(data)
	}
	return fmt.Sprintf("/assets/%x/", hash.Sum(nil)[:8]), static
}

func Register(mux *http.ServeMux, store *content.Store, baseURL string) {
	s := server{store: store, media: &media.Library{DB: store.DB}, baseURL: strings.TrimRight(baseURL, "/")}
	mux.Handle("GET "+assetRoot, http.StripPrefix(strings.TrimSuffix(assetRoot, "/"), http.HandlerFunc(s.asset)))
	mux.HandleFunc("GET /robots.txt", s.robots)
	mux.HandleFunc("GET /sitemap.xml", s.sitemap)
	for _, path := range standardPaths {
		mux.HandleFunc("GET "+path, s.page)
	}
	mux.HandleFunc("GET /projects/{slug}", s.page)
	mux.HandleFunc("GET /notes/{slug}", s.page)
	mux.HandleFunc("GET /", s.page)
}

var standardPaths = []string{
	"/about", "/projects", "/experience", "/skills", "/education", "/certifications",
	"/resume", "/contact", "/notes", "/privacy",
}

func (s server) asset(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" || strings.Contains(name, "/") {
		http.NotFound(w, r)
		return
	}
	if _, err := fs.Stat(staticAssets, name); err != nil {
		http.NotFound(w, r)
		return
	}
	if strings.HasSuffix(name, ".woff2") {
		w.Header().Set("Content-Type", "font/woff2")
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeFileFS(w, r, staticAssets, name)
}

func (s server) robots(w http.ResponseWriter, r *http.Request) {
	respond(w, r, http.StatusOK, "text/plain; charset=utf-8", []byte(
		"User-agent: *\nDisallow: /admin\nSitemap: "+s.baseURL+"/sitemap.xml\n"), false)
}

type sitemapURL struct {
	URL     string `xml:"loc"`
	Updated string `xml:"lastmod,omitempty"`
}

type urlSet struct {
	XMLName xml.Name     `xml:"urlset"`
	NS      string       `xml:"xmlns,attr"`
	URLs    []sitemapURL `xml:"url"`
}

func (s server) sitemap(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	settings, err := s.optional(ctx, "settings", "site")
	if err != nil {
		s.failed(w)
		return
	}
	set := urlSet{NS: "http://www.sitemaps.org/schemas/sitemap/0.9", URLs: []sitemapURL{{URL: s.baseURL + "/"}}}
	for _, path := range standardPaths {
		if path != "/notes" || settings.Fields["notes_enabled"] == "true" {
			set.URLs = append(set.URLs, sitemapURL{URL: s.baseURL + path})
		}
	}
	for _, kind := range []string{"projects", "notes"} {
		if kind == "notes" && settings.Fields["notes_enabled"] != "true" {
			continue
		}
		records, err := s.store.PublicIndex(ctx, kind)
		if err != nil {
			s.failed(w)
			return
		}
		for _, rec := range records {
			set.URLs = append(set.URLs, sitemapURL{URL: s.baseURL + "/" + kind + "/" + rec.Slug, Updated: rec.Updated.Format(time.DateOnly)})
		}
	}
	document, err := xml.Marshal(set)
	if err != nil {
		s.failed(w)
		return
	}
	respond(w, r, http.StatusOK, "application/xml; charset=utf-8", append([]byte(xml.Header), document...), false)
}

func Preview(w http.ResponseWriter, r *http.Request, store *content.Store, baseURL string, rec content.Record) {
	s := server{store: store, media: &media.Library{DB: store.DB}, baseURL: strings.TrimRight(baseURL, "/")}
	data, err := s.shell(r.Context(), "")
	if err != nil {
		s.failed(w)
		return
	}
	data.Preview = true
	data.Title = "Preview · " + rec.Title
	data.H1, data.Intro = rec.Title, rec.Summary
	data.Item = s.item(r.Context(), rec, true, nil)
	data.View = "preview"
	if rec.Kind == "projects" || rec.Kind == "notes" {
		data.View = "article"
	}
	s.render(w, r, http.StatusOK, data)
}

func (s server) page(w http.ResponseWriter, r *http.Request) {
	data, err := s.shell(r.Context(), r.URL.Path)
	if err != nil {
		s.failed(w)
		return
	}
	status, err := s.build(r, &data)
	if err != nil {
		s.failed(w)
		return
	}
	s.render(w, r, status, data)
}

func (s server) optional(ctx context.Context, kind, slug string) (content.Record, error) {
	rec, err := s.store.PublicOne(ctx, kind, slug)
	if errors.Is(err, content.ErrMissing) {
		return content.Record{}, nil
	}
	return rec, err
}

func (s server) failed(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	http.Error(w, "The portfolio is temporarily unavailable.", http.StatusServiceUnavailable)
}

func (s server) render(w http.ResponseWriter, r *http.Request, status int, data pageData) {
	var rendered bytes.Buffer
	if err := publicTemplates.ExecuteTemplate(&rendered, "layout", data); err != nil {
		s.failed(w)
		return
	}
	respond(w, r, status, "text/html; charset=utf-8", rendered.Bytes(), data.Preview)
}

func respond(w http.ResponseWriter, r *http.Request, status int, kind string, body []byte, private bool) {
	h := w.Header()
	h.Set("Content-Type", kind)
	h.Set("Cache-Control", "public, no-cache")
	if private || status != http.StatusOK {
		h.Set("Cache-Control", "private, no-store")
		h.Set("X-Robots-Tag", "noindex, nofollow")
	} else {
		tag := fmt.Sprintf("\"%x\"", sha256.Sum256(body))
		h.Set("ETag", tag)
		for _, value := range strings.Split(r.Header.Get("If-None-Match"), ",") {
			value = strings.TrimSpace(value)
			if value == "*" || strings.TrimPrefix(value, "W/") == tag {
				w.WriteHeader(http.StatusNotModified)
				return
			}
		}
	}
	h.Set("Content-Length", fmt.Sprint(len(body)))
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}
