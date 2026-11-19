package items

import (
	"strings"
	"time"

	"gorm.io/gorm"

	"slate/internal/common"
	"slate/internal/features/notifications"
	"slate/internal/features/projects"
)

func (s *Service) recount(tx *gorm.DB, it *Item) {
	var n int64
	tx.Model(&Vote{}).Where("item_id = ?", it.ID).Count(&n)
	it.VoteCount = int(n)
	tx.Model(&Item{}).Where("id = ?", it.ID).UpdateColumn("vote_count", n)
}

// Vote adds the caller's +1 (idempotent).
func (s *Service) Vote(a *common.Actor, key string) (*ItemDTO, error) {
	it, _, err := s.ByKey(a, key, projects.PermComment)
	if err != nil {
		return nil, err
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		tx.Clauses(onConflictNothing).Create(&Vote{ItemID: it.ID, UserID: a.UserID})
		s.recount(tx, it)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.hydrateOne(it.ID)
}

// Unvote removes the caller's +1.
func (s *Service) Unvote(a *common.Actor, key string) (*ItemDTO, error) {
	it, _, err := s.ByKey(a, key, projects.PermComment)
	if err != nil {
		return nil, err
	}
	s.db.Delete(&Vote{}, "item_id = ? AND user_id = ?", it.ID, a.UserID)
	s.recount(s.db, it)
	return s.hydrateOne(it.ID)
}

// Watch subscribes the caller to the item.
func (s *Service) Watch(a *common.Actor, key string, on bool) error {
	it, _, err := s.ByKey(a, key, projects.PermRead)
	if err != nil {
		return err
	}
	if on {
		return s.db.Clauses(onConflictNothing).Create(&Watcher{ItemID: it.ID, UserID: a.UserID}).Error
	}
	return s.db.Delete(&Watcher{}, "item_id = ? AND user_id = ?", it.ID, a.UserID).Error
}

// Verify records that a finished item was checked.
func (s *Service) Verify(a *common.Actor, key string) (*ItemDTO, error) {
	it, _, err := s.ByKey(a, key, projects.PermWrite)
	if err != nil {
		return nil, err
	}
	if !it.NeedsVerification {
		return nil, common.ErrConflict("%s does not need verification", it.Key)
	}
	if it.Status != StatusDone {
		return nil, common.ErrConflict("%s is not done yet", it.Key)
	}
	if it.VerifiedAt != nil {
		return nil, common.ErrConflict("%s is already verified", it.Key)
	}
	now := time.Now()
	err = s.db.Transaction(func(tx *gorm.DB) error {
		it.VerifiedBy, it.VerifiedAt = &a.UserID, &now
		if err := tx.Save(it).Error; err != nil {
			return common.ErrInternal("could not verify")
		}
		s.record(tx, a, it, "verified", "", nil, a.Name)
		if it.AssigneeID != nil {
			s.notif.Notify(tx, notifications.Notification{
				UserID: *it.AssigneeID, WorkspaceID: it.WorkspaceID, Kind: notifications.KindStatus,
				ItemID: &it.ID, ItemKey: it.Key, Title: it.Title, Body: it.Key + " was verified",
				ActorID: &a.UserID, ActorName: a.Name,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.hydrateOne(it.ID)
}

// Keep records that someone looked at an idle item and it is still relevant. It resets the
// idle clock; moving the item to the backlog or closing it uses the normal update.
func (s *Service) Keep(a *common.Actor, key string) (*ItemDTO, error) {
	it, _, err := s.ByKey(a, key, projects.PermWrite)
	if err != nil {
		return nil, err
	}
	s.record(s.db, a, it, "kept", "", nil, "still relevant")
	return s.hydrateOne(it.ID)
}

// TriageRequest is POST /items/:key/triage.
type TriageRequest struct {
	Action string `json:"action"` // accept | later | decline
	Kind   string `json:"kind"`   // for accept: the kind it becomes
	Reason string `json:"reason"`
}

// Triage decides what happens to a suggestion or issue in the inbox.
func (s *Service) Triage(a *common.Actor, key string, req TriageRequest) (*ItemDTO, error) {
	it, _, err := s.ByKey(a, key, projects.PermWrite)
	if err != nil {
		return nil, err
	}
	if it.Triage == TriageNone {
		return nil, common.ErrConflict("%s is not in the inbox", it.Key)
	}
	old := it.Triage
	switch strings.ToLower(req.Action) {
	case "accept":
		kind := req.Kind
		if kind == "" {
			if it.Kind == KindIssue {
				kind = KindBug
			} else {
				kind = KindFeature
			}
		}
		if !inList(Kinds, kind) || kind == KindSuggestion || kind == KindIssue {
			return nil, common.ErrBadRequest("accept it as a task, bug, feature, goal or deficiency")
		}
		if kind != it.Kind {
			if kind == KindBug || kind == KindDeficiency {
				if it.Severity == "" {
					it.Severity = "s3"
				}
			} else {
				it.Severity = ""
			}
		}
		it.Kind, it.Triage, it.TriageReason = kind, TriageNone, ""
	case "later":
		it.Triage, it.TriageReason = TriageLater, strings.TrimSpace(req.Reason)
	case "decline":
		reason := strings.TrimSpace(req.Reason)
		if reason == "" {
			return nil, common.ErrBadRequest("say why it is declined — the person who raised it will see this")
		}
		it.Triage, it.TriageReason = TriageDeclined, reason
	default:
		return nil, common.ErrBadRequest("action must be accept, later or decline")
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(it).Error; err != nil {
			return common.ErrInternal("could not triage")
		}
		s.record(tx, a, it, "triaged", "triage", old, strings.ToLower(req.Action))
		if it.ReporterID != nil {
			body := it.Key + " was " + map[string]string{"accept": "accepted", "later": "put on the shelf for later", "decline": "declined: " + it.TriageReason}[strings.ToLower(req.Action)]
			s.notif.Notify(tx, notifications.Notification{
				UserID: *it.ReporterID, WorkspaceID: it.WorkspaceID, Kind: notifications.KindStatus,
				ItemID: &it.ID, ItemKey: it.Key, Title: it.Title, Body: body, ActorID: &a.UserID, ActorName: a.Name,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.hydrateOne(it.ID)
}
