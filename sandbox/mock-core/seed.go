package mockcore

import (
	"fmt"
	"time"
)

// Seed user IDs and tokens. All names and emails are made up.
const (
	UserAva   = "u-ava"   // owner of both workspaces
	UserBen   = "u-ben"   // admin in Northwind
	UserChloe = "u-chloe" // member in both
	UserDev   = "u-dev"   // member in Northwind, guest in Harbor

	WorkspaceNorthwind = "ws-northwind"
	WorkspaceHarbor    = "ws-harbor"
)

// seedBase is "now" for the seed: every date is relative to it, so the data is stable.
var seedBase = time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)

// DefaultSeed returns the sandbox dataset: 2 workspaces, 4 members, 3 projects,
// 42 items across every status and kind (with sub-items), comments and 2 sprints.
// It is deterministic: the same call always returns the same data.
func DefaultSeed() *Dataset {
	d := &Dataset{
		Users: []User{
			{ID: UserAva, Name: "Ava Fernhill", Email: "ava@example.test", Token: "sandbox-ava"},
			{ID: UserBen, Name: "Ben Okoro", Email: "ben@example.test", Token: "sandbox-ben"},
			{ID: UserChloe, Name: "Chloe Marsh", Email: "chloe@example.test", Token: "sandbox-chloe"},
			{ID: UserDev, Name: "Dev Ranaweera", Email: "dev@example.test", Token: "sandbox-dev"},
		},
		Workspaces: []Workspace{
			{ID: WorkspaceNorthwind, Slug: "northwind", Name: "Northwind Bakery", Members: []Membership{
				{UserID: UserAva, Role: "owner"}, {UserID: UserBen, Role: "admin"},
				{UserID: UserChloe, Role: "member"}, {UserID: UserDev, Role: "member"},
			}},
			{ID: WorkspaceHarbor, Slug: "harbor", Name: "Harbor Labs", Members: []Membership{
				{UserID: UserAva, Role: "owner"}, {UserID: UserChloe, Role: "member"}, {UserID: UserDev, Role: "guest"},
			}},
		},
		Projects: []Project{
			{ID: "p-bake", WorkspaceID: WorkspaceNorthwind, Key: "BAKE", Name: "Bakery Ops", Status: "active"},
			{ID: "p-web", WorkspaceID: WorkspaceNorthwind, Key: "WEB", Name: "Website Relaunch", Status: "active",
				Private: true, MemberIDs: []string{UserAva, UserBen, UserChloe}},
			{ID: "p-lab", WorkspaceID: WorkspaceHarbor, Key: "LAB", Name: "Lab Tools", Status: "active",
				MemberIDs: []string{UserDev}}, // Dev is a guest in Harbor and sees only LAB
		},
		Sprints: []Sprint{
			{ID: "s-bake-1", WorkspaceID: WorkspaceNorthwind, ProjectKey: "BAKE", Name: "BAKE Sprint 1",
				Goal: "Stabilise the morning bake", State: "closed", StartDate: "2026-10-19", EndDate: "2026-11-01"},
			{ID: "s-bake-2", WorkspaceID: WorkspaceNorthwind, ProjectKey: "BAKE", Name: "BAKE Sprint 2",
				Goal: "Launch online pre-orders", State: "active", StartDate: "2026-11-02", EndDate: "2026-11-15"},
		},
	}

	type spec struct {
		kind, title, status, priority, assignee, parent, sprint string
		points, dueInDays                                       int
	}
	projectsItems := map[string][]spec{
		"BAKE": {
			{"goal", "Online pre-orders live by December", "doing", "high", UserAva, "", "", 0, 30},
			{"feature", "Pre-order form on the shop page", "doing", "high", UserChloe, "BAKE-1", "s-bake-2", 5, 10},
			{"task", "Pick a payment provider", "done", "high", UserBen, "BAKE-1", "s-bake-1", 3, 0},
			{"task", "Write pre-order confirmation email", "review", "medium", UserChloe, "BAKE-1", "s-bake-2", 2, 8},
			{"task", "Pickup time slots per store", "todo", "medium", UserDev, "BAKE-1", "s-bake-2", 3, 12},
			{"bug", "Oven 2 timer resets after power dip", "doing", "urgent", UserDev, "", "s-bake-2", 2, 3},
			{"bug", "Receipt printer cuts off last line", "todo", "medium", UserBen, "", "s-bake-2", 1, 0},
			{"bug", "Croissant count wrong on Saturday report", "done", "high", UserChloe, "", "s-bake-1", 2, 0},
			{"deficiency", "Proofing room humidity logs missing", "review", "high", UserDev, "", "s-bake-2", 2, 5},
			{"deficiency", "Allergen labels not reprinted after recipe change", "done", "urgent", UserAva, "", "s-bake-1", 3, 0},
			{"issue", "Customers ask for gluten-free sourdough", "backlog", "low", "", "", "", 0, 0},
			{"issue", "Delivery van double-booked on Fridays", "todo", "medium", UserBen, "", "", 0, 6},
			{"feature", "Loyalty stamp card in the app", "backlog", "low", "", "", "", 8, 0},
			{"task", "Train weekend staff on new mixer", "done", "medium", UserAva, "", "s-bake-1", 1, 0},
			{"task", "Order winter flour stock", "doing", "high", UserBen, "", "s-bake-2", 1, 2},
			{"task", "Update opening hours for holidays", "todo", "low", UserChloe, "", "", 1, 20},
			{"goal", "Cut morning waste by 20%", "todo", "medium", UserBen, "", "", 0, 45},
			{"task", "Track unsold loaves per day", "doing", "medium", UserDev, "BAKE-17", "s-bake-2", 2, 9},
			{"task", "Adjust batch sizes from last month's data", "backlog", "medium", "", "BAKE-17", "", 3, 0},
			{"bug", "Scale in store 3 reads 5 g heavy", "backlog", "low", "", "", "", 1, 0},
		},
		"WEB": {
			{"goal", "New website live before the holidays", "doing", "high", UserAva, "", "", 0, 25},
			{"feature", "Menu page with photos", "review", "high", UserChloe, "WEB-1", "", 5, 7},
			{"feature", "Store locator with opening hours", "doing", "medium", UserBen, "WEB-1", "", 5, 14},
			{"task", "Move domain DNS to new host", "todo", "high", UserBen, "WEB-1", "", 2, 4},
			{"bug", "Hero image blurry on retina screens", "todo", "low", UserChloe, "", "", 1, 0},
			{"task", "Write privacy policy page", "done", "medium", UserAva, "", "", 2, 0},
			{"deficiency", "Contrast too low on footer links", "backlog", "medium", "", "", "", 1, 0},
			{"issue", "Old URLs from flyers return 404", "backlog", "high", "", "", "", 0, 0},
		},
		"LAB": {
			{"goal", "Automate sample tracking", "doing", "high", UserAva, "", "", 0, 40},
			{"feature", "Barcode scan on sample intake", "doing", "high", UserChloe, "LAB-1", "", 8, 15},
			{"task", "Label printer driver for Linux", "todo", "medium", UserChloe, "LAB-1", "", 3, 10},
			{"bug", "Freezer temperature graph shows UTC", "review", "medium", UserAva, "", "", 1, 3},
			{"bug", "Export drops samples with commas in names", "todo", "high", UserChloe, "", "", 2, 5},
			{"deficiency", "Audit trail missing for deleted samples", "backlog", "high", "", "", "", 3, 0},
			{"task", "Calibrate pipette tracker", "done", "low", UserAva, "", "", 1, 0},
			{"issue", "Night shift cannot reach the dashboard", "todo", "urgent", UserAva, "", "", 0, 1},
			{"task", "Import last year's sample log", "backlog", "low", "", "", "", 5, 0},
			{"feature", "Weekly summary email", "backlog", "medium", "", "", "", 3, 0},
			{"task", "Document intake procedure", "done", "medium", UserChloe, "", "", 2, 0},
			{"bug", "Search ignores sample prefix", "doing", "medium", UserChloe, "", "", 1, 2},
			{"task", "Archive 2025 projects", "backlog", "low", "", "", "", 1, 0},
			{"feature", "Role-based access for interns", "todo", "medium", UserAva, "", "", 5, 21},
		},
	}
	wsOf := map[string]string{"BAKE": WorkspaceNorthwind, "WEB": WorkspaceNorthwind, "LAB": WorkspaceHarbor}
	reporters := []string{UserAva, UserBen, UserChloe}
	n := 0
	for _, pk := range []string{"BAKE", "WEB", "LAB"} {
		for i, s := range projectsItems[pk] {
			n++
			created := seedBase.Add(-time.Duration(40-i) * 24 * time.Hour)
			it := Item{
				ID: fmt.Sprintf("i-%s-%d", pk, i+1), WorkspaceID: wsOf[pk], ProjectKey: pk, Number: i + 1,
				Key: fmt.Sprintf("%s-%d", pk, i+1), Kind: s.kind, Title: s.title,
				Description: "Sandbox item. " + s.title + ".", Status: s.status, Priority: s.priority,
				AssigneeID: s.assignee, ReporterID: reporters[n%len(reporters)], ParentKey: s.parent, SprintID: s.sprint,
				CreatedAt: created, UpdatedAt: created.Add(36 * time.Hour),
			}
			if wsOf[pk] == WorkspaceHarbor && it.ReporterID == UserBen { // Ben is not in Harbor
				it.ReporterID = UserAva
			}
			if s.points > 0 {
				p := s.points
				it.Points = &p
			}
			if s.dueInDays > 0 {
				it.DueDate = seedBase.AddDate(0, 0, s.dueInDays).Format("2006-01-02")
			}
			if s.status == "done" {
				done := it.UpdatedAt
				it.DoneAt = &done
			}
			d.Items = append(d.Items, it)
		}
	}

	comments := []struct{ item, author, body string }{
		{"BAKE-2", UserBen, "Can we reuse the checkout styling from the gift card page?"},
		{"BAKE-2", UserChloe, "Yes, @Ben Okoro, I'll pull the button styles over."},
		{"BAKE-6", UserDev, "Happened again at 5:40 this morning. Logged the power dip."},
		{"BAKE-6", UserAva, "Let's get the electrician in on Thursday."},
		{"BAKE-9", UserDev, "Sensor batteries were flat. Replaced, watching it."},
		{"BAKE-12", UserBen, "Second van is free Friday mornings only."},
		{"WEB-2", UserAva, "Photos from the October shoot are in the shared drive."},
		{"WEB-4", UserBen, "Waiting on the registrar to unlock the domain."},
		{"LAB-4", UserChloe, "Should show the lab's local time, not UTC."},
		{"LAB-8", UserAva, "VPN profile for night shift expired. Renewing."},
		{"LAB-12", UserChloe, "Prefix search works if you add a trailing space, which is odd."},
	}
	for i, c := range comments {
		ws := WorkspaceNorthwind
		if c.item[:3] == "LAB" {
			ws = WorkspaceHarbor
		}
		d.Comments = append(d.Comments, Comment{
			ID: fmt.Sprintf("c-%d", i+1), WorkspaceID: ws, ItemKey: c.item, AuthorID: c.author, Body: c.body,
			CreatedAt: seedBase.Add(-time.Duration(len(comments)-i) * 5 * time.Hour),
		})
	}
	return d
}
