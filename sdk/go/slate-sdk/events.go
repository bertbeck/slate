package slatesdk

import (
	"encoding/json"
	"time"
)

// Event types a plugin can subscribe to in v0.1.
const (
	EventItemCreated       = "item.created"
	EventItemUpdated       = "item.updated"
	EventItemStatusChanged = "item.status_changed"
	EventCommentCreated    = "comment.created"
	EventSprintStarted     = "sprint.started"
	EventSprintCompleted   = "sprint.completed"
)

// KnownEvents lists every event type in this SDK version.
var KnownEvents = []string{
	EventItemCreated, EventItemUpdated, EventItemStatusChanged,
	EventCommentCreated, EventSprintStarted, EventSprintCompleted,
}

// Event is one change in Slate, delivered after it is committed.
type Event struct {
	// Type is one of the Event* constants.
	Type string `json:"type"`
	// WorkspaceID is the workspace the change happened in.
	WorkspaceID string `json:"workspace_id"`
	// ActorID and ActorName identify who made the change (may be empty for system changes).
	ActorID   string `json:"actor_id,omitempty"`
	ActorName string `json:"actor_name,omitempty"`
	// At is when the change was committed.
	At time.Time `json:"at"`
	// Data is the type-specific payload; decode it with the matching Decode* helper.
	Data json.RawMessage `json:"data"`
}

// ItemEventData is the payload of item.created and item.updated.
type ItemEventData struct {
	ItemKey    string   `json:"item_key"`
	ProjectKey string   `json:"project_key"`
	Title      string   `json:"title"`
	Status     string   `json:"status"`
	Fields     []string `json:"fields,omitempty"` // item.updated: the fields that changed
}

// StatusChangedData is the payload of item.status_changed.
type StatusChangedData struct {
	ItemKey    string `json:"item_key"`
	ProjectKey string `json:"project_key"`
	From       string `json:"from"`
	To         string `json:"to"`
}

// CommentEventData is the payload of comment.created.
type CommentEventData struct {
	ItemKey   string `json:"item_key"`
	CommentID string `json:"comment_id"`
	Excerpt   string `json:"excerpt"` // at most 200 characters
}

// SprintEventData is the payload of sprint.started and sprint.completed.
type SprintEventData struct {
	SprintID   string `json:"sprint_id"`
	Name       string `json:"name"`
	ProjectKey string `json:"project_key,omitempty"` // empty for workspace-level sprints
}

// DecodeItem decodes the payload of item.created or item.updated.
func (e Event) DecodeItem() (ItemEventData, error) {
	var d ItemEventData
	return d, json.Unmarshal(e.Data, &d)
}

// DecodeStatusChanged decodes the payload of item.status_changed.
func (e Event) DecodeStatusChanged() (StatusChangedData, error) {
	var d StatusChangedData
	return d, json.Unmarshal(e.Data, &d)
}

// DecodeComment decodes the payload of comment.created.
func (e Event) DecodeComment() (CommentEventData, error) {
	var d CommentEventData
	return d, json.Unmarshal(e.Data, &d)
}

// DecodeSprint decodes the payload of sprint.started or sprint.completed.
func (e Event) DecodeSprint() (SprintEventData, error) {
	var d SprintEventData
	return d, json.Unmarshal(e.Data, &d)
}

// NewEvent builds an event with a JSON-encoded payload. Hosts and tests use it.
func NewEvent(eventType, workspaceID string, data any) (Event, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return Event{}, err
	}
	return Event{Type: eventType, WorkspaceID: workspaceID, At: time.Now().UTC(), Data: raw}, nil
}
