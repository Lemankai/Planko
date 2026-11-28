package models

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/google/uuid"
)

const (
	ScopeGlobal  = "global"
	ScopeProject = "project"
)

// APIToken represents a database-backed API token for authenticating agents.
type APIToken struct {
	ID          uuid.UUID  `db:"id"            json:"id"`
	Name        string     `db:"name"          json:"name"`
	TokenHash   string     `db:"token_hash"    json:"-"` // never serialized
	TokenPrefix string     `db:"token_prefix"  json:"token_prefix"`
	Scope       string     `db:"scope"         json:"scope"`
	ProjectID   *uuid.UUID `db:"project_id"    json:"project_id"`
	IsActive    bool       `db:"is_active"     json:"is_active"`
	ExpiresAt   *time.Time `db:"expires_at"    json:"expires_at"`
	LastUsedAt  *time.Time `db:"last_used_at"  json:"last_used_at"`
	CreatedAt   time.Time  `db:"created_at"    json:"created_at"`
	CreatedBy   string     `db:"created_by"    json:"created_by"`
}

// IsExpired returns true when the token has passed its expiry time.
// Tokens with nil ExpiresAt never expire.
func (t *APIToken) IsExpired() bool {
	if t.ExpiresAt == nil {
		return false
	}
	return time.Now().After(*t.ExpiresAt)
}

// GenerateToken creates a new plaintext token, its SHA-256 hash, and its prefix.
// Format: plk_ + (g_ if global, p_ if project) + base64url(48 random bytes).
// Returns (plaintext, hash, prefix, error).
func GenerateToken(scope string) (plaintext, hash, prefix string, err error) {
	b := make([]byte, 48)
	if _, err = rand.Read(b); err != nil {
		return "", "", "", fmt.Errorf("generate token random bytes: %w", err)
	}

	var scopeIndicator string
	switch scope {
	case ScopeGlobal:
		scopeIndicator = "g_"
	case ScopeProject:
		scopeIndicator = "p_"
	default:
		return "", "", "", fmt.Errorf("unknown token scope: %s", scope)
	}

	plaintext = "plk_" + scopeIndicator + base64.RawURLEncoding.EncodeToString(b)
	hash = HashToken(plaintext)
	prefix = plaintext[:8]
	return plaintext, hash, prefix, nil
}

// HashToken returns the lowercase hex SHA-256 hash of the given plaintext.
// This is the deterministic function used for DB lookups.
func HashToken(plaintext string) string {
	sum := sha256.Sum256([]byte(plaintext))
	return hex.EncodeToString(sum[:])
}
