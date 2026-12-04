package items

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"slate/internal/common"
	"slate/internal/config"
	"slate/internal/events"
	"slate/internal/features/notifications"
	"slate/internal/features/projects"
	"slate/internal/features/users"
	"slate/internal/features/workspaces"
)

// Service holds the item rules.
type Service struct {
	db       *gorm.DB
	projects *projects.Service
	users    *users.Repository
	ws       *workspaces.Service
	notif    *notifications.Service
	cfg      *config.Config
	events   *events.Bus // optional; see SetEvents
}

// NewService builds the service.
func NewService(db *gorm.DB, p *projects.Service, u *users.Repository, ws *workspaces.Service, n *notifications.Service, cfg *config.Config) *Service {
	return &Service{db: db, projects: p, users: u, ws: ws, notif: n, cfg: cfg}
}

// DB exposes the handle for sibling features.
func (s *Service) DB() *gorm.DB { return s.db }

// --- hydration ------------------------------------------------------------

// Hydrate turns rows into DTOs with people, labels, sprint names and child progress.
func (s *Service) Hydrate(rows []Item) ([]ItemDTO, error) {
	out := make([]ItemDTO, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	ids := make([]uuid.UUID, len(rows))
	userIDs := []uuid.UUID{}
	sprintIDs := []uuid.UUID{}
	parentIDs := []uuid.UUID{}
	for i, r := range rows {
		ids[i] = r.ID
		for _, u := range []*uuid.UUID{r.AssigneeID, r.ReporterID, r.VerifiedBy} {
			if u != nil {
				userIDs = append(userIDs, *u)
			}
		}
		if r.SprintID != nil {
			sprintIDs = append(sprintIDs, *r.SprintID)
		}
		if r.ParentID != nil {
			parentIDs = append(parentIDs, *r.ParentID)
		}
	}
	people, err := s.users.ByIDs(userIDs)
	if err != nil {
		return nil, err
	}
	labels := map[uuid.UUID][]projects.Label{}
	{
		type lr struct {
			ItemID uuid.UUID
			projects.Label
		}
		var lrows []lr
		s.db.Table("item_labels").
			Select("item_labels.item_id, labels.id, labels.name, labels.color").
			Joins("JOIN labels ON labels.id = item_labels.label_id").
			Where("item_labels.item_id IN ?", ids).Order("labels.name").Scan(&lrows)
		for _, l := range lrows {
			labels[l.ItemID] = append(labels[l.ItemID], l.Label)
		}
	}
	sprintNames := map[uuid.UUID]string{}
	if len(sprintIDs) > 0 {
		type nr struct {
			ID   uuid.UUID
			Name string
		}
		var nrows []nr
		s.db.Table("sprints").Select("id, name").Where("id IN ?", sprintIDs).Scan(&nrows)
		for _, n := range nrows {
			sprintNames[n.ID] = n.Name
		}
	}
	parentKeys := map[uuid.UUID]string{}
	if len(parentIDs) > 0 {
		type kr struct {
			ID  uuid.UUID
			Key string
		}
		var krows []kr
		s.db.Table("items").Select("id, key").Where("id IN ?", parentIDs).Scan(&krows)
		for _, k := range krows {
			parentKeys[k.ID] = k.Key
		}
	}
	type childAgg struct {
		ParentID   uuid.UUID
		N          int
		Done       int
		Points     int
		DonePoints int
	}
	childs := map[uuid.UUID]childAgg{}
	{
		var agg []childAgg
		s.db.Raw(`SELECT parent_id, COUNT(*) AS n,
			COUNT(*) FILTER (WHERE status = 'done') AS done,
			COALESCE(SUM(points), 0) AS points,
			COALESCE(SUM(points) FILTER (WHERE status = 'done'), 0) AS done_points
			FROM items WHERE parent_id IN ? AND triage = 'none' GROUP BY parent_id`, ids).Scan(&agg)
		for _, c := range agg {
			childs[c.ParentID] = c
		}
	}
	for i := range rows {
		r := &rows[i]
		d := ItemDTO{
			ID: r.ID, Key: r.Key, ProjectID: r.ProjectID, ProjectKey: projectKeyOf(r.Key), Number: r.Number,
			Kind: r.Kind, Title: r.Title, Description: r.Description, Status: r.Status,
			Blocked: r.Blocked, BlockedReason: r.BlockedReason, NeedsVerification: r.NeedsVerification,
			VerifiedAt: r.VerifiedAt, Priority: r.Priority, Points: r.Points, Severity: r.Severity,
			SprintID: r.SprintID, ParentID: r.ParentID, Section: r.Section,
			DueDate: common.DateString(r.DueDate), StartDate: common.DateString(r.StartDate),
			Links: parseLinks(r.Links), Source: r.Source, JiraKey: r.JiraKey, Position: r.Position,
			Votes: r.VoteCount, Triage: r.Triage, TriageReason: r.TriageReason,
			DoneAt: r.DoneAt, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, LastActivityAt: r.LastActivityAt,
			Labels: labels[r.ID],
		}
		if d.Labels == nil {
			d.Labels = []projects.Label{}
		}
		if r.AssigneeID != nil {
			d.Assignee = users.ToBrief(people[*r.AssigneeID])
		}
		if r.ReporterID != nil {
			d.Reporter = users.ToBrief(people[*r.ReporterID])
		}
		if r.VerifiedBy != nil {
			d.VerifiedBy = users.ToBrief(people[*r.VerifiedBy])
		}
		if r.SprintID != nil {
			d.SprintName = sprintNames[*r.SprintID]
		}
		if r.ParentID != nil {
			d.ParentKey = parentKeys[*r.ParentID]
		}
		if c, ok := childs[r.ID]; ok {
			d.ChildCount, d.ChildDone = c.N, c.Done
			p := common.NewProgress(c.Done, c.N, c.DonePoints, c.Points)
			d.Progress = &p
		}
		out[i] = d
	}
	return out, nil
}

func projectKeyOf(key string) string {
	if i := strings.LastIndex(key, "-"); i > 0 {
		return key[:i]
	}
	return key
}

// --- lookup ----------------------------------------------------------------

// ByKey loads an item in the actor's workspace and authorizes it at level need.
func (s *Service) ByKey(a *common.Actor, key string, need projects.Perm) (*Item, *projects.Project, error) {
	var it Item
	if err := s.db.First(&it, "workspace_id = ? AND key = ?", a.WorkspaceID, strings.ToUpper(strings.TrimSpace(key))).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, common.ErrNotFound("item %s not found", key)
		}
		return nil, nil, common.ErrInternal("could not load item")
	}
	p, err := s.projects.AuthorizeID(a, it.ProjectID, need)
	if err != nil {
		if common.IsNotFound(err) {
			return nil, nil, common.ErrNotFound("item %s not found", key)
		}
		return nil, nil, err
	}
	return &it, p, nil
}

// --- members & mentions ------------------------------------------------------

func norm(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// FindMember resolves a loose reference ("rudra", "bert.beckmann", an email, a uuid) to a workspace member.
func (s *Service) FindMember(wsID uuid.UUID, ref string) (*workspaces.MemberDTO, error) {
	dir, err := s.ws.Directory(wsID)
	if err != nil {
		return nil, err
	}
	return matchMember(dir, ref), nil
}

func matchMember(dir []workspaces.MemberDTO, ref string) *workspaces.MemberDTO {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil
	}
	if id, err := uuid.Parse(ref); err == nil {
		for i := range dir {
			if dir[i].UserID == id {
				return &dir[i]
			}
		}
		return nil
	}
	if strings.Contains(ref, "@") {
		for i := range dir {
			if strings.EqualFold(dir[i].Email, ref) {
				return &dir[i]
			}
		}
		return nil
	}
	n := norm(ref)
	if n == "" {
		return nil
	}
	var prefix *workspaces.MemberDTO
	for i := range dir {
		full := norm(dir[i].Name)
		first := norm(strings.Fields(dir[i].Name + " x")[0])
		local := norm(strings.SplitN(dir[i].Email, "@", 2)[0])
		if n == full || n == first || n == local {
			return &dir[i]
		}
		if prefix == nil && (strings.HasPrefix(full, n) || strings.HasPrefix(local, n)) {
			prefix = &dir[i]
		}
	}
	return prefix
}

// assignable checks that userID is a non-guest member of the workspace.
func (s *Service) assignable(wsID, userID uuid.UUID) error {
	dir, err := s.ws.Directory(wsID)
	if err != nil {
		return err
	}
	for _, m := range dir {
		if m.UserID == userID {
			if m.Role == common.RoleGuest {
				return common.ErrBadRequest("guests cannot be assigned work")
			}
			return nil
		}
	}
	return common.ErrBadRequest("that person is not in this workspace")
}

// --- create ------------------------------------------------------------------

// CreateRequest is POST /projects/:p/items.
type CreateRequest struct {
	Kind              string     `json:"kind"`
	Title             string     `json:"title"`
	Description       string     `json:"description"`
	Status            string     `json:"status"`
	Priority          string     `json:"priority"`
	Points            *int       `json:"points"`
	Severity          string     `json:"severity"`
	AssigneeID        *uuid.UUID `json:"assignee_id"`
	SprintID          *uuid.UUID `json:"sprint_id"`
	ParentKey         string     `json:"parent_key"`
	Section           string     `json:"section"`
	Labels            []string   `json:"labels"`
	DueDate           *string    `json:"due_date"`
	StartDate         *string    `json:"start_date"`
	Links             []Link     `json:"links"`
	Blocked           bool       `json:"blocked"`
	BlockedReason     string     `json:"blocked_reason"`
	NeedsVerification *bool      `json:"needs_verification"`

	// Internal: set by quick-add, intake and import.
	Source     string     `json:"-"`
	JiraKey    string     `json:"-"`
	ReporterID *uuid.UUID `json:"-"`
	Import     bool       `json:"-"`
	CreatedAt  *time.Time `json:"-"`
	DoneAt     *time.Time `json:"-"`
	Reporter   string     `json:"-"` // free-text reporter from an import
}

func validPoints(scale string, pts int) bool {
	switch scale {
	case projects.ScaleNone:
		return false
	case projects.ScaleLinear:
		return pts >= 1 && pts <= 10
	case projects.ScaleHours:
		return pts == 4 || pts == 8
	default:
		switch pts {
		case 1, 2, 3, 5, 8, 13, 21:
			return true
		}
		return false
	}
}

// Create adds an item to a project. The caller has authorized the actor at PermComment or better.
func (s *Service) Create(a *common.Actor, p *projects.Project, req CreateRequest) (*ItemDTO, error) {
	it, err := s.create(a, p, req)
	if err != nil {
		return nil, err
	}
	dtos, err := s.Hydrate([]Item{*it})
	if err != nil {
		return nil, err
	}
	return &dtos[0], nil
}

func (s *Service) create(a *common.Actor, p *projects.Project, req CreateRequest) (*Item, error) {
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	if kind == "" {
		kind = KindTask
	}
	if !inList(Kinds, kind) {
		return nil, common.ErrBadRequest("kind must be one of %s", strings.Join(Kinds, ", "))
	}
	if a.IsGuest() && !req.Import && kind != KindSuggestion && kind != KindIssue {
		return nil, common.ErrForbidden("guests can submit suggestions and issues")
	}
	title := strings.TrimSpace(req.Title)
	if title == "" || len(title) > 300 {
		return nil, common.ErrBadRequest("title must be 1–300 characters")
	}
	it := &Item{WorkspaceID: p.WorkspaceID, ProjectID: p.ID, Kind: kind, Title: title, Description: req.Description,
		Status: StatusBacklog, Priority: "medium", Source: SourceApp, Triage: TriageNone,
		Blocked: req.Blocked, BlockedReason: req.BlockedReason, JiraKey: req.JiraKey}
	if req.Source != "" {
		it.Source = req.Source
	}
	if req.Status != "" {
		if !inList(Statuses, req.Status) {
			return nil, common.ErrBadRequest("status must be one of %s", strings.Join(Statuses, ", "))
		}
		it.Status = req.Status
	}
	if req.Priority != "" {
		if !inList(Priorities, req.Priority) {
			return nil, common.ErrBadRequest("priority must be one of %s", strings.Join(Priorities, ", "))
		}
		it.Priority = req.Priority
	}
	if kind == KindBug || kind == KindDeficiency {
		it.Severity = "s3"
		if req.Severity != "" {
			if !inList(Severities, req.Severity) {
				return nil, common.ErrBadRequest("severity must be s1, s2, s3 or s4")
			}
			it.Severity = req.Severity
		}
	}
	if kind == KindSuggestion || kind == KindIssue {
		it.Triage = TriageInbox
	}
	if req.Points != nil {
		if !req.Import && !validPoints(p.PointsScale, *req.Points) {
			return nil, common.ErrBadRequest("points must fit this project's scale (%s)", scaleHint(p.PointsScale))
		}
		it.Points = req.Points
	}
	if req.Section != "" && !req.Import {
		sec, err := matchSection(p, req.Section)
		if err != nil {
			return nil, err
		}
		it.Section = sec
	} else {
		it.Section = strings.TrimSpace(req.Section)
	}
	var err error
	if req.DueDate != nil && *req.DueDate != "" {
		t, e := common.ParseDate(*req.DueDate)
		if e != nil {
			return nil, e
		}
		it.DueDate = &t
	}
	if req.StartDate != nil && *req.StartDate != "" {
		t, e := common.ParseDate(*req.StartDate)
		if e != nil {
			return nil, e
		}
		it.StartDate = &t
	}
	if len(req.Links) > 0 {
		for _, l := range req.Links {
			if !strings.HasPrefix(l.URL, "http://") && !strings.HasPrefix(l.URL, "https://") {
				return nil, common.ErrBadRequest("links must start with http:// or https://")
			}
		}
		it.Links = common.ToJSON(req.Links)
	}
	if req.NeedsVerification != nil {
		it.NeedsVerification = *req.NeedsVerification
	} else if kind == KindBug && p.VerificationRequired {
		it.NeedsVerification = true
	}
	if req.AssigneeID != nil {
		if !req.Import {
			if err = s.assignable(p.WorkspaceID, *req.AssigneeID); err != nil {
				return nil, err
			}
		}
		it.AssigneeID = req.AssigneeID
	}
	if req.SprintID != nil && kind != KindGoal {
		if _, err = s.checkSprint(s.db, p, *req.SprintID, req.Import); err != nil {
			return nil, err
		}
		it.SprintID = req.SprintID
	}
	if it.Status == StatusDone {
		now := time.Now()
		if req.DoneAt != nil {
			now = *req.DoneAt
		}
		it.DoneAt = &now
		it.Blocked = false
	}
	if req.ReporterID != nil {
		it.ReporterID = req.ReporterID
	} else if a != nil && a.UserID != uuid.Nil {
		it.ReporterID = &a.UserID
	}
	if req.CreatedAt != nil {
		it.CreatedAt = *req.CreatedAt
		it.LastActivityAt = *req.CreatedAt
	}

	err = s.db.Transaction(func(tx *gorm.DB) error {
		if req.ParentKey != "" {
			parent, e := s.checkParent(tx, p, nil, kind, req.ParentKey)
			if e != nil {
				return e
			}
			it.ParentID = &parent.ID
		}
		n, e := s.projects.NextNumber(tx, p.ID)
		if e != nil {
			return e
		}
		it.Number = n
		it.Key = fmt.Sprintf("%s-%d", p.Key, n)
		var maxPos float64
		tx.Model(&Item{}).Where("project_id = ? AND status = ?", p.ID, it.Status).Select("COALESCE(MAX(position), 0)").Scan(&maxPos)
		it.Position = maxPos + 1024
		if err := tx.Create(it).Error; err != nil {
			return common.ErrInternal("could not create item")
		}
		if len(req.Labels) > 0 {
			if e := s.setLabels(tx, p.WorkspaceID, it.ID, req.Labels); e != nil {
				return e
			}
		}
		if a != nil && a.UserID != uuid.Nil && !req.Import {
			s.record(tx, a, it, "created", "", nil, it.Title)
			tx.Create(&Watcher{ItemID: it.ID, UserID: a.UserID})
		}
		if it.AssigneeID != nil && !req.Import {
			if a == nil || *it.AssigneeID != a.UserID {
				tx.Clauses(onConflictNothing).Create(&Watcher{ItemID: it.ID, UserID: *it.AssigneeID})
			}
			if a != nil {
				s.notif.Notify(tx, notifications.Notification{
					UserID: *it.AssigneeID, WorkspaceID: it.WorkspaceID, Kind: notifications.KindAssigned,
					ItemID: &it.ID, ItemKey: it.Key, Title: it.Title, Body: "assigned you " + it.Key,
					ActorID: &a.UserID, ActorName: a.Name,
				})
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !req.Import {
		s.emitCreated(a, it, p.Key)
	}
	return it, nil
}

func scaleHint(scale string) string {
	switch scale {
	case projects.ScaleLinear:
		return "1–10"
	case projects.ScaleHours:
		return "4 or 8 hours"
	case projects.ScaleNone:
		return "points are switched off"
	}
	return "1, 2, 3, 5, 8, 13, 21"
}

func matchSection(p *projects.Project, sec string) (string, error) {
	sec = strings.TrimSpace(sec)
	if len(p.Sections) == 0 {
		return sec, nil
	}
	for _, s := range p.Sections {
		if strings.EqualFold(s, sec) {
			return s, nil
		}
	}
	return "", common.ErrBadRequest("section must be one of: %s", strings.Join(p.Sections, ", "))
}

// checkSprint verifies a sprint can take items from project p.
func (s *Service) checkSprint(tx *gorm.DB, p *projects.Project, id uuid.UUID, allowClosed bool) (string, error) {
	var row struct {
		ID        uuid.UUID
		Name      string
		State     string
		ProjectID *uuid.UUID
	}
	if err := tx.Table("sprints").Select("id, name, state, project_id").
		Where("id = ? AND workspace_id = ?", id, p.WorkspaceID).Take(&row).Error; err != nil {
		return "", common.ErrBadRequest("that sprint does not exist")
	}
	if row.ProjectID != nil && *row.ProjectID != p.ID {
		return "", common.ErrBadRequest("that sprint belongs to a different project")
	}
	if row.State == "closed" && !allowClosed {
		return "", common.ErrBadRequest("that sprint is closed")
	}
	return row.Name, nil
}

// checkParent enforces one level of nesting.
func (s *Service) checkParent(tx *gorm.DB, p *projects.Project, self *Item, kind, parentKey string) (*Item, error) {
	var parent Item
	if err := tx.First(&parent, "workspace_id = ? AND key = ?", p.WorkspaceID, strings.ToUpper(parentKey)).Error; err != nil {
		return nil, common.ErrBadRequest("parent %s does not exist", parentKey)
	}
	if parent.ProjectID != p.ID {
		return nil, common.ErrBadRequest("the parent must be in the same project")
	}
	if parent.ParentID != nil {
		return nil, common.ErrBadRequest("sub-items go one level deep — %s is already a sub-item", parent.Key)
	}
	if kind == KindGoal {
		return nil, common.ErrBadRequest("goals cannot be sub-items")
	}
	if self != nil {
		if self.ID == parent.ID {
			return nil, common.ErrBadRequest("an item cannot be its own parent")
		}
		var kids int64
		tx.Model(&Item{}).Where("parent_id = ?", self.ID).Count(&kids)
		if kids > 0 {
			return nil, common.ErrBadRequest("%s has sub-items of its own, so it cannot become a sub-item", self.Key)
		}
	}
	return &parent, nil
}

func (s *Service) setLabels(tx *gorm.DB, wsID, itemID uuid.UUID, names []string) error {
	if err := tx.Delete(&ItemLabel{}, "item_id = ?", itemID).Error; err != nil {
		return common.ErrInternal("could not update labels")
	}
	seen := map[uuid.UUID]bool{}
	for _, n := range names {
		l, err := s.projects.FindOrCreateLabel(tx, wsID, n, "")
		if err != nil {
			return err
		}
		if seen[l.ID] {
			continue
		}
		seen[l.ID] = true
		if err := tx.Create(&ItemLabel{ItemID: itemID, LabelID: l.ID}).Error; err != nil {
			return common.ErrInternal("could not update labels")
		}
	}
	return nil
}

func (s *Service) labelNames(tx *gorm.DB, itemID uuid.UUID) []string {
	var names []string
	tx.Table("item_labels").Select("labels.name").Joins("JOIN labels ON labels.id = item_labels.label_id").
		Where("item_labels.item_id = ?", itemID).Order("labels.name").Scan(&names)
	return names
}

// --- detail ------------------------------------------------------------------

// Detail loads an item with children, comments, attachments, activity and the caller's vote/watch state.
func (s *Service) Detail(a *common.Actor, key string) (*DetailDTO, error) {
	it, _, err := s.ByKey(a, key, projects.PermRead)
	if err != nil {
		return nil, err
	}
	dtos, err := s.Hydrate([]Item{*it})
	if err != nil {
		return nil, err
	}
	d := &DetailDTO{ItemDTO: dtos[0]}
	var kids []Item
	s.db.Where("parent_id = ?", it.ID).Order("position, number").Find(&kids)
	if d.Children, err = s.Hydrate(kids); err != nil {
		return nil, err
	}
	if d.Comments, err = s.comments(it.ID); err != nil {
		return nil, err
	}
	d.Attachments = s.attachments(it.ID)
	var acts []Activity
	s.db.Where("item_id = ?", it.ID).Order("created_at DESC").Limit(60).Find(&acts)
	d.Activity = make([]ActivityDTO, len(acts))
	for i, r := range acts {
		d.Activity[i] = toActivityDTO(r)
	}
	var n int64
	s.db.Model(&Vote{}).Where("item_id = ? AND user_id = ?", it.ID, a.UserID).Count(&n)
	d.HasVoted = n > 0
	n = 0
	s.db.Model(&Watcher{}).Where("item_id = ? AND user_id = ?", it.ID, a.UserID).Count(&n)
	d.Watching = n > 0
	var wc int64
	s.db.Model(&Watcher{}).Where("item_id = ?", it.ID).Count(&wc)
	d.WatcherCount = int(wc)
	return d, nil
}

// Delete removes an item (project lead/admin, or the reporter).
func (s *Service) Delete(a *common.Actor, key string) error {
	it, p, err := s.ByKey(a, key, projects.PermComment)
	if err != nil {
		return err
	}
	isReporter := it.ReporterID != nil && *it.ReporterID == a.UserID
	if !isReporter {
		if _, err := s.projects.AuthorizeID(a, p.ID, projects.PermManage); err != nil {
			return common.ErrForbidden("only the reporter, the project lead or an admin can delete an item")
		}
	}
	var atts []Attachment
	s.db.Where("item_id = ?", it.ID).Find(&atts)
	err = s.db.Transaction(func(tx *gorm.DB) error {
		s.record(tx, a, it, "deleted", "", it.Title, nil)
		tx.Model(&Item{}).Where("parent_id = ?", it.ID).Update("parent_id", nil)
		for _, q := range []string{
			"DELETE FROM comments WHERE item_id = @i", "DELETE FROM attachments WHERE item_id = @i",
			"DELETE FROM votes WHERE item_id = @i", "DELETE FROM watchers WHERE item_id = @i",
			"DELETE FROM item_labels WHERE item_id = @i", "UPDATE activity SET item_id = NULL WHERE item_id = @i",
			"DELETE FROM items WHERE id = @i",
		} {
			if err := tx.Exec(q, map[string]any{"i": it.ID}).Error; err != nil {
				return common.ErrInternal("could not delete item")
			}
		}
		return nil
	})
	if err == nil {
		for _, at := range atts {
			s.removeFile(at.Path)
		}
	}
	return err
}
