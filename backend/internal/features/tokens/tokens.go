// Package tokens implements personal API tokens (Authorization: Bearer slate_…)
// so scripts and AI tools can act on a workspace.
package tokens

import (
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"slate/internal/common"
)

// Prefix marks API tokens apart from JWTs.
const Prefix = "slate_"

// Scopes.
const (
	ScopeRead      = "read"
	ScopeReadWrite = "read_write"

	// ScopeAgent is for AI agents that report but never decide (SPEC §10.15.2).
	// Until Phase 8b names the routes it may use, it is read-only.
	ScopeAgent = "agent"
)

// APIToken is a stored (hashed) token.
type APIToken struct {
	ID          uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	WorkspaceID uuid.UUID  `gorm:"type:uuid;not null;index" json:"workspace_id"`
	UserID      uuid.UUID  `gorm:"type:uuid;not null;index" json:"user_id"`
	Name        string     `gorm:"size:80;not null" json:"name"`
	Scope       string     `gorm:"size:16;not null" json:"scope"`
	Hint        string     `gorm:"size:12" json:"hint"`
	TokenHash   string     `gorm:"size:64;uniqueIndex;not null" json:"-"`
	LastUsedAt  *time.Time `json:"last_used_at"`
	RevokedAt   *time.Time `json:"revoked_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

func (APIToken) TableName() string { return "api_tokens" }

func (t *APIToken) BeforeCreate(*gorm.DB) error {
	if t.ID == uuid.Nil {
		t.ID = uuid.New()
	}
	return nil
}

// Info is what the auth middleware needs from a resolved token.
type Info struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	UserID      uuid.UUID
	Name        string
	Scope       string
}

// Service manages tokens.
type Service struct{ db *gorm.DB }

// NewService builds the service.
func NewService(db *gorm.DB) *Service { return &Service{db: db} }

// Created is the one-time response that includes the raw token.
type Created struct {
	APIToken
	Token string `json:"token"`
}

// Create issues a token for the actor. The raw value is returned once.
func (s *Service) Create(a *common.Actor, name, scope string) (*Created, error) {
	if a.IsGuest() {
		return nil, common.ErrForbidden("guests cannot create API tokens")
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 80 {
		return nil, common.ErrBadRequest("give the token a name (up to 80 characters)")
	}
	if scope == "" {
		scope = ScopeRead
	}
	if scope != ScopeRead && scope != ScopeReadWrite && scope != ScopeAgent {
		return nil, common.ErrBadRequest("scope must be read, read_write or agent")
	}
	raw := Prefix + common.RandomToken()
	t := &APIToken{WorkspaceID: a.WorkspaceID, UserID: a.UserID, Name: name, Scope: scope,
		Hint: raw[len(raw)-4:], TokenHash: common.HashToken(raw)}
	if err := s.db.Create(t).Error; err != nil {
		return nil, common.ErrInternal("could not create token")
	}
	return &Created{APIToken: *t, Token: raw}, nil
}

// List shows the caller's tokens (admins see everyone's).
func (s *Service) List(a *common.Actor) ([]APIToken, error) {
	q := s.db.Where("workspace_id = ? AND revoked_at IS NULL", a.WorkspaceID)
	if !a.IsAdmin() {
		q = q.Where("user_id = ?", a.UserID)
	}
	var rows []APIToken
	if err := q.Order("created_at DESC").Find(&rows).Error; err != nil {
		return nil, common.ErrInternal("could not list tokens")
	}
	return rows, nil
}

// Revoke disables a token (owner of the token, or an admin).
func (s *Service) Revoke(a *common.Actor, id uuid.UUID) error {
	var t APIToken
	if err := s.db.First(&t, "id = ? AND workspace_id = ?", id, a.WorkspaceID).Error; err != nil {
		return common.ErrNotFound("token not found")
	}
	if t.UserID != a.UserID && !a.IsAdmin() {
		return common.ErrForbidden("you can only revoke your own tokens")
	}
	now := time.Now()
	t.RevokedAt = &now
	return s.db.Save(&t).Error
}

// Resolve looks up a raw token; satisfies middleware.TokenResolver.
func (s *Service) Resolve(raw string) (*Info, error) {
	var t APIToken
	if err := s.db.First(&t, "token_hash = ? AND revoked_at IS NULL", common.HashToken(raw)).Error; err != nil {
		return nil, common.ErrUnauthorized("invalid API token")
	}
	now := time.Now()
	if t.LastUsedAt == nil || now.Sub(*t.LastUsedAt) > time.Minute {
		s.db.Model(&APIToken{}).Where("id = ?", t.ID).Update("last_used_at", now)
	}
	return &Info{ID: t.ID, WorkspaceID: t.WorkspaceID, UserID: t.UserID, Name: t.Name, Scope: t.Scope}, nil
}
