// Package imports reads Jira CSV exports into a Slate project.
package imports

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"slate/internal/common"
)

// Job records one import (dry-run or real).
type Job struct {
	ID          uuid.UUID   `gorm:"type:uuid;primaryKey" json:"id"`
	WorkspaceID uuid.UUID   `gorm:"type:uuid;not null;index" json:"workspace_id"`
	ProjectID   uuid.UUID   `gorm:"type:uuid;not null;index" json:"project_id"`
	UserID      uuid.UUID   `gorm:"type:uuid;not null" json:"user_id"`
	Source      string      `gorm:"size:12;not null" json:"source"`
	FileName    string      `gorm:"size:255" json:"file_name"`
	Mapping     common.JSON `gorm:"type:jsonb" json:"mapping"`
	DryRun      bool        `json:"dry_run"`
	Counts      common.JSON `gorm:"type:jsonb" json:"counts"`
	Errors      common.JSON `gorm:"type:jsonb" json:"errors"`
	CreatedAt   time.Time   `json:"created_at"`
}

func (Job) TableName() string { return "import_jobs" }

func (j *Job) BeforeCreate(*gorm.DB) error {
	if j.ID == uuid.Nil {
		j.ID = uuid.New()
	}
	return nil
}
