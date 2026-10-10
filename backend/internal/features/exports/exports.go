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
	out := make([]map[string]any, 0, len(dtos))
	for _, d := range dtos {
		cs := []map[string]any{}
		for _, x := range cm[d.ID] {
			cs = append(cs, map[string]any{"author": x.AuthorName, "body": x.Body, "created_at": x.CreatedAt})
		}
		out = append(out, map[string]any{"item": d, "comments": cs})
	}
	var sp []map[string]any
	s.db.Table("sprints").Where("project_id = ?", p.ID).Order("number").Find(&sp)
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-export.json"`, p.Key))
	c.JSON(http.StatusOK, gin.H{"exported_at": time.Now().UTC(), "project": gin.H{"key": p.Key, "name": p.Name}, "sprints": sp, "items": out})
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
	var goals []items.ItemDTO
	for _, d := range dtos {
		if d.Kind == items.KindGoal {
			goals = append(goals, d)
		}
	}
	if len(goals) > 0 {
		b.WriteString("## Goals\n\n")
		for _, g := range goals {
			pr := ""
			if g.Progress != nil {
				pr = fmt.Sprintf(" — %d of %d %s done", g.Progress.Done, g.Progress.Total, g.Progress.Basis)
			}
			fmt.Fprintf(&b, "- **%s** %s%s\n", g.Key, g.Title, pr)
		}
		b.WriteString("\n")
	}
	groups := map[string][]items.ItemDTO{}
	order := []string{}
	for _, d := range dtos {
		if d.Kind == items.KindGoal {
			continue
		}
		g := d.SprintName
		if g == "" {
			g = "Backlog"
		}
		if d.Triage != "none" {
			g = "Inbox"
		}
		if _, ok := groups[g]; !ok {
			order = append(order, g)
		}
		groups[g] = append(groups[g], d)
	}
	for _, g := range order {
		fmt.Fprintf(&b, "## %s\n\n", g)
		for _, d := range groups[g] {
			b.WriteString(line(d) + "\n")
			if strings.TrimSpace(d.Description) != "" {
				for _, l := range strings.Split(strings.TrimSpace(d.Description), "\n") {
					b.WriteString("  > " + l + "\n")
				}
			}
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
