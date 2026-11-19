// Package projects owns projects, who can see them, their settings, the public
// intake switch, and workspace labels.
package projects

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"slate/internal/common"
	"slate/internal/features/users"
)

// Project statuses.
const (
	StatusActive   = "active"
	StatusPaused   = "paused"
	StatusDone     = "done"
	StatusArchived = "archived"
)

// Point scales.
const (
	ScaleFibonacci = "fibonacci"
	ScaleLinear    = "linear"
	ScaleHours     = "hours" // points are budgeted hours; tickets are sized 4 or 8 (SPEC §10.2)
	ScaleNone      = "none"
)

// Project groups items.
type Project struct {
	ID                   uuid.UUID         `gorm:"type:uuid;primaryKey"`
	WorkspaceID          uuid.UUID         `gorm:"type:uuid;not null;uniqueIndex:idx_proj_ws_key,priority:1"`
	Key                  string            `gorm:"size:8;not null;uniqueIndex:idx_proj_ws_key,priority:2"`
	Name                 string            `gorm:"size:120;not null"`
	Description          string            `gorm:"type:text"`
	WeeklyGoal           string            `gorm:"size:300;not null;default:''"`
	WeeklyGoalWeek       *time.Time        `gorm:"type:date"`
	RepoURL              string            `gorm:"size:300;not null;default:''"`
	ReadmeURL            string            `gorm:"size:300;not null;default:''"`
	Color                string            `gorm:"size:9;not null;default:'#4F46E5'"`
	Status               string            `gorm:"size:12;not null;default:'active'"`
	LeadID               *uuid.UUID        `gorm:"type:uuid"`
	Sections             common.StringList `gorm:"type:jsonb"`
	PointsScale          string            `gorm:"size:12;not null;default:'fibonacci'"`
	DefaultSprintDays    int               `gorm:"not null;default:14"`
	VerificationRequired bool              `gorm:"not null;default:false"`
	Private              bool              `gorm:"not null;default:false"`
	IntakeEnabled        bool              `gorm:"not null;default:false"`
	IntakeToken          *string           `gorm:"size:64;uniqueIndex"`
	NextItemNumber       int               `gorm:"not null;default:1"`
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

func (Project) TableName() string { return "projects" }

func (p *Project) BeforeCreate(*gorm.DB) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	return nil
}

// ProjectMember is an explicit membership (private projects and guests).
type ProjectMember struct {
	ProjectID uuid.UUID `gorm:"type:uuid;primaryKey"`
	UserID    uuid.UUID `gorm:"type:uuid;primaryKey;index"`
	// RoleInProject is free text ("student", "contractor") used by check-ins (SPEC §10).
	RoleInProject string `gorm:"size:40;not null;default:''"`
	// AcknowledgedAt is set when the member accepts the project's tracking notice (SPEC §10.9).
	AcknowledgedAt *time.Time
	CreatedAt      time.Time
}

func (ProjectMember) TableName() string { return "project_members" }

// Label is a workspace-scoped, colored tag.
type Label struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	WorkspaceID uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:idx_label_ws_name,priority:1" json:"-"`
	Name        string    `gorm:"size:60;not null;uniqueIndex:idx_label_ws_name,priority:2" json:"name"`
	Color       string    `gorm:"size:9;not null;default:'#64748B'" json:"color"`
	CreatedAt   time.Time `json:"-"`
}

func (Label) TableName() string { return "labels" }

func (l *Label) BeforeCreate(*gorm.DB) error {
	if l.ID == uuid.Nil {
		l.ID = uuid.New()
	}
	return nil
}

// Settings is the nested settings object in the API.
type Settings struct {
	PointsScale          string `json:"points_scale"`
	DefaultSprintDays    int    `json:"default_sprint_days"`
	VerificationRequired bool   `json:"verification_required"`
}

// Counts summarises a project's work (goals and untriaged inbox items excluded).
type Counts struct {
	Open       int `json:"open"`
	Done       int `json:"done"`
	OpenPoints int `json:"open_points"`
	DonePoints int `json:"done_points"`
	Inbox      int `json:"inbox"`
	Blocked    int `json:"blocked"`
}

// Intake is the public-form switch.
type Intake struct {
	Enabled bool    `json:"enabled"`
	Token   *string `json:"token,omitempty"`
	Path    string  `json:"path,omitempty"`
}

// DTO is the API shape of a project.
type DTO struct {
	ID             uuid.UUID       `json:"id"`
	Key            string          `json:"key"`
	Name           string          `json:"name"`
	Description    string          `json:"description"`
	WeeklyGoal     string          `json:"weekly_goal"`
	WeeklyGoalWeek *string         `json:"weekly_goal_week"`
	RepoURL        string          `json:"repo_url"`
	ReadmeURL      string          `json:"readme_url"`
	ReadmeLink     string          `json:"readme_link"`
	Color          string          `json:"color"`
	Status         string          `json:"status"`
	Private        bool            `json:"private"`
	Lead           *users.Brief    `json:"lead"`
	Sections       []string        `json:"sections"`
	Settings       Settings        `json:"settings"`
	Intake         Intake          `json:"intake"`
	Counts         Counts          `json:"counts"`
	Progress       common.Progress `json:"progress"`
	CreatedAt      time.Time       `json:"created_at"`
}
