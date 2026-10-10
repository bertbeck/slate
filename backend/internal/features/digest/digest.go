// Package digest builds and sends the once-a-day summary by email and Slack.
// The text is deterministic: counts and lists straight from the database.
package digest

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"slate/internal/common"
	"slate/internal/config"
	"slate/internal/features/workspaces"
	"slate/internal/mail"
)

// Service sends digests.
type Service struct {
	db     *gorm.DB
	mailer mail.Mailer
	cfg    *config.Config
	client *http.Client
}

// NewService builds the digest service.
func NewService(db *gorm.DB, m mail.Mailer, cfg *config.Config) *Service {
	return &Service{db: db, mailer: m, cfg: cfg, client: &http.Client{Timeout: 10 * time.Second}}
}

type line struct {
	Key, Title, Project string
	Due                 *time.Time
}

func (l line) String() string {
	s := fmt.Sprintf("  • %s %s", l.Key, l.Title)
	if l.Due != nil {
		s += " (due " + l.Due.Format("Jan 2") + ")"
	}
	return s
}

func (s *Service) lines(where string, args ...any) []line {
	var rows []struct {
		Key     string
		Title   string
		Project string
		Due     *time.Time `gorm:"column:due_date"`
	}
	q := `SELECT i.key, i.title, p.key AS project, i.due_date FROM items i JOIN projects p ON p.id = i.project_id
		WHERE i.triage = 'none' AND ` + where + ` ORDER BY i.priority, i.due_date NULLS LAST LIMIT 50`
	s.db.Raw(q, args...).Scan(&rows)
	out := make([]line, len(rows))
	for i, r := range rows {
		out[i] = line{r.Key, r.Title, r.Project, r.Due}
	}
	return out
}

func section(title string, ls []line, max int) string {
	if len(ls) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s (%d)\n", title, len(ls))
	for i, l := range ls {
		if i >= max {
			fmt.Fprintf(&b, "  …and %d more\n", len(ls)-max)
			break
		}
		b.WriteString(l.String() + "\n")
	}
	return b.String() + "\n"
}

// teamSummary is the workspace-wide part, also posted to Slack.
func (s *Service) teamSummary(w workspaces.Workspace, now time.Time) string {
	var done int64
	s.db.Table("items").Where("workspace_id = ? AND done_at > ?", w.ID, now.Add(-24*time.Hour)).Count(&done)
	today := now.Format("2006-01-02")
	overdue := s.lines("i.workspace_id = ? AND i.status <> 'done' AND i.due_date < ?", w.ID, today)
	blocked := s.lines("i.workspace_id = ? AND i.status <> 'done' AND i.blocked", w.ID)
	var sprints []struct {
		Name    string
		Project string
		End     time.Time `gorm:"column:end_date"`
		Done    int
		Total   int
	}
	s.db.Raw(`SELECT sp.name, p.key AS project, sp.end_date,
			COUNT(i.id) FILTER (WHERE i.status = 'done') AS done, COUNT(i.id) AS total
		FROM sprints sp JOIN projects p ON p.id = sp.project_id LEFT JOIN items i ON i.sprint_id = sp.id
		WHERE sp.workspace_id = ? AND sp.state = 'active' GROUP BY sp.id, p.key`, w.ID).Scan(&sprints)

	var b strings.Builder
	fmt.Fprintf(&b, "%s — %s\n\n", w.Name, now.Format("Mon Jan 2"))
	fmt.Fprintf(&b, "Finished in the last 24 hours: %d\n\n", done)
	for _, sp := range sprints {
		fmt.Fprintf(&b, "Sprint %s · %s: %d of %d items done, ends %s\n", sp.Project, sp.Name, sp.Done, sp.Total, sp.End.Format("Jan 2"))
	}
	if len(sprints) > 0 {
		b.WriteString("\n")
	}
	b.WriteString(section("Overdue", overdue, 8))
	b.WriteString(section("Blocked", blocked, 8))
	if len(overdue) == 0 && len(blocked) == 0 {
		b.WriteString("Nothing overdue or blocked.\n")
	}
	return strings.TrimSpace(b.String())
}

func (s *Service) personal(w workspaces.Workspace, userID uuid.UUID, now time.Time) string {
	today := now.Format("2006-01-02")
	soon := now.AddDate(0, 0, 3).Format("2006-01-02")
	mine := "i.workspace_id = ? AND i.assignee_id = ? AND i.status <> 'done' AND "
	overdue := s.lines(mine+"i.due_date < ?", w.ID, userID, today)
	dueSoon := s.lines(mine+"i.due_date BETWEEN ? AND ?", w.ID, userID, today, soon)
	blocked := s.lines(mine+"i.blocked", w.ID, userID)
	return section("Yours — overdue", overdue, 8) + section("Yours — due in the next 3 days", dueSoon, 8) + section("Yours — blocked", blocked, 8)
}

// Result reports what a send did.
type Result struct {
	Emails int  `json:"emails"`
	Slack  bool `json:"slack"`
}

// Send delivers the digest for one workspace right now.
func (s *Service) Send(w workspaces.Workspace) Result {
	loc, err := time.LoadLocation(w.Timezone)
	if err != nil {
		loc = time.UTC
	}
	now := time.Now().In(loc)
	team := s.teamSummary(w, now)
	res := Result{}

	var members []struct {
		ID    uuid.UUID
		Email string
		Name  string
	}
	s.db.Raw(`SELECT u.id, u.email, u.name FROM users u JOIN memberships m ON m.user_id = u.id
		WHERE m.workspace_id = ? AND m.role <> 'guest' AND u.digest_opt_in`, w.ID).Scan(&members)
	for _, m := range members {
		body := "Hi " + strings.Fields(m.Name + " there")[0] + ",\n\n" + s.personal(w, m.ID, now) + team + "\n\n" + s.cfg.AppBaseURL + "/#/w/" + w.Slug + "\n"
		if _, err := s.mailer.Send(mail.Message{To: m.Email, Subject: fmt.Sprintf("%s: daily digest", w.Name), Body: body}); err != nil {
			slog.Error("digest email failed", "to", m.Email, "err", err)
			continue
		}
		res.Emails++
	}
	if w.SlackWebhookURL != nil && *w.SlackWebhookURL != "" {
		payload := fmt.Sprintf(`{"text":%q}`, team)
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, *w.SlackWebhookURL, bytes.NewBufferString(payload))
		req.Header.Set("Content-Type", "application/json")
		if resp, err := s.client.Do(req); err != nil {
			slog.Error("digest slack failed", "err", err)
		} else {
			resp.Body.Close()
			res.Slack = resp.StatusCode < 300
		}
	}
	today := now.Format("2006-01-02")
	s.db.Model(&workspaces.Workspace{}).Where("id = ?", w.ID).Update("last_digest_date", today)
	return res
}

// Tick sends the digest to every workspace whose hour has come and that has not had one today.
func (s *Service) Tick() {
	var all []workspaces.Workspace
	s.db.Find(&all)
	for _, w := range all {
		loc, err := time.LoadLocation(w.Timezone)
		if err != nil {
			loc = time.UTC
		}
		now := time.Now().In(loc)
		today := now.Format("2006-01-02")
		if now.Hour() < w.DigestHour || (w.LastDigestDate != nil && *w.LastDigestDate == today) {
			continue
		}
		s.Send(w)
	}
}

// Run ticks once a minute until ctx is cancelled.
func (s *Service) Run(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.Tick()
		}
	}
}

// Register mounts POST /digest/send (admins) on the workspace-scoped group.
func Register(scoped *gin.RouterGroup, s *Service) {
	scoped.POST("/digest/send", func(c *gin.Context) {
		a, _ := common.ActorFrom(c)
		if !a.IsAdmin() {
			common.Fail(c, common.ErrForbidden("only admins can send the digest"))
			return
		}
		var w workspaces.Workspace
		if err := s.db.First(&w, "id = ?", a.WorkspaceID).Error; err != nil {
			common.Fail(c, common.ErrNotFound("workspace not found"))
			return
		}
		common.OK(c, s.Send(w))
	})
}
