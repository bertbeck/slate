package workspaces

import (
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"slate/internal/common"
)

// Repository persists workspaces, memberships and invitations.
type Repository struct{ db *gorm.DB }

// NewRepository builds the repository.
func NewRepository(db *gorm.DB) *Repository { return &Repository{db: db} }

// DB exposes the handle for cross-feature transactions.
func (r *Repository) DB() *gorm.DB { return r.db }

func (r *Repository) Workspace(ref string) (*Workspace, error) {
	var w Workspace
	q := r.db
	if id, err := uuid.Parse(ref); err == nil {
		q = q.Where("id = ?", id)
	} else {
		q = q.Where("slug = ?", strings.ToLower(ref))
	}
	if err := q.First(&w).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, common.ErrNotFound("workspace not found")
		}
		return nil, common.ErrInternal("could not load workspace")
	}
	return &w, nil
}

func (r *Repository) Membership(wsID, userID uuid.UUID) (*Membership, error) {
	var m Membership
	if err := r.db.First(&m, "workspace_id = ? AND user_id = ?", wsID, userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, common.ErrNotFound("workspace not found")
		}
		return nil, common.ErrInternal("could not load membership")
	}
	return &m, nil
}

func (r *Repository) SlugTaken(slug string) bool {
	var n int64
	r.db.Model(&Workspace{}).Where("slug = ?", slug).Count(&n)
	return n > 0
}

// ForUser lists the workspaces a user belongs to, with their role.
func (r *Repository) ForUser(userID uuid.UUID) ([]WorkspaceDTO, error) {
	type row struct {
		Workspace
		Role string
	}
	var rows []row
	err := r.db.Table("workspaces").
		Select("workspaces.*, memberships.role AS role").
		Joins("JOIN memberships ON memberships.workspace_id = workspaces.id").
		Where("memberships.user_id = ?", userID).
		Order("workspaces.name ASC").Scan(&rows).Error
	if err != nil {
		return nil, common.ErrInternal("could not list workspaces")
	}
	out := make([]WorkspaceDTO, 0, len(rows))
	for _, x := range rows {
		out = append(out, WorkspaceDTO{Workspace: x.Workspace, Role: x.Role})
	}
	return out, nil
}

// Members lists everyone in a workspace.
func (r *Repository) Members(wsID uuid.UUID) ([]MemberDTO, error) {
	var out []MemberDTO
	err := r.db.Table("memberships").
		Select("users.id AS user_id, users.name, users.email, users.avatar_url, memberships.role, memberships.created_at AS joined_at").
		Joins("JOIN users ON users.id = memberships.user_id").
		Where("memberships.workspace_id = ?", wsID).
		Order("users.name ASC").Scan(&out).Error
	if err != nil {
		return nil, common.ErrInternal("could not list members")
	}
	return out, nil
}

func (r *Repository) CountRole(wsID uuid.UUID, role string) int64 {
	var n int64
	r.db.Model(&Membership{}).Where("workspace_id = ? AND role = ?", wsID, role).Count(&n)
	return n
}

func (r *Repository) InvitationByHash(hash string) (*Invitation, error) {
	var i Invitation
	if err := r.db.First(&i, "token_hash = ?", hash).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, common.ErrNotFound("invitation not found")
		}
		return nil, common.ErrInternal("could not load invitation")
	}
	return &i, nil
}

func (r *Repository) InvitationByID(wsID, id uuid.UUID) (*Invitation, error) {
	var i Invitation
	if err := r.db.First(&i, "workspace_id = ? AND id = ?", wsID, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, common.ErrNotFound("invitation not found")
		}
		return nil, common.ErrInternal("could not load invitation")
	}
	return &i, nil
}

func (r *Repository) PendingForEmail(wsID uuid.UUID, email string) (*Invitation, error) {
	var i Invitation
	err := r.db.Where("workspace_id = ? AND email = ? AND accepted_at IS NULL AND revoked_at IS NULL", wsID, email).
		Order("created_at DESC").First(&i).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, common.ErrInternal("could not load invitation")
	}
	return &i, nil
}

func (r *Repository) Invitations(wsID uuid.UUID) ([]Invitation, error) {
	var rows []Invitation
	if err := r.db.Where("workspace_id = ?", wsID).Order("created_at DESC").Limit(200).Find(&rows).Error; err != nil {
		return nil, common.ErrInternal("could not list invitations")
	}
	return rows, nil
}

// Expire is a helper for tests.
func (r *Repository) Expire(id uuid.UUID) {
	r.db.Model(&Invitation{}).Where("id = ?", id).Update("expires_at", time.Now().Add(-time.Hour))
}
