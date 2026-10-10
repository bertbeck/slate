package auth

import (
	"errors"
	"time"

	"gorm.io/gorm"

	"slate/internal/common"
)

// Repository persists magic-link tokens.
type Repository struct{ db *gorm.DB }

// NewRepository builds the auth repository.
func NewRepository(db *gorm.DB) *Repository { return &Repository{db: db} }

// CreateMagicLink stores a new hashed token and returns the raw value.
func (r *Repository) CreateMagicLink(email string) (string, error) {
	raw := common.RandomToken()
	m := &MagicLinkToken{Email: email, TokenHash: common.HashToken(raw), ExpiresAt: time.Now().Add(MagicLinkTTL)}
	if err := r.db.Create(m).Error; err != nil {
		return "", common.ErrInternal("could not create sign-in link")
	}
	return raw, nil
}

// ConsumeMagicLink marks a token used and returns it, or an error if it is
// unknown, expired or already used.
func (r *Repository) ConsumeMagicLink(raw string) (*MagicLinkToken, error) {
	var m MagicLinkToken
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Set("gorm:query_option", "FOR UPDATE").
			First(&m, "token_hash = ?", common.HashToken(raw)).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return common.ErrUnauthorized("that sign-in link is not valid")
			}
			return common.ErrInternal("could not verify link")
		}
		now := time.Now()
		if !m.Valid(now) {
			return common.ErrUnauthorized("that sign-in link has expired or was already used")
		}
		m.UsedAt = &now
		return tx.Save(&m).Error
	})
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// PurgeExpired deletes tokens that expired more than a day ago.
func (r *Repository) PurgeExpired() {
	r.db.Where("expires_at < ?", time.Now().Add(-24*time.Hour)).Delete(&MagicLinkToken{})
}
