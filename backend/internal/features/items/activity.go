package items

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"slate/internal/common"
)

// change is one field difference recorded in the activity log.
type change struct {
	Field string
	Old   any
	New   any
}

// record writes one activity row and bumps the item's last_activity_at.
func (s *Service) record(tx *gorm.DB, a *common.Actor, it *Item, action, field string, oldV, newV any) {
	row := Activity{
		WorkspaceID: it.WorkspaceID, ProjectID: it.ProjectID, ItemID: &it.ID, ItemKey: it.Key,
		ActorID: &a.UserID, ActorLabel: a.Label(), Action: action, Field: field,
		Old: common.ToJSON(oldV), New: common.ToJSON(newV), CreatedAt: time.Now(),
	}
	_ = tx.Create(&row).Error
	_ = tx.Model(&Item{}).Where("id = ?", it.ID).UpdateColumn("last_activity_at", row.CreatedAt).Error
}

// ProjectActivity lists recent activity for a project.
func (s *Service) ProjectActivity(a *common.Actor, ref string, p common.Pagination) ([]ActivityDTO, common.Page, error) {
	proj, err := s.projects.Authorize(a, ref, 0)
	if err != nil {
		return nil, common.Page{}, err
	}
	return s.activityPage(s.db.Where("project_id = ?", proj.ID), p)
}

func (s *Service) activityPage(q *gorm.DB, p common.Pagination) ([]ActivityDTO, common.Page, error) {
	var total int64
	q.Model(&Activity{}).Count(&total)
	var rows []Activity
	if err := q.Order("created_at DESC").Offset(p.Offset()).Limit(p.Limit()).Find(&rows).Error; err != nil {
		return nil, common.Page{}, common.ErrInternal("could not load activity")
	}
	out := make([]ActivityDTO, len(rows))
	for i, r := range rows {
		out[i] = toActivityDTO(r)
	}
	return out, p.Build(total), nil
}

// RecentActivity returns the latest n rows for a project id (dashboards).
func (s *Service) RecentActivity(projectID uuid.UUID, n int) []ActivityDTO {
	var rows []Activity
	s.db.Where("project_id = ?", projectID).Order("created_at DESC").Limit(n).Find(&rows)
	out := make([]ActivityDTO, len(rows))
	for i, r := range rows {
		out[i] = toActivityDTO(r)
	}
	return out
}
