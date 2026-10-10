package projects

import (
	"errors"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"slate/internal/common"
)

var colorRe = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

var labelPalette = []string{"#64748B", "#EF4444", "#F59E0B", "#10B981", "#0EA5E9", "#6366F1", "#8B5CF6", "#EC4899"}

// Labels lists the workspace's labels.
func (s *Service) Labels(a *common.Actor) ([]Label, error) {
	var rows []Label
	if err := s.db.Where("workspace_id = ?", a.WorkspaceID).Order("name ASC").Find(&rows).Error; err != nil {
		return nil, common.ErrInternal("could not list labels")
	}
	return rows, nil
}

// CreateLabel adds a label (members and up).
func (s *Service) CreateLabel(a *common.Actor, name, color string) (*Label, error) {
	if !a.CanWrite() {
		return nil, common.ErrForbidden("guests cannot create labels")
	}
	return s.FindOrCreateLabel(s.db, a.WorkspaceID, name, color)
}

// FindOrCreateLabel returns the label with this name (case-insensitive), creating it if needed.
func (s *Service) FindOrCreateLabel(tx *gorm.DB, wsID uuid.UUID, name, color string) (*Label, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 60 {
		return nil, common.ErrBadRequest("label names are 1–60 characters")
	}
	var l Label
	err := tx.Where("workspace_id = ? AND lower(name) = ?", wsID, strings.ToLower(name)).First(&l).Error
	if err == nil {
		return &l, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, common.ErrInternal("could not look up label")
	}
	if color == "" {
		var n int64
		tx.Model(&Label{}).Where("workspace_id = ?", wsID).Count(&n)
		color = labelPalette[int(n)%len(labelPalette)]
	}
	if !colorRe.MatchString(color) {
		return nil, common.ErrBadRequest("color must look like #4F46E5")
	}
	l = Label{WorkspaceID: wsID, Name: name, Color: color}
	if err := tx.Create(&l).Error; err != nil {
		return nil, common.ErrInternal("could not create label")
	}
	return &l, nil
}

// UpdateLabel renames or recolors a label.
func (s *Service) UpdateLabel(a *common.Actor, id uuid.UUID, name, color *string) (*Label, error) {
	if !a.CanWrite() {
		return nil, common.ErrForbidden("guests cannot edit labels")
	}
	var l Label
	if err := s.db.First(&l, "id = ? AND workspace_id = ?", id, a.WorkspaceID).Error; err != nil {
		return nil, common.ErrNotFound("label not found")
	}
	if name != nil {
		n := strings.TrimSpace(*name)
		if n == "" || len(n) > 60 {
			return nil, common.ErrBadRequest("label names are 1–60 characters")
		}
		var dup int64
		s.db.Model(&Label{}).Where("workspace_id = ? AND lower(name) = ? AND id <> ?", a.WorkspaceID, strings.ToLower(n), id).Count(&dup)
		if dup > 0 {
			return nil, common.ErrConflict("a label called %q already exists", n)
		}
		l.Name = n
	}
	if color != nil {
		if !colorRe.MatchString(*color) {
			return nil, common.ErrBadRequest("color must look like #4F46E5")
		}
		l.Color = *color
	}
	if err := s.db.Save(&l).Error; err != nil {
		return nil, common.ErrInternal("could not save label")
	}
	return &l, nil
}

// DeleteLabel removes a label from the workspace and from every item (admins).
func (s *Service) DeleteLabel(a *common.Actor, id uuid.UUID) error {
	if !a.IsAdmin() {
		return common.ErrForbidden("only admins can delete labels")
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		var n int64
		tx.Model(&Label{}).Where("id = ? AND workspace_id = ?", id, a.WorkspaceID).Count(&n)
		if n == 0 {
			return common.ErrNotFound("label not found")
		}
		tx.Exec("DELETE FROM item_labels WHERE label_id = ?", id)
		return tx.Delete(&Label{}, "id = ?", id).Error
	})
}
