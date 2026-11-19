// Package sprints runs time-boxed iterations of any length: plan, start,
// burn down, close with carry-over, and learn velocity.
package sprints

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"slate/internal/common"
	"slate/internal/features/items"
)

// Sprint states.
const (
	StatePlanned = "planned"
	StateActive  = "active"
	StateClosed  = "closed"
)

// Sprint is a date range with a goal. ProjectID nil means workspace-level.
type Sprint struct {
	ID              uuid.UUID   `gorm:"type:uuid;primaryKey"`
	WorkspaceID     uuid.UUID   `gorm:"type:uuid;not null;index"`
	ProjectID       *uuid.UUID  `gorm:"type:uuid;index"`
	Number          int         `gorm:"not null"`
	Name            string      `gorm:"size:120;not null"`
	Goal            string      `gorm:"size:500"`
	StartDate       time.Time   `gorm:"type:date;not null"`
	EndDate         time.Time   `gorm:"type:date;not null"`
	State           string      `gorm:"size:10;not null;default:'planned';index"`
	PlannedPoints   int         `gorm:"not null;default:0"`
	CompletedPoints int         `gorm:"not null;default:0"`
	PlannedCount    int         `gorm:"not null;default:0"`
	CompletedCount  int         `gorm:"not null;default:0"`
	Burndown        common.JSON `gorm:"type:jsonb"`
	StartedAt       *time.Time
	ClosedAt        *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

func (Sprint) TableName() string { return "sprints" }

func (s *Sprint) BeforeCreate(*gorm.DB) error {
	if s.ID == uuid.Nil {
		s.ID = uuid.New()
	}
	return nil
}

// Days is the sprint length in days (inclusive).
func (s *Sprint) Days() int { return int(s.EndDate.Sub(s.StartDate).Hours()/24) + 1 }

// Commitment is what one person was assigned when a sprint started. It is a
// snapshot: reassigning an item later does not change it (SPEC §3.6).
type Commitment struct {
	SprintID  uuid.UUID `gorm:"type:uuid;primaryKey"`
	UserID    uuid.UUID `gorm:"type:uuid;primaryKey;index"`
	Points    int       `gorm:"not null;default:0"`
	ItemCount int       `gorm:"not null;default:0"`
	CreatedAt time.Time
}

func (Commitment) TableName() string { return "sprint_commitments" }

// Totals summarises the work currently in a sprint.
type Totals struct {
	Items      int `json:"items"`
	DoneItems  int `json:"done_items"`
	Points     int `json:"points"`
	DonePoints int `json:"done_points"`
}

// BurnPoint is one point of a burndown chart. Remaining is null for days that have not happened yet.
type BurnPoint struct {
	Day       int      `json:"day"`
	Date      string   `json:"date"`
	Remaining *float64 `json:"remaining"`
	Ideal     float64  `json:"ideal"`
}

// DTO is the API shape of a sprint.
type DTO struct {
	ID              uuid.UUID       `json:"id"`
	Scope           string          `json:"scope"` // project | workspace
	ProjectID       *uuid.UUID      `json:"project_id"`
	ProjectKey      string          `json:"project_key"`
	Number          int             `json:"number"`
	Name            string          `json:"name"`
	Goal            string          `json:"goal"`
	StartDate       string          `json:"start_date"`
	EndDate         string          `json:"end_date"`
	State           string          `json:"state"`
	Days            int             `json:"days"`
	DaysLeft        int             `json:"days_left"`
	Totals          Totals          `json:"totals"`
	Progress        common.Progress `json:"progress"`
	Health          string          `json:"health"`
	PlannedPoints   int             `json:"planned_points"`
	CompletedPoints int             `json:"completed_points"`
	PlannedCount    int             `json:"planned_count"`
	CompletedCount  int             `json:"completed_count"`
	AvgVelocity     float64         `json:"avg_velocity"`
	Burndown        []BurnPoint     `json:"burndown,omitempty"`
	Items           []items.ItemDTO `json:"items,omitempty"`
	StartedAt       *time.Time      `json:"started_at"`
	ClosedAt        *time.Time      `json:"closed_at"`
}
