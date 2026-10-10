package imports

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"slate/internal/common"
	"slate/internal/features/items"
	"slate/internal/features/projects"
	"slate/internal/features/sprints"
)

// Service imports Jira CSV exports.
type Service struct {
	db       *gorm.DB
	projects *projects.Service
	items    *items.Service
}

// NewService builds the importer.
func NewService(db *gorm.DB, p *projects.Service, i *items.Service) *Service {
	return &Service{db: db, projects: p, items: i}
}

// Mapping lets the caller override how Jira values become Slate values.
type Mapping struct {
	Kinds    map[string]string `json:"kinds"`    // Jira issue type → Slate kind
	Statuses map[string]string `json:"statuses"` // Jira status → Slate status
}

// RowError is a problem with one CSV row.
type RowError struct {
	Row     int    `json:"row"`
	Key     string `json:"key"`
	Message string `json:"message"`
}

// Report is the dry-run / result payload.
type Report struct {
	JobID           uuid.UUID         `json:"job_id"`
	DryRun          bool              `json:"dry_run"`
	Rows            int               `json:"rows"`
	Counts          map[string]int    `json:"counts"`
	UnmatchedUsers  []string          `json:"unmatched_users"`
	UnknownStatuses []string          `json:"unknown_statuses"`
	UnknownTypes    []string          `json:"unknown_types"`
	Columns         map[string]string `json:"columns"`
	Errors          []RowError        `json:"errors"`
}

type parsedComment struct {
	At     time.Time
	Author string
	Body   string
}

type row struct {
	n          int
	jiraKey    string
	jiraID     string
	title      string
	desc       string
	kind       string
	status     string
	priority   string
	assignee   string
	reporter   string
	created    *time.Time
	resolved   *time.Time
	due        *string
	points     *int
	labels     []string
	parentRef  string
	sprints    []string
	comments   []parsedComment
	assigneeID *uuid.UUID
	reporterID *uuid.UUID
}

var defaultKinds = map[string]string{
	"epic": "goal", "bug": "bug", "story": "feature", "task": "task", "sub-task": "task", "subtask": "task",
	"improvement": "feature", "new feature": "feature", "feature": "feature", "technical task": "task",
}

var defaultStatuses = map[string]string{
	"backlog": "backlog", "to do": "todo", "todo": "todo", "open": "todo", "new": "todo", "selected for development": "todo", "reopened": "todo",
	"in progress": "doing", "doing": "doing", "in development": "doing",
	"in review": "review", "review": "review", "code review": "review", "in qa": "review", "testing": "review",
	"done": "done", "closed": "done", "resolved": "done", "complete": "done", "completed": "done",
}

var defaultPriorities = map[string]string{
	"highest": "urgent", "blocker": "urgent", "critical": "urgent", "urgent": "urgent",
	"high": "high", "major": "high", "medium": "medium", "normal": "medium", "low": "low", "lowest": "low", "minor": "low", "trivial": "low",
}

var dateLayouts = []string{
	"02/Jan/06 3:04 PM", "02/Jan/2006 3:04 PM", "2/Jan/06 3:04 PM", "02/Jan/06 15:04", "2006-01-02 15:04:05", "2006-01-02T15:04:05Z07:00",
	"2006-01-02 15:04", "2006-01-02", "1/2/2006 15:04", "1/2/06 15:04", "1/2/2006 3:04 PM", "1/2/2006", "02/Jan/06", "02/Jan/2006",
}

func parseTime(s string) *time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	for _, l := range dateLayouts {
		if t, err := time.ParseInLocation(l, s, time.UTC); err == nil {
			return &t
		}
	}
	return nil
}

type header struct {
	names []string
}

// idx returns all column indexes whose header equals any alias (case-insensitive).
func (h header) idx(aliases ...string) []int {
	var out []int
	for i, n := range h.names {
		ln := strings.ToLower(strings.TrimSpace(n))
		for _, a := range aliases {
			if ln == strings.ToLower(a) {
				out = append(out, i)
				break
			}
		}
	}
	return out
}

func cell(rec []string, idx []int) string {
	for _, i := range idx {
		if i < len(rec) && strings.TrimSpace(rec[i]) != "" {
			return strings.TrimSpace(rec[i])
		}
	}
	return ""
}

func cells(rec []string, idx []int) []string {
	var out []string
	for _, i := range idx {
		if i < len(rec) && strings.TrimSpace(rec[i]) != "" {
			out = append(out, strings.TrimSpace(rec[i]))
		}
	}
	return out
}

func parseComment(raw string, md bool) parsedComment {
	conv := WikiToMarkdown
	if md {
		conv = func(s string) string { return strings.TrimSpace(s) }
	}
	parts := strings.SplitN(raw, ";", 3)
	if len(parts) == 3 {
		if t := parseTime(parts[0]); t != nil {
			return parsedComment{At: *t, Author: strings.TrimSpace(parts[1]), Body: conv(parts[2])}
		}
	}
	return parsedComment{At: time.Now().UTC(), Body: conv(raw)}
}

// Run parses the CSV and, unless dryRun, writes it into the project.
func (s *Service) Run(a *common.Actor, ref string, data []byte, fileName string, mapping Mapping, dryRun bool) (*Report, error) {
	p, err := s.projects.Authorize(a, ref, projects.PermManage)
	if err != nil {
		return nil, err
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	recs, err := r.ReadAll()
	if err != nil && len(recs) == 0 {
		return nil, common.ErrBadRequest("that file is not a readable CSV: %v", err)
	}
	if len(recs) < 2 {
		return nil, common.ErrBadRequest("the file has no rows")
	}
	h := header{names: recs[0]}
	isMD := len(h.idx("X-Slate-Markdown")) > 0
	cSummary := h.idx("Summary", "Title")
	if len(cSummary) == 0 {
		return nil, common.ErrBadRequest("no Summary column found — is this a Jira CSV export?")
	}
	cols := map[string][]int{
		"key": h.idx("Issue key", "Key"), "id": h.idx("Issue id", "Id"), "type": h.idx("Issue Type", "Type"),
		"status": h.idx("Status"), "priority": h.idx("Priority"), "assignee": h.idx("Assignee"), "reporter": h.idx("Reporter", "Creator"),
		"created": h.idx("Created"), "resolved": h.idx("Resolved"), "due": h.idx("Due date", "Due Date"),
		"desc": h.idx("Description"), "labels": h.idx("Labels"),
		"parent": h.idx("Parent", "Parent key", "Parent id", "Custom field (Parent Link)", "Custom field (Epic Link)", "Epic Link"),
		"sprint": h.idx("Sprint"), "points": h.idx("Story Points", "Custom field (Story Points)", "Story point estimate", "Custom field (Story point estimate)"),
		"comment": h.idx("Comment"),
	}
	report := &Report{DryRun: dryRun, Counts: map[string]int{}, UnmatchedUsers: []string{}, UnknownStatuses: []string{}, UnknownTypes: []string{}, Errors: []RowError{}, Columns: map[string]string{}}
	for k, v := range cols {
		if len(v) > 0 {
			report.Columns[k] = h.names[v[0]]
		}
	}
	lower := func(m map[string]string) map[string]string {
		out := map[string]string{}
		for k, v := range m {
			out[strings.ToLower(strings.TrimSpace(k))] = v
		}
		return out
	}
	kindMap, statusMap := lower(defaultKinds), lower(defaultStatuses)
	for k, v := range lower(mapping.Kinds) {
		kindMap[k] = v
	}
	for k, v := range lower(mapping.Statuses) {
		statusMap[k] = v
	}
	unknownT, unknownS, unmatched := map[string]bool{}, map[string]bool{}, map[string]bool{}
	userCache := map[string]*uuid.UUID{}
	resolveUser := func(name string) *uuid.UUID {
		if name == "" {
			return nil
		}
		if v, ok := userCache[name]; ok {
			return v
		}
		var id *uuid.UUID
		if m, e := s.items.FindMember(a.WorkspaceID, name); e == nil && m != nil {
			u := m.UserID
			id = &u
		} else {
			unmatched[name] = true
		}
		userCache[name] = id
		return id
	}

	var rows []*row
	for i, rec := range recs[1:] {
		rw := &row{n: i + 2}
		rw.title = cell(rec, cSummary)
		rw.jiraKey, rw.jiraID = cell(rec, cols["key"]), cell(rec, cols["id"])
		if rw.title == "" {
			report.Errors = append(report.Errors, RowError{Row: rw.n, Key: rw.jiraKey, Message: "empty summary — skipped"})
			continue
		}
		if len(rw.title) > 300 {
			rw.title = rw.title[:300]
		}
		typ := cell(rec, cols["type"])
		if k, ok := kindMap[strings.ToLower(typ)]; ok || typ == "" {
			rw.kind = k
		} else {
			rw.kind = "task"
			unknownT[typ] = true
		}
		if rw.kind == "" {
			rw.kind = "task"
		}
		st := cell(rec, cols["status"])
		if v, ok := statusMap[strings.ToLower(st)]; ok {
			rw.status = v
		} else {
			rw.status = "todo"
			if st != "" {
				unknownS[st] = true
			}
		}
		rw.priority = "medium"
		if v, ok := defaultPriorities[strings.ToLower(cell(rec, cols["priority"]))]; ok {
			rw.priority = v
		}
		rw.assignee, rw.reporter = cell(rec, cols["assignee"]), cell(rec, cols["reporter"])
		rw.assigneeID, rw.reporterID = resolveUser(rw.assignee), resolveUser(rw.reporter)
		rw.created, rw.resolved = parseTime(cell(rec, cols["created"])), parseTime(cell(rec, cols["resolved"]))
		if d := parseTime(cell(rec, cols["due"])); d != nil {
			ds := d.Format("2006-01-02")
			rw.due = &ds
		}
		rw.desc = strings.TrimSpace(cell(rec, cols["desc"]))
		if !isMD {
			rw.desc = WikiToMarkdown(rw.desc)
		}
		if pts := cell(rec, cols["points"]); pts != "" {
			if f, e := strconv.ParseFloat(pts, 64); e == nil && f > 0 {
				n := int(math.Round(f))
				rw.points = &n
			}
		}
		for _, l := range cells(rec, cols["labels"]) {
			for _, tok := range strings.FieldsFunc(l, func(r rune) bool { return r == ' ' || r == ',' }) {
				if strings.HasPrefix(tok, "kind:") {
					if k := strings.TrimPrefix(tok, "kind:"); contains(items.Kinds, k) {
						rw.kind = k
					}
					continue
				}
				rw.labels = append(rw.labels, tok)
			}
		}
		rw.parentRef = cell(rec, cols["parent"])
		rw.sprints = cells(rec, cols["sprint"])
		for _, c := range cells(rec, cols["comment"]) {
			rw.comments = append(rw.comments, parseComment(c, isMD))
		}
		rows = append(rows, rw)
	}

	report.Rows = len(rows)
	for _, rw := range rows {
		report.Counts["kind_"+rw.kind]++
		report.Counts["comments"] += len(rw.comments)
		if len(rw.sprints) > 0 {
			report.Counts["with_sprint"]++
		}
	}
	sprintNames := map[string]bool{}
	for _, rw := range rows {
		for _, n := range rw.sprints {
			sprintNames[n] = true
		}
	}
	report.Counts["sprints"] = len(sprintNames)
	report.UnmatchedUsers, report.UnknownStatuses, report.UnknownTypes = keys(unmatched), keys(unknownS), keys(unknownT)

	job := &Job{WorkspaceID: a.WorkspaceID, ProjectID: p.ID, UserID: a.UserID, Source: "jira", FileName: fileName, DryRun: dryRun,
		Mapping: common.ToJSON(mapping)}
	if !dryRun {
		s.write(a, p, rows, report)
	}
	job.Counts, job.Errors = common.ToJSON(report.Counts), common.ToJSON(report.Errors)
	s.db.Create(job)
	report.JobID = job.ID
	return report, nil
}

func contains(l []string, v string) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (s *Service) write(a *common.Actor, p *projects.Project, rows []*row, report *Report) {
	// 1. sprints, by name
	sprintID := map[string]uuid.UUID{}
	type span struct {
		start, end time.Time
		pts, done  int
		open       int
	}
	spans := map[string]*span{}
	for _, rw := range rows {
		for _, n := range rw.sprints {
			sp := spans[n]
			if sp == nil {
				sp = &span{start: time.Now().UTC(), end: time.Time{}}
				spans[n] = sp
			}
			if rw.created != nil && rw.created.Before(sp.start) {
				sp.start = *rw.created
			}
			end := rw.created
			if rw.resolved != nil {
				end = rw.resolved
			}
			if end != nil && end.After(sp.end) {
				sp.end = *end
			}
			pt := 0
			if rw.points != nil {
				pt = *rw.points
			}
			sp.pts += pt
			if rw.status == "done" {
				sp.done += pt
			} else {
				sp.open++
			}
		}
	}
	names := keys(func() map[string]bool {
		m := map[string]bool{}
		for n := range spans {
			m[n] = true
		}
		return m
	}())
	for _, n := range names {
		var existing sprints.Sprint
		if err := s.db.Where("project_id = ? AND name = ?", p.ID, n).First(&existing).Error; err == nil {
			sprintID[n] = existing.ID
			continue
		}
		sp := spans[n]
		if !sp.end.After(sp.start) {
			sp.end = sp.start.AddDate(0, 0, 13)
		}
		var maxNum int
		s.db.Model(&sprints.Sprint{}).Where("project_id = ?", p.ID).Select("COALESCE(MAX(number),0)").Scan(&maxNum)
		state := "planned"
		var closedAt *time.Time
		if sp.open == 0 {
			state = "closed"
			closedAt = &sp.end
		}
		row := sprints.Sprint{WorkspaceID: p.WorkspaceID, ProjectID: &p.ID, Number: maxNum + 1, Name: n,
			StartDate: sp.start, EndDate: sp.end, State: state, PlannedPoints: sp.pts, CompletedPoints: sp.done, ClosedAt: closedAt}
		if err := s.db.Create(&row).Error; err == nil {
			sprintID[n] = row.ID
			report.Counts["sprints_created"]++
		}
	}

	// 2. items (upsert on jira_key)
	byRef := map[string]*items.Item{} // jira key or id → item
	for _, rw := range rows {
		var sid *uuid.UUID
		if len(rw.sprints) > 0 {
			if id, ok := sprintID[rw.sprints[len(rw.sprints)-1]]; ok {
				sid = &id
			}
		}
		var existing items.Item
		found := rw.jiraKey != "" && s.db.Where("project_id = ? AND jira_key = ?", p.ID, rw.jiraKey).First(&existing).Error == nil
		if found {
			upd := map[string]any{"title": rw.title, "description": rw.desc, "status": rw.status, "priority": rw.priority,
				"kind": rw.kind, "points": rw.points, "assignee_id": rw.assigneeID, "sprint_id": sid}
			if rw.due != nil {
				if d, e := common.ParseDate(*rw.due); e == nil {
					upd["due_date"] = d
				}
			}
			s.db.Model(&items.Item{}).Where("id = ?", existing.ID).Updates(upd)
			report.Counts["updated"]++
			it := existing
			byRef[rw.jiraKey], byRef[rw.jiraID] = &it, &it
			s.addComments(&it, rw)
			continue
		}
		it, err := s.items.ImportCreate(a, p, items.CreateRequest{
			Kind: rw.kind, Title: rw.title, Description: rw.desc, Status: rw.status, Priority: rw.priority, Points: rw.points,
			AssigneeID: sid2(rw.assigneeID), SprintID: sid, Labels: rw.labels, DueDate: rw.due, Source: items.SourceJira, JiraKey: rw.jiraKey,
			ReporterID: rw.reporterID, CreatedAt: rw.created, DoneAt: rw.resolved,
		})
		if err != nil {
			report.Errors = append(report.Errors, RowError{Row: rw.n, Key: rw.jiraKey, Message: err.Error()})
			continue
		}
		report.Counts["created"]++
		byRef[rw.jiraKey], byRef[rw.jiraID] = it, it
		s.addComments(it, rw)
	}

	// 3. parents (one level: deeper chains attach to the top ancestor)
	parentOf := map[uuid.UUID]uuid.UUID{}
	for _, rw := range rows {
		child, parent := byRef[rw.jiraKey], byRef[rw.parentRef]
		if child == nil || parent == nil || rw.parentRef == "" || child.ID == parent.ID {
			continue
		}
		parentOf[child.ID] = parent.ID
	}
	for childID, pid := range parentOf {
		for hops := 0; hops < 5; hops++ {
			up, ok := parentOf[pid]
			if !ok {
				break
			}
			pid = up
		}
		s.db.Model(&items.Item{}).Where("id = ?", childID).Update("parent_id", pid)
		report.Counts["linked"]++
	}
}

func sid2(id *uuid.UUID) *uuid.UUID { return id }

func (s *Service) addComments(it *items.Item, rw *row) {
	for _, c := range rw.comments {
		var n int64
		s.db.Model(&items.Comment{}).Where("item_id = ? AND body = ? AND created_at = ?", it.ID, c.Body, c.At).Count(&n)
		if n > 0 {
			continue
		}
		author := c.Author
		if author == "" {
			author = "Jira import"
		}
		s.db.Create(&items.Comment{ID: uuid.New(), ItemID: it.ID, AuthorName: author, Body: c.Body, CreatedAt: c.At})
	}
}

// ParseMapping decodes an optional mapping JSON string.
func ParseMapping(raw string) (Mapping, error) {
	var m Mapping
	if strings.TrimSpace(raw) == "" {
		return m, nil
	}
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return m, common.ErrBadRequest("mapping must be JSON like {\"kinds\":{...},\"statuses\":{...}}")
	}
	return m, nil
}

// readUpload reads a multipart file with a size cap.
func readUpload(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, 10<<20+1))
	if err != nil {
		return nil, common.ErrBadRequest("could not read the file")
	}
	if len(b) > 10<<20 {
		return nil, common.ErrBadRequest("the file is larger than 10 MB")
	}
	return b, nil
}

var _ = fmt.Sprintf
