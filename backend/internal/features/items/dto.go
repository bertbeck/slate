package items

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"slate/internal/common"
	"slate/internal/features/projects"
	"slate/internal/features/users"
)

// Link is a URL attached to an item (affected page, reference, PR…).
type Link struct {
	URL   string `json:"url"`
	Label string `json:"label"`
}

// ItemDTO is the API shape of an item.
type ItemDTO struct {
	ID                uuid.UUID        `json:"id"`
	Key               string           `json:"key"`
	ProjectID         uuid.UUID        `json:"project_id"`
	ProjectKey        string           `json:"project_key"`
	Number            int              `json:"number"`
	Kind              string           `json:"kind"`
	Title             string           `json:"title"`
	Description       string           `json:"description"`
	Status            string           `json:"status"`
	Blocked           bool             `json:"blocked"`
	BlockedReason     string           `json:"blocked_reason"`
	NeedsVerification bool             `json:"needs_verification"`
	VerifiedBy        *users.Brief     `json:"verified_by"`
	VerifiedAt        *time.Time       `json:"verified_at"`
	Priority          string           `json:"priority"`
	Points            *int             `json:"points"`
	Severity          string           `json:"severity"`
	Assignee          *users.Brief     `json:"assignee"`
	Reporter          *users.Brief     `json:"reporter"`
	SprintID          *uuid.UUID       `json:"sprint_id"`
	SprintName        string           `json:"sprint_name"`
	ParentID          *uuid.UUID       `json:"parent_id"`
	ParentKey         string           `json:"parent_key"`
	Section           string           `json:"section"`
	Labels            []projects.Label `json:"labels"`
	DueDate           *string          `json:"due_date"`
	StartDate         *string          `json:"start_date"`
	Links             []Link           `json:"links"`
	Source            string           `json:"source"`
	JiraKey           string           `json:"jira_key"`
	Position          float64          `json:"position"`
	Votes             int              `json:"votes"`
	Triage            string           `json:"triage"`
	TriageReason      string           `json:"triage_reason"`
	ChildCount        int              `json:"child_count"`
	ChildDone         int              `json:"child_done"`
	Progress          *common.Progress `json:"progress"`
	DoneAt            *time.Time       `json:"done_at"`
	CreatedAt         time.Time        `json:"created_at"`
	UpdatedAt         time.Time        `json:"updated_at"`
	LastActivityAt    time.Time        `json:"last_activity_at"`
}

// CommentDTO is a comment with its author.
type CommentDTO struct {
	ID         uuid.UUID    `json:"id"`
	Author     *users.Brief `json:"author"`
	AuthorName string       `json:"author_name"`
	Body       string       `json:"body"`
	Source     string       `json:"source"`
	CreatedAt  time.Time    `json:"created_at"`
	EditedAt   *time.Time   `json:"edited_at"`
}

// AttachmentDTO carries a short-lived signed URL.
type AttachmentDTO struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
	Mime      string    `json:"mime"`
	URL       string    `json:"url"`
	CreatedAt time.Time `json:"created_at"`
}

// ActivityDTO is one audit row.
type ActivityDTO struct {
	ID        uuid.UUID `json:"id"`
	ItemKey   string    `json:"item_key"`
	Actor     string    `json:"actor"`
	Action    string    `json:"action"`
	Field     string    `json:"field"`
	Old       any       `json:"old"`
	New       any       `json:"new"`
	CreatedAt time.Time `json:"created_at"`
}

// DetailDTO is an item with everything around it.
type DetailDTO struct {
	ItemDTO
	Children     []ItemDTO       `json:"children"`
	Comments     []CommentDTO    `json:"comments"`
	Activity     []ActivityDTO   `json:"activity"`
	Attachments  []AttachmentDTO `json:"attachments"`
	HasVoted     bool            `json:"has_voted"`
	Watching     bool            `json:"watching"`
	WatcherCount int             `json:"watcher_count"`
}

func parseLinks(j common.JSON) []Link {
	out := []Link{}
	if len(j) == 0 || string(j) == "null" {
		return out
	}
	_ = json.Unmarshal(j, &out)
	if out == nil {
		out = []Link{}
	}
	return out
}

func toActivityDTO(a Activity) ActivityDTO {
	var o, n any
	if len(a.Old) > 0 {
		_ = json.Unmarshal(a.Old, &o)
	}
	if len(a.New) > 0 {
		_ = json.Unmarshal(a.New, &n)
	}
	return ActivityDTO{ID: a.ID, ItemKey: a.ItemKey, Actor: a.ActorLabel, Action: a.Action, Field: a.Field, Old: o, New: n, CreatedAt: a.CreatedAt}
}
