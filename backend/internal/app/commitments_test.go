package app_test

import "testing"

// TestSprintCommitments checks the snapshot taken when a sprint starts (SPEC §3.6).
func TestSprintCommitments(t *testing.T) {
	e := newEnv(t)
	alice := e.signIn(e.email("cora"))
	ws := e.expect(e.do("POST", "/workspaces", alice, map[string]any{"name": "Commit " + e.run}), 201, "ws")
	base := "/workspaces/" + ws.str("slug")
	e.expect(e.do("POST", base+"/projects", alice, map[string]any{"name": "Commit Project", "key": "CMT"}), 201, "project")

	quick := func(text string) string {
		return e.expect(e.do("POST", base+"/projects/CMT/items/quick", alice, map[string]any{"text": text}), 201, text).str("item", "key")
	}
	a := quick("alpha @me 3pts")
	b := quick("beta @me 2pts")
	c := quick("gamma 5pts") // unassigned: belongs to nobody

	sp := e.expect(e.do("POST", base+"/projects/CMT/sprints", alice, map[string]any{"days": 7}), 201, "sprint")
	id := sp.str("id")
	e.expect(e.do("POST", base+"/projects/CMT/items/bulk", alice, map[string]any{"keys": []string{a, b, c}, "patch": map[string]any{"sprint_id": id}}), 200, "plan")
	e.expect(e.do("POST", base+"/sprints/"+id+"/start", alice, nil), 200, "start")

	type row struct{ Points, ItemCount int }
	var rows []row
	e.app.DB.Raw("SELECT points, item_count FROM sprint_commitments WHERE sprint_id = ?", id).Scan(&rows)
	if len(rows) != 1 || rows[0].Points != 5 || rows[0].ItemCount != 2 {
		t.Fatalf("want one commitment of 5 points / 2 items, got %+v", rows)
	}

	// unassigning an item mid-sprint must not change what she committed to
	e.expect(e.do("PATCH", base+"/items/"+a, alice, map[string]any{"assignee_id": nil}), 200, "unassign")
	rows = nil
	e.app.DB.Raw("SELECT points, item_count FROM sprint_commitments WHERE sprint_id = ?", id).Scan(&rows)
	if len(rows) != 1 || rows[0].Points != 5 || rows[0].ItemCount != 2 {
		t.Fatalf("commitment changed after reassigning: %+v", rows)
	}
}
