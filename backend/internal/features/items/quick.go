package items

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"slate/internal/common"
	"slate/internal/features/projects"
)

// Quick is the parsed form of a quick-add line:
//
//	Fix login redirect #bug !high @rudra 3pts ~sprint +auth due:fri
type Quick struct {
	Title    string     `json:"title"`
	Kind     string     `json:"kind"`
	Priority string     `json:"priority"`
	Assignee string     `json:"assignee"` // raw @reference
	Points   *int       `json:"points"`
	Sprint   string     `json:"sprint"` // active | next | none | ""
	Labels   []string   `json:"labels"`
	Due      *time.Time `json:"-"`
	DueStr   string     `json:"due"`
}

var (
	ptsRe  = regexp.MustCompile(`^(\d{1,2})(?:pts|pt|p|sp)$`)
	kindAl = map[string]string{
		"task": KindTask, "t": KindTask, "bug": KindBug, "b": KindBug, "feature": KindFeature, "feat": KindFeature, "f": KindFeature,
		"goal": KindGoal, "g": KindGoal, "suggestion": KindSuggestion, "idea": KindSuggestion, "sug": KindSuggestion,
		"issue": KindIssue, "deficiency": KindDeficiency, "def": KindDeficiency, "debt": KindDeficiency,
	}
	prioAl = map[string]string{
		"urgent": "urgent", "u": "urgent", "p0": "urgent", "1": "urgent",
		"high": "high", "h": "high", "p1": "high", "2": "high",
		"medium": "medium", "med": "medium", "m": "medium", "p2": "medium", "3": "medium",
		"low": "low", "l": "low", "p3": "low", "4": "low",
	}
	weekdays = map[string]time.Weekday{"sun": time.Sunday, "mon": time.Monday, "tue": time.Tuesday, "wed": time.Wednesday,
		"thu": time.Thursday, "fri": time.Friday, "sat": time.Saturday}
)

// ParseQuick parses a quick-add line. Tokens it does not understand stay in the title.
func ParseQuick(text string, now time.Time) Quick {
	q := Quick{Labels: []string{}}
	var title []string
	for _, tok := range strings.Fields(text) {
		low := strings.ToLower(tok)
		switch {
		case strings.HasPrefix(tok, "#") && len(tok) > 1:
			if k, ok := kindAl[strings.TrimPrefix(low, "#")]; ok && q.Kind == "" {
				q.Kind = k
				continue
			}
		case strings.HasPrefix(tok, "!") && len(tok) > 1:
			if p, ok := prioAl[strings.TrimPrefix(low, "!")]; ok && q.Priority == "" {
				q.Priority = p
				continue
			}
		case strings.HasPrefix(tok, "@") && len(tok) > 1:
			if q.Assignee == "" {
				q.Assignee = strings.TrimPrefix(tok, "@")
				continue
			}
		case strings.HasPrefix(tok, "~") && len(tok) > 1:
			switch strings.TrimPrefix(low, "~") {
			case "sprint", "active", "current", "now":
				q.Sprint = "active"
				continue
			case "next":
				q.Sprint = "next"
				continue
			case "backlog", "none":
				q.Sprint = "none"
				continue
			}
		case strings.HasPrefix(tok, "+") && len(tok) > 1:
			q.Labels = append(q.Labels, strings.ReplaceAll(strings.TrimPrefix(tok, "+"), "_", " "))
			continue
		case strings.HasPrefix(low, "due:") && len(tok) > 4:
			if d, ok := parseQuickDate(strings.TrimPrefix(low, "due:"), now); ok && q.Due == nil {
				q.Due = &d
				q.DueStr = d.Format("2006-01-02")
				continue
			}
		default:
			if m := ptsRe.FindStringSubmatch(low); m != nil && q.Points == nil {
				n, _ := strconv.Atoi(m[1])
				q.Points = &n
				continue
			}
		}
		title = append(title, tok)
	}
	q.Title = strings.Join(title, " ")
	return q
}

func parseQuickDate(s string, now time.Time) (time.Time, bool) {
	today := common.DateOnly(now)
	switch s {
	case "today", "tod":
		return today, true
	case "tomorrow", "tom":
		return today.AddDate(0, 0, 1), true
	}
	if len(s) >= 3 {
		if wd, ok := weekdays[s[:3]]; ok {
			diff := (int(wd) - int(today.Weekday()) + 7) % 7
			if diff == 0 {
				diff = 7
			}
			return today.AddDate(0, 0, diff), true
		}
	}
	if strings.HasPrefix(s, "+") && strings.HasSuffix(s, "d") {
		if n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(s, "+"), "d")); err == nil && n >= 0 && n < 1000 {
			return today.AddDate(0, 0, n), true
		}
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t.UTC(), true
	}
	return time.Time{}, false
}

// QuickResult is the response of POST /items/quick.
type QuickResult struct {
	Parsed     Quick    `json:"parsed"`
	Assignee   *string  `json:"assignee_name"`
	Sprint     *string  `json:"sprint_name"`
	Unresolved []string `json:"unresolved"`
	Item       *ItemDTO `json:"item"`
}

// QuickAdd parses a line and (unless dryRun) creates the item.
func (s *Service) QuickAdd(a *common.Actor, p *projects.Project, text string, dryRun bool) (*QuickResult, error) {
	q := ParseQuick(text, time.Now())
	res := &QuickResult{Parsed: q, Unresolved: []string{}}
	req := CreateRequest{Kind: q.Kind, Title: q.Title, Priority: q.Priority, Points: q.Points, Labels: q.Labels, Source: SourceQuick}
	if q.Due != nil {
		d := q.Due.Format("2006-01-02")
		req.DueDate = &d
	}
	if strings.EqualFold(q.Assignee, "me") {
		req.AssigneeID = &a.UserID
		res.Assignee = &a.Name
	} else if q.Assignee != "" {
		m, err := s.FindMember(a.WorkspaceID, q.Assignee)
		if err != nil {
			return nil, err
		}
		if m == nil || m.Role == common.RoleGuest {
			res.Unresolved = append(res.Unresolved, "@"+q.Assignee)
		} else {
			req.AssigneeID = &m.UserID
			res.Assignee = &m.Name
		}
	}
	if q.Sprint != "" && q.Sprint != "none" {
		id, name := s.findSprintFor(p, q.Sprint)
		if id == nil {
			res.Unresolved = append(res.Unresolved, "~"+q.Sprint)
		} else {
			req.SprintID, res.Sprint = id, &name
		}
	}
	if dryRun {
		return res, nil
	}
	if strings.TrimSpace(q.Title) == "" {
		return nil, common.ErrBadRequest("add a title — for example: Fix login redirect #bug !high 3pts")
	}
	item, err := s.Create(a, p, req)
	if err != nil {
		return nil, err
	}
	res.Item = item
	return res, nil
}

// findSprintFor resolves "active" or "next" for a project (project sprints first, then workspace-level).
func (s *Service) findSprintFor(p *projects.Project, which string) (*uuid.UUID, string) {
	var row struct {
		ID   uuid.UUID
		Name string
	}
	state := "active"
	order := "project_id IS NULL, start_date"
	if which == "next" {
		state = "planned"
		order = "start_date, project_id IS NULL"
	}
	err := s.db.Table("sprints").Select("id, name").
		Where("workspace_id = ? AND state = ? AND (project_id = ? OR project_id IS NULL)", p.WorkspaceID, state, p.ID).
		Order(order).Limit(1).Take(&row).Error
	if err != nil {
		return nil, ""
	}
	return &row.ID, row.Name
}

// ExportUser contributes the user's items and comments to the data export.
func (s *Service) ExportUser(userID uuid.UUID) (string, any, error) {
	type brief struct {
		Key    string `json:"key"`
		Title  string `json:"title"`
		Status string `json:"status"`
	}
	var reported, assigned []brief
	s.db.Table("items").Select("key, title, status").Where("reporter_id = ?", userID).Scan(&reported)
	s.db.Table("items").Select("key, title, status").Where("assignee_id = ?", userID).Scan(&assigned)
	var comments []struct {
		ItemID    uuid.UUID `json:"item_id"`
		Body      string    `json:"body"`
		CreatedAt time.Time `json:"created_at"`
	}
	s.db.Table("comments").Select("item_id, body, created_at").Where("author_id = ?", userID).Scan(&comments)
	return "items", map[string]any{"reported": reported, "assigned": assigned, "comments": comments}, nil
}
