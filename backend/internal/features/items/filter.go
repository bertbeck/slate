package items

import (
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"slate/internal/common"
	"slate/internal/features/projects"
)

// Filter describes an item query. Empty fields mean "no constraint".
type Filter struct {
	ProjectIDs        []uuid.UUID
	Status            []string // may contain "open" (= not done)
	Kind              []string
	Priority          []string
	Assignee          string // uuid | me | none
	Reporter          string // uuid | me
	Sprint            string // uuid | active | none
	Label             string // name or uuid
	Section           string
	Q                 string
	Parent            string // key | none
	Triage            string // "" (= none) | inbox | later | declined | open (= inbox+later) | all
	Blocked           *bool
	NeedsVerification *bool
	Unverified        bool
	DueBefore         *time.Time
	DueAfter          *time.Time
	StaleBefore       *time.Time
	Sort              string
	Dir               string
}

var priorityRank = "CASE items.priority WHEN 'urgent' THEN 0 WHEN 'high' THEN 1 WHEN 'medium' THEN 2 ELSE 3 END"

var tokenRe = regexp.MustCompile(`[A-Za-z0-9]+`)

// tsQuery turns free text into a prefix tsquery ("fix log" → "fix:* & log:*").
func tsQuery(q string) string {
	toks := tokenRe.FindAllString(q, 8)
	for i, t := range toks {
		toks[i] = strings.ToLower(t) + ":*"
	}
	return strings.Join(toks, " & ")
}

func (s *Service) applyFilter(q *gorm.DB, a *common.Actor, f Filter) *gorm.DB {
	q = q.Where("items.workspace_id = ?", a.WorkspaceID)
	if len(f.ProjectIDs) > 0 {
		q = q.Where("items.project_id IN ?", f.ProjectIDs)
	}
	switch f.Triage {
	case "", TriageNone:
		q = q.Where("items.triage = 'none'")
	case "open":
		q = q.Where("items.triage IN ('inbox','later')")
	case "all":
	default:
		q = q.Where("items.triage = ?", f.Triage)
	}
	if len(f.Status) > 0 {
		var sts []string
		open := false
		for _, st := range f.Status {
			if st == "open" {
				open = true
			} else {
				sts = append(sts, st)
			}
		}
		switch {
		case open && len(sts) == 0:
			q = q.Where("items.status <> 'done'")
		case open:
			q = q.Where("items.status <> 'done' OR items.status IN ?", sts)
		default:
			q = q.Where("items.status IN ?", sts)
		}
	}
	if len(f.Kind) > 0 {
		q = q.Where("items.kind IN ?", f.Kind)
	}
	if len(f.Priority) > 0 {
		q = q.Where("items.priority IN ?", f.Priority)
	}
	switch f.Assignee {
	case "":
	case "none":
		q = q.Where("items.assignee_id IS NULL")
	case "me":
		q = q.Where("items.assignee_id = ?", a.UserID)
	default:
		if id, err := uuid.Parse(f.Assignee); err == nil {
			q = q.Where("items.assignee_id = ?", id)
		}
	}
	switch f.Reporter {
	case "":
	case "me":
		q = q.Where("items.reporter_id = ?", a.UserID)
	default:
		if id, err := uuid.Parse(f.Reporter); err == nil {
			q = q.Where("items.reporter_id = ?", id)
		}
	}
	switch f.Sprint {
	case "":
	case "none":
		q = q.Where("items.sprint_id IS NULL")
	case "active":
		q = q.Where("items.sprint_id IN (SELECT id FROM sprints WHERE workspace_id = ? AND state = 'active')", a.WorkspaceID)
	default:
		if id, err := uuid.Parse(f.Sprint); err == nil {
			q = q.Where("items.sprint_id = ?", id)
		}
	}
	if f.Label != "" {
		if id, err := uuid.Parse(f.Label); err == nil {
			q = q.Where("items.id IN (SELECT item_id FROM item_labels WHERE label_id = ?)", id)
		} else {
			q = q.Where("items.id IN (SELECT item_labels.item_id FROM item_labels JOIN labels ON labels.id = item_labels.label_id WHERE labels.workspace_id = ? AND lower(labels.name) = ?)",
				a.WorkspaceID, strings.ToLower(f.Label))
		}
	}
	if f.Section != "" {
		q = q.Where("lower(items.section) = ?", strings.ToLower(f.Section))
	}
	switch f.Parent {
	case "":
	case "none":
		q = q.Where("items.parent_id IS NULL")
	default:
		q = q.Where("items.parent_id IN (SELECT id FROM items WHERE workspace_id = ? AND key = ?)", a.WorkspaceID, strings.ToUpper(f.Parent))
	}
	if f.Blocked != nil {
		q = q.Where("items.blocked = ?", *f.Blocked)
	}
	if f.NeedsVerification != nil {
		q = q.Where("items.needs_verification = ?", *f.NeedsVerification)
	}
	if f.Unverified {
		q = q.Where("items.needs_verification = true AND items.status = 'done' AND items.verified_at IS NULL")
	}
	if f.DueBefore != nil {
		q = q.Where("items.due_date IS NOT NULL AND items.due_date < ?", *f.DueBefore)
	}
	if f.DueAfter != nil {
		q = q.Where("items.due_date IS NOT NULL AND items.due_date >= ?", *f.DueAfter)
	}
	if f.StaleBefore != nil {
		q = q.Where("items.last_activity_at < ?", *f.StaleBefore)
	}
	if f.Q != "" {
		trim := strings.TrimSpace(f.Q)
		if keyLike.MatchString(trim) {
			q = q.Where("items.key = ?", strings.ToUpper(trim))
		} else if ts := tsQuery(trim); ts != "" {
			q = q.Where("items.search @@ to_tsquery('simple', ?)", ts)
		}
	}
	return q
}

var keyLike = regexp.MustCompile(`^(?i)[A-Z][A-Z0-9]{1,5}-\d+$`)

func orderClause(f Filter) string {
	dir := "ASC"
	if strings.EqualFold(f.Dir, "desc") {
		dir = "DESC"
	}
	switch f.Sort {
	case "created":
		return "items.created_at " + dir
	case "updated":
		return "items.last_activity_at " + dir
	case "priority":
		return priorityRank + " " + dir + ", items.number ASC"
	case "due":
		return "items.due_date " + dir + " NULLS LAST, items.number ASC"
	case "points":
		return "items.points " + dir + " NULLS LAST, items.number ASC"
	case "key":
		return "items.number " + dir
	case "title":
		return "lower(items.title) " + dir
	case "votes":
		return "items.vote_count " + dir + ", items.created_at DESC"
	default:
		return "items.position ASC, items.number ASC"
	}
}

// List returns one page of a project's items.
func (s *Service) List(a *common.Actor, ref string, f Filter, page common.Pagination) ([]ItemDTO, common.Page, error) {
	p, err := s.projects.Authorize(a, ref, projects.PermRead)
	if err != nil {
		return nil, common.Page{}, err
	}
	f.ProjectIDs = []uuid.UUID{p.ID}
	rows, total, err := s.Find(a, f, page)
	if err != nil {
		return nil, common.Page{}, err
	}
	dtos, err := s.Hydrate(rows)
	if err != nil {
		return nil, common.Page{}, err
	}
	return dtos, page.Build(total), nil
}

// Find runs a filter (callers have already limited ProjectIDs to visible projects).
func (s *Service) Find(a *common.Actor, f Filter, page common.Pagination) ([]Item, int64, error) {
	q := s.applyFilter(s.db.Model(&Item{}), a, f)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, common.ErrInternal("could not count items")
	}
	var rows []Item
	if err := q.Order(orderClause(f)).Offset(page.Offset()).Limit(page.Limit()).Find(&rows).Error; err != nil {
		return nil, 0, common.ErrInternal("could not list items")
	}
	return rows, total, nil
}

// FindAll returns up to limit rows for dashboards.
func (s *Service) FindAll(a *common.Actor, f Filter, limit int) ([]Item, error) {
	var rows []Item
	if err := s.applyFilter(s.db.Model(&Item{}), a, f).Order(orderClause(f)).Limit(limit).Find(&rows).Error; err != nil {
		return nil, common.ErrInternal("could not list items")
	}
	return rows, nil
}

// Search looks across every project the actor can see.
func (s *Service) Search(a *common.Actor, q string, limit int) ([]ItemDTO, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return []ItemDTO{}, nil
	}
	ids, err := s.projects.VisibleIDs(a)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return []ItemDTO{}, nil
	}
	if limit <= 0 || limit > 50 {
		limit = 30
	}
	rows, err := s.FindAll(a, Filter{ProjectIDs: ids, Q: q, Triage: "all", Sort: "updated", Dir: "desc"}, limit)
	if err != nil {
		return nil, err
	}
	return s.Hydrate(rows)
}
