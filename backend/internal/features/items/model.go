// Package items is the heart of Slate: one table for tasks, bugs, features,
// goals, suggestions, issues and deficiencies, plus comments, attachments,
// votes, watchers and the activity log.
package items

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"slate/internal/common"
)

// Kinds.
const (
	KindTask       = "task"
	KindBug        = "bug"
	KindFeature    = "feature"
	KindGoal       = "goal"
	KindSuggestion = "suggestion"
	KindIssue      = "issue"
	KindDeficiency = "deficiency"
)

// Kinds lists every valid kind.
var Kinds = []string{KindTask, KindBug, KindFeature, KindGoal, KindSuggestion, KindIssue, KindDeficiency}

// Statuses.
const (
	StatusBacklog = "backlog"
	StatusTodo    = "todo"
	StatusDoing   = "doing"
	StatusReview  = "review"
	StatusDone    = "done"
)

// Statuses lists every valid status, in board order.
var Statuses = []string{StatusBacklog, StatusTodo, StatusDoing, StatusReview, StatusDone}

// Priorities, most urgent first.
var Priorities = []string{"urgent", "high", "medium", "low"}

// Severities, most severe first.
var Severities = []string{"s1", "s2", "s3", "s4"}

// Triage states.
const (
	TriageNone     = "none"
	TriageInbox    = "inbox"
	TriageLater    = "later"
	TriageDeclined = "declined"
)

// Sources.
const (
	SourceApp   = "app"
	SourceForm  = "form"
	SourceJira  = "jira"
	SourceAPI   = "api"
	SourceQuick = "quick"
)

func inList(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// Item is a unit of work, an idea, a problem, or an outcome.
type Item struct {
	ID                uuid.UUID  `gorm:"type:uuid;primaryKey"`
	WorkspaceID       uuid.UUID  `gorm:"type:uuid;not null;uniqueIndex:idx_item_ws_key,priority:1"`
	ProjectID         uuid.UUID  `gorm:"type:uuid;not null;index:idx_item_proj_status,priority:1"`
	Number            int        `gorm:"not null"`
	Key               string     `gorm:"size:20;not null;uniqueIndex:idx_item_ws_key,priority:2"`
	Kind              string     `gorm:"size:12;not null;default:'task'"`
	Title             string     `gorm:"size:300;not null"`
	Description       string     `gorm:"type:text"`
	Status            string     `gorm:"size:10;not null;default:'backlog';index:idx_item_proj_status,priority:2"`
	Blocked           bool       `gorm:"not null;default:false"`
	BlockedReason     string     `gorm:"size:300"`
	NeedsVerification bool       `gorm:"not null;default:false"`
	VerifiedBy        *uuid.UUID `gorm:"type:uuid"`
	VerifiedAt        *time.Time
	Priority          string `gorm:"size:8;not null;default:'medium'"`
	Points            *int
	Severity          string      `gorm:"size:2"`
	AssigneeID        *uuid.UUID  `gorm:"type:uuid;index"`
	ReporterID        *uuid.UUID  `gorm:"type:uuid"`
	SprintID          *uuid.UUID  `gorm:"type:uuid;index"`
	ParentID          *uuid.UUID  `gorm:"type:uuid;index"`
	Section           string      `gorm:"size:60"`
	DueDate           *time.Time  `gorm:"type:date"`
	StartDate         *time.Time  `gorm:"type:date"`
	Links             common.JSON `gorm:"type:jsonb"`
	Source            string      `gorm:"size:8;not null;default:'app'"`
	JiraKey           string      `gorm:"size:40;index"`
	Position          float64     `gorm:"not null;default:0"`
	VoteCount         int         `gorm:"not null;default:0"`
	Triage            string      `gorm:"size:10;not null;default:'none';index"`
	TriageReason      string      `gorm:"size:500"`
	DoneAt            *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
	LastActivityAt    time.Time `gorm:"index"`
}

func (Item) TableName() string { return "items" }

func (i *Item) BeforeCreate(*gorm.DB) error {
	if i.ID == uuid.Nil {
		i.ID = uuid.New()
	}
	if i.LastActivityAt.IsZero() {
		i.LastActivityAt = time.Now()
	}
	return nil
}

// ItemLabel attaches a label to an item.
type ItemLabel struct {
	ItemID  uuid.UUID `gorm:"type:uuid;primaryKey"`
	LabelID uuid.UUID `gorm:"type:uuid;primaryKey;index"`
}

func (ItemLabel) TableName() string { return "item_labels" }

// Vote is one person's +1.
type Vote struct {
	ItemID    uuid.UUID `gorm:"type:uuid;primaryKey"`
	UserID    uuid.UUID `gorm:"type:uuid;primaryKey"`
	CreatedAt time.Time
}

func (Vote) TableName() string { return "votes" }

// Watcher gets notified about changes.
type Watcher struct {
	ItemID uuid.UUID `gorm:"type:uuid;primaryKey"`
	UserID uuid.UUID `gorm:"type:uuid;primaryKey;index"`
}

func (Watcher) TableName() string { return "watchers" }

// Comment is a markdown note on an item.
type Comment struct {
	ID       uuid.UUID  `gorm:"type:uuid;primaryKey"`
	ItemID   uuid.UUID  `gorm:"type:uuid;not null;index"`
	AuthorID *uuid.UUID `gorm:"type:uuid"`
	// AuthorName preserves a name when no user matches (Jira import) or after deletion.
	AuthorName string `gorm:"size:120"`
	Body       string `gorm:"type:text;not null"`
	// Source says where the comment came from: web, slack, agent or import.
	Source string `gorm:"size:12;not null;default:'web'"`
	// SourceRef is the external id (for example a Slack message timestamp), used to avoid duplicates.
	SourceRef *string `gorm:"size:200;index"`
	CreatedAt time.Time
	EditedAt  *time.Time
}

func (Comment) TableName() string { return "comments" }

func (c *Comment) BeforeCreate(*gorm.DB) error {
	if c.ID == uuid.Nil {
		c.ID = uuid.New()
	}
	return nil
}

// Attachment is an uploaded file.
type Attachment struct {
	ID         uuid.UUID  `gorm:"type:uuid;primaryKey"`
	ItemID     uuid.UUID  `gorm:"type:uuid;not null;index"`
	UploaderID *uuid.UUID `gorm:"type:uuid"`
	Name       string     `gorm:"size:255;not null"`
	Size       int64
	Mime       string `gorm:"size:100"`
	Path       string `gorm:"size:500;not null"`
	CreatedAt  time.Time
}

func (Attachment) TableName() string { return "attachments" }

func (a *Attachment) BeforeCreate(*gorm.DB) error {
	if a.ID == uuid.Nil {
		a.ID = uuid.New()
	}
	return nil
}

// Activity is the audit trail: every change, who made it, when.
type Activity struct {
	ID          uuid.UUID   `gorm:"type:uuid;primaryKey"`
	WorkspaceID uuid.UUID   `gorm:"type:uuid;not null;index:idx_act_ws,priority:1"`
	ProjectID   uuid.UUID   `gorm:"type:uuid;not null;index:idx_act_proj,priority:1"`
	ItemID      *uuid.UUID  `gorm:"type:uuid;index:idx_act_item,priority:1"`
	ItemKey     string      `gorm:"size:20"`
	ActorID     *uuid.UUID  `gorm:"type:uuid"`
	ActorLabel  string      `gorm:"size:200"`
	Action      string      `gorm:"size:20;not null"`
	Field       string      `gorm:"size:30"`
	Old         common.JSON `gorm:"type:jsonb"`
	New         common.JSON `gorm:"type:jsonb"`
	CreatedAt   time.Time   `gorm:"index:idx_act_ws,priority:2;index:idx_act_proj,priority:2;index:idx_act_item,priority:2"`
}

func (Activity) TableName() string { return "activity" }

func (a *Activity) BeforeCreate(*gorm.DB) error {
	if a.ID == uuid.Nil {
		a.ID = uuid.New()
	}
	return nil
}
