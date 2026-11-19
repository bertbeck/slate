package app_test

import (
	"bytes"
	"mime/multipart"
	"net/http/httptest"
	"testing"
)

// TestGoalProgressAndVerification covers Phase 4: goal progress says what it counts,
// and a finished item that needs verification waits for someone else to verify it.
func TestGoalProgressAndVerification(t *testing.T) {
	e := newEnv(t)
	alice := e.signIn(e.email("vera"))
	ws := e.expect(e.do("POST", "/workspaces", alice, map[string]any{"name": "Kinds " + e.run}), 201, "ws")
	base := "/workspaces/" + ws.str("slug")
	e.expect(e.do("POST", base+"/projects", alice, map[string]any{"name": "Kinds Project", "key": "KND"}), 201, "project")

	goal := e.expect(e.do("POST", base+"/projects/KND/items", alice, map[string]any{"title": "Launch Madison", "kind": "goal"}), 201, "goal").str("key")
	t1 := e.expect(e.do("POST", base+"/projects/KND/items", alice, map[string]any{"title": "one", "parent_key": goal}), 201, "child 1").str("key")
	e.expect(e.do("POST", base+"/projects/KND/items", alice, map[string]any{"title": "two", "parent_key": goal}), 201, "child 2")
	e.expect(e.do("PATCH", base+"/items/"+t1, alice, map[string]any{"status": "done"}), 200, "finish one")

	g := e.expect(e.do("GET", base+"/items/"+goal, alice, nil), 200, "goal detail")
	if g.str("progress", "basis") != "items" || g.str("progress", "done") != "1" || g.str("progress", "total") != "2" || g.str("progress", "percent") != "50" {
		t.Fatalf("goal should be 1 of 2 items, 50%%: %s", g.Raw)
	}

	// a goal cannot be a sub-item
	e.expect(e.do("POST", base+"/projects/KND/items", alice, map[string]any{"title": "nested goal", "kind": "goal", "parent_key": goal}), 400, "goal under goal")

	// verification: done + needs_verification waits in My Work until someone verifies it
	bug := e.expect(e.do("POST", base+"/projects/KND/items", alice, map[string]any{"title": "crash", "kind": "bug", "needs_verification": true}), 201, "bug").str("key")
	e.expect(e.do("POST", base+"/items/"+bug+"/verify", alice, nil), 409, "verify before done")
	e.expect(e.do("PATCH", base+"/items/"+bug, alice, map[string]any{"status": "done"}), 200, "bug done")
	mw := e.expect(e.do("GET", base+"/my-work", alice, nil), 200, "my-work")
	found := false
	for _, it := range mw.get("waiting_on_me").([]any) {
		if it.(map[string]any)["key"] == bug {
			found = true
		}
	}
	if !found {
		t.Fatalf("%s should be waiting on verification: %s", bug, mw.Raw)
	}
	v := e.expect(e.do("POST", base+"/items/"+bug+"/verify", alice, nil), 200, "verify")
	if v.str("verified_by", "name") == "" || v.str("verified_at") == "" {
		t.Fatalf("verified_by not recorded: %s", v.Raw)
	}
	e.expect(e.do("POST", base+"/items/"+bug+"/verify", alice, nil), 409, "verify twice")
	// reopening clears the verification
	re := e.expect(e.do("PATCH", base+"/items/"+bug, alice, map[string]any{"status": "doing"}), 200, "reopen")
	if re.str("verified_at") != "" && re.str("verified_at") != "<nil>" {
		t.Fatalf("reopening should clear verification: %s", re.Raw)
	}
}

// TestIntakeWithAttachment: the public form accepts a screenshot with the suggestion.
func TestIntakeWithAttachment(t *testing.T) {
	e := newEnv(t)
	owner := e.signIn(e.email("ivan"))
	ws := e.expect(e.do("POST", "/workspaces", owner, map[string]any{"name": "Form " + e.run}), 201, "ws")
	base := "/workspaces/" + ws.str("slug")
	e.expect(e.do("POST", base+"/projects", owner, map[string]any{"name": "Form Project", "key": "FRM"}), 201, "project")
	tok := e.expect(e.do("POST", base+"/projects/FRM/intake", owner, map[string]any{"enabled": true}), 200, "enable").str("intake", "token")

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.WriteField("title", "Button is cut off")
	mw.WriteField("kind", "issue")
	fw, _ := mw.CreateFormFile("file", "shot.png")
	fw.Write([]byte("\x89PNG fake"))
	mw.Close()
	req := httptest.NewRequest("POST", "/api/v1/intake/"+tok, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	e.app.Router.ServeHTTP(w, req)
	if w.Code != 201 {
		t.Fatalf("submit with file: %d %s", w.Code, w.Body.String())
	}

	inbox := e.expect(e.do("GET", base+"/projects/FRM/items?triage=inbox", owner, nil), 200, "inbox").data()
	if len(inbox) != 1 {
		t.Fatalf("want one inbox item, got %d", len(inbox))
	}
	key := inbox[0].(map[string]any)["key"].(string)
	d := e.expect(e.do("GET", base+"/items/"+key, owner, nil), 200, "item")
	atts, _ := d.get("attachments").([]any)
	if len(atts) != 1 || atts[0].(map[string]any)["name"] != "shot.png" {
		t.Fatalf("screenshot should be attached: %s", d.Raw)
	}
}
