package mockcore

import (
	"context"
	"fmt"
	"strings"
	"time"

	sdk "github.com/bertbeck/slate_dev/sdk/go/slate-sdk"
)

// Fire delivers e to every plugin subscribed to e.Type, synchronously and in
// registration order, exactly once per handler. Each handler runs with a
// system context for e.WorkspaceID and a 10-second timeout. Handler errors and
// panics are recorded (see HandlerErrors) and never stop delivery.
func (c *Core) Fire(e sdk.Event) {
	c.mu.RLock()
	type target struct {
		h  *pluginHost
		fn sdk.EventHandler
	}
	var targets []target
	for _, id := range c.order {
		h := c.plugins[id]
		for _, fn := range h.handlers[e.Type] {
			targets = append(targets, target{h, fn})
		}
	}
	c.mu.RUnlock()
	for _, t := range targets {
		c.deliver(t.h, t.fn, e)
	}
}

func (c *Core) deliver(h *pluginHost, fn sdk.EventHandler, e sdk.Event) {
	defer func() {
		if r := recover(); r != nil {
			c.mu.Lock()
			h.errs = append(h.errs, fmt.Errorf("%s handler panicked: %v", e.Type, r))
			c.mu.Unlock()
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := fn(c.SystemContext(ctx, h.id(), e.WorkspaceID), e); err != nil {
		c.mu.Lock()
		h.errs = append(h.errs, fmt.Errorf("%s handler: %w", e.Type, err))
		c.mu.Unlock()
	}
}

func (c *Core) event(eventType, ws, actorID string, data any) sdk.Event {
	e, _ := sdk.NewEvent(eventType, ws, data)
	e.At = c.now()
	if actorID != "" {
		e.ActorID = actorID
		c.mu.RLock()
		e.ActorName = c.user(actorID).Name
		c.mu.RUnlock()
	}
	return e
}

// ItemPatch is a change to an item. Nil fields are left alone.
type ItemPatch struct {
	Status     *string `json:"status"`
	Title      *string `json:"title"`
	AssigneeID *string `json:"assignee_id"`
	Priority   *string `json:"priority"`
}

var validStatus = map[string]bool{sdk.StatusBacklog: true, sdk.StatusTodo: true, sdk.StatusDoing: true, sdk.StatusReview: true, sdk.StatusDone: true}

// UpdateItem changes an item as actorID and fires item.updated (and
// item.status_changed when the status moved), like Slate does after a commit.
func (c *Core) UpdateItem(workspaceID, actorID, key string, p ItemPatch) (Item, error) {
	c.mu.Lock()
	ws := c.workspace(workspaceID)
	if ws == nil {
		c.mu.Unlock()
		return Item{}, sdk.ErrNotFound
	}
	var it *Item
	for i := range c.data.Items {
		if c.data.Items[i].WorkspaceID == ws.ID && strings.EqualFold(c.data.Items[i].Key, key) {
			it = &c.data.Items[i]
		}
	}
	if it == nil {
		c.mu.Unlock()
		return Item{}, sdk.ErrNotFound
	}
	from := it.Status
	var fields []string
	if p.Status != nil && *p.Status != it.Status {
		if !validStatus[*p.Status] {
			c.mu.Unlock()
			return Item{}, fmt.Errorf("unknown status %q", *p.Status)
		}
		it.Status = *p.Status
		fields = append(fields, "status")
		if it.Status == sdk.StatusDone {
			now := c.now()
			it.DoneAt = &now
		} else {
			it.DoneAt = nil
		}
	}
	if p.Title != nil && *p.Title != it.Title {
		it.Title = *p.Title
		fields = append(fields, "title")
	}
	if p.AssigneeID != nil && *p.AssigneeID != it.AssigneeID {
		it.AssigneeID = *p.AssigneeID
		fields = append(fields, "assignee")
	}
	if p.Priority != nil && *p.Priority != it.Priority {
		it.Priority = *p.Priority
		fields = append(fields, "priority")
	}
	if len(fields) > 0 {
		it.UpdatedAt = c.now()
	}
	out := *it
	wsID := ws.ID
	c.mu.Unlock()
	if len(fields) == 0 {
		return out, nil
	}
	c.Fire(c.event(sdk.EventItemUpdated, wsID, actorID, sdk.ItemEventData{
		ItemKey: out.Key, ProjectKey: out.ProjectKey, Title: out.Title, Status: out.Status, Fields: fields,
	}))
	if from != out.Status {
		c.Fire(c.event(sdk.EventItemStatusChanged, wsID, actorID, sdk.StatusChangedData{
			ItemKey: out.Key, ProjectKey: out.ProjectKey, From: from, To: out.Status,
		}))
	}
	return out, nil
}

// SetStatus is a shortcut for UpdateItem with only a status change.
func (c *Core) SetStatus(workspaceID, actorID, key, status string) (Item, error) {
	return c.UpdateItem(workspaceID, actorID, key, ItemPatch{Status: &status})
}

// CreateItem adds an item to a project and fires item.created.
func (c *Core) CreateItem(workspaceID, actorID, projectKey, kind, title string) (Item, error) {
	c.mu.Lock()
	ws := c.workspace(workspaceID)
	if ws == nil {
		c.mu.Unlock()
		return Item{}, sdk.ErrNotFound
	}
	p, ok := c.project(ws.ID, projectKey)
	if !ok {
		c.mu.Unlock()
		return Item{}, sdk.ErrNotFound
	}
	n := 0
	for _, it := range c.data.Items {
		if it.WorkspaceID == ws.ID && it.ProjectKey == p.Key && it.Number > n {
			n = it.Number
		}
	}
	if kind == "" {
		kind = "task"
	}
	now := c.now()
	it := Item{ID: c.newID("i"), WorkspaceID: ws.ID, ProjectKey: p.Key, Number: n + 1, Key: fmt.Sprintf("%s-%d", p.Key, n+1),
		Kind: kind, Title: title, Status: sdk.StatusTodo, Priority: "medium", ReporterID: actorID, CreatedAt: now, UpdatedAt: now}
	c.data.Items = append(c.data.Items, it)
	wsID := ws.ID
	c.mu.Unlock()
	c.Fire(c.event(sdk.EventItemCreated, wsID, actorID, sdk.ItemEventData{ItemKey: it.Key, ProjectKey: it.ProjectKey, Title: it.Title, Status: it.Status}))
	return it, nil
}

// AddComment adds a comment and fires comment.created.
func (c *Core) AddComment(workspaceID, actorID, itemKey, body string) (Comment, error) {
	c.mu.Lock()
	ws := c.workspace(workspaceID)
	if ws == nil {
		c.mu.Unlock()
		return Comment{}, sdk.ErrNotFound
	}
	found := false
	for _, it := range c.data.Items {
		if it.WorkspaceID == ws.ID && strings.EqualFold(it.Key, itemKey) {
			itemKey, found = it.Key, true
		}
	}
	if !found {
		c.mu.Unlock()
		return Comment{}, sdk.ErrNotFound
	}
	cm := Comment{ID: c.newID("c"), WorkspaceID: ws.ID, ItemKey: itemKey, AuthorID: actorID, Body: body, CreatedAt: c.now()}
	c.data.Comments = append(c.data.Comments, cm)
	wsID := ws.ID
	c.mu.Unlock()
	excerpt := body
	if len(excerpt) > 200 {
		excerpt = excerpt[:200]
	}
	c.Fire(c.event(sdk.EventCommentCreated, wsID, actorID, sdk.CommentEventData{ItemKey: itemKey, CommentID: cm.ID, Excerpt: excerpt}))
	return cm, nil
}

// StartSprint marks a planned sprint active and fires sprint.started.
func (c *Core) StartSprint(workspaceID, actorID, sprintID string) (Sprint, error) {
	return c.moveSprint(workspaceID, actorID, sprintID, "active", sdk.EventSprintStarted)
}

// CompleteSprint closes an active sprint and fires sprint.completed.
func (c *Core) CompleteSprint(workspaceID, actorID, sprintID string) (Sprint, error) {
	return c.moveSprint(workspaceID, actorID, sprintID, "closed", sdk.EventSprintCompleted)
}

func (c *Core) moveSprint(workspaceID, actorID, sprintID, state, eventType string) (Sprint, error) {
	c.mu.Lock()
	ws := c.workspace(workspaceID)
	var sp *Sprint
	for i := range c.data.Sprints {
		if ws != nil && c.data.Sprints[i].ID == sprintID && c.data.Sprints[i].WorkspaceID == ws.ID {
			sp = &c.data.Sprints[i]
		}
	}
	if sp == nil {
		c.mu.Unlock()
		return Sprint{}, sdk.ErrNotFound
	}
	want := map[string]string{"active": "planned", "closed": "active"}[state]
	if sp.State != want {
		c.mu.Unlock()
		return Sprint{}, fmt.Errorf("sprint %s is %s, not %s", sp.Name, sp.State, want)
	}
	sp.State = state
	out := *sp
	c.mu.Unlock()
	c.Fire(c.event(eventType, out.WorkspaceID, actorID, sdk.SprintEventData{SprintID: out.ID, Name: out.Name, ProjectKey: out.ProjectKey}))
	return out, nil
}

// SamplePayload returns a realistic event of eventType for workspaceID, using
// seed data. Contract tests fire one of each declared event with it.
func (c *Core) SamplePayload(eventType, workspaceID string) sdk.Event {
	c.mu.RLock()
	var it Item
	var sp Sprint
	for _, x := range c.data.Items {
		if x.WorkspaceID == workspaceID {
			it = x
			break
		}
	}
	for _, x := range c.data.Sprints {
		if x.WorkspaceID == workspaceID {
			sp = x
			break
		}
	}
	c.mu.RUnlock()
	switch eventType {
	case sdk.EventItemStatusChanged:
		return c.event(eventType, workspaceID, UserAva, sdk.StatusChangedData{ItemKey: it.Key, ProjectKey: it.ProjectKey, From: sdk.StatusDoing, To: sdk.StatusDone})
	case sdk.EventCommentCreated:
		return c.event(eventType, workspaceID, UserAva, sdk.CommentEventData{ItemKey: it.Key, CommentID: "c-sample", Excerpt: "Sample comment"})
	case sdk.EventSprintStarted, sdk.EventSprintCompleted:
		return c.event(eventType, workspaceID, UserAva, sdk.SprintEventData{SprintID: sp.ID, Name: sp.Name, ProjectKey: sp.ProjectKey})
	default: // item.created, item.updated
		return c.event(eventType, workspaceID, UserAva, sdk.ItemEventData{ItemKey: it.Key, ProjectKey: it.ProjectKey, Title: it.Title, Status: it.Status, Fields: []string{"title"}})
	}
}
