package app_test

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// rawAuth makes a signed-in request and returns the raw response (for non-JSON bodies).
func (e *env) rawAuth(method, path, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/v1"+path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	e.app.Router.ServeHTTP(w, req)
	return w
}

// TestProjectExports covers Phase 6: PROJECT.md reads as a brief, the JSON has attachments,
// and DELETE /me returns the person's data before removing the account.
func TestProjectExports(t *testing.T) {
	e := newEnv(t)
	email := e.email("xena")
	al := e.signIn(email)
	ws := e.expect(e.do("POST", "/workspaces", al, map[string]any{"name": "Export " + e.run}), 201, "ws")
	base := "/workspaces/" + ws.str("slug")
	e.expect(e.do("POST", base+"/projects", al, map[string]any{"name": "Export Project", "key": "EXP", "description": "A project about exports."}), 201, "project")
	e.expect(e.do("POST", base+"/projects/EXP/items", al, map[string]any{"title": "Launch", "kind": "goal"}), 201, "goal")
	a := e.expect(e.do("POST", base+"/projects/EXP/items", al, map[string]any{"title": "write docs", "status": "doing", "points": 3}), 201, "doing").str("key")
	e.expect(e.do("POST", base+"/projects/EXP/items", al, map[string]any{"title": "someday", "status": "backlog"}), 201, "backlog")
	e.expect(e.do("POST", base+"/projects/EXP/items", al, map[string]any{"title": "shipped", "status": "done", "points": 2}), 201, "done")
	e.expect(e.do("POST", base+"/items/"+a+"/comments", al, map[string]any{"body": "first note"}), 201, "comment")
	e.expect(e.upload(base+"/items/"+a+"/attachments", al, "notes.txt", []byte("hello")), 201, "attach")
	sp := e.expect(e.do("POST", base+"/projects/EXP/sprints", al, map[string]any{"goal": "Docs done", "days": 7}), 201, "sprint")
	e.expect(e.do("PATCH", base+"/items/"+a, al, map[string]any{"sprint_id": sp.str("id")}), 200, "plan")
	e.expect(e.do("POST", base+"/sprints/"+sp.str("id")+"/start", al, nil), 200, "start")

	md := e.rawAuth("GET", base+"/projects/EXP/export.md", al)
	if md.Code != 200 {
		t.Fatalf("export.md: %d", md.Code)
	}
	body := md.Body.String()
	for _, want := range []string{"# Export Project (EXP)", "## Overview", "A project about exports.", "Open: 2 items, 3 points", "Done: 1 items, 2 points",
		"## Goals", "## Active sprint: Sprint 1", "Goal: Docs done", "## Open items by status", "### Doing", "### Backlog", "write docs", "someday"} {
		if !strings.Contains(body, want) {
			t.Fatalf("PROJECT.md is missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "shipped") {
		t.Fatalf("done items belong in the counts, not the open list:\n%s", body)
	}
	if strings.Index(body, "## Overview") > strings.Index(body, "## Goals") {
		t.Fatalf("the overview should come before the goals:\n%s", body)
	}

	js := e.expect(e.do("GET", base+"/projects/EXP/export.json", al, nil), 200, "export.json")
	found := false
	for _, it := range js.get("items").([]any) {
		m := it.(map[string]any)
		if m["item"].(map[string]any)["key"] == a {
			atts := m["attachments"].([]any)
			cs := m["comments"].([]any)
			found = len(atts) == 1 && atts[0].(map[string]any)["name"] == "notes.txt" && atts[0].(map[string]any)["url"] != "" && len(cs) == 1
		}
	}
	if !found || len(js.get("sprints").([]any)) != 1 {
		t.Fatalf("export.json should hold items with comments and attachment URLs, and sprints: %s", js.Raw)
	}

	del := e.expect(e.do("DELETE", "/me", al, nil), 200, "delete me")
	if del.str("export", "user", "email") != email || del.get("deleted") != true {
		t.Fatalf("DELETE /me should return the export: %s", del.Raw)
	}
	e.expect(e.do("GET", "/me", al, nil), 401, "account is gone")
}
