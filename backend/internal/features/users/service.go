package users

import (
	"strings"
	"time"

	"github.com/google/uuid"

	"slate/internal/common"
)

// Service holds the user rules.
type Service struct{ repo *Repository }

// NewService builds the user service.
func NewService(repo *Repository) *Service { return &Service{repo: repo} }

// Repo exposes the repository to sibling services.
func (s *Service) Repo() *Repository { return s.repo }

// Get loads a user.
func (s *Service) Get(id uuid.UUID) (*User, error) { return s.repo.ByID(id) }

// ProfilePatch is a partial update of the signed-in user.
type ProfilePatch struct {
	Name        *string
	AvatarURL   *string
	Timezone    *string
	DigestOptIn *bool
}

// UpdateProfile applies a partial profile update.
func (s *Service) UpdateProfile(id uuid.UUID, p ProfilePatch) (*User, error) {
	u, err := s.repo.ByID(id)
	if err != nil {
		return nil, err
	}
	if p.Name != nil {
		n := strings.TrimSpace(*p.Name)
		if n == "" || len(n) > 120 {
			return nil, common.ErrBadRequest("name must be 1–120 characters")
		}
		u.Name = n
	}
	if p.AvatarURL != nil {
		u.AvatarURL = common.NilIfEmpty(*p.AvatarURL)
	}
	if p.Timezone != nil {
		tz := strings.TrimSpace(*p.Timezone)
		if _, err := time.LoadLocation(tz); err != nil || tz == "" {
			return nil, common.ErrBadRequest("unknown timezone %q", tz)
		}
		u.Timezone = tz
	}
	if p.DigestOptIn != nil {
		u.DigestOptIn = *p.DigestOptIn
	}
	if err := s.repo.Save(u); err != nil {
		return nil, err
	}
	return u, nil
}
