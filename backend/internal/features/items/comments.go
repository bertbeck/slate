package items

import (
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"slate/internal/common"
	"slate/internal/features/notifications"
	"slate/internal/features/projects"
	"slate/internal/features/users"
)

var mentionRe = regexp.MustCompile(`(?:^|[\s(])@([A-Za-z0-9][A-Za-z0-9._\-]*[A-Za-z0-9]|[A-Za-z0-9])`)

// Mentions resolves @names in text to workspace members (deduplicated).
func (s *Service) Mentions(wsID uuid.UUID, body string) []uuid.UUID {
	dir, err := s.ws.Directory(wsID)
	if err != nil {
		return nil
	}
	seen := map[uuid.UUID]bool{}
	var out []uuid.UUID
	for _, m := range mentionRe.FindAllStringSubmatch(body, -1) {
		if mem := matchMember(dir, m[1]); mem != nil && !seen[mem.UserID] && mem.Role != common.RoleGuest {
			seen[mem.UserID] = true
			out = append(out, mem.UserID)
		}
	}
	return out
}

func (s *Service) comments(itemID uuid.UUID) ([]CommentDTO, error) {
	var rows []Comment
	if err := s.db.Where("item_id = ?", itemID).Order("created_at ASC").Find(&rows).Error; err != nil {
		return nil, common.ErrInternal("could not load comments")
	}
	ids := []uuid.UUID{}
	for _, r := range rows {
		if r.AuthorID != nil {
			ids = append(ids, *r.AuthorID)
		}
	}
	people, err := s.users.ByIDs(ids)
	if err != nil {
		return nil, err
	}
	out := make([]CommentDTO, len(rows))
	for i, r := range rows {
		d := CommentDTO{ID: r.ID, AuthorName: r.AuthorName, Body: r.Body, Source: r.Source, CreatedAt: r.CreatedAt, EditedAt: r.EditedAt}
		if r.AuthorID != nil {
			d.Author = users.ToBrief(people[*r.AuthorID])
			if d.Author != nil {
				d.AuthorName = d.Author.Name
			}
		}
		out[i] = d
	}
	return out, nil
}

// Comments lists an item's comments.
func (s *Service) Comments(a *common.Actor, key string) ([]CommentDTO, error) {
	it, _, err := s.ByKey(a, key, projects.PermRead)
	if err != nil {
		return nil, err
	}
	return s.comments(it.ID)
}

// AddComment posts a comment, notifies mentioned people and watchers.
func (s *Service) AddComment(a *common.Actor, key, body string) (*CommentDTO, error) {
	it, _, err := s.ByKey(a, key, projects.PermComment)
	if err != nil {
		return nil, err
	}
	body = strings.TrimSpace(body)
	if body == "" || len(body) > 20000 {
		return nil, common.ErrBadRequest("a comment is 1–20,000 characters")
	}
	c := &Comment{ItemID: it.ID, AuthorID: &a.UserID, AuthorName: a.Name, Body: body, Source: "web"}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(c).Error; err != nil {
			return common.ErrInternal("could not post comment")
		}
		s.record(tx, a, it, "commented", "", nil, truncate(body, 140))
		tx.Clauses(onConflictNothing).Create(&Watcher{ItemID: it.ID, UserID: a.UserID})
		mentioned := s.Mentions(it.WorkspaceID, body)
		notified := map[uuid.UUID]bool{a.UserID: true}
		for _, m := range mentioned {
			notified[m] = true
			s.notif.Notify(tx, notifications.Notification{
				UserID: m, WorkspaceID: it.WorkspaceID, Kind: notifications.KindMention,
				ItemID: &it.ID, ItemKey: it.Key, Title: it.Title, Body: truncate(body, 200),
				ActorID: &a.UserID, ActorName: a.Name,
			})
			tx.Clauses(onConflictNothing).Create(&Watcher{ItemID: it.ID, UserID: m})
		}
		var watchers []uuid.UUID
		tx.Model(&Watcher{}).Where("item_id = ?", it.ID).Pluck("user_id", &watchers)
		for _, w := range watchers {
			if notified[w] {
				continue
			}
			s.notif.Notify(tx, notifications.Notification{
				UserID: w, WorkspaceID: it.WorkspaceID, Kind: notifications.KindComment,
				ItemID: &it.ID, ItemKey: it.Key, Title: it.Title, Body: truncate(body, 200),
				ActorID: &a.UserID, ActorName: a.Name,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.emitComment(a, it, c)
	out := CommentDTO{ID: c.ID, AuthorName: a.Name, Body: c.Body, Source: c.Source, CreatedAt: c.CreatedAt,
		Author: &users.Brief{ID: a.UserID, Name: a.Name, Email: a.Email}}
	return &out, nil
}

// EditComment changes a comment (author only).
func (s *Service) EditComment(a *common.Actor, key string, id uuid.UUID, body string) (*CommentDTO, error) {
	it, _, err := s.ByKey(a, key, projects.PermComment)
	if err != nil {
		return nil, err
	}
	var c Comment
	if err := s.db.First(&c, "id = ? AND item_id = ?", id, it.ID).Error; err != nil {
		return nil, common.ErrNotFound("comment not found")
	}
	if c.AuthorID == nil || *c.AuthorID != a.UserID {
		return nil, common.ErrForbidden("you can only edit your own comments")
	}
	body = strings.TrimSpace(body)
	if body == "" || len(body) > 20000 {
		return nil, common.ErrBadRequest("a comment is 1–20,000 characters")
	}
	now := time.Now()
	c.Body, c.EditedAt = body, &now
	if err := s.db.Save(&c).Error; err != nil {
		return nil, common.ErrInternal("could not save comment")
	}
	return &CommentDTO{ID: c.ID, AuthorName: a.Name, Body: c.Body, Source: c.Source, CreatedAt: c.CreatedAt, EditedAt: c.EditedAt,
		Author: &users.Brief{ID: a.UserID, Name: a.Name, Email: a.Email}}, nil
}

// DeleteComment removes a comment (author or admin).
func (s *Service) DeleteComment(a *common.Actor, key string, id uuid.UUID) error {
	it, _, err := s.ByKey(a, key, projects.PermComment)
	if err != nil {
		return err
	}
	var c Comment
	if err := s.db.First(&c, "id = ? AND item_id = ?", id, it.ID).Error; err != nil {
		return common.ErrNotFound("comment not found")
	}
	if (c.AuthorID == nil || *c.AuthorID != a.UserID) && !a.IsAdmin() {
		return common.ErrForbidden("you can only delete your own comments")
	}
	return s.db.Delete(&c).Error
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
