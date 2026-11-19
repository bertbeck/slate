package users

import (
	"time"

	"github.com/google/uuid"
)

// Providers an identity can belong to. Only Slack is used for now.
const ProviderSlack = "slack"

// Identity links a person to their account at another provider (for example a
// Slack user id) so Slate can message them or match their posts. A provider id
// can belong to only one person.
type Identity struct {
	UserID      uuid.UUID `gorm:"type:uuid;primaryKey"`
	Provider    string    `gorm:"size:16;primaryKey;uniqueIndex:idx_user_identities_external,priority:1"`
	ExternalID  string    `gorm:"size:120;not null;uniqueIndex:idx_user_identities_external,priority:2"`
	ConfirmedAt *time.Time
	CreatedAt   time.Time
}

func (Identity) TableName() string { return "user_identities" }
