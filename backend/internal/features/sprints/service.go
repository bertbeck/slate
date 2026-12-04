package sprints

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	sdk "github.com/bertbeck/slate_dev/sdk/go/slate-sdk"

	"slate/internal/common"
	"slate/internal/events"
	"slate/internal/features/items"
	"slate/internal/features/projects"
)

// Service holds the sprint rules.
type Service struct {
	db       *gorm.DB
	projects *projects.Service
	items    *items.Service
	events   *events.Bus // optional; see SetEvents
}

// SetEvents connects the service to the event bus (sprint.started, sprint.completed).
func (s *Service) SetEvents(b *events.Bus) { s.events = b }

func (s *Service) emitSprint(eventType string, a *common.Actor, sp *Sprint) {
	s.events.Emit(eventType, sp.WorkspaceID, a, sdk.SprintEventData{
		SprintID: sp.ID.String(), Name: sp.Name, ProjectKey: s.projectKey(sp.ProjectID),
	})
}

// NewService builds the service.
func NewService(db *gorm.DB, p *projects.Service, i *items.Service) *Service {
	return &Service{db: db, projects: p, items: i}
}

// authorize loads a sprint and checks the actor's access to its scope.
func (s *Service) authorize(a *common.Actor, id uuid.UUID, need projects.Perm) (*Sprint, *projects.Project, error) {
	var sp Sprint
	if err := s.db.First(&sp, "id = ? AND workspace_id = ?", id, a.WorkspaceID).Error; err != nil {
		return nil, nil, common.ErrNotFound("sprint not found")
	}
	if sp.ProjectID == nil {
		if a.IsGuest() || (need >= projects.PermWrite && !a.CanWrite()) {
			return nil, nil, common.ErrForbidden("you cannot change workspace sprints")
		}
		return &sp, nil, nil
	}
	p, err := s.projects.AuthorizeID(a, *sp.ProjectID, need)
	if err != nil {
		return nil, nil, err
	}
	return &sp, p, nil
}

// --- DTOs --------------------------------------------------------------------

func (s *Service) totals(sprintID uuid.UUID) Totals {
	var t Totals
	s.db.Raw(`SELECT COUNT(*) AS items,
		COUNT(*) FILTER (WHERE status = 'done') AS done_items,
		COALESCE(SUM(points), 0) AS points,
		COALESCE(SUM(points) FILTER (WHERE status = 'done'), 0) AS done_points
		FROM items WHERE sprint_id = ?`, sprintID).Scan(&t)
	return t
}

func (s *Service) velocityFor(sp *Sprint) float64 {
	var completed []int
	q := s.db.Model(&Sprint{}).Where("workspace_id = ? AND state = 'closed'", sp.WorkspaceID)
	if sp.ProjectID != nil {
		q = q.Where("project_id = ?", *sp.ProjectID)
	} else {
		q = q.Where("project_id IS NULL")
	}
	q.Order("closed_at DESC").Limit(3).Pluck("completed_points", &completed)
	return AvgVelocity(completed)
}

func (s *Service) projectKey(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	var k string
	s.db.Model(&projects.Project{}).Select("key").Where("id = ?", *id).Scan(&k)
	return k
}

func (s *Service) dto(sp *Sprint, detail bool, a *common.Actor) (*DTO, error) {
	now := time.Now()
	t := s.totals(sp.ID)
	if sp.State == StateClosed {
		// A closed sprint reports what it committed and completed, not what remains attached.
		t = Totals{Items: sp.PlannedCount, DoneItems: sp.CompletedCount, Points: sp.PlannedPoints, DonePoints: sp.CompletedPoints}
	}
	d := &DTO{
		ID: sp.ID, ProjectID: sp.ProjectID, ProjectKey: s.projectKey(sp.ProjectID), Number: sp.Number, Name: sp.Name,
		Goal: sp.Goal, StartDate: sp.StartDate.Format("2006-01-02"), EndDate: sp.EndDate.Format("2006-01-02"),
		State: sp.State, Days: sp.Days(), Totals: t, PlannedPoints: sp.PlannedPoints, CompletedPoints: sp.CompletedPoints,
		PlannedCount: sp.PlannedCount, CompletedCount: sp.CompletedCount, StartedAt: sp.StartedAt, ClosedAt: sp.ClosedAt,
		Scope: "project",
	}
	if sp.ProjectID == nil {
		d.Scope = "workspace"
	}
	d.Progress = common.NewProgress(t.DoneItems, t.Items, t.DonePoints, t.Points)
	if left := int(dayOnly(sp.EndDate).Sub(dayOnly(now)).Hours()/24) + 1; left > 0 && sp.State == StateActive {
		d.DaysLeft = left
	}
	d.Health = Health(sp.State, d.Progress.Percent/100, sp.StartDate, sp.EndDate, now, d.Progress.Total)
	d.AvgVelocity = s.velocityFor(sp)
	if detail {
		var rows []items.Item
		s.db.Where("sprint_id = ?", sp.ID).Order("position, number").Find(&rows)
		var err error
		if d.Items, err = s.items.Hydrate(rows); err != nil {
			return nil, err
		}
		if sp.State == StateClosed && len(sp.Burndown) > 0 {
			_ = jsonUnmarshal(sp.Burndown, &d.Burndown)
		} else {
			d.Burndown = Burndown(sp.StartDate, sp.EndDate, now, burnWork(rows))
		}
	}
	return d, nil
}

func burnWork(rows []items.Item) []BurnItem {
	pointed := false
	for _, r := range rows {
		if r.Points != nil && *r.Points > 0 {
			pointed = true
			break
		}
	}
	out := make([]BurnItem, len(rows))
	for i, r := range rows {
		w := 1
		if pointed {
			w = 0
			if r.Points != nil {
				w = *r.Points
			}
		}
		out[i] = BurnItem{Weight: w, DoneAt: r.DoneAt}
	}
	return out
}

// --- queries -----------------------------------------------------------------

// ListForProject returns the project's sprints plus workspace-level ones.
func (s *Service) ListForProject(a *common.Actor, ref, state string) ([]DTO, error) {
	p, err := s.projects.Authorize(a, ref, projects.PermRead)
	if err != nil {
		return nil, err
	}
	q := s.db.Where("workspace_id = ? AND (project_id = ? OR project_id IS NULL)", a.WorkspaceID, p.ID)
	return s.list(a, q, state)
}

// ListWorkspace returns workspace-level sprints.
func (s *Service) ListWorkspace(a *common.Actor, state string) ([]DTO, error) {
	if a.IsGuest() {
		return nil, common.ErrForbidden("guests cannot see workspace sprints")
	}
	return s.list(a, s.db.Where("workspace_id = ? AND project_id IS NULL", a.WorkspaceID), state)
}

func (s *Service) list(a *common.Actor, q *gorm.DB, state string) ([]DTO, error) {
	if state != "" && state != "all" {
		q = q.Where("state = ?", state)
	}
	var rows []Sprint
	if err := q.Order("CASE state WHEN 'active' THEN 0 WHEN 'planned' THEN 1 ELSE 2 END, start_date DESC").Limit(200).Find(&rows).Error; err != nil {
		return nil, common.ErrInternal("could not list sprints")
	}
	out := make([]DTO, 0, len(rows))
	for i := range rows {
		d, err := s.dto(&rows[i], false, a)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	return out, nil
}

// Get returns one sprint with its items and burndown.
func (s *Service) Get(a *common.Actor, id uuid.UUID) (*DTO, error) {
	sp, _, err := s.authorize(a, id, projects.PermRead)
	if err != nil {
		return nil, err
	}
	return s.dto(sp, true, a)
}

// Active returns the active sprint(s) for a project (project-level first).
func (s *Service) ActiveFor(a *common.Actor, projectID uuid.UUID) (*DTO, error) {
	var sp Sprint
	err := s.db.Where("workspace_id = ? AND state = 'active' AND (project_id = ? OR project_id IS NULL)", a.WorkspaceID, projectID).
		Order("project_id IS NULL").First(&sp).Error
	if err != nil {
		return nil, nil
	}
	return s.dto(&sp, true, a)
}

// --- commands ----------------------------------------------------------------

// CreateRequest is POST /sprints.
type CreateRequest struct {
	Name      string `json:"name"`
	Goal      string `json:"goal"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	Days      int    `json:"days"` // alternative to end_date
}

// Create plans a sprint. ref == "" creates a workspace-level sprint.
func (s *Service) Create(a *common.Actor, ref string, req CreateRequest) (*DTO, error) {
	var p *projects.Project
	if ref != "" {
		var err error
		if p, err = s.projects.Authorize(a, ref, projects.PermWrite); err != nil {
			return nil, err
		}
	} else if !a.CanWrite() {
		return nil, common.ErrForbidden("only members can plan workspace sprints")
	}
	sp := &Sprint{WorkspaceID: a.WorkspaceID, State: StatePlanned, Goal: strings.TrimSpace(req.Goal)}
	if p != nil {
		sp.ProjectID = &p.ID
	}
	days := req.Days
	if days == 0 && p != nil {
		days = p.DefaultSprintDays
	}
	if days == 0 {
		days = 14
	}
	var err error
	if req.StartDate != "" {
		if sp.StartDate, err = common.ParseDate(req.StartDate); err != nil {
			return nil, err
		}
	} else {
		sp.StartDate = s.nextStart(a.WorkspaceID, sp.ProjectID)
	}
	if req.EndDate != "" {
		if sp.EndDate, err = common.ParseDate(req.EndDate); err != nil {
			return nil, err
		}
	} else {
		if days < 1 || days > 366 {
			return nil, common.ErrBadRequest("a sprint lasts 1–366 days")
		}
		sp.EndDate = sp.StartDate.AddDate(0, 0, days-1)
	}
	if sp.EndDate.Before(sp.StartDate) {
		return nil, common.ErrBadRequest("the end date cannot be before the start date")
	}
	if sp.Days() > 366 {
		return nil, common.ErrBadRequest("a sprint lasts at most 366 days")
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		sp.Number = s.nextNumber(tx, a.WorkspaceID, sp.ProjectID)
		sp.Name = strings.TrimSpace(req.Name)
		if sp.Name == "" {
			sp.Name = fmt.Sprintf("Sprint %d", sp.Number)
		}
		if len(sp.Name) > 120 {
			return common.ErrBadRequest("the sprint name is limited to 120 characters")
		}
		return tx.Create(sp).Error
	})
	if err != nil {
		var api *common.APIError
		if asAPI(err, &api) {
			return nil, api
		}
		return nil, common.ErrInternal("could not create sprint")
	}
	return s.dto(sp, false, a)
}

func (s *Service) scopeQuery(tx *gorm.DB, wsID uuid.UUID, projectID *uuid.UUID) *gorm.DB {
	q := tx.Model(&Sprint{}).Where("workspace_id = ?", wsID)
	if projectID != nil {
		return q.Where("project_id = ?", *projectID)
	}
	return q.Where("project_id IS NULL")
}

func (s *Service) nextNumber(tx *gorm.DB, wsID uuid.UUID, projectID *uuid.UUID) int {
	var max int
	s.scopeQuery(tx, wsID, projectID).Select("COALESCE(MAX(number), 0)").Scan(&max)
	return max + 1
}

// nextStart is the day after the latest sprint ends (or today).
func (s *Service) nextStart(wsID uuid.UUID, projectID *uuid.UUID) time.Time {
	var last sql.NullTime // NULL when the project has no sprints yet
	s.scopeQuery(s.db, wsID, projectID).Select("MAX(end_date)").Scan(&last)
	today := common.Today()
	if last.Valid && last.Time.After(today.AddDate(0, 0, -1)) {
		return common.DateOnly(last.Time).AddDate(0, 0, 1)
	}
	return today
}

// Update edits a sprint's name, goal or dates.
func (s *Service) Update(a *common.Actor, id uuid.UUID, patch map[string]any) (*DTO, error) {
	sp, _, err := s.authorize(a, id, projects.PermWrite)
	if err != nil {
		return nil, err
	}
	if sp.State == StateClosed {
		return nil, common.ErrConflict("a closed sprint cannot be edited")
	}
	if v, ok := patch["name"].(string); ok {
		v = strings.TrimSpace(v)
		if v == "" || len(v) > 120 {
			return nil, common.ErrBadRequest("the sprint name must be 1–120 characters")
		}
		sp.Name = v
	}
	if v, ok := patch["goal"].(string); ok {
		if len(v) > 500 {
			return nil, common.ErrBadRequest("the goal is limited to 500 characters")
		}
		sp.Goal = strings.TrimSpace(v)
	}
	if v, ok := patch["start_date"].(string); ok {
		if sp.State == StateActive {
			return nil, common.ErrConflict("an active sprint's start date is fixed — change the end date instead")
		}
		if sp.StartDate, err = common.ParseDate(v); err != nil {
			return nil, err
		}
	}
	if v, ok := patch["end_date"].(string); ok {
		if sp.EndDate, err = common.ParseDate(v); err != nil {
			return nil, err
		}
	}
	if sp.EndDate.Before(sp.StartDate) {
		return nil, common.ErrBadRequest("the end date cannot be before the start date")
	}
	if err := s.db.Save(sp).Error; err != nil {
		return nil, common.ErrInternal("could not save sprint")
	}
	return s.dto(sp, false, a)
}

// Delete removes a planned sprint; its items go back to the backlog.
func (s *Service) Delete(a *common.Actor, id uuid.UUID) error {
	sp, _, err := s.authorize(a, id, projects.PermWrite)
	if err != nil {
		return err
	}
	if sp.State != StatePlanned {
		return common.ErrConflict("only a planned sprint can be deleted — close an active one instead")
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		tx.Model(&items.Item{}).Where("sprint_id = ?", sp.ID).Update("sprint_id", nil)
		tx.Where("sprint_id = ?", sp.ID).Delete(&Commitment{})
		return tx.Delete(sp).Error
	})
}

// Start makes a planned sprint active (one active sprint per project, or per workspace for workspace sprints).
func (s *Service) Start(a *common.Actor, id uuid.UUID) (*DTO, error) {
	sp, _, err := s.authorize(a, id, projects.PermWrite)
	if err != nil {
		return nil, err
	}
	if sp.State != StatePlanned {
		return nil, common.ErrConflict("%s is already %s", sp.Name, sp.State)
	}
	var other Sprint
	if err := s.scopeQuery(s.db, a.WorkspaceID, sp.ProjectID).Where("state = 'active'").First(&other).Error; err == nil {
		return nil, common.ErrSprintActive("%s is still active — close it before starting %s", other.Name, sp.Name)
	}
	today := common.Today()
	if sp.StartDate.After(today) {
		length := sp.Days()
		sp.StartDate = today
		sp.EndDate = today.AddDate(0, 0, length-1)
	}
	if sp.EndDate.Before(today) {
		return nil, common.ErrBadRequest("the sprint's end date is in the past — move the dates first")
	}
	t := s.totals(sp.ID)
	now := time.Now()
	sp.State, sp.StartedAt = StateActive, &now
	sp.PlannedPoints, sp.PlannedCount = t.Points, t.Items
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(sp).Error; err != nil {
			return err
		}
		// Snapshot each assignee's commitment; unassigned items belong to nobody.
		tx.Where("sprint_id = ?", sp.ID).Delete(&Commitment{})
		return tx.Exec(`INSERT INTO sprint_commitments (sprint_id, user_id, points, item_count, created_at)
			SELECT sprint_id, assignee_id, COALESCE(SUM(points), 0), COUNT(*), NOW()
			FROM items WHERE sprint_id = ? AND assignee_id IS NOT NULL
			GROUP BY sprint_id, assignee_id`, sp.ID).Error
	})
	if err != nil {
		return nil, common.ErrInternal("could not start sprint")
	}
	s.emitSprint(sdk.EventSprintStarted, a, sp)
	return s.dto(sp, true, a)
}

// CloseRequest is POST /sprints/:id/close.
type CloseRequest struct {
	Carry   string            `json:"carry"`    // next | backlog (default backlog)
	PerItem map[string]string `json:"per_item"` // key → next | backlog
}

// CloseResult is the response of closing a sprint.
type CloseResult struct {
	Sprint  *DTO `json:"sprint"`
	Next    *DTO `json:"next_sprint"`
	Moved   int  `json:"moved_to_next"`
	Backlog int  `json:"moved_to_backlog"`
}

// Close finishes a sprint, snapshots its numbers, and carries unfinished work forward.
func (s *Service) Close(a *common.Actor, id uuid.UUID, req CloseRequest) (*CloseResult, error) {
	sp, _, err := s.authorize(a, id, projects.PermWrite)
	if err != nil {
		return nil, err
	}
	if sp.State != StateActive {
		return nil, common.ErrConflict("only an active sprint can be closed")
	}
	carry := strings.ToLower(req.Carry)
	if carry == "" {
		carry = "backlog"
	}
	if carry != "next" && carry != "backlog" {
		return nil, common.ErrBadRequest("carry must be next or backlog")
	}
	for k, v := range req.PerItem {
		if v != "next" && v != "backlog" {
			return nil, common.ErrBadRequest("per_item[%s] must be next or backlog", k)
		}
	}
	res := &CloseResult{}
	var next *Sprint
	err = s.db.Transaction(func(tx *gorm.DB) error {
		var rows []items.Item
		tx.Where("sprint_id = ?", sp.ID).Find(&rows)
		// snapshot first, from the full committed set
		var donePts, doneCnt int
		for _, r := range rows {
			if r.Status == items.StatusDone {
				doneCnt++
				if r.Points != nil {
					donePts += *r.Points
				}
			}
		}
		sp.CompletedPoints, sp.CompletedCount = donePts, doneCnt
		sp.PlannedPoints, sp.PlannedCount = maxInt(sp.PlannedPoints, sumPoints(rows)), maxInt(sp.PlannedCount, len(rows))
		sp.Burndown = common.ToJSON(Burndown(sp.StartDate, sp.EndDate, time.Now(), burnWork(rows)))

		for i := range rows {
			it := &rows[i]
			if it.Status == items.StatusDone {
				continue
			}
			dest := carry
			if v, ok := req.PerItem[it.Key]; ok {
				dest = v
			}
			if dest == "next" {
				if next == nil {
					var e error
					if next, e = s.findOrCreateNext(tx, sp); e != nil {
						return e
					}
				}
				if e := s.items.SetSprintTrusted(tx, a, it, &next.ID, sp.Name, next.Name); e != nil {
					return e
				}
				res.Moved++
			} else {
				if e := s.items.SetSprintTrusted(tx, a, it, nil, sp.Name, ""); e != nil {
					return e
				}
				res.Backlog++
			}
		}
		now := time.Now()
		sp.State, sp.ClosedAt = StateClosed, &now
		return tx.Save(sp).Error
	})
	if err != nil {
		var api *common.APIError
		if asAPI(err, &api) {
			return nil, api
		}
		return nil, common.ErrInternal("could not close sprint")
	}
	s.emitSprint(sdk.EventSprintCompleted, a, sp)
	if res.Sprint, err = s.dto(sp, true, a); err != nil {
		return nil, err
	}
	if next != nil {
		if res.Next, err = s.dto(next, false, a); err != nil {
			return nil, err
		}
	}
	return res, nil
}

func sumPoints(rows []items.Item) int {
	n := 0
	for _, r := range rows {
		if r.Points != nil {
			n += *r.Points
		}
	}
	return n
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// findOrCreateNext picks the earliest planned sprint in the same scope, or creates one of the same length.
func (s *Service) findOrCreateNext(tx *gorm.DB, closing *Sprint) (*Sprint, error) {
	var next Sprint
	err := s.scopeQuery(tx, closing.WorkspaceID, closing.ProjectID).Where("state = 'planned' AND id <> ?", closing.ID).Order("start_date").First(&next).Error
	if err == nil {
		return &next, nil
	}
	start := common.Today()
	if e := common.DateOnly(closing.EndDate).AddDate(0, 0, 1); e.After(start) {
		start = e
	}
	n := &Sprint{WorkspaceID: closing.WorkspaceID, ProjectID: closing.ProjectID, State: StatePlanned,
		StartDate: start, EndDate: start.AddDate(0, 0, closing.Days()-1), Number: s.nextNumber(tx, closing.WorkspaceID, closing.ProjectID)}
	n.Name = fmt.Sprintf("Sprint %d", n.Number)
	if err := tx.Create(n).Error; err != nil {
		return nil, common.ErrInternal("could not create the next sprint")
	}
	return n, nil
}

// VelocityPoint is one closed sprint in the velocity chart.
type VelocityPoint struct {
	SprintID        uuid.UUID `json:"sprint_id"`
	Name            string    `json:"name"`
	EndDate         string    `json:"end_date"`
	PlannedPoints   int       `json:"planned_points"`
	CompletedPoints int       `json:"completed_points"`
	PlannedCount    int       `json:"planned_count"`
	CompletedCount  int       `json:"completed_count"`
}

// Velocity lists the last n closed sprints (oldest first) and their average.
func (s *Service) Velocity(a *common.Actor, ref string, n int) (map[string]any, error) {
	p, err := s.projects.Authorize(a, ref, projects.PermRead)
	if err != nil {
		return nil, err
	}
	if n < 1 || n > 30 {
		n = 8
	}
	var rows []Sprint
	s.db.Where("workspace_id = ? AND project_id = ? AND state = 'closed'", a.WorkspaceID, p.ID).Order("closed_at DESC").Limit(n).Find(&rows)
	pts := make([]VelocityPoint, 0, len(rows))
	completed := make([]int, 0, len(rows))
	for _, r := range rows {
		completed = append(completed, r.CompletedPoints)
		pts = append([]VelocityPoint{{SprintID: r.ID, Name: r.Name, EndDate: r.EndDate.Format("2006-01-02"),
			PlannedPoints: r.PlannedPoints, CompletedPoints: r.CompletedPoints, PlannedCount: r.PlannedCount, CompletedCount: r.CompletedCount}}, pts...)
	}
	return map[string]any{"data": pts, "average": AvgVelocity(completed)}, nil
}
