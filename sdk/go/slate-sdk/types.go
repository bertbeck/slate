package slatesdk

import "time"

// Item statuses.
const (
	StatusBacklog = "backlog"
	StatusTodo    = "todo"
	StatusDoing   = "doing"
	StatusReview  = "review"
	StatusDone    = "done"
)

// Workspace roles, as seen in [Caller.Role] and [Member.Role].
const (
	RoleOwner  = "owner"
	RoleAdmin  = "admin"
	RoleMember = "member"
	RoleGuest  = "guest"
)

// Item is the SDK's stable view of a Slate item.
type Item struct {
	ID           string     `json:"id"`
	Key          string     `json:"key"`
	ProjectKey   string     `json:"project_key"`
	Kind         string     `json:"kind"`
	Title        string     `json:"title"`
	Status       string     `json:"status"`
	Priority     string     `json:"priority"`
	Points       *int       `json:"points,omitempty"`
	AssigneeID   string     `json:"assignee_id,omitempty"`
	AssigneeName string     `json:"assignee_name,omitempty"`
	ParentKey    string     `json:"parent_key,omitempty"`
	SprintID     string     `json:"sprint_id,omitempty"`
	DueDate      string     `json:"due_date,omitempty"`
	DoneAt       *time.Time `json:"done_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// Project is the SDK's stable view of a Slate project.
type Project struct {
	ID     string `json:"id"`
	Key    string `json:"key"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

// Member is the SDK's stable view of a workspace member.
type Member struct {
	UserID string `json:"user_id"`
	Name   string `json:"name"`
	Role   string `json:"role"`
}
