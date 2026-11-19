package auth

import (
	"errors"
	"net/url"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"slate/internal/common"
	"slate/internal/config"
	"slate/internal/features/users"
	"slate/internal/mail"
)

// AccountEraser removes a user's references from a feature's tables.
type AccountEraser interface {
	EraseUser(tx *gorm.DB, userID uuid.UUID) error
}

// AccountExporter contributes a section to the data export.
type AccountExporter interface {
	ExportUser(userID uuid.UUID) (name string, data any, err error)
}

// Service ties magic links, Google sign-in, user creation and JWT issuing.
type Service struct {
	repo      *Repository
	usersSvc  *users.Service
	issuer    *TokenIssuer
	mailer    mail.Mailer
	google    *GoogleVerifier
	cfg       *config.Config
	erasers   []AccountEraser
	exporters []AccountExporter
}

// NewService builds the auth service.
func NewService(repo *Repository, usersSvc *users.Service, issuer *TokenIssuer, mailer mail.Mailer, google *GoogleVerifier, cfg *config.Config) *Service {
	return &Service{repo: repo, usersSvc: usersSvc, issuer: issuer, mailer: mailer, google: google, cfg: cfg}
}

// RegisterEraser adds a feature to account deletion.
func (s *Service) RegisterEraser(e AccountEraser) { s.erasers = append(s.erasers, e) }

// RegisterExporter adds a feature to the data export.
func (s *Service) RegisterExporter(e AccountExporter) { s.exporters = append(s.exporters, e) }

// RequestMagicLink creates a token, mails it, and returns the dev link when the
// log mailer is in use. next, if set, is an in-app path to open after sign-in.
func (s *Service) RequestMagicLink(email, next string) (devLink string, err error) {
	email, err = common.NormalizeEmail(email)
	if err != nil {
		return "", err
	}
	raw, err := s.repo.CreateMagicLink(email)
	if err != nil {
		return "", err
	}
	link := s.cfg.AppBaseURL + "/auth/verify?token=" + url.QueryEscape(raw)
	if strings.HasPrefix(next, "/") && !strings.HasPrefix(next, "//") {
		link += "&next=" + url.QueryEscape(next)
	}
	dev, mailErr := s.mailer.Send(mail.Message{
		To:      email,
		Subject: "Your Slate sign-in link",
		Body: "Click to sign in to Slate (valid for 15 minutes, single use):\n\n" + link +
			"\n\nIf you didn't ask for this, ignore it — nothing happens until the link is opened.",
		DevLink: link,
	})
	if mailErr != nil {
		return "", common.ErrInternal("could not send the sign-in email")
	}
	return dev, nil
}

// VerifyMagicLink exchanges a magic-link token for a JWT, creating the user on
// first sign-in.
func (s *Service) VerifyMagicLink(token string) (string, *users.User, error) {
	m, err := s.repo.ConsumeMagicLink(token)
	if err != nil {
		return "", nil, err
	}
	u, err := s.findOrCreate(m.Email, displayNameFromEmail(m.Email), nil)
	if err != nil {
		return "", nil, err
	}
	jwtToken, err := s.issuer.Issue(u.ID, u.Email)
	if err != nil {
		return "", nil, err
	}
	return jwtToken, u, nil
}

// SignInWithGoogle verifies a Google ID token and returns a JWT.
func (s *Service) SignInWithGoogle(idToken string) (string, *users.User, error) {
	claims, err := s.google.Verify(idToken)
	if err != nil {
		return "", nil, err
	}
	name := strings.TrimSpace(claims.Name)
	if name == "" {
		name = displayNameFromEmail(claims.Email)
	}
	u, err := s.findOrCreate(claims.Email, name, common.NilIfEmpty(claims.Picture))
	if err != nil {
		return "", nil, err
	}
	jwtToken, err := s.issuer.Issue(u.ID, u.Email)
	if err != nil {
		return "", nil, err
	}
	return jwtToken, u, nil
}

// Export builds the data export.
func (s *Service) Export(id uuid.UUID) (map[string]any, error) {
	u, err := s.usersSvc.Get(id)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"user": users.ToDTO(u)}
	for _, e := range s.exporters {
		name, data, err := e.ExportUser(id)
		if err != nil {
			return nil, err
		}
		out[name] = data
	}
	return out, nil
}

// DeleteAccount erases the user and every reference to them.
func (s *Service) DeleteAccount(id uuid.UUID) error {
	db := s.usersSvc.Repo().DB()
	return db.Transaction(func(tx *gorm.DB) error {
		for _, e := range s.erasers {
			if err := e.EraseUser(tx, id); err != nil {
				return err
			}
		}
		if err := tx.Delete(&users.Identity{}, "user_id = ?", id).Error; err != nil {
			return common.ErrInternal("could not delete account")
		}
		if err := tx.Delete(&users.User{}, "id = ?", id).Error; err != nil {
			return common.ErrInternal("could not delete account")
		}
		return nil
	})
}

func (s *Service) findOrCreate(email, displayName string, avatar *string) (*users.User, error) {
	repo := s.usersSvc.Repo()
	existing, err := repo.ByEmail(email)
	if err == nil {
		if existing.AvatarURL == nil && avatar != nil {
			existing.AvatarURL = avatar
			_ = repo.Save(existing)
		}
		return existing, nil
	}
	var apiErr *common.APIError
	if !errors.As(err, &apiErr) || apiErr.Code != common.CodeNotFound {
		return nil, err
	}
	u := &users.User{
		Email:     strings.ToLower(strings.TrimSpace(email)),
		Name:      displayName,
		AvatarURL: avatar,
		Timezone:  "UTC",
	}
	if err := repo.Create(u); err != nil {
		if existing, e2 := repo.ByEmail(email); e2 == nil {
			return existing, nil
		}
		return nil, err
	}
	return repo.ByID(u.ID)
}

func displayNameFromEmail(email string) string {
	local := email
	if i := strings.Index(email, "@"); i > 0 {
		local = email[:i]
	}
	local = strings.NewReplacer(".", " ", "_", " ", "-", " ", "+", " ").Replace(local)
	fields := strings.Fields(local)
	for i, f := range fields {
		r := []rune(f)
		r[0] = []rune(strings.ToUpper(string(r[0])))[0]
		fields[i] = string(r)
	}
	name := strings.Join(fields, " ")
	if name == "" {
		return "Friend"
	}
	return name
}
