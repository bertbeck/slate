package app_test

import "testing"

// TestStaleItems: an item idle for a week shows on the dashboard, and "keep" resets the clock.
func TestStaleItems(t *testing.T) {
	e := newEnv(t)
	al := e.signIn(e.email("stella"))
	ws := e.expect(e.do("POST", "/workspaces", al, map[string]any{"name": "Stale " + e.run}), 201, "ws")
	slug := ws.str("slug")
	base := "/workspaces/" + slug
	e.expect(e.do("POST", base+"/projects", al, map[string]any{"name": "Stale Project", "key": "STL"}), 201, "project")
	key := e.expect(e.do("POST", base+"/projects/STL/items", al, map[string]any{"title": "forgotten", "status": "doing"}), 201, "item").str("key")

	d := e.expect(e.do("GET", base+"/dashboard", al, nil), 200, "fresh dashboard")
	if d.str("stale") != "0" {
		t.Fatalf("a new item is not stale: %s", d.Raw)
	}

	e.app.DB.Exec("UPDATE items SET last_activity_at = now() - interval '10 days' WHERE workspace_id = (SELECT id FROM workspaces WHERE slug = ?)", slug)
	d = e.expect(e.do("GET", base+"/dashboard", al, nil), 200, "stale dashboard")
	list, _ := d.get("stale_items").([]any)
	if d.str("stale") != "1" || len(list) != 1 || list[0].(map[string]any)["key"] != key {
		t.Fatalf("want one stale item %s: %s", key, d.Raw)
	}

	if trend, _ := d.get("activity").([]any); len(trend) == 0 {
		t.Fatalf("the 30-day activity chart should have today's activity: %s", d.Raw)
	}

	e.expect(e.do("POST", base+"/items/"+key+"/keep", al, nil), 200, "keep")
	d = e.expect(e.do("GET", base+"/dashboard", al, nil), 200, "after keep")
	if d.str("stale") != "0" {
		t.Fatalf("keep should reset the idle clock: %s", d.Raw)
	}
}
