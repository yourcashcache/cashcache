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
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"

	"cashcache/internal/crypto"
	"cashcache/internal/domain"
	"cashcache/internal/store"
)

const (
	SessionCookieName       = "cashcache_session"
	legacySessionCookieName = "money_session"
	SessionTTL              = 30 * 24 * time.Hour
	SessionIdleTTL          = 7 * 24 * time.Hour
	DeviceTokenTTL          = 90 * 24 * time.Hour
	StepUpWindow            = 15 * time.Minute

	argonTime           uint32 = 1
	argonMemory         uint32 = 64 * 1024
	argonThreads        uint8  = 4
	argonKeyLen         uint32 = 32
	argonSaltLen               = 16
	sessionCacheTTL            = 30 * time.Second
	sessionTouchGap            = 60 * time.Second
	deviceTokenCacheTTL        = 30 * time.Second
	deviceTokenTouchGap        = 60 * time.Second
)

var (
	argonSem      = make(chan struct{}, 4)
	dummyHashOnce sync.Once
	dummyHashVal  string
)

type cachedSession struct {
	user        domain.User
	session     domain.Session
	sessionExp  time.Time
	cachedUntil time.Time
}

type cachedDeviceToken struct {
	user        domain.User
	device      domain.DeviceToken
	expiresAt   time.Time
	cachedUntil time.Time
}

type userCtxKey struct{}
type sessionCtxKey struct{}
type deviceTokenCtxKey struct{}

// UserFromContext extracts the authenticated user from r.Context().
func UserFromContext(ctx context.Context) (*domain.User, bool) {
	u, ok := ctx.Value(userCtxKey{}).(*domain.User)
	return u, ok && u != nil
}

// SessionFromContext extracts the authenticated session from r.Context() (nil in trusted-header or Bearer mode).
func SessionFromContext(ctx context.Context) (*domain.Session, bool) {
	sess, ok := ctx.Value(sessionCtxKey{}).(*domain.Session)
	return sess, ok && sess != nil
}

// DeviceTokenFromContext extracts the authenticated mobile device token from r.Context() (nil unless Bearer auth).
func DeviceTokenFromContext(ctx context.Context) (*domain.DeviceToken, bool) {
	dt, ok := ctx.Value(deviceTokenCtxKey{}).(*domain.DeviceToken)
	return dt, ok && dt != nil
}

// Service manages password hashing, sessions, trusted-proxy auth, WebAuthn challenges, and CSRF checks.
type Service struct {
	store                  store.Store
	cipher                 *crypto.Cipher
	cookieSecure           bool
	trustedHeader          string
	trustedProxyCIDRs      []netip.Prefix
	trustedProxyExplicit   bool
	webAuthnRPID           string
	webAuthnAllowedOrigins []string
	lockPrefsLoader        func(ctx context.Context, sess *domain.Session, userID string) AppLockPrefs

	challengeMu        sync.Mutex
	challenges         map[string]WebAuthnChallenge
	challengeLastPrune time.Time

	sessionMu    sync.RWMutex
	sessionCache map[string]cachedSession
	cacheGen     uint64

	deviceMu       sync.RWMutex
	deviceCache    map[string]cachedDeviceToken
	deviceCacheGen uint64
}

// NewService constructs an auth Service.
func NewService(st store.Store, cookieSecure bool, trustedHeader string) *Service {
	return &Service{
		store:         st,
		cookieSecure:  cookieSecure,
		trustedHeader: trustedHeader,
		challenges:    make(map[string]WebAuthnChallenge),
		sessionCache:  make(map[string]cachedSession),
		deviceCache:   make(map[string]cachedDeviceToken),
	}
}

// SetCipher configures the master KEK cipher used to wrap per-user DEKs on user provisioning.
func (s *Service) SetCipher(c *crypto.Cipher) {
	s.cipher = c
}

// SetTrustedProxies configures proxy CIDR allowlists for trusted-header auth and forwarded headers.
func (s *Service) SetTrustedProxies(cidrs []netip.Prefix, explicit bool) {
	s.trustedProxyCIDRs = cidrs
	s.trustedProxyExplicit = explicit
}

// SetWebAuthnConfig sets canonical WebAuthn RP ID and exact origin allowlist.
func (s *Service) SetWebAuthnConfig(rpID string, allowedOrigins []string) {
	s.webAuthnRPID = strings.ToLower(strings.TrimSpace(rpID))
	var cleaned []string
	for _, o := range allowedOrigins {
		if norm, err := normalizeOrigin(o); err == nil {
			cleaned = append(cleaned, norm)
		}
	}
	s.webAuthnAllowedOrigins = cleaned
}

// SetLockPrefsLoader wires per-session / per-user AppLockPrefs lookup so RequireAuth enforces server-side idle locks.
func (s *Service) SetLockPrefsLoader(fn func(ctx context.Context, sess *domain.Session, userID string) AppLockPrefs) {
	s.lockPrefsLoader = fn
}

// TrustedHeader reports the configured reverse-proxy identity header, if any.
func (s *Service) TrustedHeader() string {
	return s.trustedHeader
}

// CookieSecure reports whether session cookies require HTTPS.
func (s *Service) CookieSecure() bool {
	return s.cookieSecure
}

// IsTrustedProxy reports whether remoteAddr belongs to the configured trusted proxy CIDRs.
func (s *Service) IsTrustedProxy(remoteAddr string) bool {
	if len(s.trustedProxyCIDRs) == 0 || strings.TrimSpace(remoteAddr) == "" {
		return false
	}
	host := remoteAddr
	if h, _, err := net.SplitHostPort(remoteAddr); err == nil {
		host = h
	}
	addr, err := netip.ParseAddr(strings.Trim(host, "[]"))
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	for _, p := range s.trustedProxyCIDRs {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// HashPassword hashes a plaintext password with Argon2id in standard PHC format, bounded by a concurrency semaphore.
func HashPassword(password string) (string, error) {
	argonSem <- struct{}{}
	defer func() { <-argonSem }()

	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}
	hash := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	defer clear(hash)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		argonMemory,
		argonTime,
		argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash),
	), nil
}

// VerifyDummyPassword performs a bounded Argon2id verification against a dummy hash to equalize unknown-username timing.
func VerifyDummyPassword(password string) {
	dummyHashOnce.Do(func() {
		if h, err := HashPassword("dummy-timing-equalizer-never-matches"); err == nil {
			dummyHashVal = h
		}
	})
	if dummyHashVal != "" {
		_ = VerifyPassword(password, dummyHashVal)
	}
}

// VerifyPassword verifies a plaintext password against a PHC Argon2id hash with strict parameter bounds.
func VerifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	if parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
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
			if v == 0 || v > 16 {
				return false
			}
			threads = uint8(v)
		default:
			return false
		}
	}
	if memory < 1024 || memory > 262144 || iterations < 1 || iterations > 10 || threads < 1 {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) < 8 || len(salt) > 64 {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(expected) < 16 || len(expected) > 128 {
		return false
	}

	argonSem <- struct{}{}
	computed := argon2.IDKey([]byte(password), salt, iterations, memory, threads, uint32(len(expected)))
	<-argonSem
	defer clear(computed)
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
	defer clear(raw)
	if _, err := rand.Read(raw); err != nil {
		return fmt.Errorf("generate session token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	now := time.Now().UTC()
	nowStr := now.Format(time.RFC3339)
	expiresAt := now.Add(SessionTTL)

	sess := &domain.Session{
		ID:         domain.NewID(),
		UserID:     userID,
		TokenHash:  HashToken(token),
		ExpiresAt:  expiresAt.Format(time.RFC3339),
		LastSeenAt: &nowStr,
		AuthAt:     &nowStr,
		CreatedAt:  nowStr,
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

func sessionCookieValue(r *http.Request) (string, bool) {
	if c, err := r.Cookie(SessionCookieName); err == nil && c.Value != "" {
		return c.Value, true
	}
	if c, err := r.Cookie(legacySessionCookieName); err == nil && c.Value != "" {
		return c.Value, true
	}
	return "", false
}

// BearerTokenFromRequest extracts the raw token from an "Authorization: Bearer <token>" header.
func BearerTokenFromRequest(r *http.Request) (string, bool) {
	h := strings.TrimSpace(r.Header.Get("Authorization"))
	if h == "" {
		return "", false
	}
	scheme, token, ok := strings.Cut(h, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	token = strings.TrimSpace(token)
	if token == "" || strings.ContainsAny(token, " \t\r\n") {
		return "", false
	}
	return token, true
}

// CreateDeviceToken mints an opaque Bearer token with a 90-day TTL and persists only its SHA-256 hash.
func (s *Service) CreateDeviceToken(ctx context.Context, userID, deviceName, platform string) (string, *domain.DeviceToken, error) {
	raw := make([]byte, 32)
	defer clear(raw)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, fmt.Errorf("generate device token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	now := time.Now().UTC()
	nowStr := now.Format(time.RFC3339)
	expiresAt := now.Add(DeviceTokenTTL)

	dt := &domain.DeviceToken{
		ID:         domain.NewID(),
		UserID:     userID,
		DeviceName: deviceName,
		Platform:   platform,
		TokenHash:  HashToken(token),
		LastUsedAt: nil,
		ExpiresAt:  expiresAt.Format(time.RFC3339),
		CreatedAt:  nowStr,
	}
	if err := s.store.CreateDeviceToken(ctx, dt); err != nil {
		return "", nil, err
	}
	return token, dt, nil
}

func (s *Service) evictDeviceToken(tokenHash string) {
	s.deviceMu.Lock()
	s.deviceCacheGen++
	delete(s.deviceCache, tokenHash)
	s.deviceMu.Unlock()
}

// RevokeDeviceTokenByHash evicts and deletes a device token identified by its SHA-256 hash.
func (s *Service) RevokeDeviceTokenByHash(ctx context.Context, tokenHash string) error {
	s.evictDeviceToken(tokenHash)
	return s.store.DeleteDeviceTokenByHash(ctx, tokenHash)
}

// RevokeDeviceTokenByID deletes a device token owned by userID and evicts any matching cache entry.
func (s *Service) RevokeDeviceTokenByID(ctx context.Context, userID, id string) error {
	if err := s.store.DeleteDeviceTokenByIDForUser(ctx, userID, id); err != nil {
		return err
	}
	s.deviceMu.Lock()
	s.deviceCacheGen++
	for k, v := range s.deviceCache {
		if v.user.ID == userID && v.device.ID == id {
			delete(s.deviceCache, k)
		}
	}
	s.deviceMu.Unlock()
	return nil
}

// InvalidateUserDeviceTokens deletes all DB device tokens for userID and evicts matching cache entries.
func (s *Service) InvalidateUserDeviceTokens(ctx context.Context, userID string) error {
	err := s.store.DeleteDeviceTokensByUserID(ctx, userID)
	s.deviceMu.Lock()
	s.deviceCacheGen++
	for k, v := range s.deviceCache {
		if v.user.ID == userID {
			delete(s.deviceCache, k)
		}
	}
	s.deviceMu.Unlock()
	return err
}

// CurrentDeviceToken resolves the authenticated mobile device token and user from Authorization: Bearer.
func (s *Service) CurrentDeviceToken(r *http.Request) (*domain.DeviceToken, *domain.User, error) {
	rawToken, ok := BearerTokenFromRequest(r)
	if !ok {
		return nil, nil, nil
	}
	tokenHash := HashToken(rawToken)
	now := time.Now().UTC()

	s.deviceMu.RLock()
	gen := s.deviceCacheGen
	if entry, found := s.deviceCache[tokenHash]; found && now.Before(entry.cachedUntil) && now.Before(entry.expiresAt) {
		u := entry.user
		dt := entry.device
		s.deviceMu.RUnlock()
		return &dt, &u, nil
	}
	s.deviceMu.RUnlock()

	dt, user, err := s.store.GetDeviceTokenByHash(r.Context(), tokenHash)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	exp, err := time.Parse(time.RFC3339, dt.ExpiresAt)
	if err != nil || now.After(exp) {
		s.evictDeviceToken(tokenHash)
		_ = s.store.DeleteDeviceTokenByHash(r.Context(), dt.TokenHash)
		return nil, nil, nil
	}

	s.deviceMu.Lock()
	if s.deviceCacheGen == gen {
		if s.deviceCache == nil {
			s.deviceCache = make(map[string]cachedDeviceToken)
		}
		if len(s.deviceCache) > 256 {
			for k, v := range s.deviceCache {
				if now.After(v.cachedUntil) || now.After(v.expiresAt) {
					delete(s.deviceCache, k)
				}
			}
		}
		s.deviceCache[tokenHash] = cachedDeviceToken{
			user:        *user,
			device:      *dt,
			expiresAt:   exp,
			cachedUntil: now.Add(deviceTokenCacheTTL),
		}
	}
	s.deviceMu.Unlock()
	return dt, user, nil
}

// RotateSession deletes any existing session cookie from r before minting a fresh session for userID.
func (s *Service) RotateSession(ctx context.Context, w http.ResponseWriter, r *http.Request, userID string) error {
	if val, ok := sessionCookieValue(r); ok {
		tokenHash := HashToken(val)
		s.evictToken(tokenHash)
		_ = s.store.DeleteSessionByTokenHash(ctx, tokenHash)
	}
	return s.CreateSession(ctx, w, userID)
}

func (s *Service) evictToken(tokenHash string) {
	s.sessionMu.Lock()
	s.cacheGen++
	delete(s.sessionCache, tokenHash)
	s.sessionMu.Unlock()
}

// InvalidateUserSessions deletes all DB sessions for userID and evicts matching cache entries.
func (s *Service) InvalidateUserSessions(ctx context.Context, userID string) error {
	err := s.store.DeleteSessionsByUserID(ctx, userID)
	s.sessionMu.Lock()
	s.cacheGen++
	for k, v := range s.sessionCache {
		if v.user.ID == userID {
			delete(s.sessionCache, k)
		}
	}
	s.sessionMu.Unlock()
	return err
}

// InvalidateUserSessionsExcept deletes all DB sessions for userID except keepTokenHash.
func (s *Service) InvalidateUserSessionsExcept(ctx context.Context, userID, keepTokenHash string) error {
	err := s.store.DeleteSessionsByUserIDExcept(ctx, userID, keepTokenHash)
	s.sessionMu.Lock()
	s.cacheGen++
	for k, v := range s.sessionCache {
		if v.user.ID == userID && k != keepTokenHash {
			delete(s.sessionCache, k)
		}
	}
	s.sessionMu.Unlock()
	return err
}

// LockCurrentSession persists locked_at on the current session and evicts it from cache.
func (s *Service) LockCurrentSession(ctx context.Context, r *http.Request) error {
	val, ok := sessionCookieValue(r)
	if !ok {
		return nil
	}
	tokenHash := HashToken(val)
	now := domain.NowUTC()
	if err := s.store.SetSessionLocked(ctx, tokenHash, &now, nil); err != nil {
		return err
	}
	s.evictToken(tokenHash)
	return nil
}

// UnlockCurrentSession clears locked_at and updates auth_at/last_seen_at on the current session.
func (s *Service) UnlockCurrentSession(ctx context.Context, r *http.Request) error {
	val, ok := sessionCookieValue(r)
	if !ok {
		return nil
	}
	tokenHash := HashToken(val)
	now := domain.NowUTC()
	if err := s.store.SetSessionLocked(ctx, tokenHash, nil, &now); err != nil {
		return err
	}
	s.evictToken(tokenHash)
	return nil
}

// MarkSessionReauthenticated updates auth_at on the current session (for step-up auth).
func (s *Service) MarkSessionReauthenticated(ctx context.Context, r *http.Request) error {
	return s.UnlockCurrentSession(ctx, r)
}

// ClearSession deletes the current session from the store and clears the cookie.
func (s *Service) ClearSession(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	if val, ok := sessionCookieValue(r); ok {
		tokenHash := HashToken(val)
		s.evictToken(tokenHash)
		_ = s.store.DeleteSessionByTokenHash(ctx, tokenHash)
	}
	for _, name := range []string{SessionCookieName, legacySessionCookieName} {
		http.SetCookie(w, &http.Cookie{
			Name:     name,
			Value:    "",
			Path:     "/",
			HttpOnly: true,
			Secure:   s.cookieSecure,
			SameSite: http.SameSiteLaxMode,
			MaxAge:   -1,
			Expires:  time.Unix(0, 0),
		})
	}
}

// IsSessionIdleLocked checks if the user's AppLockPrefs idle timeout has elapsed since sess.LastSeenAt.
func (s *Service) IsSessionIdleLocked(ctx context.Context, sess *domain.Session, userID string) bool {
	if sess == nil {
		return false
	}
	if sess.LockedAt != nil && *sess.LockedAt != "" {
		return true
	}
	if s.lockPrefsLoader == nil {
		return false
	}
	prefs := s.lockPrefsLoader(ctx, sess, userID)
	if !prefs.Enabled || prefs.TimeoutMinutes <= 0 {
		return false
	}
	lastSeen := sess.CreatedAt
	if sess.LastSeenAt != nil && *sess.LastSeenAt != "" {
		lastSeen = *sess.LastSeenAt
	}
	t, err := time.Parse(time.RFC3339, lastSeen)
	if err != nil {
		return false
	}
	return time.Since(t) > time.Duration(prefs.TimeoutMinutes)*time.Minute
}

// CurrentSession resolves the authenticated session (if cookie-based) and user.
func (s *Service) CurrentSession(r *http.Request) (*domain.Session, *domain.User, error) {
	ctx := r.Context()

	if s.trustedHeader != "" && s.trustedProxyExplicit && s.IsTrustedProxy(r.RemoteAddr) {
		if headerUser := strings.TrimSpace(r.Header.Get(s.trustedHeader)); headerUser != "" && len(headerUser) <= 64 {
			u, err := s.store.GetUserByUsername(ctx, headerUser)
			if err == nil {
				return nil, u, nil
			}
			if !errors.Is(err, store.ErrNotFound) {
				return nil, nil, err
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
					return nil, nil, err
				}
				wrapped, err := crypto.WrapUserDEK(s.cipher, newUser.ID, dek)
				clear(dek)
				if err != nil {
					return nil, nil, err
				}
				newUser.EncryptedDEK = &wrapped
			}
			// Only the very first user ever gets owner; subsequent users become member.
			if err := s.store.CreateFirstOwnerUser(ctx, newUser); err != nil {
				if !errors.Is(err, store.ErrConflict) {
					return nil, nil, err
				}
				newUser.Role = "member"
				if err2 := s.store.CreateUser(ctx, newUser); err2 != nil {
					if errors.Is(err2, store.ErrConflict) {
						u2, gErr := s.store.GetUserByUsername(ctx, headerUser)
						return nil, u2, gErr
					}
					return nil, nil, err2
				}
			}
			return nil, newUser, nil
		}
	}

	cookieVal, ok := sessionCookieValue(r)
	if !ok {
		return nil, nil, nil
	}
	tokenHash := HashToken(cookieVal)
	now := time.Now().UTC()

	s.sessionMu.RLock()
	gen := s.cacheGen
	if entry, ok := s.sessionCache[tokenHash]; ok && now.Before(entry.cachedUntil) && now.Before(entry.sessionExp) {
		u := entry.user
		sess := entry.session
		s.sessionMu.RUnlock()
		return &sess, &u, nil
	}
	s.sessionMu.RUnlock()

	sess, user, err := s.store.GetSessionByTokenHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	exp, err := time.Parse(time.RFC3339, sess.ExpiresAt)
	if err != nil || now.After(exp) {
		s.evictToken(tokenHash)
		_ = s.store.DeleteSessionByTokenHash(ctx, sess.TokenHash)
		return nil, nil, nil
	}
	if sess.LastSeenAt != nil && *sess.LastSeenAt != "" {
		if ls, pErr := time.Parse(time.RFC3339, *sess.LastSeenAt); pErr == nil && now.Sub(ls) > SessionIdleTTL {
			s.evictToken(tokenHash)
			_ = s.store.DeleteSessionByTokenHash(ctx, sess.TokenHash)
			return nil, nil, nil
		}
	}

	s.sessionMu.Lock()
	if s.cacheGen == gen {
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
			session:     *sess,
			sessionExp:  exp,
			cachedUntil: now.Add(sessionCacheTTL),
		}
	}
	s.sessionMu.Unlock()
	return sess, user, nil
}

// CurrentUser resolves the authenticated user from trusted proxy header or session cookie.
func (s *Service) CurrentUser(r *http.Request) (*domain.User, error) {
	_, u, err := s.CurrentSession(r)
	return u, err
}

func (s *Service) authMiddleware(allowLocked bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, hasBearer := BearerTokenFromRequest(r); hasBearer {
				dt, user, err := s.CurrentDeviceToken(r)
				if err != nil {
					http.Error(w, `{"error":"authentication error"}`, http.StatusInternalServerError)
					return
				}
				if dt == nil || user == nil {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusUnauthorized)
					_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
					return
				}
				now := time.Now().UTC()
				needTouch := dt.LastUsedAt == nil || *dt.LastUsedAt == ""
				if !needTouch {
					if t, pErr := time.Parse(time.RFC3339, *dt.LastUsedAt); pErr == nil && now.Sub(t) >= deviceTokenTouchGap {
						needTouch = true
					}
				}
				if needTouch {
					nowStr := now.Format(time.RFC3339)
					_ = s.store.TouchDeviceTokenLastUsed(r.Context(), dt.TokenHash, nowStr)
					dt.LastUsedAt = &nowStr
					s.deviceMu.Lock()
					if entry, ok := s.deviceCache[dt.TokenHash]; ok {
						entry.device.LastUsedAt = &nowStr
						s.deviceCache[dt.TokenHash] = entry
					}
					s.deviceMu.Unlock()
				}
				ctx := context.WithValue(r.Context(), userCtxKey{}, user)
				ctx = context.WithValue(ctx, deviceTokenCtxKey{}, dt)
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}

			sess, user, err := s.CurrentSession(r)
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
			if sess != nil && !allowLocked {
				if sess.LockedAt != nil && *sess.LockedAt != "" {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusLocked)
					_, _ = w.Write([]byte(`{"error":"session locked","locked":true}`))
					return
				}
				if s.IsSessionIdleLocked(r.Context(), sess, user.ID) {
					nowStr := domain.NowUTC()
					_ = s.store.SetSessionLocked(r.Context(), sess.TokenHash, &nowStr, nil)
					s.evictToken(sess.TokenHash)
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusLocked)
					_, _ = w.Write([]byte(`{"error":"session locked","locked":true}`))
					return
				}
				// Throttled touch of last_seen_at for idle tracking.
				now := time.Now().UTC()
				needTouch := sess.LastSeenAt == nil || *sess.LastSeenAt == ""
				if !needTouch {
					if t, pErr := time.Parse(time.RFC3339, *sess.LastSeenAt); pErr == nil && now.Sub(t) >= sessionTouchGap {
						needTouch = true
					}
				}
				if needTouch {
					nowStr := now.Format(time.RFC3339)
					_ = s.store.TouchSessionLastSeen(r.Context(), sess.TokenHash, nowStr)
					sess.LastSeenAt = &nowStr
					s.sessionMu.Lock()
					if entry, ok := s.sessionCache[sess.TokenHash]; ok {
						entry.session.LastSeenAt = &nowStr
						s.sessionCache[sess.TokenHash] = entry
					}
					s.sessionMu.Unlock()
				}
			}
			ctx := context.WithValue(r.Context(), userCtxKey{}, user)
			if sess != nil {
				ctx = context.WithValue(ctx, sessionCtxKey{}, sess)
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireAuth rejects unauthenticated requests with 401 and locked sessions with 423 Locked.
func (s *Service) RequireAuth(next http.Handler) http.Handler {
	return s.authMiddleware(false)(next)
}

// RequireAuthAllowLocked rejects unauthenticated requests with 401 while permitting locked sessions (unlock/logout/me).
func (s *Service) RequireAuthAllowLocked(next http.Handler) http.Handler {
	return s.authMiddleware(true)(next)
}

// RequireOwner rejects non-owner authenticated users with 403 Forbidden.
func RequireOwner(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := UserFromContext(r.Context())
		if !ok {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
			return
		}
		if user.Role != "owner" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":"owner role required"}`))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireCSRF blocks cross-site state-changing requests by requiring X-Requested-With: fetch
// and rejecting cross-site Sec-Fetch-Site headers when present.
// When Authorization: Bearer <token> is present and no session cookie is sent, CSRF checks are skipped.
func RequireCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			if _, hasBearer := BearerTokenFromRequest(r); hasBearer {
				if _, hasCookie := sessionCookieValue(r); !hasCookie {
					next.ServeHTTP(w, r)
					return
				}
			}
			if r.Header.Get("X-Requested-With") != "fetch" {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"error":"missing X-Requested-With header"}`))
				return
			}
			if sfs := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))); sfs != "" && sfs != "same-origin" && sfs != "none" {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"error":"cross-site request rejected"}`))
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// RequireSameOriginNavigation rejects cross-site browser navigations on sensitive download/export endpoints.
func RequireSameOriginNavigation(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if sfs := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))); sfs == "cross-site" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":"cross-site download rejected"}`))
			return
		}
		next.ServeHTTP(w, r)
	})
}
