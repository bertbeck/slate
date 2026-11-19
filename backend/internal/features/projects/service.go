package projects

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"slate/internal/common"
	"slate/internal/features/users"
)

// Perm is the level of access a caller needs on a project.
type Perm int

const (
	PermRead    Perm = iota // see the project and its items
	PermComment             // comment, vote, submit suggestions/issues (guests)
	PermWrite               // create and edit items, run sprints
	PermManage              // edit the project itself
)

var keyRe = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,5}$`)

// Service holds the project rules.
type Service struct {
	db    *gorm.DB
	users *users.Repository
}

// NewService builds the service.
func NewService(db *gorm.DB, userRepo *users.Repository) *Service {
	return &Service{db: db, users: userRepo}
}

// DB exposes the handle for sibling features.
func (s *Service) DB() *gorm.DB { return s.db }

func (s *Service) isExplicitMember(projectID, userID uuid.UUID) bool {
	var n int64
	s.db.Model(&ProjectMember{}).Where("project_id = ? AND user_id = ?", projectID, userID).Count(&n)
	return n > 0
}

// level computes the caller's access level on a project (-1 = none).
func (s *Service) level(a *common.Actor, p *Project) Perm {
	switch {
	case a.IsAdmin():
		return PermManage
	case a.Role == common.RoleMember:
		if p.Private && !s.isExplicitMember(p.ID, a.UserID) {
			return -1
		}
		if p.LeadID != nil && *p.LeadID == a.UserID {
			return PermManage
		}
		return PermWrite
	case a.IsGuest():
		if s.isExplicitMember(p.ID, a.UserID) {
			return PermComment
		}
	}
	return -1
}

// ByRef loads a project by id or (case-insensitive) key within the actor's workspace.
func (s *Service) ByRef(wsID uuid.UUID, ref string) (*Project, error) {
	var p Project
	q := s.db.Where("workspace_id = ?", wsID)
	if id, err := uuid.Parse(ref); err == nil {
		q = q.Where("id = ?", id)
	} else {
		q = q.Where("key = ?", strings.ToUpper(ref))
	}
	if err := q.First(&p).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, common.ErrNotFound("project not found")
		}
		return nil, common.ErrInternal("could not load project")
	}
	return &p, nil
}

// Authorize loads a project and checks the actor may act on it at level need.
// Projects the actor cannot see are reported as not found.
func (s *Service) Authorize(a *common.Actor, ref string, need Perm) (*Project, error) {
	p, err := s.ByRef(a.WorkspaceID, ref)
	if err != nil {
		return nil, err
	}
	return s.check(a, p, need)
}

// AuthorizeID is Authorize by project id.
func (s *Service) AuthorizeID(a *common.Actor, id uuid.UUID, need Perm) (*Project, error) {
	return s.Authorize(a, id.String(), need)
}

func (s *Service) check(a *common.Actor, p *Project, need Perm) (*Project, error) {
	lvl := s.level(a, p)
	if lvl < 0 {
		return nil, common.ErrNotFound("project not found")
	}
	if lvl < need {
		switch need {
		case PermManage:
			return nil, common.ErrForbidden("only a project lead or an admin can change this project")
		case PermWrite:
			return nil, common.ErrForbidden("guests can comment and submit suggestions, not edit")
		default:
			return nil, common.ErrForbidden("you do not have access to that")
		}
	}
	return p, nil
}

// VisibleIDs lists the ids of non-archived projects the actor can read.
func (s *Service) VisibleIDs(a *common.Actor) ([]uuid.UUID, error) {
	ps, err := s.visible(a, false)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(ps))
	for _, p := range ps {
		ids = append(ids, p.ID)
	}
	return ids, nil
}

// Visible lists non-archived projects the actor can read.
func (s *Service) Visible(a *common.Actor) ([]Project, error) { return s.visible(a, false) }

func (s *Service) visible(a *common.Actor, includeArchived bool) ([]Project, error) {
	q := s.db.Where("workspace_id = ?", a.WorkspaceID)
	if !includeArchived {
		q = q.Where("status <> ?", StatusArchived)
	}
	switch {
	case a.IsAdmin():
	case a.Role == common.RoleMember:
		q = q.Where("private = false OR id IN (?)",
			s.db.Model(&ProjectMember{}).Select("project_id").Where("user_id = ?", a.UserID))
	default:
		q = q.Where("id IN (?)",
			s.db.Model(&ProjectMember{}).Select("project_id").Where("user_id = ?", a.UserID))
	}
	var rows []Project
	if err := q.Order("name ASC").Find(&rows).Error; err != nil {
		return nil, common.ErrInternal("could not list projects")
	}
	return rows, nil
}

// List returns visible projects with counts. status: "" (not archived) | archived | all.
func (s *Service) List(a *common.Actor, status string) ([]DTO, error) {
	rows, err := s.visible(a, status == "archived" || status == "all")
	if err != nil {
		return nil, err
	}
	if status == "archived" {
		kept := rows[:0]
		for _, p := range rows {
			if p.Status == StatusArchived {
				kept = append(kept, p)
			}
		}
		rows = kept
	}
	return s.dtos(a, rows)
}

func (s *Service) dtos(a *common.Actor, rows []Project) ([]DTO, error) {
	ids := make([]uuid.UUID, len(rows))
	leads := []uuid.UUID{}
	for i, p := range rows {
		ids[i] = p.ID
		if p.LeadID != nil {
			leads = append(leads, *p.LeadID)
		}
	}
	counts, err := s.counts(ids)
	if err != nil {
		return nil, err
	}
	lead, err := s.users.ByIDs(leads)
	if err != nil {
		return nil, err
	}
	out := make([]DTO, 0, len(rows))
	for i := range rows {
		out = append(out, s.dto(a, &rows[i], counts[rows[i].ID], lead))
	}
	return out, nil
}

func (s *Service) dto(a *common.Actor, p *Project, c Counts, leads map[uuid.UUID]*users.User) DTO {
	d := DTO{
		ID: p.ID, Key: p.Key, Name: p.Name, Description: p.Description, Color: p.Color,
		RepoURL: p.RepoURL, ReadmeURL: p.ReadmeURL, ReadmeLink: readmeLink(p), WeeklyGoal: p.WeeklyGoal, WeeklyGoalWeek: dateStr(p.WeeklyGoalWeek),
		Status: p.Status, Private: p.Private, Sections: []string(p.Sections), Counts: c, CreatedAt: p.CreatedAt,
		Settings: Settings{PointsScale: p.PointsScale, DefaultSprintDays: p.DefaultSprintDays, VerificationRequired: p.VerificationRequired},
		Progress: common.NewProgress(c.Done, c.Done+c.Open, c.DonePoints, c.DonePoints+c.OpenPoints),
	}
	if d.Sections == nil {
		d.Sections = []string{}
	}
	if p.LeadID != nil {
		d.Lead = users.ToBrief(leads[*p.LeadID])
	}
	d.Intake = Intake{Enabled: p.IntakeEnabled}
	if a != nil && s.level(a, p) >= PermManage && p.IntakeToken != nil {
		d.Intake.Token = p.IntakeToken
		d.Intake.Path = "/intake/" + *p.IntakeToken
	}
	return d
}

func (s *Service) counts(ids []uuid.UUID) (map[uuid.UUID]Counts, error) {
	out := make(map[uuid.UUID]Counts, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	type row struct {
		ProjectID  uuid.UUID
		Open       int
		Done       int
		OpenPoints int
		DonePoints int
		Inbox      int
		Blocked    int
	}
	var rows []row
	err := s.db.Raw(`
		SELECT project_id,
		  COUNT(*) FILTER (WHERE triage = 'none' AND kind <> 'goal' AND status <> 'done') AS open,
		  COUNT(*) FILTER (WHERE triage = 'none' AND kind <> 'goal' AND status = 'done') AS done,
		  COALESCE(SUM(points) FILTER (WHERE triage = 'none' AND kind <> 'goal' AND status <> 'done'), 0) AS open_points,
		  COALESCE(SUM(points) FILTER (WHERE triage = 'none' AND kind <> 'goal' AND status = 'done'), 0) AS done_points,
		  COUNT(*) FILTER (WHERE triage = 'inbox') AS inbox,
		  COUNT(*) FILTER (WHERE triage = 'none' AND blocked AND status <> 'done') AS blocked
		FROM items WHERE project_id IN ? GROUP BY project_id`, ids).Scan(&rows).Error
	if err != nil {
		return nil, common.ErrInternal("could not count items")
	}
	for _, r := range rows {
		out[r.ProjectID] = Counts{Open: r.Open, Done: r.Done, OpenPoints: r.OpenPoints, DonePoints: r.DonePoints, Inbox: r.Inbox, Blocked: r.Blocked}
	}
	return out, nil
}

// DTOFor builds the DTO for one project.
func (s *Service) DTOFor(a *common.Actor, p *Project) (*DTO, error) {
	rows, err := s.dtos(a, []Project{*p})
	if err != nil {
		return nil, err
	}
	return &rows[0], nil
}

// CreateRequest is POST /projects.
type CreateRequest struct {
	Name        string   `json:"name"`
	Key         string   `json:"key"`
	Description string   `json:"description"`
	Color       string   `json:"color"`
	Sections    []string `json:"sections"`
	Private     bool     `json:"private"`
	Settings    *struct {
		PointsScale          *string `json:"points_scale"`
		DefaultSprintDays    *int    `json:"default_sprint_days"`
		VerificationRequired *bool   `json:"verification_required"`
	} `json:"settings"`
}

// Create makes a project (admins).
func (s *Service) Create(a *common.Actor, req CreateRequest) (*DTO, error) {
	if !a.IsAdmin() {
		return nil, common.ErrForbidden("only admins can create projects")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 120 {
		return nil, common.ErrBadRequest("project name must be 1–120 characters")
	}
	key := strings.ToUpper(strings.TrimSpace(req.Key))
	auto := key == ""
	if auto {
		key = SuggestKey(name)
	}
	if !keyRe.MatchString(key) {
		return nil, common.ErrBadRequest("the key must be 2–6 letters or digits and start with a letter, like BAG")
	}
	if auto {
		base := key
		for i := 2; s.keyTaken(a.WorkspaceID, key); i++ {
			key = fmt.Sprintf("%s%d", base[:min(len(base), 5)], i)
			if len(key) > 6 {
				return nil, common.ErrConflict("could not find a free key — choose one")
			}
		}
	} else if s.keyTaken(a.WorkspaceID, key) {
		return nil, common.ErrConflict("the key %s is already used by another project", key)
	}
	color := req.Color
	if color == "" {
		color = palette[int(time.Now().UnixNano()/1000)%len(palette)]
	}
	p := &Project{WorkspaceID: a.WorkspaceID, Key: key, Name: name, Description: req.Description, Color: color,
		Status: StatusActive, Sections: cleanList(req.Sections), PointsScale: ScaleFibonacci, DefaultSprintDays: 14,
		Private: req.Private, NextItemNumber: 1, LeadID: &a.UserID}
	if req.Settings != nil {
		if err := applySettings(p, req.Settings.PointsScale, req.Settings.DefaultSprintDays, req.Settings.VerificationRequired); err != nil {
			return nil, err
		}
	}
	if err := s.db.Create(p).Error; err != nil {
		return nil, common.ErrInternal("could not create project")
	}
	if p.Private {
		s.db.Create(&ProjectMember{ProjectID: p.ID, UserID: a.UserID})
	}
	return s.DTOFor(a, p)
}

var palette = []string{"#4F46E5", "#0EA5E9", "#10B981", "#F59E0B", "#EF4444", "#8B5CF6", "#EC4899", "#14B8A6"}

func (s *Service) keyTaken(wsID uuid.UUID, key string) bool {
	var n int64
	s.db.Model(&Project{}).Where("workspace_id = ? AND key = ?", wsID, key).Count(&n)
	return n > 0
}

// SuggestKey derives a project key from its name: initials of 2+ words, else the first letters.
func SuggestKey(name string) string {
	words := strings.FieldsFunc(strings.ToUpper(name), func(r rune) bool { return !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') })
	var b strings.Builder
	if len(words) >= 2 {
		for _, w := range words {
			if w[0] >= 'A' && w[0] <= 'Z' {
				b.WriteByte(w[0])
			}
			if b.Len() == 6 {
				break
			}
		}
	}
	if b.Len() < 3 {
		b.Reset()
		for _, w := range words {
			for _, r := range w {
				if r >= 'A' && r <= 'Z' || (b.Len() > 0 && r >= '0' && r <= '9') {
					b.WriteRune(r)
				}
				if b.Len() == 3 {
					break
				}
			}
			if b.Len() == 3 {
				break
			}
		}
	}
	k := b.String()
	if len(k) < 2 {
		k = "PRJ"
	}
	return k
}

func applySettings(p *Project, scale *string, days *int, verify *bool) error {
	if scale != nil {
		switch *scale {
		case ScaleFibonacci, ScaleLinear, ScaleHours, ScaleNone:
			p.PointsScale = *scale
		default:
			return common.ErrBadRequest("points_scale must be fibonacci, linear, hours or none")
		}
	}
	if days != nil {
		if *days < 1 || *days > 90 {
			return common.ErrBadRequest("default_sprint_days must be 1–90")
		}
		p.DefaultSprintDays = *days
	}
	if verify != nil {
		p.VerificationRequired = *verify
	}
	return nil
}

func cleanList(in []string) common.StringList {
	out := common.StringList{}
	seen := map[string]bool{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s != "" && len(s) <= 60 && !seen[strings.ToLower(s)] {
			seen[strings.ToLower(s)] = true
			out = append(out, s)
		}
	}
	return out
}

// Get returns one project the actor can see.
func (s *Service) Get(a *common.Actor, ref string) (*DTO, error) {
	p, err := s.Authorize(a, ref, PermRead)
	if err != nil {
		return nil, err
	}
	return s.DTOFor(a, p)
}

// Update applies a partial update (project lead or admin).
func (s *Service) Update(a *common.Actor, ref string, patch map[string]any) (*DTO, error) {
	p, err := s.Authorize(a, ref, PermManage)
	if err != nil {
		return nil, err
	}
	str := func(k string) (string, bool) { v, ok := patch[k].(string); return v, ok }
	if v, ok := str("name"); ok {
		v = strings.TrimSpace(v)
		if v == "" || len(v) > 120 {
			return nil, common.ErrBadRequest("project name must be 1–120 characters")
		}
		p.Name = v
	}
	if v, ok := str("description"); ok {
		p.Description = v
	}
	if v, ok := str("weekly_goal"); ok {
		v = strings.TrimSpace(v)
		if len(v) > 300 {
			return nil, common.ErrBadRequest("the weekly goal must be 300 characters or fewer")
		}
		if v != p.WeeklyGoal {
			p.WeeklyGoal = v
			if v == "" {
				p.WeeklyGoalWeek = nil
			} else {
				m := WeekStart(common.Today())
				p.WeeklyGoalWeek = &m
			}
		}
	}
	for _, f := range []struct {
		key string
		dst *string
	}{{"repo_url", &p.RepoURL}, {"readme_url", &p.ReadmeURL}} {
		if v, ok := str(f.key); ok {
			v = strings.TrimSpace(v)
			if v != "" && (len(v) > 300 || !(strings.HasPrefix(v, "https://") || strings.HasPrefix(v, "http://"))) {
				return nil, common.ErrBadRequest("%s must be a web address starting with https://", f.key)
			}
			*f.dst = v
		}
	}
	if v, ok := str("color"); ok && v != "" {
		p.Color = v
	}
	if v, ok := str("status"); ok {
		switch v {
		case StatusActive, StatusPaused, StatusDone, StatusArchived:
			p.Status = v
		default:
			return nil, common.ErrBadRequest("status must be active, paused, done or archived")
		}
	}
	if raw, ok := patch["sections"].([]any); ok {
		list := make([]string, 0, len(raw))
		for _, x := range raw {
			if sv, ok := x.(string); ok {
				list = append(list, sv)
			}
		}
		p.Sections = cleanList(list)
	}
	if v, ok := patch["private"].(bool); ok {
		if !a.IsAdmin() {
			return nil, common.ErrForbidden("only admins can change project privacy")
		}
		p.Private = v
	}
	if _, has := patch["lead_id"]; has {
		switch v := patch["lead_id"].(type) {
		case nil:
			p.LeadID = nil
		case string:
			id, err := common.ParseUUID(v, "lead_id")
			if err != nil {
				return nil, err
			}
			var n int64
			s.db.Table("memberships").Where("workspace_id = ? AND user_id = ?", a.WorkspaceID, id).Count(&n)
			if n == 0 {
				return nil, common.ErrBadRequest("the lead must be a member of the workspace")
			}
			p.LeadID = &id
		}
	}
	if st, ok := patch["settings"].(map[string]any); ok {
		var scale *string
		var days *int
		var verify *bool
		if v, ok := st["points_scale"].(string); ok {
			scale = &v
		}
		if v, ok := st["default_sprint_days"].(float64); ok {
			d := int(v)
			days = &d
		}
		if v, ok := st["verification_required"].(bool); ok {
			verify = &v
		}
		if err := applySettings(p, scale, days, verify); err != nil {
			return nil, err
		}
	}
	if err := s.db.Save(p).Error; err != nil {
		return nil, common.ErrInternal("could not save project")
	}
	return s.DTOFor(a, p)
}

// Delete permanently removes a project and its items (owner, typed key).
func (s *Service) Delete(a *common.Actor, ref, confirm string) error {
	if !a.IsOwner() {
		return common.ErrForbidden("only an owner can permanently delete a project (archive it instead)")
	}
	p, err := s.Authorize(a, ref, PermManage)
	if err != nil {
		return err
	}
	if strings.ToUpper(confirm) != p.Key {
		return common.ErrBadRequest("type the project key (%s) to confirm", p.Key)
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		for _, q := range []string{
			"DELETE FROM comments WHERE item_id IN (SELECT id FROM items WHERE project_id = @p)",
			"DELETE FROM attachments WHERE item_id IN (SELECT id FROM items WHERE project_id = @p)",
			"DELETE FROM votes WHERE item_id IN (SELECT id FROM items WHERE project_id = @p)",
			"DELETE FROM watchers WHERE item_id IN (SELECT id FROM items WHERE project_id = @p)",
			"DELETE FROM item_labels WHERE item_id IN (SELECT id FROM items WHERE project_id = @p)",
			"DELETE FROM activity WHERE project_id = @p",
			"UPDATE items SET parent_id = NULL WHERE project_id = @p",
			"DELETE FROM items WHERE project_id = @p",
			"DELETE FROM sprint_commitments WHERE sprint_id IN (SELECT id FROM sprints WHERE project_id = @p)",
			"DELETE FROM sprints WHERE project_id = @p",
			"DELETE FROM import_jobs WHERE project_id = @p",
			"DELETE FROM project_members WHERE project_id = @p",
			"DELETE FROM projects WHERE id = @p",
		} {
			if err := tx.Exec(q, map[string]any{"p": p.ID}).Error; err != nil {
				return common.ErrInternal("could not delete project")
			}
		}
		return nil
	})
}

// NextNumber atomically reserves the next item number for a project.
func (s *Service) NextNumber(tx *gorm.DB, projectID uuid.UUID) (int, error) {
	var p Project
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "next_item_number").First(&p, "id = ?", projectID).Error; err != nil {
		return 0, common.ErrInternal("could not reserve an item number")
	}
	n := p.NextItemNumber
	if err := tx.Model(&Project{}).Where("id = ?", projectID).Update("next_item_number", n+1).Error; err != nil {
		return 0, common.ErrInternal("could not reserve an item number")
	}
	return n, nil
}

// --- members -------------------------------------------------------------

// Member is a person with explicit access to a project.
type Member struct {
	users.Brief
	Role string `json:"role"`
}

// Members lists the people who can see a project.
func (s *Service) Members(a *common.Actor, ref string) ([]Member, error) {
	p, err := s.Authorize(a, ref, PermRead)
	if err != nil {
		return nil, err
	}
	q := s.db.Table("memberships").
		Select("users.id, users.name, users.email, users.avatar_url, memberships.role").
		Joins("JOIN users ON users.id = memberships.user_id").
		Where("memberships.workspace_id = ?", a.WorkspaceID).Order("users.name")
	if p.Private {
		q = q.Where("memberships.role IN ('owner','admin') OR users.id IN (?)",
			s.db.Model(&ProjectMember{}).Select("user_id").Where("project_id = ?", p.ID))
	} else {
		q = q.Where("memberships.role <> 'guest' OR users.id IN (?)",
			s.db.Model(&ProjectMember{}).Select("user_id").Where("project_id = ?", p.ID))
	}
	var out []Member
	if err := q.Scan(&out).Error; err != nil {
		return nil, common.ErrInternal("could not list project members")
	}
	return out, nil
}

// AddMember gives a workspace member explicit access (admins). Also satisfies workspaces.ProjectMemberAdder.
func (s *Service) AddMember(tx *gorm.DB, wsID, projectID, userID uuid.UUID) error {
	if tx == nil {
		tx = s.db
	}
	var n int64
	tx.Model(&Project{}).Where("id = ? AND workspace_id = ?", projectID, wsID).Count(&n)
	if n == 0 {
		return nil // stale id on an invitation: skip quietly
	}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&ProjectMember{ProjectID: projectID, UserID: userID}).Error
}

// GrantMember is the admin-facing add.
func (s *Service) GrantMember(a *common.Actor, ref string, userID uuid.UUID) error {
	if !a.IsAdmin() {
		return common.ErrForbidden("only admins can change project access")
	}
	p, err := s.Authorize(a, ref, PermManage)
	if err != nil {
		return err
	}
	var n int64
	s.db.Table("memberships").Where("workspace_id = ? AND user_id = ?", a.WorkspaceID, userID).Count(&n)
	if n == 0 {
		return common.ErrBadRequest("that person is not in this workspace")
	}
	return s.AddMember(nil, a.WorkspaceID, p.ID, userID)
}

// RevokeMember removes explicit access (admins).
func (s *Service) RevokeMember(a *common.Actor, ref string, userID uuid.UUID) error {
	if !a.IsAdmin() {
		return common.ErrForbidden("only admins can change project access")
	}
	p, err := s.Authorize(a, ref, PermManage)
	if err != nil {
		return err
	}
	return s.db.Delete(&ProjectMember{}, "project_id = ? AND user_id = ?", p.ID, userID).Error
}

// SetIntake turns the public intake form on or off (generating the token once).
func (s *Service) SetIntake(a *common.Actor, ref string, enabled bool) (*DTO, error) {
	p, err := s.Authorize(a, ref, PermManage)
	if err != nil {
		return nil, err
	}
	p.IntakeEnabled = enabled
	if enabled && p.IntakeToken == nil {
		t := common.RandomToken()[:32]
		p.IntakeToken = &t
	}
	if err := s.db.Save(p).Error; err != nil {
		return nil, common.ErrInternal("could not change intake")
	}
	return s.DTOFor(a, p)
}

// ByIntakeToken finds the project behind a public intake link.
func (s *Service) ByIntakeToken(token string) (*Project, error) {
	var p Project
	if err := s.db.First(&p, "intake_token = ? AND intake_enabled = true AND status <> ?", token, StatusArchived).Error; err != nil {
		return nil, common.ErrNotFound("this form is not available")
	}
	return &p, nil
}

// --- erase / export -------------------------------------------------------

// EraseUser is handled by workspaces.EraseUser (it owns the cross-table cleanup).
func (s *Service) EraseUser(tx *gorm.DB, id uuid.UUID) error { return nil }

// readmeLink is the explicit README link, or one derived from a GitHub repo.
func readmeLink(p *Project) string {
	if p.ReadmeURL != "" {
		return p.ReadmeURL
	}
	if strings.HasPrefix(p.RepoURL, "https://github.com/") {
		return strings.TrimSuffix(strings.TrimRight(p.RepoURL, "/"), ".git") + "/blob/HEAD/README.md"
	}
	return ""
}

// WeekStart returns the Monday of the week containing d.
func WeekStart(d time.Time) time.Time {
	d = time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)
	return d.AddDate(0, 0, -((int(d.Weekday()) + 6) % 7))
}

func dateStr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format("2006-01-02")
	return &s
}
