package workspaces

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"slate/internal/common"
	"slate/internal/config"
	"slate/internal/features/notifications"
	"slate/internal/features/users"
	"slate/internal/mail"
)

// ProjectMemberAdder lets accepted guest invitations join specific projects
// without this package importing projects.
type ProjectMemberAdder interface {
	AddMember(tx *gorm.DB, wsID, projectID, userID uuid.UUID) error
}

// Service holds the workspace rules.
type Service struct {
	repo   *Repository
	users  *users.Service
	mailer mail.Mailer
	cfg    *config.Config
	notif  *notifications.Service
	adder  ProjectMemberAdder
}

// NewService builds the workspace service.
func NewService(repo *Repository, usersSvc *users.Service, mailer mail.Mailer, cfg *config.Config, notif *notifications.Service) *Service {
	return &Service{repo: repo, users: usersSvc, mailer: mailer, cfg: cfg, notif: notif}
}

// SetProjectAdder wires the projects feature in after construction.
func (s *Service) SetProjectAdder(a ProjectMemberAdder) { s.adder = a }

// Repo exposes the repository.
func (s *Service) Repo() *Repository { return s.repo }

// Create makes a workspace and its first owner.
func (s *Service) Create(userID uuid.UUID, name string) (*WorkspaceDTO, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 120 {
		return nil, common.ErrBadRequest("workspace name must be 1–120 characters")
	}
	base := common.Slugify(name)
	if base == "" {
		base = "workspace"
	}
	slug := base
	for i := 2; s.repo.SlugTaken(slug); i++ {
		slug = fmt.Sprintf("%s-%d", base, i)
	}
	u, err := s.users.Get(userID)
	if err != nil {
		return nil, err
	}
	w := &Workspace{Name: name, Slug: slug, DigestHour: 8, Timezone: u.Timezone}
	err = s.repo.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(w).Error; err != nil {
			return err
		}
		return tx.Create(&Membership{WorkspaceID: w.ID, UserID: userID, Role: common.RoleOwner}).Error
	})
	if err != nil {
		return nil, common.ErrInternal("could not create workspace")
	}
	return &WorkspaceDTO{Workspace: *w, Role: common.RoleOwner}, nil
}

// ForUser lists a user's workspaces.
func (s *Service) ForUser(userID uuid.UUID) ([]WorkspaceDTO, error) { return s.repo.ForUser(userID) }

// Scope resolves a workspace reference for a user and returns the actor.
// Non-members get not_found so workspace existence is not leaked.
func (s *Service) Scope(ref string, userID uuid.UUID) (*Workspace, *common.Actor, error) {
	w, err := s.repo.Workspace(ref)
	if err != nil {
		return nil, nil, err
	}
	m, err := s.repo.Membership(w.ID, userID)
	if err != nil {
		return nil, nil, err
	}
	u, err := s.users.Get(userID)
	if err != nil {
		return nil, nil, err
	}
	return w, &common.Actor{UserID: userID, Name: u.Name, Email: u.Email, WorkspaceID: w.ID, Role: m.Role}, nil
}

// SettingsPatch is a partial workspace update.
type SettingsPatch struct {
	Name            *string
	SlackWebhookURL *string
	DigestHour      *int
	Timezone        *string
}

// Update changes workspace settings (admins).
func (s *Service) Update(a *common.Actor, p SettingsPatch) (*Workspace, error) {
	if !a.IsAdmin() {
		return nil, common.ErrForbidden("only admins can change workspace settings")
	}
	w, err := s.repo.Workspace(a.WorkspaceID.String())
	if err != nil {
		return nil, err
	}
	if p.Name != nil {
		n := strings.TrimSpace(*p.Name)
		if n == "" || len(n) > 120 {
			return nil, common.ErrBadRequest("workspace name must be 1–120 characters")
		}
		w.Name = n
	}
	if p.SlackWebhookURL != nil {
		v := strings.TrimSpace(*p.SlackWebhookURL)
		if v != "" && !strings.HasPrefix(v, "https://") {
			return nil, common.ErrBadRequest("the Slack webhook must be an https URL")
		}
		w.SlackWebhookURL = common.NilIfEmpty(v)
	}
	if p.DigestHour != nil {
		if *p.DigestHour < 0 || *p.DigestHour > 23 {
			return nil, common.ErrBadRequest("digest_hour must be 0–23")
		}
		w.DigestHour = *p.DigestHour
	}
	if p.Timezone != nil {
		if _, err := time.LoadLocation(*p.Timezone); err != nil {
			return nil, common.ErrBadRequest("unknown timezone %q", *p.Timezone)
		}
		w.Timezone = *p.Timezone
	}
	if err := s.repo.db.Save(w).Error; err != nil {
		return nil, common.ErrInternal("could not save workspace")
	}
	return w, nil
}

// Members lists the workspace's people.
func (s *Service) Members(a *common.Actor) ([]MemberDTO, error) {
	if a.IsGuest() {
		return nil, common.ErrForbidden("guests cannot see the member list")
	}
	return s.repo.Members(a.WorkspaceID)
}

// Directory lists members without the guest check, for internal use (mentions, assignee lookup).
func (s *Service) Directory(wsID uuid.UUID) ([]MemberDTO, error) { return s.repo.Members(wsID) }

// SetRole changes a member's role.
func (s *Service) SetRole(a *common.Actor, userID uuid.UUID, role string) error {
	if !a.IsAdmin() {
		return common.ErrForbidden("only admins can change roles")
	}
	if !common.ValidRole(role) {
		return common.ErrBadRequest("role must be owner, admin, member or guest")
	}
	target, err := s.repo.Membership(a.WorkspaceID, userID)
	if err != nil {
		return err
	}
	if (role == common.RoleOwner || target.Role == common.RoleOwner) && !a.IsOwner() {
		return common.ErrForbidden("only an owner can grant or change the owner role")
	}
	if target.Role == common.RoleOwner && role != common.RoleOwner && s.repo.CountRole(a.WorkspaceID, common.RoleOwner) <= 1 {
		return common.ErrConflict("a workspace needs at least one owner")
	}
	target.Role = role
	if err := s.repo.db.Save(target).Error; err != nil {
		return common.ErrInternal("could not change role")
	}
	return nil
}

// Remove drops a member (admins), or lets a member leave.
func (s *Service) Remove(a *common.Actor, userID uuid.UUID) error {
	if userID != a.UserID && !a.IsAdmin() {
		return common.ErrForbidden("only admins can remove other people")
	}
	target, err := s.repo.Membership(a.WorkspaceID, userID)
	if err != nil {
		return err
	}
	if target.Role == common.RoleOwner {
		if userID != a.UserID && !a.IsOwner() {
			return common.ErrForbidden("only an owner can remove an owner")
		}
		if s.repo.CountRole(a.WorkspaceID, common.RoleOwner) <= 1 {
			return common.ErrConflict("a workspace needs at least one owner")
		}
	}
	return s.repo.db.Transaction(func(tx *gorm.DB) error {
		// Items stay; the person simply stops being assignable.
		tx.Exec("UPDATE items SET assignee_id = NULL WHERE workspace_id = ? AND assignee_id = ?", a.WorkspaceID, userID)
		tx.Exec("DELETE FROM project_members WHERE user_id = ? AND project_id IN (SELECT id FROM projects WHERE workspace_id = ?)", userID, a.WorkspaceID)
		tx.Exec("DELETE FROM watchers WHERE user_id = ? AND item_id IN (SELECT id FROM items WHERE workspace_id = ?)", userID, a.WorkspaceID)
		return tx.Delete(&Membership{}, "workspace_id = ? AND user_id = ?", a.WorkspaceID, userID).Error
	})
}

// --- invitations ---------------------------------------------------------

// InviteRequest is POST /invitations.
type InviteRequest struct {
	Emails     []string `json:"emails"`
	Role       string   `json:"role"`
	ProjectIDs []string `json:"project_ids"`
}

// Invite creates (or refreshes) invitations and emails them.
func (s *Service) Invite(a *common.Actor, req InviteRequest) ([]InvitationDTO, error) {
	if !a.IsAdmin() {
		return nil, common.ErrForbidden("only admins can invite people")
	}
	if req.Role == "" {
		req.Role = common.RoleMember
	}
	if !common.ValidRole(req.Role) || (req.Role == common.RoleOwner && !a.IsOwner()) {
		return nil, common.ErrBadRequest("choose admin, member or guest")
	}
	if len(req.Emails) == 0 || len(req.Emails) > 50 {
		return nil, common.ErrBadRequest("send between 1 and 50 email addresses")
	}
	for _, p := range req.ProjectIDs {
		if _, err := uuid.Parse(p); err != nil {
			return nil, common.ErrBadRequest("project_ids must be uuids")
		}
	}
	ws, err := s.repo.Workspace(a.WorkspaceID.String())
	if err != nil {
		return nil, err
	}
	var out []InvitationDTO
	seen := map[string]bool{}
	for _, raw := range req.Emails {
		email, err := common.NormalizeEmail(raw)
		if err != nil {
			out = append(out, InvitationDTO{Invitation: Invitation{Email: strings.TrimSpace(raw)}, Status: "invalid", Note: "not a valid email address"})
			continue
		}
		if seen[email] {
			continue
		}
		seen[email] = true
		if existing, err := s.users.Repo().ByEmail(email); err == nil {
			if _, err := s.repo.Membership(a.WorkspaceID, existing.ID); err == nil {
				out = append(out, InvitationDTO{Invitation: Invitation{Email: email}, Status: "already_member", Note: "already in this workspace"})
				continue
			}
		}
		inv, err := s.repo.PendingForEmail(a.WorkspaceID, email)
		if err != nil {
			return nil, err
		}
		if inv == nil {
			inv = &Invitation{WorkspaceID: a.WorkspaceID, Email: email, InvitedBy: &a.UserID}
		}
		inv.Role = req.Role
		inv.ProjectIDs = common.StringList(req.ProjectIDs)
		dto, err := s.issue(ws, a, inv)
		if err != nil {
			return nil, err
		}
		out = append(out, *dto)
	}
	return out, nil
}

func (s *Service) issue(ws *Workspace, a *common.Actor, inv *Invitation) (*InvitationDTO, error) {
	raw := common.RandomToken()
	inv.TokenHash = common.HashToken(raw)
	inv.ExpiresAt = time.Now().Add(InvitationTTL)
	if err := s.repo.db.Save(inv).Error; err != nil {
		return nil, common.ErrInternal("could not save invitation")
	}
	link := s.cfg.AppBaseURL + "/invite?token=" + url.QueryEscape(raw)
	dev, err := s.mailer.Send(mail.Message{
		To:      inv.Email,
		Subject: fmt.Sprintf("%s invited you to %s on Slate", a.Name, ws.Name),
		Body: fmt.Sprintf("%s invited you to join %q on Slate as %s.\n\nAccept the invitation (valid 7 days):\n%s\n\nSign in with this email address (%s) to join.",
			a.Name, ws.Name, inv.Role, link, inv.Email),
		DevLink: link,
	})
	if err != nil {
		return nil, common.ErrInternal("could not send the invitation email")
	}
	return &InvitationDTO{Invitation: *inv, Status: "pending", DevLink: dev}, nil
}

// Invitations lists invitations (admins).
func (s *Service) Invitations(a *common.Actor) ([]InvitationDTO, error) {
	if !a.IsAdmin() {
		return nil, common.ErrForbidden("only admins can see invitations")
	}
	rows, err := s.repo.Invitations(a.WorkspaceID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	out := make([]InvitationDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, InvitationDTO{Invitation: r, Status: invitationStatus(&r, now)})
	}
	return out, nil
}

func invitationStatus(i *Invitation, now time.Time) string {
	switch {
	case i.AcceptedAt != nil:
		return "accepted"
	case i.RevokedAt != nil:
		return "revoked"
	case !now.Before(i.ExpiresAt):
		return "expired"
	default:
		return "pending"
	}
}

// Resend issues a fresh token and email for an invitation.
func (s *Service) Resend(a *common.Actor, id uuid.UUID) (*InvitationDTO, error) {
	if !a.IsAdmin() {
		return nil, common.ErrForbidden("only admins can resend invitations")
	}
	inv, err := s.repo.InvitationByID(a.WorkspaceID, id)
	if err != nil {
		return nil, err
	}
	if inv.AcceptedAt != nil {
		return nil, common.ErrConflict("that invitation was already accepted")
	}
	inv.RevokedAt = nil
	ws, err := s.repo.Workspace(a.WorkspaceID.String())
	if err != nil {
		return nil, err
	}
	return s.issue(ws, a, inv)
}

// Revoke cancels a pending invitation.
func (s *Service) Revoke(a *common.Actor, id uuid.UUID) error {
	if !a.IsAdmin() {
		return common.ErrForbidden("only admins can revoke invitations")
	}
	inv, err := s.repo.InvitationByID(a.WorkspaceID, id)
	if err != nil {
		return err
	}
	if inv.AcceptedAt != nil {
		return common.ErrConflict("that invitation was already accepted")
	}
	now := time.Now()
	inv.RevokedAt = &now
	return s.repo.db.Save(inv).Error
}

// InvitePreview is what the public accept page shows before sign-in.
type InvitePreview struct {
	WorkspaceName string `json:"workspace_name"`
	Email         string `json:"email"`
	Role          string `json:"role"`
	InvitedBy     string `json:"invited_by"`
	Status        string `json:"status"`
}

// Preview describes an invitation by its raw token.
func (s *Service) Preview(raw string) (*InvitePreview, error) {
	inv, err := s.repo.InvitationByHash(common.HashToken(raw))
	if err != nil {
		return nil, err
	}
	ws, err := s.repo.Workspace(inv.WorkspaceID.String())
	if err != nil {
		return nil, err
	}
	by := ""
	if inv.InvitedBy != nil {
		if u, err := s.users.Get(*inv.InvitedBy); err == nil {
			by = u.Name
		}
	}
	return &InvitePreview{WorkspaceName: ws.Name, Email: inv.Email, Role: inv.Role, InvitedBy: by, Status: invitationStatus(inv, time.Now())}, nil
}

// Accept joins the signed-in user to the workspace named by the invitation.
func (s *Service) Accept(userID uuid.UUID, raw string) (*WorkspaceDTO, error) {
	inv, err := s.repo.InvitationByHash(common.HashToken(raw))
	if err != nil {
		return nil, err
	}
	u, err := s.users.Get(userID)
	if err != nil {
		return nil, err
	}
	switch invitationStatus(inv, time.Now()) {
	case "expired", "revoked":
		return nil, common.ErrInvitationExpired("this invitation has expired — ask for a new one")
	case "accepted":
		return nil, common.ErrConflict("this invitation was already used")
	}
	if !strings.EqualFold(u.Email, inv.Email) {
		return nil, common.ErrForbidden("this invitation was sent to %s — sign in with that address", inv.Email)
	}
	err = s.repo.db.Transaction(func(tx *gorm.DB) error {
		var existing Membership
		if e := tx.First(&existing, "workspace_id = ? AND user_id = ?", inv.WorkspaceID, userID).Error; e == gorm.ErrRecordNotFound {
			if err := tx.Create(&Membership{WorkspaceID: inv.WorkspaceID, UserID: userID, Role: inv.Role}).Error; err != nil {
				return err
			}
		}
		if inv.Role == common.RoleGuest && s.adder != nil {
			for _, p := range inv.ProjectIDs {
				if pid, e := uuid.Parse(p); e == nil {
					if err := s.adder.AddMember(tx, inv.WorkspaceID, pid, userID); err != nil {
						return err
					}
				}
			}
		}
		now := time.Now()
		inv.AcceptedAt = &now
		return tx.Save(inv).Error
	})
	if err != nil {
		return nil, common.ErrInternal("could not accept invitation")
	}
	if inv.InvitedBy != nil {
		s.notif.Notify(nil, notifications.Notification{
			UserID: *inv.InvitedBy, WorkspaceID: inv.WorkspaceID, Kind: notifications.KindInviteAccept,
			Title: u.Name + " joined the workspace", ActorID: &userID, ActorName: u.Name,
		})
	}
	ws, err := s.repo.Workspace(inv.WorkspaceID.String())
	if err != nil {
		return nil, err
	}
	m, err := s.repo.Membership(ws.ID, userID)
	if err != nil {
		return nil, err
	}
	return &WorkspaceDTO{Workspace: *ws, Role: m.Role}, nil
}

// --- account deletion / export --------------------------------------------

// EraseUser removes memberships and deletes workspaces left without members.
// A sole owner of a workspace that still has other people must hand it over first.
func (s *Service) EraseUser(tx *gorm.DB, userID uuid.UUID) error {
	var mine []Membership
	if err := tx.Where("user_id = ?", userID).Find(&mine).Error; err != nil {
		return common.ErrInternal("could not load memberships")
	}
	for _, m := range mine {
		var others int64
		tx.Model(&Membership{}).Where("workspace_id = ? AND user_id <> ?", m.WorkspaceID, userID).Count(&others)
		if others == 0 {
			if err := s.DeleteWorkspaceData(tx, m.WorkspaceID); err != nil {
				return err
			}
			continue
		}
		if m.Role == common.RoleOwner {
			var owners int64
			tx.Model(&Membership{}).Where("workspace_id = ? AND role = ? AND user_id <> ?", m.WorkspaceID, common.RoleOwner, userID).Count(&owners)
			if owners == 0 {
				return common.ErrConflict("you are the only owner of a workspace that has other members — make someone else an owner first")
			}
		}
		tx.Exec("UPDATE items SET assignee_id = NULL WHERE workspace_id = ? AND assignee_id = ?", m.WorkspaceID, userID)
	}
	tx.Exec("UPDATE items SET reporter_id = NULL WHERE reporter_id = ?", userID)
	tx.Exec("UPDATE items SET verified_by = NULL WHERE verified_by = ?", userID)
	tx.Exec("UPDATE comments SET author_id = NULL WHERE author_id = ?", userID)
	tx.Exec("UPDATE activity SET actor_id = NULL WHERE actor_id = ?", userID)
	tx.Exec("UPDATE attachments SET uploader_id = NULL WHERE uploader_id = ?", userID)
	tx.Exec("UPDATE projects SET lead_id = NULL WHERE lead_id = ?", userID)
	tx.Exec("UPDATE invitations SET invited_by = NULL WHERE invited_by = ?", userID)
	tx.Exec("DELETE FROM votes WHERE user_id = ?", userID)
	tx.Exec("DELETE FROM watchers WHERE user_id = ?", userID)
	tx.Exec("DELETE FROM project_members WHERE user_id = ?", userID)
	tx.Exec("DELETE FROM api_tokens WHERE user_id = ?", userID)
	return tx.Delete(&Membership{}, "user_id = ?", userID).Error
}

// ExportUser lists the user's workspaces for the data export.
func (s *Service) ExportUser(userID uuid.UUID) (string, any, error) {
	ws, err := s.repo.ForUser(userID)
	return "workspaces", ws, err
}

// DeleteWorkspaceData removes a workspace and everything inside it.
func (s *Service) DeleteWorkspaceData(tx *gorm.DB, wsID uuid.UUID) error {
	stmts := []string{
		"DELETE FROM comments WHERE item_id IN (SELECT id FROM items WHERE workspace_id = @w)",
		"DELETE FROM attachments WHERE item_id IN (SELECT id FROM items WHERE workspace_id = @w)",
		"DELETE FROM votes WHERE item_id IN (SELECT id FROM items WHERE workspace_id = @w)",
		"DELETE FROM watchers WHERE item_id IN (SELECT id FROM items WHERE workspace_id = @w)",
		"DELETE FROM item_labels WHERE item_id IN (SELECT id FROM items WHERE workspace_id = @w)",
		"DELETE FROM activity WHERE workspace_id = @w",
		"DELETE FROM notifications WHERE workspace_id = @w",
		"UPDATE items SET parent_id = NULL WHERE workspace_id = @w",
		"DELETE FROM items WHERE workspace_id = @w",
		"DELETE FROM sprint_commitments WHERE sprint_id IN (SELECT id FROM sprints WHERE workspace_id = @w)",
		"DELETE FROM sprints WHERE workspace_id = @w",
		"DELETE FROM labels WHERE workspace_id = @w",
		"DELETE FROM import_jobs WHERE workspace_id = @w",
		"DELETE FROM project_members WHERE project_id IN (SELECT id FROM projects WHERE workspace_id = @w)",
		"DELETE FROM projects WHERE workspace_id = @w",
		"DELETE FROM api_tokens WHERE workspace_id = @w",
		"DELETE FROM invitations WHERE workspace_id = @w",
		"DELETE FROM memberships WHERE workspace_id = @w",
		"DELETE FROM workspaces WHERE id = @w",
	}
	for _, q := range stmts {
		if err := tx.Exec(q, map[string]any{"w": wsID}).Error; err != nil {
			return common.ErrInternal("could not delete workspace data")
		}
	}
	return nil
}

// Delete removes a whole workspace (owner only; slug must be typed to confirm).
func (s *Service) Delete(a *common.Actor, confirm string) error {
	if !a.IsOwner() {
		return common.ErrForbidden("only an owner can delete a workspace")
	}
	w, err := s.repo.Workspace(a.WorkspaceID.String())
	if err != nil {
		return err
	}
	if confirm != w.Slug {
		return common.ErrBadRequest("type the workspace slug (%s) to confirm", w.Slug)
	}
	return s.repo.db.Transaction(func(tx *gorm.DB) error { return s.DeleteWorkspaceData(tx, w.ID) })
}
