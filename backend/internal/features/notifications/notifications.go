// Package notifications is the in-app bell: assigned, mentioned, commented,
// watched-status-change, verification requested, invitation accepted.
package notifications

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"slate/internal/common"
)

// Kinds.
const (
	KindAssigned     = "assigned"
	KindMention      = "mention"
	KindComment      = "comment"
	KindStatus       = "status"
	KindVerify       = "verify"
	KindInviteAccept = "invitation_accepted"
)

// Notification is one bell entry.
type Notification struct {
	ID          uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	UserID      uuid.UUID  `gorm:"type:uuid;not null;index:idx_notif_user,priority:1" json:"-"`
	WorkspaceID uuid.UUID  `gorm:"type:uuid;not null" json:"workspace_id"`
	Kind        string     `gorm:"size:32;not null" json:"kind"`
	ItemID      *uuid.UUID `gorm:"type:uuid" json:"item_id"`
	ItemKey     string     `gorm:"size:32" json:"item_key"`
	Title       string     `gorm:"size:300" json:"title"`
	Body        string     `gorm:"size:500" json:"body"`
	ActorID     *uuid.UUID `gorm:"type:uuid" json:"actor_id"`
	ActorName   string     `gorm:"size:120" json:"actor_name"`
	ReadAt      *time.Time `json:"read_at"`
	CreatedAt   time.Time  `gorm:"index:idx_notif_user,priority:2" json:"created_at"`
}

func (Notification) TableName() string { return "notifications" }

func (n *Notification) BeforeCreate(*gorm.DB) error {
	if n.ID == uuid.Nil {
		n.ID = uuid.New()
	}
	return nil
}

// Service writes and reads notifications.
type Service struct{ db *gorm.DB }

// NewService builds the service.
func NewService(db *gorm.DB) *Service { return &Service{db: db} }

// Notify records a notification; the actor never notifies themselves.
func (s *Service) Notify(tx *gorm.DB, n Notification) {
	if n.ActorID != nil && *n.ActorID == n.UserID {
		return
	}
	if tx == nil {
		tx = s.db
	}
	_ = tx.Create(&n).Error
}

// List returns the user's newest notifications.
func (s *Service) List(userID uuid.UUID, unreadOnly bool, limit int) ([]Notification, int64, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	q := s.db.Model(&Notification{}).Where("user_id = ?", userID)
	if unreadOnly {
		q = q.Where("read_at IS NULL")
	}
	var rows []Notification
	if err := q.Order("created_at DESC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, 0, common.ErrInternal("could not load notifications")
	}
	var unread int64
	s.db.Model(&Notification{}).Where("user_id = ? AND read_at IS NULL", userID).Count(&unread)
	return rows, unread, nil
}

// MarkRead marks the given ids (or everything) as read.
func (s *Service) MarkRead(userID uuid.UUID, ids []uuid.UUID, all bool) error {
	q := s.db.Model(&Notification{}).Where("user_id = ? AND read_at IS NULL", userID)
	if !all {
		if len(ids) == 0 {
			return nil
		}
		q = q.Where("id IN ?", ids)
	}
	if err := q.Update("read_at", time.Now()).Error; err != nil {
		return common.ErrInternal("could not mark notifications read")
	}
	return nil
}

// UnreadMentions counts unread mention notifications for the user in a workspace.
func (s *Service) UnreadMentions(userID, wsID uuid.UUID) int64 {
	var n int64
	s.db.Model(&Notification{}).
		Where("user_id = ? AND workspace_id = ? AND kind = ? AND read_at IS NULL", userID, wsID, KindMention).
		Count(&n)
	return n
}

// EraseUser removes the user's notifications and detaches them as an actor.
func (s *Service) EraseUser(tx *gorm.DB, id uuid.UUID) error {
	if err := tx.Where("user_id = ?", id).Delete(&Notification{}).Error; err != nil {
		return common.ErrInternal("could not erase notifications")
	}
	return tx.Model(&Notification{}).Where("actor_id = ?", id).Update("actor_id", nil).Error
}

// Register mounts /me/notifications.
func Register(me *gin.RouterGroup, svc *Service) {
	me.GET("/notifications", func(c *gin.Context) {
		rows, unread, err := svc.List(common.UserIDFrom(c), c.Query("unread") == "true", common.QueryInt(c, "limit", 50))
		if err != nil {
			common.Fail(c, err)
			return
		}
		c.JSON(200, gin.H{"data": rows, "unread": unread})
	})
	me.POST("/notifications/read", func(c *gin.Context) {
		var req struct {
			IDs []uuid.UUID `json:"ids"`
			All bool        `json:"all"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			common.Fail(c, common.ErrBadRequest("send {ids:[...]} or {all:true}"))
			return
		}
		if err := svc.MarkRead(common.UserIDFrom(c), req.IDs, req.All); err != nil {
			common.Fail(c, err)
			return
		}
		common.NoContent(c)
	})
}
