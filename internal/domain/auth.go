package domain

type User struct {
	ID                  string  `json:"id"`
	Username            string  `json:"username"`
	PasswordHash        string  `json:"-"`
	TOTPSecretEncrypted *string `json:"-"`
	TOTPEnabled         bool    `json:"totp_enabled"`
	LastTOTPStep        int64   `json:"-"`
	EncryptedDEK        *string `json:"-"`
	DEKVersion          int     `json:"-"`
	Role                string  `json:"role"`
	CreatedAt           string  `json:"created_at"`
}

// PasskeyCredential represents a registered WebAuthn platform credential (public key only).
type PasskeyCredential struct {
	ID           string `json:"id"`
	UserID       string `json:"user_id"`
	CredentialID string `json:"credential_id"`
	PublicKey    string `json:"public_key"` // base64url SPKI DER
	Alg          int    `json:"alg"`
	Label        string `json:"label"`
	SignCount    uint32 `json:"sign_count"`
	CreatedAt    string `json:"created_at"`
	LastUsedAt   string `json:"last_used_at,omitempty"`
}

// PasskeySummary is the safe public projection returned to the client.
type PasskeySummary struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	Alg        int    `json:"alg"`
	CreatedAt  string `json:"created_at"`
	LastUsedAt string `json:"last_used_at,omitempty"`
}

// Summary converts a stored credential into its public projection.
func (p PasskeyCredential) Summary() PasskeySummary {
	return PasskeySummary{
		ID:         p.ID,
		Label:      p.Label,
		Alg:        p.Alg,
		CreatedAt:  p.CreatedAt,
		LastUsedAt: p.LastUsedAt,
	}
}

type BackupInfo struct {
	Name      string `json:"name"`
	SizeBytes int64  `json:"size_bytes"`
	CreatedAt string `json:"created_at"`
}

type Session struct {
	ID         string  `json:"id"`
	UserID     string  `json:"user_id"`
	TokenHash  string  `json:"-"`
	ExpiresAt  string  `json:"expires_at"`
	LastSeenAt *string `json:"last_seen_at,omitempty"`
	LockedAt   *string `json:"locked_at,omitempty"`
	AuthAt     *string `json:"auth_at,omitempty"`
	CreatedAt  string  `json:"created_at"`
}

// DeviceToken represents a persistent mobile Bearer device token stored hashed by SHA-256.
type DeviceToken struct {
	ID         string  `json:"id"`
	UserID     string  `json:"user_id"`
	DeviceName string  `json:"device_name"`
	Platform   string  `json:"platform"`
	TokenHash  string  `json:"-"`
	LastUsedAt *string `json:"last_used_at"`
	ExpiresAt  string  `json:"expires_at"`
	CreatedAt  string  `json:"created_at"`
}

// DeviceTokenSummary is the safe public projection returned by device login/listing endpoints.
type DeviceTokenSummary struct {
	ID         string  `json:"id"`
	DeviceName string  `json:"device_name"`
	Platform   string  `json:"platform"`
	LastUsedAt *string `json:"last_used_at"`
	ExpiresAt  string  `json:"expires_at"`
	CreatedAt  string  `json:"created_at"`
	Current    *bool   `json:"current,omitempty"`
}

// Summary converts a stored DeviceToken into its safe public projection.
func (d DeviceToken) Summary() DeviceTokenSummary {
	return DeviceTokenSummary{
		ID:         d.ID,
		DeviceName: d.DeviceName,
		Platform:   d.Platform,
		LastUsedAt: d.LastUsedAt,
		ExpiresAt:  d.ExpiresAt,
		CreatedAt:  d.CreatedAt,
	}
}
