package items

import (
	sdk "github.com/bertbeck/slate_dev/sdk/go/slate-sdk"

	"slate/internal/common"
	"slate/internal/events"
)

// SetEvents connects the service to the event bus. Events are emitted only
// after a transaction commits. With no bus (the default) nothing is emitted.
func (s *Service) SetEvents(b *events.Bus) { s.events = b }

// pendingEvent is an event held back until its transaction commits.
type pendingEvent struct {
	it         Item
	projectKey string
	fromStatus string
	fields     []string
}

func (s *Service) pending(it *Item, projectKey, fromStatus string, res *patchResult) pendingEvent {
	fields := make([]string, 0, len(res.changes))
	for _, c := range res.changes {
		fields = append(fields, c.Field)
	}
	return pendingEvent{it: *it, projectKey: projectKey, fromStatus: fromStatus, fields: fields}
}

// emitUpdated sends item.updated and, when the status moved, item.status_changed.
func (s *Service) emitUpdated(a *common.Actor, pe pendingEvent) {
	if len(pe.fields) == 0 {
		return
	}
	s.events.Emit(sdk.EventItemUpdated, pe.it.WorkspaceID, a, sdk.ItemEventData{
		ItemKey: pe.it.Key, ProjectKey: pe.projectKey, Title: pe.it.Title, Status: pe.it.Status, Fields: pe.fields,
	})
	if pe.fromStatus != pe.it.Status {
		s.events.Emit(sdk.EventItemStatusChanged, pe.it.WorkspaceID, a, sdk.StatusChangedData{
			ItemKey: pe.it.Key, ProjectKey: pe.projectKey, From: pe.fromStatus, To: pe.it.Status,
		})
	}
}

func (s *Service) emitCreated(a *common.Actor, it *Item, projectKey string) {
	s.events.Emit(sdk.EventItemCreated, it.WorkspaceID, a, sdk.ItemEventData{
		ItemKey: it.Key, ProjectKey: projectKey, Title: it.Title, Status: it.Status,
	})
}

func (s *Service) emitComment(a *common.Actor, it *Item, c *Comment) {
	s.events.Emit(sdk.EventCommentCreated, it.WorkspaceID, a, sdk.CommentEventData{
		ItemKey: it.Key, CommentID: c.ID.String(), Excerpt: truncate(c.Body, 200),
	})
}
