// Package auth implements passwordless sign-in: email magic links and Google
// ID tokens, both exchanged for a 30-day HS256 JWT.
package auth

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// MagicLinkTTL is how long an emailed sign-in link stays valid.
const MagicLinkTTL = 15 * time.Minute

// TokenTTL is the lifetime of an issued JWT.
const TokenTTL = 30 * 24 * time.Hour

// MagicLinkToken is a single-use, short-lived sign-in token (stored hashed).
type MagicLinkToken struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey"`
	Email     string    `gorm:"size:255;not null;index"`
	TokenHash string    `gorm:"size:64;uniqueIndex;not null"`
	ExpiresAt time.Time `gorm:"not null;index"`
	UsedAt    *time.Time
	CreatedAt time.Time
}

func (MagicLinkToken) TableName() string { return "magic_link_tokens" }

func (m *MagicLinkToken) BeforeCreate(*gorm.DB) error {
	if m.ID == uuid.Nil {
		m.ID = uuid.New()
	}
	return nil
}

// Valid reports whether the token is still usable.
func (m *MagicLinkToken) Valid(now time.Time) bool {
	return m.UsedAt == nil && now.Before(m.ExpiresAt)
}
