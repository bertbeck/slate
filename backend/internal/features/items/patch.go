package items

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"slate/internal/common"
	"slate/internal/features/notifications"
	"slate/internal/features/projects"
)

func isNull(raw json.RawMessage) bool { return strings.TrimSpace(string(raw)) == "null" }

func decodeString(field string, raw json.RawMessage) (string, error) {
	var v string
	if err := json.Unmarshal(raw, &v); err != nil {
		return "", common.ErrBadRequest("%s must be text", field)
	}
	return v, nil
}

func decodeBool(field string, raw json.RawMessage) (bool, error) {
	var v bool
	if err := json.Unmarshal(raw, &v); err != nil {
		return false, common.ErrBadRequest("%s must be true or false", field)
	}
	return v, nil
}

func decodeInt(field string, raw json.RawMessage) (*int, error) {
	if isNull(raw) {
		return nil, nil
	}
	var v float64
	if err := json.Unmarshal(raw, &v); err != nil || v != float64(int(v)) {
		return nil, common.ErrBadRequest("%s must be a whole number", field)
	}
	i := int(v)
	return &i, nil
}

func decodeUUID(field string, raw json.RawMessage) (*uuid.UUID, error) {
	if isNull(raw) {
		return nil, nil
	}
	s, err := decodeString(field, raw)
	if err != nil {
		return nil, err
	}
	if s == "" {
		return nil, nil
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return nil, common.ErrBadRequest("%s must be a valid id", field)
	}
	return &id, nil
}

func decodeDate(field string, raw json.RawMessage) (*time.Time, error) {
	if isNull(raw) {
		return nil, nil
	}
	s, err := decodeString(field, raw)
	if err != nil {
		return nil, err
	}
	if s == "" {
		return nil, nil
	}
	t, err := common.ParseDate(s)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func fmtDate(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Format("2006-01-02")
}

func fmtInt(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

// patchResult carries side effects for notifications after a successful patch.
type patchResult struct {
	changes         []change
	assigneeChanged bool
	statusChanged   bool
	nowDone         bool
}

// applyPatch mutates it according to patch (only the keys present) and returns what changed.
// Order matters: kind first, then everything that depends on it.
func (s *Service) applyPatch(tx *gorm.DB, a *common.Actor, p *projects.Project, it *Item, patch map[string]json.RawMessage) (*patchResult, error) {
	res := &patchResult{}
	add := func(field string, o, n any) { res.changes = append(res.changes, change{field, o, n}) }
	has := func(k string) (json.RawMessage, bool) { v, ok := patch[k]; return v, ok }

	if raw, ok := has("kind"); ok {
		v, err := decodeString("kind", raw)
		if err != nil {
			return nil, err
		}
		v = strings.ToLower(strings.TrimSpace(v))
		if !inList(Kinds, v) {
			return nil, common.ErrBadRequest("kind must be one of %s", strings.Join(Kinds, ", "))
		}
		if v != it.Kind {
			if v == KindGoal {
				var kids int64
				tx.Model(&Item{}).Where("id = ? AND parent_id IS NOT NULL", it.ID).Count(&kids)
				if kids > 0 {
					return nil, common.ErrBadRequest("a sub-item cannot become a goal")
				}
				if it.SprintID != nil {
					add("sprint", "(sprint)", nil)
					it.SprintID = nil
				}
			}
			add("kind", it.Kind, v)
			it.Kind = v
			if v != KindBug && v != KindDeficiency {
				it.Severity = ""
			} else if it.Severity == "" {
				it.Severity = "s3"
			}
			if it.Triage == TriageInbox && v != KindSuggestion && v != KindIssue {
				it.Triage = TriageNone
			}
		}
	}
	if raw, ok := has("title"); ok {
		v, err := decodeString("title", raw)
		if err != nil {
			return nil, err
		}
		v = strings.TrimSpace(v)
		if v == "" || len(v) > 300 {
			return nil, common.ErrBadRequest("title must be 1–300 characters")
		}
		if v != it.Title {
			add("title", it.Title, v)
			it.Title = v
		}
	}
	if raw, ok := has("description"); ok {
		v, err := decodeString("description", raw)
		if err != nil {
			return nil, err
		}
		if v != it.Description {
			add("description", "", "(edited)")
			it.Description = v
		}
	}
	if raw, ok := has("status"); ok {
		v, err := decodeString("status", raw)
		if err != nil {
			return nil, err
		}
		if !inList(Statuses, v) {
			return nil, common.ErrBadRequest("status must be one of %s", strings.Join(Statuses, ", "))
		}
		if v != it.Status {
			add("status", it.Status, v)
			res.statusChanged = true
			wasDone := it.Status == StatusDone
			it.Status = v
			now := time.Now()
			if v == StatusDone {
				it.DoneAt = &now
				it.Blocked = false
				it.BlockedReason = ""
				res.nowDone = true
			} else if wasDone {
				it.DoneAt = nil
				it.VerifiedAt, it.VerifiedBy = nil, nil
			}
		}
	}
	if raw, ok := has("priority"); ok {
		v, err := decodeString("priority", raw)
		if err != nil {
			return nil, err
		}
		if !inList(Priorities, v) {
			return nil, common.ErrBadRequest("priority must be one of %s", strings.Join(Priorities, ", "))
		}
		if v != it.Priority {
			add("priority", it.Priority, v)
			it.Priority = v
		}
	}
	if raw, ok := has("points"); ok {
		v, err := decodeInt("points", raw)
		if err != nil {
			return nil, err
		}
		if v != nil && !validPoints(p.PointsScale, *v) {
			return nil, common.ErrBadRequest("points must fit this project's scale (%s)", scaleHint(p.PointsScale))
		}
		if fmtInt(v) != fmtInt(it.Points) {
			add("points", fmtInt(it.Points), fmtInt(v))
			it.Points = v
		}
	}
	if raw, ok := has("severity"); ok {
		v, err := decodeString("severity", raw)
		if err != nil {
			return nil, err
		}
		if it.Kind != KindBug && it.Kind != KindDeficiency {
			return nil, common.ErrBadRequest("only bugs and deficiencies have a severity")
		}
		if !inList(Severities, v) {
			return nil, common.ErrBadRequest("severity must be s1, s2, s3 or s4")
		}
		if v != it.Severity {
			add("severity", it.Severity, v)
			it.Severity = v
		}
	}
	if raw, ok := has("assignee_id"); ok {
		v, err := decodeUUID("assignee_id", raw)
		if err != nil {
			return nil, err
		}
		if v != nil {
			if err := s.assignable(p.WorkspaceID, *v); err != nil {
				return nil, err
			}
		}
		if !sameUUID(v, it.AssigneeID) {
			add("assignee", s.personName(it.AssigneeID), s.personName(v))
			it.AssigneeID = v
			res.assigneeChanged = v != nil
			if v != nil {
				tx.Clauses(onConflictNothing).Create(&Watcher{ItemID: it.ID, UserID: *v})
			}
		}
	}
	if raw, ok := has("sprint_id"); ok {
		v, err := decodeUUID("sprint_id", raw)
		if err != nil {
			return nil, err
		}
		if v != nil && it.Kind == KindGoal {
			return nil, common.ErrBadRequest("goals do not go in a sprint — put their sub-items there")
		}
		name := ""
		if v != nil && !sameUUID(v, it.SprintID) {
			if name, err = s.checkSprint(tx, p, *v, false); err != nil {
				return nil, err
			}
		}
		if !sameUUID(v, it.SprintID) {
			add("sprint", s.sprintName(tx, it.SprintID), nilIfEmpty(name))
			it.SprintID = v
		}
	}
	if raw, ok := has("parent_key"); ok {
		var newParent *Item
		if !isNull(raw) {
			v, err := decodeString("parent_key", raw)
			if err != nil {
				return nil, err
			}
			if v != "" {
				if newParent, err = s.checkParent(tx, p, it, it.Kind, v); err != nil {
					return nil, err
				}
			}
		}
		var newID *uuid.UUID
		if newParent != nil {
			newID = &newParent.ID
		}
		if !sameUUID(newID, it.ParentID) {
			oldKey := ""
			if it.ParentID != nil {
				tx.Model(&Item{}).Select("key").Where("id = ?", *it.ParentID).Scan(&oldKey)
			}
			newKey := ""
			if newParent != nil {
				newKey = newParent.Key
			}
			add("parent", nilIfEmpty(oldKey), nilIfEmpty(newKey))
			it.ParentID = newID
		}
	}
	if raw, ok := has("section"); ok {
		v := ""
		if !isNull(raw) {
			var err error
			if v, err = decodeString("section", raw); err != nil {
				return nil, err
			}
		}
		if v != "" {
			var err error
			if v, err = matchSection(p, v); err != nil {
				return nil, err
			}
		}
		if v != it.Section {
			add("section", nilIfEmpty(it.Section), nilIfEmpty(v))
			it.Section = v
		}
	}
	if raw, ok := has("due_date"); ok {
		v, err := decodeDate("due_date", raw)
		if err != nil {
			return nil, err
		}
		if fmt.Sprint(fmtDate(v)) != fmt.Sprint(fmtDate(it.DueDate)) {
			add("due_date", fmtDate(it.DueDate), fmtDate(v))
			it.DueDate = v
		}
	}
	if raw, ok := has("start_date"); ok {
		v, err := decodeDate("start_date", raw)
		if err != nil {
			return nil, err
		}
		if fmt.Sprint(fmtDate(v)) != fmt.Sprint(fmtDate(it.StartDate)) {
			add("start_date", fmtDate(it.StartDate), fmtDate(v))
			it.StartDate = v
		}
	}
	if raw, ok := has("links"); ok {
		var links []Link
		if !isNull(raw) {
			if err := json.Unmarshal(raw, &links); err != nil {
				return nil, common.ErrBadRequest("links must be a list of {url, label}")
			}
		}
		for _, l := range links {
			if !strings.HasPrefix(l.URL, "http://") && !strings.HasPrefix(l.URL, "https://") {
				return nil, common.ErrBadRequest("links must start with http:// or https://")
			}
		}
		add("links", len(parseLinks(it.Links)), len(links))
		it.Links = common.ToJSON(links)
	}
	if raw, ok := has("blocked"); ok {
		v, err := decodeBool("blocked", raw)
		if err != nil {
			return nil, err
		}
		if v && it.Status == StatusDone {
			return nil, common.ErrBadRequest("a finished item cannot be blocked")
		}
		if v != it.Blocked {
			add("blocked", it.Blocked, v)
			it.Blocked = v
			if !v {
				it.BlockedReason = ""
			}
		}
	}
	if raw, ok := has("blocked_reason"); ok {
		v, err := decodeString("blocked_reason", raw)
		if err != nil {
			return nil, err
		}
		if len(v) > 300 {
			return nil, common.ErrBadRequest("blocked_reason is limited to 300 characters")
		}
		if v != it.BlockedReason {
			add("blocked_reason", it.BlockedReason, v)
			it.BlockedReason = v
		}
	}
	if raw, ok := has("needs_verification"); ok {
		v, err := decodeBool("needs_verification", raw)
		if err != nil {
			return nil, err
		}
		if v != it.NeedsVerification {
			add("needs_verification", it.NeedsVerification, v)
			it.NeedsVerification = v
			if !v {
				it.VerifiedAt, it.VerifiedBy = nil, nil
			}
		}
	}
	if raw, ok := has("labels"); ok {
		var names []string
		if !isNull(raw) {
			if err := json.Unmarshal(raw, &names); err != nil {
				return nil, common.ErrBadRequest("labels must be a list of names")
			}
		}
		before := s.labelNames(tx, it.ID)
		if err := s.setLabels(tx, p.WorkspaceID, it.ID, names); err != nil {
			return nil, err
		}
		after := s.labelNames(tx, it.ID)
		if strings.Join(before, "\x00") != strings.Join(after, "\x00") {
			add("labels", before, after)
		}
	}
	for _, k := range []string{"add_labels", "remove_labels"} {
		if raw, ok := has(k); ok {
			var names []string
			if err := json.Unmarshal(raw, &names); err != nil {
				return nil, common.ErrBadRequest("%s must be a list of names", k)
			}
			cur := s.labelNames(tx, it.ID)
			set := map[string]bool{}
			for _, n := range cur {
				set[strings.ToLower(n)] = true
			}
			next := append([]string{}, cur...)
			if k == "add_labels" {
				for _, n := range names {
					if !set[strings.ToLower(n)] {
						next = append(next, n)
					}
				}
			} else {
				rm := map[string]bool{}
				for _, n := range names {
					rm[strings.ToLower(n)] = true
				}
				next = next[:0]
				for _, n := range cur {
					if !rm[strings.ToLower(n)] {
						next = append(next, n)
					}
				}
			}
			if err := s.setLabels(tx, p.WorkspaceID, it.ID, next); err != nil {
				return nil, err
			}
			add("labels", cur, s.labelNames(tx, it.ID))
		}
	}
	return res, nil
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func sameUUID(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func (s *Service) personName(id *uuid.UUID) any {
	if id == nil {
		return nil
	}
	if u, err := s.users.ByID(*id); err == nil {
		return u.Name
	}
	return nil
}

func (s *Service) sprintName(tx *gorm.DB, id *uuid.UUID) any {
	if id == nil {
		return nil
	}
	var n string
	tx.Table("sprints").Select("name").Where("id = ?", *id).Scan(&n)
	return nilIfEmpty(n)
}

// after-commit notifications for a patch.
func (s *Service) notifyPatch(tx *gorm.DB, a *common.Actor, it *Item, res *patchResult) {
	if res.assigneeChanged && it.AssigneeID != nil {
		s.notif.Notify(tx, notifications.Notification{
			UserID: *it.AssigneeID, WorkspaceID: it.WorkspaceID, Kind: notifications.KindAssigned,
			ItemID: &it.ID, ItemKey: it.Key, Title: it.Title, Body: "assigned you " + it.Key,
			ActorID: &a.UserID, ActorName: a.Name,
		})
	}
	if res.statusChanged {
		var watchers []uuid.UUID
		tx.Model(&Watcher{}).Where("item_id = ?", it.ID).Pluck("user_id", &watchers)
		for _, w := range watchers {
			s.notif.Notify(tx, notifications.Notification{
				UserID: w, WorkspaceID: it.WorkspaceID, Kind: notifications.KindStatus,
				ItemID: &it.ID, ItemKey: it.Key, Title: it.Title, Body: it.Key + " is now " + it.Status,
				ActorID: &a.UserID, ActorName: a.Name,
			})
		}
	}
	if res.nowDone && it.NeedsVerification && it.VerifiedAt == nil && it.ReporterID != nil {
		s.notif.Notify(tx, notifications.Notification{
			UserID: *it.ReporterID, WorkspaceID: it.WorkspaceID, Kind: notifications.KindVerify,
			ItemID: &it.ID, ItemKey: it.Key, Title: it.Title, Body: it.Key + " is done and needs verifying",
			ActorID: &a.UserID, ActorName: a.Name,
		})
	}
}

// Update applies a partial update from PATCH /items/:key.
func (s *Service) Update(a *common.Actor, key string, patch map[string]json.RawMessage) (*ItemDTO, error) {
	it, p, err := s.ByKey(a, key, projects.PermWrite)
	if err != nil {
		return nil, err
	}
	fromStatus := it.Status
	var pe *pendingEvent
	err = s.db.Transaction(func(tx *gorm.DB) error {
		res, err := s.applyPatch(tx, a, p, it, patch)
		if err != nil {
			return err
		}
		if len(res.changes) == 0 {
			return nil
		}
		if err := tx.Save(it).Error; err != nil {
			return common.ErrInternal("could not save item")
		}
		for _, c := range res.changes {
			s.record(tx, a, it, "updated", c.Field, c.Old, c.New)
		}
		s.notifyPatch(tx, a, it, res)
		ev := s.pending(it, p.Key, fromStatus, res)
		pe = &ev
		return nil
	})
	if err != nil {
		return nil, err
	}
	if pe != nil {
		s.emitUpdated(a, *pe)
	}
	return s.hydrateOne(it.ID)
}

func (s *Service) hydrateOne(id uuid.UUID) (*ItemDTO, error) {
	var it Item
	if err := s.db.First(&it, "id = ?", id).Error; err != nil {
		return nil, common.ErrNotFound("item not found")
	}
	d, err := s.Hydrate([]Item{it})
	if err != nil {
		return nil, err
	}
	return &d[0], nil
}

// MoveRequest is POST /items/:key/move (a board drag).
type MoveRequest struct {
	Status   string     `json:"status"`
	Index    *int       `json:"index"`
	Position *float64   `json:"position"`
	SprintID *uuid.UUID `json:"sprint_id"`
	// ClearSprint removes the item from its sprint.
	ClearSprint bool `json:"clear_sprint"`
}

// Move changes status and/or order in one call.
func (s *Service) Move(a *common.Actor, key string, req MoveRequest) (*ItemDTO, error) {
	it, p, err := s.ByKey(a, key, projects.PermWrite)
	if err != nil {
		return nil, err
	}
	patch := map[string]json.RawMessage{}
	if req.Status != "" {
		patch["status"], _ = json.Marshal(req.Status)
	}
	if req.SprintID != nil {
		patch["sprint_id"], _ = json.Marshal(req.SprintID.String())
	} else if req.ClearSprint {
		patch["sprint_id"] = json.RawMessage("null")
	}
	fromStatus := it.Status
	var pe *pendingEvent
	err = s.db.Transaction(func(tx *gorm.DB) error {
		res, err := s.applyPatch(tx, a, p, it, patch)
		if err != nil {
			return err
		}
		switch {
		case req.Position != nil:
			it.Position = *req.Position
		case req.Index != nil:
			var neighbours []Item
			tx.Select("id", "position").Where("project_id = ? AND status = ? AND id <> ? AND triage = 'none'", it.ProjectID, it.Status, it.ID).
				Order("position, number").Find(&neighbours)
			idx := common.Clamp(*req.Index, 0, len(neighbours))
			switch {
			case len(neighbours) == 0:
				it.Position = 1024
			case idx == 0:
				it.Position = neighbours[0].Position - 1024
			case idx >= len(neighbours):
				it.Position = neighbours[len(neighbours)-1].Position + 1024
			default:
				it.Position = (neighbours[idx-1].Position + neighbours[idx].Position) / 2
			}
		case res.statusChanged:
			var maxPos float64
			tx.Model(&Item{}).Where("project_id = ? AND status = ? AND id <> ?", it.ProjectID, it.Status, it.ID).Select("COALESCE(MAX(position), 0)").Scan(&maxPos)
			it.Position = maxPos + 1024
		}
		if err := tx.Save(it).Error; err != nil {
			return common.ErrInternal("could not move item")
		}
		for _, c := range res.changes {
			s.record(tx, a, it, "updated", c.Field, c.Old, c.New)
		}
		s.notifyPatch(tx, a, it, res)
		ev := s.pending(it, p.Key, fromStatus, res)
		pe = &ev
		return nil
	})
	if err != nil {
		return nil, err
	}
	if pe != nil {
		s.emitUpdated(a, *pe)
	}
	return s.hydrateOne(it.ID)
}

// BulkRequest is POST /projects/:p/items/bulk.
type BulkRequest struct {
	Keys  []string                   `json:"keys"`
	Patch map[string]json.RawMessage `json:"patch"`
}

// Bulk applies one patch to many items atomically.
func (s *Service) Bulk(a *common.Actor, req BulkRequest) ([]ItemDTO, error) {
	if len(req.Keys) == 0 || len(req.Keys) > 200 {
		return nil, common.ErrBadRequest("choose between 1 and 200 items")
	}
	if len(req.Patch) == 0 {
		return nil, common.ErrBadRequest("send a patch")
	}
	for k := range req.Patch {
		switch k {
		case "status", "sprint_id", "assignee_id", "priority", "section", "add_labels", "remove_labels", "blocked", "labels":
		default:
			return nil, common.ErrBadRequest("bulk edits can change status, sprint, assignee, priority, section, labels and blocked — not %q", k)
		}
	}
	ids := make([]uuid.UUID, 0, len(req.Keys))
	var pes []pendingEvent
	err := s.db.Transaction(func(tx *gorm.DB) error {
		for _, key := range req.Keys {
			it, p, err := s.ByKey(a, key, projects.PermWrite)
			if err != nil {
				return err
			}
			fromStatus := it.Status
			res, err := s.applyPatch(tx, a, p, it, req.Patch)
			if err != nil {
				var api *common.APIError
				if errors.As(err, &api) {
					return &common.APIError{Status: api.Status, Code: api.Code, Message: it.Key + ": " + api.Message}
				}
				return err
			}
			if len(res.changes) > 0 {
				if err := tx.Save(it).Error; err != nil {
					return common.ErrInternal("could not save %s", it.Key)
				}
				for _, c := range res.changes {
					s.record(tx, a, it, "updated", c.Field, c.Old, c.New)
				}
				s.notifyPatch(tx, a, it, res)
				pes = append(pes, s.pending(it, p.Key, fromStatus, res))
			}
			ids = append(ids, it.ID)
		}
		return nil
	})
	if err != nil {
		var api *common.APIError
		if asAPI(err, &api) {
			return nil, api
		}
		return nil, common.ErrBadRequest("%s", err.Error())
	}
	for _, pe := range pes {
		s.emitUpdated(a, pe)
	}
	var rows []Item
	s.db.Where("id IN ?", ids).Order("number").Find(&rows)
	return s.Hydrate(rows)
}

// SetSprintTrusted moves an item between sprints inside the caller's transaction
// (used by sprint close/carry-over, which has already validated both sprints).
func (s *Service) SetSprintTrusted(tx *gorm.DB, a *common.Actor, it *Item, sprintID *uuid.UUID, oldName, newName string) error {
	if sameUUID(it.SprintID, sprintID) {
		return nil
	}
	it.SprintID = sprintID
	if err := tx.Model(&Item{}).Where("id = ?", it.ID).Update("sprint_id", sprintID).Error; err != nil {
		return common.ErrInternal("could not move %s", it.Key)
	}
	s.record(tx, a, it, "updated", "sprint", nilIfEmpty(oldName), nilIfEmpty(newName))
	return nil
}
