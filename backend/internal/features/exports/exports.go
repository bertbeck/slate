// Package exports writes a project out as Jira-layout CSV, JSON or a readable PROJECT.md.
package exports

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"slate/internal/common"
	"slate/internal/features/items"
	"slate/internal/features/projects"
	"slate/internal/features/users"
)

// Service builds exports.
type Service struct {
	db       *gorm.DB
	projects *projects.Service
	items    *items.Service
}

// NewService builds the exporter.
func NewService(db *gorm.DB, p *projects.Service, i *items.Service) *Service {
	return &Service{db: db, projects: p, items: i}
}

const jiraTime = "02/Jan/06 3:04 PM"

var jiraStatus = map[string]string{"backlog": "Backlog", "todo": "To Do", "doing": "In Progress", "review": "In Review", "done": "Done"}
var jiraPriority = map[string]string{"urgent": "Highest", "high": "High", "medium": "Medium", "low": "Low"}

func jiraType(it items.ItemDTO) (string, string) {
	switch it.Kind {
	case items.KindGoal:
		return "Epic", ""
	case items.KindBug:
		return "Bug", ""
	case items.KindFeature:
		return "Story", ""
	case items.KindTask:
		if it.ParentKey != "" {
			return "Sub-task", ""
		}
		return "Task", ""
	default: // suggestion, issue, deficiency have no Jira twin: keep them as a label so a round trip restores them
		return "Task", "kind:" + it.Kind
	}
}

func (s *Service) load(c *gin.Context) (*projects.Project, []items.ItemDTO, *common.Actor, error) {
	a, _ := common.ActorFrom(c)
	p, err := s.projects.Authorize(a, c.Param("p"), projects.PermRead)
	if err != nil {
		return nil, nil, nil, err
	}
	f := items.ParseFilter(c)
	f.ProjectIDs = []uuid.UUID{p.ID}
	if f.Triage == "" {
		f.Triage = "all"
	}
	rows, err := s.items.FindAll(a, f, 50000)
	if err != nil {
		return nil, nil, nil, err
	}
	dtos, err := s.items.Hydrate(rows)
	if err != nil {
		return nil, nil, nil, err
	}
	sort.SliceStable(dtos, func(i, j int) bool { return dtos[i].Number < dtos[j].Number })
	return p, dtos, a, nil
}

func (s *Service) comments(ids []uuid.UUID) map[uuid.UUID][]items.Comment {
	out := map[uuid.UUID][]items.Comment{}
	if len(ids) == 0 {
		return out
	}
	var rows []items.Comment
	s.db.Where("item_id IN ?", ids).Order("created_at").Find(&rows)
	for _, r := range rows {
		out[r.ItemID] = append(out[r.ItemID], r)
	}
	return out
}

func (s *Service) authorNames(rows []items.Comment) map[uuid.UUID]string {
	ids := []uuid.UUID{}
	for _, r := range rows {
		if r.AuthorID != nil {
			ids = append(ids, *r.AuthorID)
		}
	}
	names := map[uuid.UUID]string{}
	if len(ids) == 0 {
		return names
	}
	var us []struct {
		ID   uuid.UUID
		Name string
	}
	s.db.Table("users").Select("id, name").Where("id IN ?", ids).Scan(&us)
	for _, u := range us {
		names[u.ID] = u.Name
	}
	return names
}

func (s *Service) CSV(c *gin.Context) {
	p, dtos, _, err := s.load(c)
	if err != nil {
		common.Fail(c, err)
		return
	}
	ids := make([]uuid.UUID, len(dtos))
	for i, d := range dtos {
		ids[i] = d.ID
	}
	cm := s.comments(ids)
	var all []items.Comment
	maxC, maxL := 0, 0
	for _, d := range dtos {
		all = append(all, cm[d.ID]...)
		if len(cm[d.ID]) > maxC {
			maxC = len(cm[d.ID])
		}
		if n := len(d.Labels) + 1; n > maxL {
			maxL = n
		}
	}
	authors := s.authorNames(all)

	head := []string{"Summary", "Issue key", "Issue id", "Issue Type", "Status", "Priority", "Assignee", "Reporter", "Created", "Resolved", "Due Date", "Description"}
	for i := 0; i < maxL; i++ {
		head = append(head, "Labels")
	}
	head = append(head, "Parent", "Sprint", "Story Points")
	for i := 0; i < maxC; i++ {
		head = append(head, "Comment")
	}
	head = append(head, "X-Slate-Markdown")

	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-export.csv"`, p.Key))
	w := csv.NewWriter(c.Writer)
	_ = w.Write(head)
	for _, d := range dtos {
		typ, kindLabel := jiraType(d)
		rec := []string{d.Title, d.Key, strconv.Itoa(d.Number), typ, jiraStatus[d.Status], jiraPriority[d.Priority], nameOf(d.Assignee), nameOf(d.Reporter),
			d.CreatedAt.UTC().Format(jiraTime), "", ptr(d.DueDate), d.Description}
		if d.DoneAt != nil {
			rec[9] = d.DoneAt.UTC().Format(jiraTime)
		}
		labels := []string{}
		if kindLabel != "" {
			labels = append(labels, kindLabel)
		}
		for _, l := range d.Labels {
			labels = append(labels, strings.ReplaceAll(l.Name, " ", "-"))
		}
		for i := 0; i < maxL; i++ {
			if i < len(labels) {
				rec = append(rec, labels[i])
			} else {
				rec = append(rec, "")
			}
		}
		pts := ""
		if d.Points != nil {
			pts = strconv.Itoa(*d.Points)
		}
		rec = append(rec, d.ParentKey, d.SprintName, pts)
		for i := 0; i < maxC; i++ {
			if i < len(cm[d.ID]) {
				cmt := cm[d.ID][i]
				who := cmt.AuthorName
				if cmt.AuthorID != nil {
					who = authors[*cmt.AuthorID]
				}
				rec = append(rec, cmt.CreatedAt.UTC().Format(jiraTime)+";"+who+";"+cmt.Body)
			} else {
				rec = append(rec, "")
			}
		}
		rec = append(rec, "1")
		_ = w.Write(rec)
	}
	w.Flush()
}

func nameOf(b *users.Brief) string {
	if b == nil {
		return ""
	}
	return b.Name
}

func ptr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// JSON returns everything about the project's items in one document.
func (s *Service) JSON(c *gin.Context) {
	p, dtos, _, err := s.load(c)
	if err != nil {
		common.Fail(c, err)
		return
	}
	ids := make([]uuid.UUID, len(dtos))
	for i, d := range dtos {
		ids[i] = d.ID
	}
	cm := s.comments(ids)
	files := s.items.AttachmentsFor(ids)
	out := make([]map[string]any, 0, len(dtos))
	for _, d := range dtos {
		cs := []map[string]any{}
		for _, x := range cm[d.ID] {
			cs = append(cs, map[string]any{"author": x.AuthorName, "body": x.Body, "created_at": x.CreatedAt})
		}
		atts := files[d.ID]
		if atts == nil {
			atts = []items.AttachmentDTO{}
		}
		out = append(out, map[string]any{"item": d, "comments": cs, "attachments": atts})
	}
	var sp []map[string]any
	s.db.Table("sprints").Where("project_id = ?", p.ID).Order("number").Find(&sp)
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-export.json"`, p.Key))
	c.JSON(http.StatusOK, gin.H{"exported_at": time.Now().UTC(), "project": gin.H{"key": p.Key, "name": p.Name, "description": p.Description, "status": p.Status, "sections": p.Sections}, "note": "attachment URLs are signed links that expire after 24 hours; open them on this server", "sprints": sp, "items": out})
}

// Markdown writes a human-readable PROJECT.md.
func (s *Service) Markdown(c *gin.Context) {
	p, dtos, _, err := s.load(c)
	if err != nil {
		common.Fail(c, err)
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s (%s)\n\n_Exported %s from Slate._\n\n", p.Name, p.Key, time.Now().Format("2006-01-02"))
	line := func(d items.ItemDTO) string {
		box := "[ ]"
		if d.Status == "done" {
			box = "[x]"
		}
		extra := []string{d.Kind}
		if d.Points != nil {
			extra = append(extra, fmt.Sprintf("%d pts", *d.Points))
		}
		if d.Assignee != nil {
			extra = append(extra, "@"+d.Assignee.Name)
		}
		if d.DueDate != nil {
			extra = append(extra, "due "+*d.DueDate)
		}
		if d.Blocked {
			extra = append(extra, "BLOCKED")
		}
		return fmt.Sprintf("- %s **%s** %s — %s", box, d.Key, d.Title, strings.Join(extra, ", "))
	}
	var gb strings.Builder // goals are written after the overview
	var goals []items.ItemDTO
	for _, d := range dtos {
		if d.Kind == items.KindGoal {
			goals = append(goals, d)
		}
	}
	if len(goals) > 0 {
		gb.WriteString("## Goals\n\n")
		for _, g := range goals {
			pr := ""
			if g.Progress != nil {
				pr = fmt.Sprintf(" — %d of %d %s done", g.Progress.Done, g.Progress.Total, g.Progress.Basis)
			}
			fmt.Fprintf(&gb, "- **%s** %s%s\n", g.Key, g.Title, pr)
		}
		gb.WriteString("\n")
	}
	// Active sprint, if there is one.
	var sp struct {
		ID        uuid.UUID
		Name      string
		Goal      string
		StartDate time.Time
		EndDate   time.Time
	}
	hasSprint := s.db.Table("sprints").Where("project_id = ? AND state = 'active'", p.ID).Limit(1).Scan(&sp).RowsAffected > 0

	var open, done, openPts, donePts int
	byStatus := map[string][]items.ItemDTO{}
	var inbox, inSprint []items.ItemDTO
	for _, d := range dtos {
		if d.Kind == items.KindGoal {
			continue
		}
		if d.Triage != "none" {
			inbox = append(inbox, d)
			continue
		}
		pts := 0
		if d.Points != nil {
			pts = *d.Points
		}
		if d.Status == "done" {
			done++
			donePts += pts
			continue
		}
		open++
		openPts += pts
		byStatus[d.Status] = append(byStatus[d.Status], d)
		if hasSprint && d.SprintID != nil && *d.SprintID == sp.ID {
			inSprint = append(inSprint, d)
		}
	}
	// The overview goes first, so the file reads top-down as a project brief.
	overview := "## Overview\n\n"
	if strings.TrimSpace(p.Description) != "" {
		overview += strings.TrimSpace(p.Description) + "\n\n"
	}
	overview += fmt.Sprintf("- Open: %d items, %d points\n- Done: %d items, %d points\n", open, openPts, done, donePts)
	if len(inbox) > 0 {
		overview += fmt.Sprintf("- Waiting in the inbox: %d\n", len(inbox))
	}
	b.WriteString(overview + "\n")
	b.WriteString(gb.String())
	if hasSprint {
		fmt.Fprintf(&b, "## Active sprint: %s\n\n%s to %s", sp.Name, sp.StartDate.Format("2006-01-02"), sp.EndDate.Format("2006-01-02"))
		if sp.Goal != "" {
			fmt.Fprintf(&b, " · Goal: %s", sp.Goal)
		}
		b.WriteString("\n\n")
		for _, d := range inSprint {
			b.WriteString(line(d) + "\n")
		}
		if len(inSprint) == 0 {
			b.WriteString("_Nothing open in this sprint._\n")
		}
		b.WriteString("\n")
	}
	names := map[string]string{"doing": "Doing", "review": "Review", "todo": "To do", "backlog": "Backlog"}
	b.WriteString("## Open items by status\n\n")
	for _, st := range []string{"doing", "review", "todo", "backlog"} {
		if len(byStatus[st]) == 0 {
			continue
		}
		fmt.Fprintf(&b, "### %s\n\n", names[st])
		for _, d := range byStatus[st] {
			b.WriteString(line(d) + "\n")
			if strings.TrimSpace(d.Description) != "" {
				for _, l := range strings.Split(strings.TrimSpace(d.Description), "\n") {
					b.WriteString("  > " + l + "\n")
				}
			}
		}
		b.WriteString("\n")
	}
	if open == 0 {
		b.WriteString("_Nothing open._\n\n")
	}
	if len(inbox) > 0 {
		b.WriteString("## Inbox (not yet triaged)\n\n")
		for _, d := range inbox {
			b.WriteString(line(d) + "\n")
		}
		b.WriteString("\n")
	}
	c.Header("Content-Type", "text/markdown; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-PROJECT.md"`, p.Key))
	c.String(http.StatusOK, b.String())
}

// Register mounts the export routes.
func Register(scoped *gin.RouterGroup, s *Service) {
	scoped.GET("/projects/:p/export.csv", s.CSV)
	scoped.GET("/projects/:p/export.json", s.JSON)
	scoped.GET("/projects/:p/export.md", s.Markdown)
}
