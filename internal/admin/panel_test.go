package admin

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"kiettran.site/portfolio/internal/auth"
	"kiettran.site/portfolio/internal/config"
	"kiettran.site/portfolio/internal/content"
	"kiettran.site/portfolio/internal/database"
	"kiettran.site/portfolio/internal/httpservice"
	"kiettran.site/portfolio/internal/media"
)

func TestLoginCSRFAndProtectedRoutes(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	cfg, err := config.Parse(func(key string) string {
		if key == "DATA_DIR" {
			return dir
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(ctx, filepath.Join(dir, "site.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	const user = "sample-owner"
	const password = "synthetic test password only"
	if err := auth.SetOwner(ctx, db, user, password); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := &content.Store{DB: db}
	library, err := media.New(db, cfg.MediaDir, cfg.MaxUpload)
	if err != nil {
		t.Fatal(err)
	}
	pub := http.NewServeMux()
	pub.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "public") })
	panel := New(cfg, store, library, log, func(w http.ResponseWriter, r *http.Request, rec content.Record) { io.WriteString(w, rec.Title) })
	panel.Mount(pub)
	server := httptest.NewServer(httpservice.Wrap(pub, log, false))
	defer server.Close()
	jar, _ := cookiejar.New(nil)
	client := server.Client()
	client.Jar = jar
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	var retryAfter string
	check := func(method, path string, form url.Values, want int) (string, string) {
		t.Helper()
		req, err := http.NewRequest(method, server.URL+path, strings.NewReader(form.Encode()))
		if err != nil {
			t.Fatal(err)
		}
		if method == http.MethodPost {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != want {
			t.Fatalf("%s %s got %d want %d: %s", method, path, res.StatusCode, want, body)
		}
		if strings.HasPrefix(path, "/admin/") && !strings.Contains(res.Header.Get("Cache-Control"), "no-store") {
			t.Fatal("admin response is cacheable")
		}
		retryAfter = res.Header.Get("Retry-After")
		return string(body), res.Header.Get("Location")
	}
	tokenPattern := regexp.MustCompile(`name="csrf" value="([^"]+)"`)
	csrf := func(body string) string {
		t.Helper()
		m := tokenPattern.FindStringSubmatch(body)
		if len(m) != 2 {
			t.Fatal("missing CSRF field")
		}
		return m[1]
	}
	check("GET", "/admin/dashboard", nil, 303)
	check("POST", "/admin/projects/save", nil, 401)
	body, _ := check("GET", "/admin/login", nil, 200)
	check("POST", "/admin/login", url.Values{"csrf": {csrf(body)}, "username": {user}, "password": {strings.Repeat("a", 12<<10)}}, 413)
	check("POST", "/admin/login", url.Values{"csrf": {"wrong"}}, 403)
	check("POST", "/admin/login", url.Values{"csrf": {csrf(body)}, "username": {user}, "password": {password}}, 303)
	check("GET", "/admin/dashboard", nil, 200)
	body, _ = check("GET", "/admin/new/projects", nil, 200)
	token := csrf(body)
	form := url.Values{"csrf": {token}, "title": {"Review-only fixture"}, "position": {"10"}, "enabled": {"1"}, "body": {"## Hello"}}
	_, edit := check("POST", "/admin/projects/save", form, 303)
	body, _ = check("GET", edit, nil, 200)
	if !strings.Contains(body, "Review-only fixture") || !strings.Contains(body, "<h2>Hello</h2>") {
		t.Fatal("editor did not show saved content")
	}
	check("GET", "/admin/preview/"+filepath.Base(edit), nil, 200)
	check("POST", "/admin/logout", url.Values{"csrf": {token}}, 303)
	check("GET", "/admin/preview/"+filepath.Base(edit), nil, 303)

	body, _ = check("GET", "/admin/login", nil, 200)
	for i := 0; i < 4; i++ {
		body, _ = check("POST", "/admin/login", url.Values{"csrf": {csrf(body)}, "username": {user}, "password": {"incorrect"}}, 401)
	}
	check("POST", "/admin/login", url.Values{"csrf": {csrf(body)}, "username": {user}, "password": {password}}, 429)
	if seconds, err := strconv.Atoi(retryAfter); err != nil || seconds < 1 || seconds > 60 {
		t.Fatalf("invalid Retry-After %q", retryAfter)
	}
	check("GET", "/admin/dashboard", nil, 303)
}

func TestLoginClientKey(t *testing.T) {
	p := &Panel{cfg: config.Config{Proxies: []netip.Prefix{netip.MustParsePrefix("172.21.0.1/32")}}}
	for _, tc := range []struct {
		name, remote, forwarded, want string
	}{
		{"ignore untrusted forwarding", "192.0.2.1:1234", "203.0.113.4", "192.0.2.1"},
		{"trusted proxy", "172.21.0.1:1234", "203.0.113.4", "203.0.113.4"},
		{"rightmost untrusted address", "172.21.0.1:1234", "192.0.2.10, 203.0.113.4, 172.21.0.1", "203.0.113.4"},
		{"malformed forwarded address", "172.21.0.1:1234", "203.0.113.4, bad", "172.21.0.1"},
		{"mapped IPv4", "[::ffff:192.0.2.1]:1234", "", "192.0.2.1"},
		{"IPv6 prefix", "[2001:db8:1:2::3]:1234", "", "2001:db8:1:2::/64"},
		{"same forwarded IPv6 prefix", "172.21.0.1:1234", "2001:db8:1:2::af", "2001:db8:1:2::/64"},
		{"different IPv6 prefix", "[2001:db8:1:3::3]:1234", "", "2001:db8:1:3::/64"},
		{"scoped IPv6 peer", "[fe80::a%eth0]:1234", "", "fe80::/64"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/admin/login", nil)
			req.RemoteAddr = tc.remote
			req.Header.Set("X-Forwarded-For", tc.forwarded)
			if got := p.clientKey(req); got != tc.want {
				t.Fatalf("client key %q, want %q", got, tc.want)
			}
		})
	}
}
