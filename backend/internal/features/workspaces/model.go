// Package workspaces owns the account boundary: workspaces, memberships,
// invitations, and the rules that decide who is allowed in.
package workspaces

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"slate/internal/common"
)

// InvitationTTL is how long an invitation stays valid.
const InvitationTTL = 7 * 24 * time.Hour

// Workspace is an account (e.g. "Betty").
type Workspace struct {
	ID              uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	Name            string    `gorm:"size:120;not null" json:"name"`
	Slug            string    `gorm:"size:80;uniqueIndex;not null" json:"slug"`
	SlackWebhookURL *string   `gorm:"size:500" json:"slack_webhook_url"`
	DigestHour      int       `gorm:"not null;default:8" json:"digest_hour"`
	Timezone        string    `gorm:"size:64;not null;default:'UTC'" json:"timezone"`
	LastDigestDate  *string   `gorm:"size:10" json:"-"`
	CreatedAt       time.Time `json:"created_at"`
}

func (Workspace) TableName() string { return "workspaces" }

func (w *Workspace) BeforeCreate(*gorm.DB) error {
	if w.ID == uuid.Nil {
		w.ID = uuid.New()
	}
	return nil
}

// Membership ties a user to a workspace with a role.
type Membership struct {
	WorkspaceID uuid.UUID `gorm:"type:uuid;primaryKey"`
	UserID      uuid.UUID `gorm:"type:uuid;primaryKey;index"`
	Role        string    `gorm:"size:16;not null"`
	CreatedAt   time.Time
}

func (Membership) TableName() string { return "memberships" }

// Invitation is a pending offer to join a workspace.
type Invitation struct {
	ID          uuid.UUID         `gorm:"type:uuid;primaryKey" json:"id"`
	WorkspaceID uuid.UUID         `gorm:"type:uuid;not null;index" json:"workspace_id"`
	Email       string            `gorm:"size:255;not null;index" json:"email"`
	Role        string            `gorm:"size:16;not null" json:"role"`
	ProjectIDs  common.StringList `gorm:"type:jsonb" json:"project_ids"`
	TokenHash   string            `gorm:"size:64;uniqueIndex;not null" json:"-"`
	ExpiresAt   time.Time         `gorm:"not null" json:"expires_at"`
	AcceptedAt  *time.Time        `json:"accepted_at"`
	RevokedAt   *time.Time        `json:"revoked_at"`
	InvitedBy   *uuid.UUID        `gorm:"type:uuid" json:"invited_by"`
	CreatedAt   time.Time         `json:"created_at"`
}

func (Invitation) TableName() string { return "invitations" }

func (i *Invitation) BeforeCreate(*gorm.DB) error {
	if i.ID == uuid.Nil {
		i.ID = uuid.New()
	}
	return nil
}

// Pending reports whether the invitation can still be accepted.
func (i *Invitation) Pending(now time.Time) bool {
	return i.AcceptedAt == nil && i.RevokedAt == nil && now.Before(i.ExpiresAt)
}

// MemberDTO is a member as shown on the People page.
type MemberDTO struct {
	UserID    uuid.UUID `json:"user_id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	AvatarURL *string   `json:"avatar_url"`
	Role      string    `json:"role"`
	JoinedAt  time.Time `json:"joined_at"`
}

// WorkspaceDTO is a workspace together with the caller's role.
type WorkspaceDTO struct {
	Workspace
	Role string `json:"role"`
}

// InvitationDTO adds the status and (dev only) the accept link.
type InvitationDTO struct {
	Invitation
	Status   string `json:"status"`
	DevLink  string `json:"dev_link,omitempty"`
	Note     string `json:"note,omitempty"`
	Resolved bool   `json:"-"`
}
