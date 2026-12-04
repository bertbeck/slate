// Package mockcore is an in-memory stand-in for Slate's core, for building and
// testing plugins without Slate's source. It implements slatesdk.Host for any
// number of plugins, keeps a small fake dataset (workspaces, members, projects,
// items, comments, sprints), applies Slate's permission rules, delivers events,
// and serves the same /api/v1 shapes a plugin and its Flutter UI use.
//
// It depends only on the Go standard library and the Slate SDK.
package mockcore

import "time"

// Dataset is the fake data the mock core serves. It is plain JSON-friendly data.
type Dataset struct {
	Users      []User      `json:"users"`
	Workspaces []Workspace `json:"workspaces"`
	Projects   []Project   `json:"projects"`
	Items      []Item      `json:"items"`
	Comments   []Comment   `json:"comments"`
	Sprints    []Sprint    `json:"sprints"`
}

// User is a fake person. Token is the sandbox bearer token that signs in as them.
type User struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Token string `json:"token"`
}

// Workspace is a fake workspace with its members.
type Workspace struct {
	ID      string       `json:"id"`
	Slug    string       `json:"slug"`
	Name    string       `json:"name"`
	Members []Membership `json:"members"`
}

// Membership gives a user a role in a workspace.
type Membership struct {
	UserID string `json:"user_id"`
	Role   string `json:"role"`
}

// Project is a fake project. A private project is visible to admins and to MemberIDs only.
type Project struct {
	ID          string   `json:"id"`
	WorkspaceID string   `json:"workspace_id"`
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Status      string   `json:"status"`
	Private     bool     `json:"private"`
	MemberIDs   []string `json:"member_ids,omitempty"`
}

// Item is a fake item (task, bug, feature, issue, deficiency or goal).
type Item struct {
	ID          string     `json:"id"`
	WorkspaceID string     `json:"workspace_id"`
	ProjectKey  string     `json:"project_key"`
	Number      int        `json:"number"`
	Key         string     `json:"key"`
	Kind        string     `json:"kind"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Status      string     `json:"status"`
	Priority    string     `json:"priority"`
	Points      *int       `json:"points,omitempty"`
	AssigneeID  string     `json:"assignee_id,omitempty"`
	ReporterID  string     `json:"reporter_id,omitempty"`
	ParentKey   string     `json:"parent_key,omitempty"`
	SprintID    string     `json:"sprint_id,omitempty"`
	DueDate     string     `json:"due_date,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	DoneAt      *time.Time `json:"done_at,omitempty"`
}

// Comment is a fake comment on an item.
type Comment struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	ItemKey     string    `json:"item_key"`
	AuthorID    string    `json:"author_id"`
	Body        string    `json:"body"`
	CreatedAt   time.Time `json:"created_at"`
}

// Sprint is a fake sprint. State is planned, active or closed.
type Sprint struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspace_id"`
	ProjectKey  string `json:"project_key"`
	Name        string `json:"name"`
	Goal        string `json:"goal"`
	State       string `json:"state"`
	StartDate   string `json:"start_date"`
	EndDate     string `json:"end_date"`
}

// clone returns a deep-enough copy (slices copied) so Reset can restore the seed.
func (d *Dataset) clone() *Dataset {
	out := &Dataset{
		Users:    append([]User(nil), d.Users...),
		Projects: append([]Project(nil), d.Projects...),
		Items:    append([]Item(nil), d.Items...),
		Comments: append([]Comment(nil), d.Comments...),
		Sprints:  append([]Sprint(nil), d.Sprints...),
	}
	for _, w := range d.Workspaces {
		w.Members = append([]Membership(nil), w.Members...)
		out.Workspaces = append(out.Workspaces, w)
	}
	return out
}
