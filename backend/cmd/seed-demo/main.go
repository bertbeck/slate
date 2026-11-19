// Command seed-demo fills one workspace with a big project so you can check Slate stays fast.
//
//	make seed-demo WS=<workspace-slug>          (5,000 items by default; ITEMS=10000 for more)
//
// It adds a project "BIG" to an existing workspace, assigns about a fifth of the items to the
// workspace owner, and prints how long the main queries take. Run it twice and it does nothing
// the second time.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/google/uuid"

	"slate/internal/common"
	"slate/internal/config"
	"slate/internal/database"
	"slate/internal/features/items"
	"slate/internal/features/projects"
	"slate/internal/features/workspaces"
)

func main() {
	slug := flag.String("workspace", "", "slug of an existing workspace (the part after /w/ in the address)")
	n := flag.Int("items", 5000, "how many items to create")
	flag.Parse()
	if *slug == "" {
		fmt.Println("usage: seed-demo -workspace <slug> [-items 5000]")
		os.Exit(2)
	}
	cfg := config.Load()
	db, err := database.Connect(cfg)
	if err != nil {
		fmt.Println("database unavailable:", err)
		os.Exit(1)
	}
	if err := database.AutoMigrate(db); err != nil {
		fmt.Println("migration failed:", err)
		os.Exit(1)
	}

	var ws workspaces.Workspace
	if err := db.Where("slug = ?", *slug).First(&ws).Error; err != nil {
		fmt.Println("no workspace with slug", *slug)
		os.Exit(1)
	}
	var owner workspaces.Membership
	if err := db.Where("workspace_id = ? AND role = ?", ws.ID, common.RoleOwner).First(&owner).Error; err != nil {
		fmt.Println("that workspace has no owner")
		os.Exit(1)
	}

	var p projects.Project
	if err := db.Where("workspace_id = ? AND key = ?", ws.ID, "BIG").First(&p).Error; err == nil {
		var have int64
		db.Model(&items.Item{}).Where("project_id = ?", p.ID).Count(&have)
		if have > 0 {
			fmt.Printf("project BIG already has %d items; nothing to do\n", have)
			return
		}
	} else {
		p = projects.Project{
			WorkspaceID: ws.ID, Key: "BIG", Name: "Big demo", Status: projects.StatusActive,
			Sections: common.StringList{}, PointsScale: projects.ScaleFibonacci, DefaultSprintDays: 14, NextItemNumber: 1,
		}
		if err := db.Create(&p).Error; err != nil {
			fmt.Println("could not create the project:", err)
			os.Exit(1)
		}
		db.Create(&projects.ProjectMember{ProjectID: p.ID, UserID: owner.UserID})
	}

	statuses := []string{"backlog", "backlog", "backlog", "todo", "todo", "doing", "review", "done", "done", "done"}
	kinds := []string{"task", "task", "task", "task", "bug", "feature", "deficiency"}
	prios := []string{"low", "medium", "medium", "high", "urgent"}
	fib := []int{1, 2, 3, 5, 8, 13}
	words := []string{"login", "billing", "search", "export", "onboarding", "email", "mobile", "report", "import", "settings"}

	start := time.Now()
	rows := make([]items.Item, 0, *n)
	now := time.Now()
	for i := 1; i <= *n; i++ {
		st := statuses[i%len(statuses)]
		pts := fib[i%len(fib)]
		it := items.Item{
			ID: uuid.New(), WorkspaceID: ws.ID, ProjectID: p.ID, Number: i, Key: fmt.Sprintf("BIG-%d", i),
			Kind: kinds[i%len(kinds)], Title: fmt.Sprintf("Demo item %d: fix the %s flow", i, words[i%len(words)]),
			Description: "Seeded by make seed-demo.", Status: st, Priority: prios[i%len(prios)], Points: &pts,
			Source: "app", Position: float64(i), Triage: "none", ReporterID: &owner.UserID,
			CreatedAt: now.Add(-time.Duration(i) * time.Minute), UpdatedAt: now, LastActivityAt: now.Add(-time.Duration(i) * time.Minute),
		}
		if it.Kind == "bug" {
			it.Severity = "s3"
		}
		if i%5 == 0 {
			it.AssigneeID = &owner.UserID
		}
		if st == "done" {
			d := now.Add(-time.Duration(i) * time.Minute)
			it.DoneAt = &d
		}
		rows = append(rows, it)
	}
	if err := db.CreateInBatches(rows, 500).Error; err != nil {
		fmt.Println("insert failed:", err)
		os.Exit(1)
	}
	db.Model(&projects.Project{}).Where("id = ?", p.ID).Update("next_item_number", *n+1)
	fmt.Printf("created %d items in %s\n\n", *n, time.Since(start).Round(time.Millisecond))

	timeit := func(label string, fn func()) {
		t := time.Now()
		fn()
		fmt.Printf("  %-34s %s\n", label, time.Since(t).Round(time.Microsecond))
	}
	fmt.Println("query timings (target: well under 200 ms each):")
	timeit("board: first 50 doing items", func() {
		var out []items.Item
		db.Where("project_id = ? AND status = 'doing' AND triage = 'none'", p.ID).Order("position").Limit(50).Find(&out)
	})
	timeit("counts per status", func() {
		var out []struct {
			Status string
			N      int
		}
		db.Raw("SELECT status, COUNT(*) AS n FROM items WHERE project_id = ? GROUP BY status", p.ID).Scan(&out)
	})
	timeit("search: 'billing flow'", func() {
		var out []items.Item
		db.Where("workspace_id = ? AND search @@ to_tsquery('simple', 'billing:* & flow:*')", ws.ID).Limit(25).Find(&out)
	})
	timeit("my open items (assigned to owner)", func() {
		var out []items.Item
		db.Where("workspace_id = ? AND assignee_id = ? AND status <> 'done'", ws.ID, owner.UserID).Order("priority").Limit(50).Find(&out)
	})
	fmt.Printf("\nNow open /w/%s/p/BIG/board and /w/%s/p/BIG/list in the app and see how they feel.\n", *slug, *slug)
}
