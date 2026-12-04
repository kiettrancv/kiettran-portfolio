package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
	"kiettran.site/portfolio/internal/content"
)

var (
	ErrInvalid      = errors.New("invalid credentials or session")
	ErrRateLimited  = errors.New("too many authentication requests")
	usernamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
)

const (
	cookieName = "portfolio-session"
	saltSize   = 16
	keySize    = 32
	phcPrefix  = "$argon2id$v=19$m=32768,t=3,p=1$"

	loginWindow      = time.Minute
	loginClientLimit = 5
	loginGlobalLimit = 15
)

type Session struct {
	CSRF    string
	Expires time.Time
}

// RateLimitError reports the time until a login attempt may be admitted.
type RateLimitError struct {
	RetryAfter time.Duration
}

func (e *RateLimitError) Error() string { return ErrRateLimited.Error() }
func (e *RateLimitError) Unwrap() error { return ErrRateLimited }

type Service struct {
	db     *sql.DB
	ttl    time.Duration
	secure bool
	slots  chan struct{}
	limits limiter
}

func New(db *sql.DB, ttl time.Duration, secure bool) *Service {
	return &Service{db: db, ttl: ttl, secure: secure, slots: make(chan struct{}, 1)}
}

// SetOwner initializes or rotates the sole owner's credentials and revokes sessions atomically.
func SetOwner(ctx context.Context, db *sql.DB, username, password string) error {
	username = normalizeUser(username)
	if !usernamePattern.MatchString(username) {
		return errors.New("use 1 to 64 letters, digits, periods, hyphens or underscores for the username")
	}
	if !utf8.ValidString(password) || utf8.RuneCountInString(password) < 15 || len(password) > 1024 {
		return errors.New("use a password with at least 15 characters and at most 1024 bytes")
	}
	var salt [saltSize]byte
	if _, err := rand.Read(salt[:]); err != nil {
		return err
	}
	verifier := phcPrefix + base64.RawStdEncoding.EncodeToString(salt[:]) + "$" + base64.RawStdEncoding.EncodeToString(derive(password, salt[:]))
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO users(id,username,verifier,updated) VALUES(1,?,?,?)
		ON CONFLICT(id) DO UPDATE SET username=excluded.username,verifier=excluded.verifier,updated=excluded.updated`,
		username, verifier, time.Now().Unix()); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM sessions"); err != nil {
		return err
	}
	if err := content.Audit(ctx, tx, "security.owner_set", "owner"); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) Authenticate(ctx context.Context, username, password, clientKey string) (string, error) {
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		return "", &RateLimitError{RetryAfter: time.Second}
	}
	if retryAfter := s.limits.take(clientKey, time.Now()); retryAfter > 0 {
		return "", &RateLimitError{RetryAfter: retryAfter}
	}
	if len(password) > 1024 {
		return "", s.invalid(ctx)
	}
	var storedUser, verifier string
	err := s.db.QueryRowContext(ctx, "SELECT username,verifier FROM users WHERE id=1").Scan(&storedUser, &verifier)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	username = normalizeUser(username)
	validPassword := verify(password, verifier)
	if !usernamePattern.MatchString(username) || !validPassword || subtle.ConstantTimeCompare([]byte(storedUser), []byte(username)) != 1 {
		return "", s.invalid(ctx)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	now := time.Now()
	if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE expires<=? OR digest IN (SELECT digest FROM sessions ORDER BY expires DESC,digest LIMIT -1 OFFSET 49)", now.Unix()); err != nil {
		return "", err
	}
	token := rand.Text()
	digest := sha256.Sum256([]byte(token))
	result, err := tx.ExecContext(ctx, `INSERT INTO sessions(digest,user_id,csrf,expires)
		SELECT ?,id,?,? FROM users WHERE id=1 AND verifier=?`, digest[:], rand.Text(), now.Add(s.ttl).Unix(), verifier)
	if err != nil {
		return "", err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return "", err
	}
	if rows != 1 {
		return "", ErrInvalid
	}
	if err := content.Audit(ctx, tx, "auth.login", "owner"); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return token, nil
}

func (s *Service) invalid(ctx context.Context) error {
	if err := content.Audit(ctx, s.db, "auth.rejected", "owner"); err != nil {
		return err
	}
	return ErrInvalid
}

func (s *Service) Session(ctx context.Context, token string) (Session, error) {
	if !validToken(token) {
		return Session{}, ErrInvalid
	}
	digest := sha256.Sum256([]byte(token))
	var session Session
	var expires int64
	err := s.db.QueryRowContext(ctx, "SELECT csrf,expires FROM sessions WHERE digest=? AND expires>?", digest[:], time.Now().Unix()).Scan(&session.CSRF, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrInvalid
	}
	if err != nil {
		return Session{}, err
	}
	session.Expires = time.Unix(expires, 0).UTC()
	return session, nil
}

func (s *Service) Revoke(ctx context.Context, token string) error {
	if !validToken(token) {
		return nil
	}
	digest := sha256.Sum256([]byte(token))
	return s.revoke(ctx, "auth.logout", "DELETE FROM sessions WHERE digest=?", digest[:])
}

func (s *Service) RevokeAll(ctx context.Context) error {
	return s.revoke(ctx, "security.revoke_sessions", "DELETE FROM sessions")
}

func (s *Service) revoke(ctx context.Context, action, query string, args ...any) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return err
	}
	if err := content.Audit(ctx, tx, action, "owner"); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) Cookie(token string) *http.Cookie {
	return &http.Cookie{
		Name: cookieName, Value: token, Path: "/admin", MaxAge: int(s.ttl / time.Second),
		Secure: s.secure, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	}
}

func Token(r *http.Request) string {
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func normalizeUser(username string) string { return strings.ToLower(strings.TrimSpace(username)) }

func derive(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, 3, 32*1024, 1, keySize)
}

func verify(password, verifier string) bool {
	payload, known := strings.CutPrefix(verifier, phcPrefix)
	saltText, digestText, found := strings.Cut(payload, "$")
	// Invalid or absent verifiers still pay the same bounded derivation cost.
	var salt [saltSize]byte
	var expected [keySize]byte
	valid := known && found && len(saltText) == base64.RawStdEncoding.EncodedLen(saltSize) && len(digestText) == base64.RawStdEncoding.EncodedLen(keySize)
	if valid {
		n, saltErr := base64.RawStdEncoding.Strict().Decode(salt[:], []byte(saltText))
		m, digestErr := base64.RawStdEncoding.Strict().Decode(expected[:], []byte(digestText))
		valid = n == saltSize && m == keySize && saltErr == nil && digestErr == nil
	}
	match := subtle.ConstantTimeCompare(derive(password, salt[:]), expected[:]) == 1
	return valid && match
}

func validToken(token string) bool {
	// rand.Text uses unpadded base32 and guarantees at least 128 bits.
	if len(token) < 26 || len(token) > 64 {
		return false
	}
	for _, c := range token {
		if (c < 'A' || c > 'Z') && (c < '2' || c > '7') {
			return false
		}
	}
	return true
}

type loginAttempt struct {
	client  string
	expires time.Time
}

type limiter struct {
	mu       sync.Mutex
	attempts []loginAttempt
}

func (l *limiter) take(client string, now time.Time) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()

	expired := 0
	for _, attempt := range l.attempts {
		if attempt.expires.After(now) {
			break
		}
		expired++
	}
	l.attempts = slices.Delete(l.attempts, 0, expired)

	var retryAfter time.Duration
	if len(l.attempts) >= loginGlobalLimit {
		retryAfter = l.attempts[0].expires.Sub(now)
	}
	var clientExpiry time.Time
	clientAttempts := 0
	for _, attempt := range l.attempts {
		if attempt.client != client {
			continue
		}
		if clientAttempts == 0 {
			clientExpiry = attempt.expires
		}
		clientAttempts++
	}
	if clientAttempts >= loginClientLimit {
		retryAfter = max(retryAfter, clientExpiry.Sub(now))
	}
	if retryAfter > 0 {
		return retryAfter
	}

	l.attempts = append(l.attempts, loginAttempt{client: client, expires: now.Add(loginWindow)})
	return 0
}
