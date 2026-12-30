package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"

	"money/internal/crypto"
	"money/internal/domain"
	"money/internal/store"
)

const (
	SessionCookieName = "money_session"
	SessionTTL        = 30 * 24 * time.Hour

	argonTime    uint32 = 1
	argonMemory  uint32 = 64 * 1024
	argonThreads uint8  = 4
	argonKeyLen  uint32 = 32
	argonSaltLen        = 16
	sessionCacheTTL     = 30 * time.Second
)

type cachedSession struct {
	user        domain.User
	sessionExp  time.Time
	cachedUntil time.Time
}

type ctxKey struct{}

// UserFromContext extracts the authenticated user from r.Context().
func UserFromContext(ctx context.Context) (*domain.User, bool) {
	u, ok := ctx.Value(ctxKey{}).(*domain.User)
	return u, ok && u != nil
}

// Service manages password hashing, sessions, trusted-proxy auth, WebAuthn challenges, and CSRF checks.
type Service struct {
	store         store.Store
	cipher        *crypto.Cipher
	cookieSecure  bool
	trustedHeader string
	challengeMu   sync.Mutex
	challenges    map[string]WebAuthnChallenge
	sessionMu     sync.RWMutex
	sessionCache  map[string]cachedSession
}

// NewService constructs an auth Service.
func NewService(st store.Store, cookieSecure bool, trustedHeader string) *Service {
	return &Service{
		store:         st,
		cookieSecure:  cookieSecure,
		trustedHeader: trustedHeader,
		challenges:    make(map[string]WebAuthnChallenge),
		sessionCache:  make(map[string]cachedSession),
	}
}

// SetCipher configures the master KEK cipher used to wrap per-user DEKs on user provisioning.
func (s *Service) SetCipher(c *crypto.Cipher) {
	s.cipher = c
}

// TrustedHeader reports the configured reverse-proxy identity header, if any.
func (s *Service) TrustedHeader() string {
	return s.trustedHeader
}

// HashPassword hashes a plaintext password with Argon2id in standard PHC format.
func HashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}
	hash := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		argonMemory,
		argonTime,
		argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash),
	), nil
}

// VerifyPassword verifies a plaintext password against a PHC Argon2id hash.
func VerifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var memory, iterations uint32
	var threads uint8
	for _, kv := range strings.Split(parts[3], ",") {
		pair := strings.SplitN(kv, "=", 2)
		if len(pair) != 2 {
			return false
		}
		v, err := strconv.ParseUint(pair[1], 10, 32)
		if err != nil {
			return false
		}
		switch pair[0] {
		case "m":
			memory = uint32(v)
		case "t":
			iterations = uint32(v)
		case "p":
			threads = uint8(v)
		}
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false
	}
	computed := argon2.IDKey([]byte(password), salt, iterations, memory, threads, uint32(len(expected)))
	return subtle.ConstantTimeCompare(computed, expected) == 1
}

// HashToken computes the SHA-256 hex digest stored in the sessions table.
func HashToken(rawToken string) string {
	sum := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(sum[:])
}

// CreateSession creates a new session token for userID and writes the HTTP-only cookie.
func (s *Service) CreateSession(ctx context.Context, w http.ResponseWriter, userID string) error {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return fmt.Errorf("generate session token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	expiresAt := time.Now().UTC().Add(SessionTTL)

	sess := &domain.Session{
		ID:        domain.NewID(),
		UserID:    userID,
		TokenHash: HashToken(token),
		ExpiresAt: expiresAt.Format(time.RFC3339),
		CreatedAt: domain.NowUTC(),
	}
	if err := s.store.CreateSession(ctx, sess); err != nil {
		return err
	}

	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		Expires:  expiresAt,
		MaxAge:   int(SessionTTL.Seconds()),
	})
	return nil
}

// InvalidateUserSessions evicts all cached session entries belonging to userID.
func (s *Service) InvalidateUserSessions(userID string) {
	s.sessionMu.Lock()
	defer s.sessionMu.Unlock()
	for k, v := range s.sessionCache {
		if v.user.ID == userID {
			delete(s.sessionCache, k)
		}
	}
}

// ClearSession deletes the current session from the store and clears the cookie.
func (s *Service) ClearSession(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(SessionCookieName); err == nil && c.Value != "" {
		tokenHash := HashToken(c.Value)
		s.sessionMu.Lock()
		delete(s.sessionCache, tokenHash)
		s.sessionMu.Unlock()
		_ = s.store.DeleteSessionByTokenHash(ctx, tokenHash)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
}

// CurrentUser resolves the authenticated user from trusted proxy header or session cookie.
func (s *Service) CurrentUser(r *http.Request) (*domain.User, error) {
	ctx := r.Context()

	if s.trustedHeader != "" {
		if headerUser := strings.TrimSpace(r.Header.Get(s.trustedHeader)); headerUser != "" {
			u, err := s.store.GetUserByUsername(ctx, headerUser)
			if err == nil {
				return u, nil
			}
			if !errors.Is(err, store.ErrNotFound) {
				return nil, err
			}
			newUser := &domain.User{
				ID:           domain.NewID(),
				Username:     headerUser,
				PasswordHash: "!trusted-proxy!",
				DEKVersion:   1,
				Role:         "owner",
				CreatedAt:    domain.NowUTC(),
			}
			if s.cipher != nil {
				dek, err := crypto.GenerateDEK()
				if err != nil {
					return nil, err
				}
				wrapped, err := crypto.WrapUserDEK(s.cipher, newUser.ID, dek)
				clear(dek)
				if err != nil {
					return nil, err
				}
				newUser.EncryptedDEK = &wrapped
			}
			if err := s.store.CreateUser(ctx, newUser); err != nil {
				if errors.Is(err, store.ErrConflict) {
					return s.store.GetUserByUsername(ctx, headerUser)
				}
				return nil, err
			}
			return newUser, nil
		}
	}

	cookie, err := r.Cookie(SessionCookieName)
	if err != nil || cookie.Value == "" {
		return nil, nil
	}
	tokenHash := HashToken(cookie.Value)
	now := time.Now().UTC()

	s.sessionMu.RLock()
	if entry, ok := s.sessionCache[tokenHash]; ok && now.Before(entry.cachedUntil) && now.Before(entry.sessionExp) {
		u := entry.user
		s.sessionMu.RUnlock()
		return &u, nil
	}
	s.sessionMu.RUnlock()

	sess, user, err := s.store.GetSessionByTokenHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	exp, err := time.Parse(time.RFC3339, sess.ExpiresAt)
	if err != nil || now.After(exp) {
		s.sessionMu.Lock()
		delete(s.sessionCache, tokenHash)
		s.sessionMu.Unlock()
		_ = s.store.DeleteSessionByTokenHash(ctx, sess.TokenHash)
		return nil, nil
	}

	s.sessionMu.Lock()
	if s.sessionCache == nil {
		s.sessionCache = make(map[string]cachedSession)
	}
	if len(s.sessionCache) > 256 {
		for k, v := range s.sessionCache {
			if now.After(v.cachedUntil) || now.After(v.sessionExp) {
				delete(s.sessionCache, k)
			}
		}
	}
	s.sessionCache[tokenHash] = cachedSession{
		user:        *user,
		sessionExp:  exp,
		cachedUntil: now.Add(sessionCacheTTL),
	}
	s.sessionMu.Unlock()
	return user, nil
}

// RequireAuth rejects unauthenticated requests with 401 JSON.
func (s *Service) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, err := s.CurrentUser(r)
		if err != nil {
			http.Error(w, `{"error":"authentication error"}`, http.StatusInternalServerError)
			return
		}
		if user == nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, user)))
	})
}

// RequireCSRF blocks cross-site state-changing requests by requiring X-Requested-With: fetch.
func RequireCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			if r.Header.Get("X-Requested-With") != "fetch" {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"error":"missing X-Requested-With header"}`))
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
