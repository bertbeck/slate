package plugins

import (
	"time"

	"github.com/google/uuid"
)

// KV is one row of plugin key-value storage, namespaced by plugin and workspace.
type KV struct {
	PluginID    string    `gorm:"primaryKey;size:40"`
	WorkspaceID uuid.UUID `gorm:"primaryKey;type:uuid"`
	Key         string    `gorm:"primaryKey;size:200"`
	Value       []byte    `gorm:"type:bytea;not null"`
	UpdatedAt   time.Time
}

// TableName keeps the table name stable.
func (KV) TableName() string { return "plugin_kv" }

// SettingsRow holds one workspace admin's settings for one plugin (JSON object).
type SettingsRow struct {
	PluginID    string    `gorm:"primaryKey;size:40"`
	WorkspaceID uuid.UUID `gorm:"primaryKey;type:uuid"`
	Values      string    `gorm:"type:jsonb;not null;default:'{}'"`
	UpdatedAt   time.Time
}

// TableName keeps the table name stable.
func (SettingsRow) TableName() string { return "plugin_settings" }

// Models are the tables the plugin system adds; database.AutoMigrate creates them.
func Models() []any { return []any{&KV{}, &SettingsRow{}} }
