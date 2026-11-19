// Package dashboard serves the read-only roll-ups: My Work, the workspace
// dashboard, project overview and the calendar.
package dashboard

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"slate/internal/common"
	"slate/internal/features/items"
	"slate/internal/features/projects"
	"slate/internal/features/sprints"
)

// Service computes dashboards from items and sprints.
type Service struct {
	db       *gorm.DB
	items    *items.Service
	projects *projects.Service
	sprints  *sprints.Service
}

// NewService builds the service.
func NewService(db *gorm.DB, i *items.Service, p *projects.Service, s *sprints.Service) *Service {
	return &Service{db: db, items: i, projects: p, sprints: s}
}

func (s *Service) hydrate(rows []items.Item) []items.ItemDTO {
	out, err := s.items.Hydrate(rows)
	if err != nil || out == nil {
		return []items.ItemDTO{}
	}
	return out
}

func (s *Service) find(a *common.Actor, f items.Filter, limit int) []items.ItemDTO {
	rows, err := s.items.FindAll(a, f, limit)
	if err != nil {
		return []items.ItemDTO{}
	}
	return s.hydrate(rows)
}

// MyWork is everything that needs the caller's attention.
func (s *Service) MyWork(a *common.Actor) map[string]any {
	today := common.Today()
	open := []string{"open"}
	mine := items.Filter{Status: open, Assignee: "me", Sort: "priority"}

	overdueF := mine
	overdueF.DueBefore = &today
	blockedT := true
	blockedF := mine
	blockedF.Blocked = &blockedT
	doingF := items.Filter{Status: []string{"doing", "review"}, Assignee: "me", Sort: "priority"}
	nextF := items.Filter{Status: []string{"todo", "backlog"}, Assignee: "me", Sort: "priority"}
	activeF := mine
	activeF.Sprint = "active"
	waiting := items.Filter{Status: []string{"done"}, Unverified: true, Sort: "updated"}
	nv := true
	waiting.NeedsVerification = &nv

	var inbox int64
	if ids, err := s.projects.VisibleIDs(a); err == nil && len(ids) > 0 && !a.IsGuest() {
		s.db.Model(&items.Item{}).Where("project_id IN ? AND triage = 'inbox'", ids).Count(&inbox)
	}
	waitingItems := s.find(a, waiting, 20)
	filtered := make([]items.ItemDTO, 0, len(waitingItems))
	for _, it := range waitingItems {
		if it.Assignee == nil || it.Assignee.ID != a.UserID {
			filtered = append(filtered, it)
		}
	}
	return map[string]any{
		"urgent":          s.find(a, items.Filter{Status: open, Assignee: "me", Priority: []string{"urgent"}, Sort: "due"}, 20),
		"inspiration":     s.inspiration(a),
		"weekly_goals":    s.weeklyGoals(a),
		"overdue":         s.find(a, overdueF, 50),
		"blocked":         s.find(a, blockedF, 50),
		"in_progress":     s.find(a, doingF, 50),
		"next_up":         s.find(a, nextF, 25),
		"in_sprint":       s.find(a, activeF, 100),
		"waiting_on_me":   filtered,
		"inbox_count":     inbox,
		"unread_mentions": s.mentions(a),
	}
}

// weeklyGoals lists "This week's goal" for each project the user is working
// on: they have open items assigned to them, or they lead it. Projects without
// a goal are included for people who can set one, as a nudge.
func (s *Service) weeklyGoals(a *common.Actor) []map[string]any {
	out := []map[string]any{}
	ps, err := s.projects.Visible(a)
	if err != nil || len(ps) == 0 {
		return out
	}
	ids := make([]uuid.UUID, 0, len(ps))
	for _, p := range ps {
		ids = append(ids, p.ID)
	}
	var mine []uuid.UUID
	s.db.Raw(`SELECT DISTINCT project_id FROM items WHERE project_id IN ? AND assignee_id = ? AND status <> 'done' AND triage = 'none'`, ids, a.UserID).Scan(&mine)
	working := map[uuid.UUID]bool{}
	for _, id := range mine {
		working[id] = true
	}
	thisWeek := projects.WeekStart(common.Today()).Format("2006-01-02")
	for _, p := range ps {
		lead := p.LeadID != nil && *p.LeadID == a.UserID
		if !working[p.ID] && !lead {
			continue
		}
		canEdit := a.IsAdmin() || lead
		if p.WeeklyGoal == "" && !canEdit {
			continue
		}
		week := ""
		if p.WeeklyGoalWeek != nil {
			week = p.WeeklyGoalWeek.Format("2006-01-02")
		}
		out = append(out, map[string]any{"project": p.Name, "key": p.Key, "goal": p.WeeklyGoal, "week": week, "current": week == thisWeek, "can_edit": canEdit})
	}
	return out
}

// inspiration gathers the goals worth rotating through on the home banner:
// active sprint goals and open goal items from the projects the user can see.
func (s *Service) inspiration(a *common.Actor) []map[string]string {
	out := []map[string]string{}
	ids, err := s.projects.VisibleIDs(a)
	if err != nil || len(ids) == 0 {
		return out
	}
	var sp []struct{ Project, Text, Name string }
	s.db.Raw(`SELECT p.name AS project, sp.goal AS text, sp.name AS name FROM sprints sp JOIN projects p ON p.id = sp.project_id
		WHERE sp.project_id IN ? AND sp.state = 'active' AND sp.goal <> '' ORDER BY sp.end_date LIMIT 6`, ids).Scan(&sp)
	for _, r := range sp {
		out = append(out, map[string]string{"kind": "sprint", "project": r.Project, "label": r.Name, "text": r.Text})
	}
	var gs []struct{ Project, Text, Key string }
	s.db.Raw(`SELECT p.name AS project, i.title AS text, p.key || '-' || i.number AS key FROM items i JOIN projects p ON p.id = i.project_id
		WHERE i.project_id IN ? AND i.kind = 'goal' AND i.status <> 'done' AND i.triage = 'none' ORDER BY i.updated_at DESC LIMIT 8`, ids).Scan(&gs)
	for _, r := range gs {
		out = append(out, map[string]string{"kind": "goal", "project": r.Project, "label": "Goal", "text": r.Text, "key": r.Key})
	}
	return out
}

func (s *Service) mentions(a *common.Actor) int64 {
	var n int64
	s.db.Table("notifications").Where("user_id = ? AND workspace_id = ? AND kind = 'mention' AND read_at IS NULL", a.UserID, a.WorkspaceID).Count(&n)
	return n
}

// Workspace is the manager's view across projects.
func (s *Service) Workspace(a *common.Actor) (map[string]any, error) {
	ps, err := s.projects.Visible(a)
	if err != nil {
		return nil, err
	}
	today := common.Today()
	ids := make([]uuid.UUID, 0, len(ps))
	for _, p := range ps {
		ids = append(ids, p.ID)
	}
	sprintRows := []map[string]any{}
	for _, p := range ps {
		sp, err := s.sprints.ActiveFor(a, p.ID)
		if err != nil || sp == nil {
			sprintRows = append(sprintRows, map[string]any{"project_key": p.Key, "project_name": p.Name, "sprint": nil})
			continue
		}
		sprintRows = append(sprintRows, map[string]any{"project_key": p.Key, "project_name": p.Name, "sprint": sp})
	}
	var overdue, blocked, stale int64
	if len(ids) > 0 {
		s.db.Model(&items.Item{}).Where("project_id IN ? AND triage='none' AND status <> 'done' AND due_date < ?", ids, today).Count(&overdue)
		s.db.Model(&items.Item{}).Where("project_id IN ? AND triage='none' AND status <> 'done' AND blocked", ids).Count(&blocked)
		s.db.Model(&items.Item{}).Where("project_id IN ? AND triage='none' AND status IN ('doing','review') AND last_activity_at < ?", ids, time.Now().AddDate(0, 0, -7)).Count(&stale)
	}

	type load struct {
		UserID uuid.UUID `json:"user_id"`
		Name   string    `json:"name"`
		Open   int       `json:"open"`
		Points int       `json:"points"`
		// Overloaded is true when open points exceed 1.5 times the median of the team.
		Overloaded bool `json:"overloaded"`
	}
	loads := []load{}
	if len(ids) > 0 {
		s.db.Raw(`SELECT i.assignee_id AS user_id, u.name AS name, COUNT(*) AS open, COALESCE(SUM(i.points),0) AS points
			FROM items i JOIN users u ON u.id = i.assignee_id
			WHERE i.project_id IN ? AND i.triage='none' AND i.status <> 'done' AND i.assignee_id IS NOT NULL
			GROUP BY i.assignee_id, u.name ORDER BY points DESC, open DESC`, ids).Scan(&loads)
	}
	allPoints := make([]int, 0, len(loads))
	for _, l := range loads {
		allPoints = append(allPoints, l.Points)
	}
	for i := range loads {
		loads[i].Overloaded = overloaded(loads[i].Points, allPoints)
	}
	// Items nobody has touched for a week, oldest first, for the "Still relevant?" actions.
	staleRows := []items.Item{}
	if len(ids) > 0 {
		s.db.Where("project_id IN ? AND triage = 'none' AND status IN ('doing','review') AND last_activity_at < ?", ids, time.Now().AddDate(0, 0, -7)).
			Order("last_activity_at ASC").Limit(20).Find(&staleRows)
	}
	var avg float64
	for _, r := range sprintRows {
		if sp, ok := r["sprint"].(*sprints.DTO); ok && sp != nil && sp.AvgVelocity > avg {
			avg = sp.AvgVelocity
		}
	}

	type day struct {
		Day   string `json:"day"`
		Count int    `json:"count"`
	}
	trend := []day{}
	if len(ids) > 0 {
		s.db.Raw(`SELECT to_char(date_trunc('day', a.created_at), 'YYYY-MM-DD') AS day, COUNT(*) AS count
			FROM activity a JOIN items i ON i.id = a.item_id
			WHERE i.project_id IN ? AND a.created_at > now() - interval '30 days'
			GROUP BY 1 ORDER BY 1`, ids).Scan(&trend)
	}
	return map[string]any{
		"sprints":       sprintRows,
		"overdue":       overdue,
		"blocked":       blocked,
		"stale":         stale,
		"stale_items":   s.hydrate(staleRows),
		"workload":      loads,
		"activity":      trend,
		"project_count": len(ps),
	}, nil
}

// Overview is one project's roll-up.
func (s *Service) Overview(a *common.Actor, ref string) (map[string]any, error) {
	p, err := s.projects.Authorize(a, ref, projects.PermRead)
	if err != nil {
		return nil, err
	}
	dto, err := s.projects.DTOFor(a, p)
	if err != nil {
		return nil, err
	}
	var byStatus []struct {
		Status string
		N      int
		Pts    int
	}
	s.db.Raw(`SELECT status, COUNT(*) n, COALESCE(SUM(points),0) pts FROM items WHERE project_id=? AND triage='none' AND kind <> 'goal' GROUP BY status`, p.ID).Scan(&byStatus)
	statuses := map[string]int{}
	doneItems, totalItems, donePts, totalPts := 0, 0, 0, 0
	for _, r := range byStatus {
		statuses[r.Status] = r.N
		totalItems += r.N
		totalPts += r.Pts
		if r.Status == "done" {
			doneItems += r.N
			donePts += r.Pts
		}
	}
	var kinds []struct {
		Kind string
		N    int
	}
	s.db.Raw(`SELECT kind, COUNT(*) n FROM items WHERE project_id=? AND triage='none' AND status <> 'done' GROUP BY kind`, p.ID).Scan(&kinds)
	kindMap := map[string]int{}
	for _, k := range kinds {
		kindMap[k.Kind] = k.N
	}
	var sev []struct {
		Severity string
		N        int
	}
	s.db.Raw(`SELECT COALESCE(NULLIF(severity,''),'none') severity, COUNT(*) n FROM items WHERE project_id=? AND kind='bug' AND status <> 'done' AND triage='none' GROUP BY 1`, p.ID).Scan(&sev)
	sevMap := map[string]int{}
	for _, k := range sev {
		sevMap[k.Severity] = k.N
	}
	var inbox int64
	s.db.Model(&items.Item{}).Where("project_id=? AND triage='inbox'", p.ID).Count(&inbox)

	af := items.Filter{ProjectIDs: []uuid.UUID{p.ID}, Kind: []string{"goal"}, Sort: "updated"}
	debt := items.Filter{ProjectIDs: []uuid.UUID{p.ID}, Kind: []string{"deficiency", "issue"}, Status: []string{"open"}, Sort: "priority"}
	sp, _ := s.sprints.ActiveFor(a, p.ID)
	work := func(status string) []items.ItemDTO {
		return s.find(a, items.Filter{ProjectIDs: []uuid.UUID{p.ID}, Status: []string{status}, Sort: "priority"}, 6)
	}
	return map[string]any{
		"active_work":   map[string]any{"todo": work("todo"), "doing": work("doing"), "review": work("review")},
		"project":       dto,
		"progress":      common.NewProgress(doneItems, totalItems, donePts, totalPts),
		"by_status":     statuses,
		"open_by_kind":  kindMap,
		"bugs_by_sev":   sevMap,
		"inbox_count":   inbox,
		"goals":         s.find(a, af, 20),
		"debt":          s.find(a, debt, 20),
		"active_sprint": sp,
		"activity":      s.items.RecentActivity(p.ID, 15),
	}, nil
}

// Calendar returns dated items and sprints in [from, to].
func (s *Service) Calendar(a *common.Actor, from, to time.Time) map[string]any {
	f := items.Filter{DueAfter: &from, DueBefore: &to, Sort: "due"}
	sp, _ := s.sprints.ListWorkspace(a, "")
	bands := []sprints.DTO{}
	for _, x := range sp {
		if x.EndDate >= from.Format("2006-01-02") && x.StartDate <= to.Format("2006-01-02") && x.State != "planned" || x.State == "planned" {
			bands = append(bands, x)
		}
	}
	return map[string]any{"items": s.find(a, f, 500), "sprints": bands}
}

// Register mounts the dashboard routes.
func Register(scoped *gin.RouterGroup, s *Service) {
	scoped.GET("/my-work", func(c *gin.Context) {
		a, _ := common.ActorFrom(c)
		common.OK(c, s.MyWork(a))
	})
	scoped.GET("/dashboard", func(c *gin.Context) {
		a, _ := common.ActorFrom(c)
		out, err := s.Workspace(a)
		if err != nil {
			common.Fail(c, err)
			return
		}
		common.OK(c, out)
	})
	scoped.GET("/projects/:p/overview", func(c *gin.Context) {
		a, _ := common.ActorFrom(c)
		out, err := s.Overview(a, c.Param("p"))
		if err != nil {
			common.Fail(c, err)
			return
		}
		common.OK(c, out)
	})
	scoped.GET("/calendar", func(c *gin.Context) {
		a, _ := common.ActorFrom(c)
		from, e1 := common.ParseDate(c.Query("from"))
		to, e2 := common.ParseDate(c.Query("to"))
		if e1 != nil || e2 != nil {
			now := common.Today()
			from = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
			to = from.AddDate(0, 1, 0)
		}
		common.OK(c, s.Calendar(a, from, to))
	})
}
