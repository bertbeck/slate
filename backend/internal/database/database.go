// Package database opens Postgres and migrates the schema.
package database

import (
	"fmt"
	"log/slog"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"slate/internal/config"
	"slate/internal/features/auth"
	"slate/internal/features/imports"
	"slate/internal/features/items"
	"slate/internal/features/notifications"
	"slate/internal/features/projects"
	"slate/internal/features/sprints"
	"slate/internal/features/tokens"
	"slate/internal/features/users"
	"slate/internal/features/workspaces"
	"slate/internal/plugins"
)

// Connect opens the database with sensible pool settings.
func Connect(cfg *config.Config) (*gorm.DB, error) {
	level := logger.Warn
	if cfg.LogLevel <= slog.LevelDebug {
		level = logger.Info
	}
	var db *gorm.DB
	var err error
	for attempt := 1; attempt <= 5; attempt++ {
		db, err = gorm.Open(postgres.Open(cfg.DatabaseURL), &gorm.Config{
			Logger:                                   logger.Default.LogMode(level),
			DisableForeignKeyConstraintWhenMigrating: true,
			NowFunc:                                  func() time.Time { return time.Now().UTC() },
		})
		if err == nil {
			break
		}
		slog.Warn("database not ready", "attempt", attempt, "err", err)
		time.Sleep(time.Duration(attempt) * time.Second)
	}
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(20)
	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)
	return db, nil
}

// AutoMigrate creates and updates tables, then applies the SQL GORM cannot express.
func AutoMigrate(db *gorm.DB) error {
	if err := db.AutoMigrate(
		&users.User{}, &users.Identity{}, &auth.MagicLinkToken{},
		&workspaces.Workspace{}, &workspaces.Membership{}, &workspaces.Invitation{},
		&tokens.APIToken{},
		&projects.Project{}, &projects.ProjectMember{}, &projects.Label{},
		&items.Item{}, &items.ItemLabel{}, &items.Vote{}, &items.Watcher{}, &items.Comment{}, &items.Attachment{}, &items.Activity{},
		&sprints.Sprint{}, &sprints.Commitment{}, &notifications.Notification{}, &imports.Job{},
	); err != nil {
		return err
	}
	// Plugin storage and settings (plugin_kv, plugin_settings). Created even when
	// no plugin is enabled, so turning one on never needs a migration step.
	if err := db.AutoMigrate(plugins.Models()...); err != nil {
		return err
	}
	for _, stmt := range []string{
		// Full-text search over title, description and key (prefix matching via to_tsquery 'foo:*').
		`ALTER TABLE items ADD COLUMN IF NOT EXISTS search tsvector GENERATED ALWAYS AS (
			to_tsvector('simple', coalesce(title,'') || ' ' || coalesce(description,'') || ' ' || coalesce(key,''))) STORED`,
		`CREATE INDEX IF NOT EXISTS idx_items_search ON items USING GIN (search)`,
		// At most one active sprint per scope (project, or workspace-level).
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_sprints_one_active_project ON sprints (project_id) WHERE state = 'active' AND project_id IS NOT NULL`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_sprints_one_active_ws ON sprints (workspace_id) WHERE state = 'active' AND project_id IS NULL`,
	} {
		if err := db.Exec(stmt).Error; err != nil {
			return fmt.Errorf("post-migrate: %w", err)
		}
	}
	return nil
}
