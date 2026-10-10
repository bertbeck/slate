// Package users holds the person record. Roles live on workspace memberships,
// not here.
package users

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// User is a person who can sign in.
type User struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey"`
	Email       string    `gorm:"size:255;uniqueIndex;not null"`
	Name        string    `gorm:"size:120;not null"`
	AvatarURL   *string   `gorm:"size:500"`
	Timezone    string    `gorm:"size:64;not null;default:'UTC'"`
	DigestOptIn bool      `gorm:"not null;default:false"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (User) TableName() string { return "users" }

func (u *User) BeforeCreate(*gorm.DB) error {
	if u.ID == uuid.Nil {
		u.ID = uuid.New()
	}
	return nil
}

// DTO is the API shape of a user.
type DTO struct {
	ID          uuid.UUID `json:"id"`
	Email       string    `json:"email"`
	Name        string    `json:"name"`
	AvatarURL   *string   `json:"avatar_url"`
	Timezone    string    `json:"timezone"`
	DigestOptIn bool      `json:"digest_opt_in"`
	CreatedAt   time.Time `json:"created_at"`
}

// ToDTO converts a user to its API shape.
func ToDTO(u *User) *DTO {
	return &DTO{ID: u.ID, Email: u.Email, Name: u.Name, AvatarURL: u.AvatarURL,
		Timezone: u.Timezone, DigestOptIn: u.DigestOptIn, CreatedAt: u.CreatedAt}
}

// Brief is the small user reference embedded in other resources.
type Brief struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email,omitempty"`
	AvatarURL *string   `json:"avatar_url"`
}

// ToBrief converts a user to a Brief.
func ToBrief(u *User) *Brief {
	if u == nil {
		return nil
	}
	return &Brief{ID: u.ID, Name: u.Name, Email: u.Email, AvatarURL: u.AvatarURL}
}
