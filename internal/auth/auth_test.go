package auth

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"kiettran.site/portfolio/internal/database"
)

func TestOwnerSessionLifecycle(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "auth.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	s := New(db, time.Hour, true)
	if _, err := s.Authenticate(ctx, "owner", "a synthetic password", "before"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unconfigured authentication = %v", err)
	}
	if err := SetOwner(ctx, db, "owner", "short"); err == nil {
		t.Fatal("short password accepted")
	}
	if err := SetOwner(ctx, db, "owner", "a synthetic password"); err != nil {
		t.Fatal(err)
	}
	login := func(password string) string {
		t.Helper()
		token, err := s.Authenticate(ctx, " Owner ", password, t.Name())
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	token := login("a synthetic password")
	session, err := s.Session(ctx, token)
	if err != nil || session.CSRF == "" || session.CSRF == token || !session.Expires.After(time.Now()) {
		t.Fatalf("invalid session: %v", err)
	}
	cookie := s.Cookie(token)
	if !cookie.Secure || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatal("incomplete session cookie controls")
	}
	req := httptest.NewRequest(http.MethodGet, "/admin/dashboard", nil)
	req.AddCookie(cookie)
	if Token(req) != token {
		t.Fatal("cookie token missing")
	}
	if err := s.Revoke(ctx, token); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Session(ctx, token); !errors.Is(err, ErrInvalid) {
		t.Fatalf("revoked session = %v", err)
	}
	token = login("a synthetic password")
	if err := SetOwner(ctx, db, "owner", "a rotated synthetic password"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Session(ctx, token); !errors.Is(err, ErrInvalid) {
		t.Fatalf("rotated session = %v", err)
	}
	if _, err := s.Authenticate(ctx, "owner", "a synthetic password", "old password"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("old password = %v", err)
	}
	token = login("a rotated synthetic password")
	digest := sha256.Sum256([]byte(token))
	if _, err := db.ExecContext(ctx, "UPDATE sessions SET expires=0 WHERE digest=?", digest[:]); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Session(ctx, token); !errors.Is(err, ErrInvalid) {
		t.Fatalf("expired session = %v", err)
	}
}

func TestLoginRateLimits(t *testing.T) {
	var l limiter
	now := time.Unix(1000, 0)
	admit := func(client string, when time.Time) {
		t.Helper()
		if got := l.take(client, when); got != 0 {
			t.Fatalf("admit %q: retry after %v", client, got)
		}
	}
	admit("same", now)
	for i := 1; i < loginClientLimit; i++ {
		admit("same", now.Add(10*time.Second))
	}
	if got := l.take("same", now.Add(59*time.Second)); got != time.Second {
		t.Fatalf("retry after %v, want 1s", got)
	}
	admit("another", now.Add(59*time.Second))
	admit("same", now.Add(time.Minute))
	if got := l.take("same", now.Add(time.Minute)); got != 10*time.Second {
		t.Fatalf("rolling window released more than one attempt: retry after %v", got)
	}
}

func TestGlobalLoginRateLimitAcrossSources(t *testing.T) {
	var l limiter
	now := time.Unix(2000, 0)
	for i := 0; i < loginGlobalLimit; i++ {
		when := now.Add(time.Duration(i) * time.Second)
		if got := l.take(strconv.Itoa(i), when); got != 0 {
			t.Fatalf("attempt %d prematurely blocked for %v", i, got)
		}
	}
	if got := l.take("new-source", now.Add(59*time.Second)); got != time.Second {
		t.Fatalf("global retry after %v, want 1s", got)
	}
	if got := l.take("new-source", now.Add(time.Minute)); got != 0 {
		t.Fatalf("expired slot not released for %v", got)
	}
	if got := l.take("another-source", now.Add(time.Minute)); got != time.Second {
		t.Fatalf("more than one global slot released: retry after %v", got)
	}
}
