package users

import (
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"slate/internal/common"
)

// Repository persists users.
type Repository struct{ db *gorm.DB }

// NewRepository builds the user repository.
func NewRepository(db *gorm.DB) *Repository { return &Repository{db: db} }

// DB exposes the handle for transactions that span features.
func (r *Repository) DB() *gorm.DB { return r.db }

func (r *Repository) ByID(id uuid.UUID) (*User, error) {
	var u User
	if err := r.db.First(&u, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, common.ErrNotFound("user not found")
		}
		return nil, common.ErrInternal("could not load user")
	}
	return &u, nil
}

func (r *Repository) ByEmail(email string) (*User, error) {
	var u User
	if err := r.db.First(&u, "email = ?", strings.ToLower(strings.TrimSpace(email))).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, common.ErrNotFound("user not found")
		}
		return nil, common.ErrInternal("could not load user")
	}
	return &u, nil
}

// ByIDs loads many users keyed by id.
func (r *Repository) ByIDs(ids []uuid.UUID) (map[uuid.UUID]*User, error) {
	out := make(map[uuid.UUID]*User, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []User
	if err := r.db.Where("id IN ?", ids).Find(&rows).Error; err != nil {
		return nil, common.ErrInternal("could not load users")
	}
	for i := range rows {
		out[rows[i].ID] = &rows[i]
	}
	return out, nil
}

func (r *Repository) Create(u *User) error {
	if err := r.db.Create(u).Error; err != nil {
		return common.ErrInternal("could not create user")
	}
	return nil
}

func (r *Repository) Save(u *User) error {
	if err := r.db.Save(u).Error; err != nil {
		return common.ErrInternal("could not save user")
	}
	return nil
}

// SetIdentity links the user to an account at a provider (for example a Slack
// user id), replacing any earlier link for that provider.
func (r *Repository) SetIdentity(userID uuid.UUID, provider, externalID string, confirmed bool) error {
	id := Identity{UserID: userID, Provider: provider, ExternalID: externalID}
	if confirmed {
		now := time.Now().UTC()
		id.ConfirmedAt = &now
	}
	err := r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}, {Name: "provider"}},
		DoUpdates: clause.AssignmentColumns([]string{"external_id", "confirmed_at"}),
	}).Create(&id).Error
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return common.ErrConflict("that %s account is already linked to someone else", provider)
		}
		return common.ErrInternal("could not save the link")
	}
	return nil
}

// UserByIdentity finds the person linked to a provider id.
func (r *Repository) UserByIdentity(provider, externalID string) (*User, error) {
	var u User
	err := r.db.Joins("JOIN user_identities i ON i.user_id = users.id").
		Where("i.provider = ? AND i.external_id = ?", provider, externalID).First(&u).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, common.ErrNotFound("no one is linked to that account")
		}
		return nil, common.ErrInternal("could not look up the link")
	}
	return &u, nil
}
