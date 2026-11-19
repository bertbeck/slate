package app_test

import (
	"strings"
	"testing"
	"time"
)

func TestJourneyCore(t *testing.T) {
	e := newEnv(t)
	alice := e.signIn(e.email("alice"))

	// --- workspace, invitations, roles -------------------------------------
	ws := e.expect(e.do("POST", "/workspaces", alice, map[string]any{"name": "Betty " + e.run}), 201, "create workspace")
	slug := ws.str("slug")
	if ws.str("role") != "owner" {
		t.Fatalf("creator should be owner, got %q", ws.str("role"))
	}
	base := "/workspaces/" + slug

	inv := e.expect(e.do("POST", base+"/invitations", alice, map[string]any{
		"emails": []string{e.email("bob"), e.email("bob"), "not-an-email"}, "role": "member"}), 201, "invite bob")
	rows := inv.data()
	if len(rows) != 2 {
		t.Fatalf("want 2 rows (bob once, one invalid), got %d", len(rows))
	}
	bobLink := rows[0].(map[string]any)["dev_link"].(string)

	// carol is a guest; she will be scoped to a project later, so invite after creating it.
	proj := e.expect(e.do("POST", base+"/projects", alice, map[string]any{"name": "Betty Agent", "key": "BAG"}), 201, "create project")
	if proj.str("key") != "BAG" {
		t.Fatalf("key = %q", proj.str("key"))
	}
	e.expect(e.do("POST", base+"/projects", alice, map[string]any{"name": "Other", "key": "BAG"}), 409, "duplicate key")
	e.expect(e.do("POST", base+"/projects", alice, map[string]any{"name": "Secret", "key": "SEC", "private": true}), 201, "private project")

	// Bob signs in and accepts; a wrong-email accept is refused.
	bob := e.signIn(e.email("bob"))
	mallory := e.signIn(e.email("mallory"))
	e.expect(e.do("POST", "/invitations/accept", mallory, map[string]any{"token": inviteToken(bobLink)}), 403, "wrong person accepts")
	prev := e.expect(e.do("GET", "/invitations/preview?token="+inviteToken(bobLink), "", nil), 200, "preview")
	if prev.str("status") != "pending" || prev.str("role") != "member" {
		t.Fatalf("preview wrong: %s", prev.Raw)
	}
	e.expect(e.do("POST", "/invitations/accept", bob, map[string]any{"token": inviteToken(bobLink)}), 200, "bob accepts")
	e.expect(e.do("POST", "/invitations/accept", bob, map[string]any{"token": inviteToken(bobLink)}), 409, "reuse invitation")
	e.expect(e.do("GET", base, mallory, nil), 404, "non-member cannot see workspace")

	members := e.expect(e.do("GET", base+"/members", alice, nil), 200, "members")
	if len(members.data()) != 2 {
		t.Fatalf("want 2 members, got %d", len(members.data()))
	}
	ginv := e.expect(e.do("POST", base+"/invitations", alice, map[string]any{
		"emails": []string{e.email("carol")}, "role": "guest", "project_ids": []string{proj.str("id")}}), 201, "invite guest")
	carolLink := ginv.data()[0].(map[string]any)["dev_link"].(string)
	carol := e.signIn(e.email("carol"))
	e.expect(e.do("POST", "/invitations/accept", carol, map[string]any{"token": inviteToken(carolLink)}), 200, "carol accepts")

	// Members cannot invite or create projects; the private project is invisible to bob.
	e.expect(e.do("POST", base+"/invitations", bob, map[string]any{"emails": []string{"x@y.zz"}}), 403, "member invites")
	e.expect(e.do("POST", base+"/projects", bob, map[string]any{"name": "Bob's"}), 403, "member creates project")
	if got := len(e.expect(e.do("GET", base+"/projects", bob, nil), 200, "bob projects").data()); got != 1 {
		t.Fatalf("bob should see 1 project, sees %d", got)
	}
	if got := len(e.expect(e.do("GET", base+"/projects", carol, nil), 200, "carol projects").data()); got != 1 {
		t.Fatalf("carol should see 1 project, sees %d", got)
	}
	e.expect(e.do("GET", base+"/projects/SEC", bob, nil), 404, "private project hidden")

	// --- items ------------------------------------------------------------
	q := e.expect(e.do("POST", base+"/projects/BAG/items/quick", alice, map[string]any{
		"text": "Fix login redirect #bug !high @bob 3pts +auth"}), 201, "quick add")
	if q.str("item", "key") != "BAG-1" || q.str("item", "kind") != "bug" || q.str("item", "priority") != "high" ||
		q.str("item", "points") != "3" || q.str("item", "assignee", "name") == "" || q.str("item", "status") != "backlog" {
		t.Fatalf("quick add wrong: %s", q.Raw)
	}
	prev2 := e.expect(e.do("POST", base+"/projects/BAG/items/quick", alice, map[string]any{"text": "Nope @ghost ~sprint", "dry_run": true}), 200, "dry run")
	if len(prev2.get("unresolved").([]any)) != 2 {
		t.Fatalf("expected 2 unresolved: %s", prev2.Raw)
	}
	e.expect(e.do("POST", base+"/projects/BAG/items", alice, map[string]any{"title": "Bad points", "points": 4}), 400, "points off the fibonacci scale")
	_ = e.expect(e.do("POST", base+"/projects/BAG/items", alice, map[string]any{"title": "Write onboarding copy", "points": 5, "labels": []string{"docs"}}), 201, "create task")
	t2 := e.expect(e.do("POST", base+"/projects/BAG/items", alice, map[string]any{"title": "Add dark mode", "points": 8, "kind": "feature"}), 201, "feature")
	sub := e.expect(e.do("POST", base+"/projects/BAG/items", alice, map[string]any{"title": "Dark mode: charts", "parent_key": "BAG-3", "points": 2}), 201, "sub-item")
	e.expect(e.do("POST", base+"/projects/BAG/items", alice, map[string]any{"title": "too deep", "parent_key": sub.str("key")}), 400, "second nesting level")
	if t2.str("key") != "BAG-3" || sub.str("parent_key") != "BAG-3" {
		t.Fatalf("keys/parents wrong: %s / %s", t2.Raw, sub.Raw)
	}

	// guests: suggestions/issues only; bob (member) can edit.
	e.expect(e.do("POST", base+"/projects/BAG/items", carol, map[string]any{"title": "Guest task"}), 403, "guest creates task")
	sug := e.expect(e.do("POST", base+"/projects/BAG/items", carol, map[string]any{"title": "Please add CSV export", "kind": "suggestion"}), 201, "guest suggestion")
	if sug.str("triage") != "inbox" {
		t.Fatalf("suggestion should land in the inbox: %s", sug.Raw)
	}
	e.expect(e.do("PATCH", base+"/items/BAG-1", carol, map[string]any{"title": "hax"}), 403, "guest edits")
	e.expect(e.do("PATCH", base+"/items/BAG-1", bob, map[string]any{"status": "doing", "blocked": true, "blocked_reason": "waiting on API"}), 200, "bob edits")

	// default list hides the inbox; the inbox shows it; votes carry over after accept.
	if got := len(e.expect(e.do("GET", base+"/projects/BAG/items", alice, nil), 200, "list").data()); got != 4 {
		t.Fatalf("list should hold 4 items (bug, task, feature, sub-item), got %d", got)
	}
	if got := len(e.expect(e.do("GET", base+"/projects/BAG/items?triage=inbox", alice, nil), 200, "inbox").data()); got != 1 {
		t.Fatalf("inbox should hold 1, got %d", got)
	}
	e.expect(e.do("POST", base+"/items/"+sug.str("key")+"/vote", bob, nil), 200, "vote")
	e.expect(e.do("POST", base+"/items/"+sug.str("key")+"/vote", bob, nil), 200, "vote again is idempotent")
	acc := e.expect(e.do("POST", base+"/items/"+sug.str("key")+"/triage", alice, map[string]any{"action": "accept"}), 200, "accept")
	if acc.str("kind") != "feature" || acc.str("triage") != "none" || acc.str("votes") != "1" {
		t.Fatalf("accepted suggestion wrong: %s", acc.Raw)
	}
	e.expect(e.do("POST", base+"/items/"+sug.str("key")+"/triage", alice, map[string]any{"action": "accept"}), 409, "double triage")

	// board move with index; activity trail; comment + mention → notification.
	e.expect(e.do("POST", base+"/items/BAG-2/move", bob, map[string]any{"status": "doing", "index": 0}), 200, "move")
	c := e.expect(e.do("POST", base+"/items/BAG-2/comments", alice, map[string]any{"body": "Looks good @bob — please review"}), 201, "comment")
	_ = c
	n := e.expect(e.do("GET", "/me/notifications?unread=true", bob, nil), 200, "bob notifications")
	foundMention := false
	for _, x := range n.data() {
		if x.(map[string]any)["kind"] == "mention" {
			foundMention = true
		}
	}
	if !foundMention {
		t.Fatalf("bob should have a mention notification: %s", n.Raw)
	}
	up := e.upload(base+"/items/BAG-2/attachments", alice, "shot.png", []byte("\x89PNG fake"))
	if up.Code != 201 {
		t.Fatalf("upload: %d %s", up.Code, up.Raw)
	}
	if rec := e.rawGet(up.str("url")); rec.Code != 200 || !strings.Contains(rec.Body.String(), "PNG") {
		t.Fatalf("signed file url failed: %d", rec.Code)
	}
	if rec := e.rawGet(strings.Replace(up.str("url"), "sig=", "sig=00", 1)); rec.Code != 401 {
		t.Fatalf("tampered signature should be refused, got %d", rec.Code)
	}
	if bad := e.upload(base+"/items/BAG-2/attachments", alice, "evil.exe", []byte("MZ")); bad.Code != 400 {
		t.Fatalf("exe upload should be refused, got %d", bad.Code)
	}
}

func TestJourneySprints(t *testing.T) {
	e := newEnv(t)
	alice := e.signIn(e.email("sally"))
	ws := e.expect(e.do("POST", "/workspaces", alice, map[string]any{"name": "Sprinty " + e.run}), 201, "ws")
	base := "/workspaces/" + ws.str("slug")
	e.expect(e.do("POST", base+"/projects", alice, map[string]any{"name": "Sprint Project", "key": "SPR"}), 201, "project")

	mk := func(title string, pts int) string {
		return e.expect(e.do("POST", base+"/projects/SPR/items", alice, map[string]any{"title": title, "points": pts}), 201, title).str("key")
	}
	a, b, c := mk("alpha", 3), mk("beta", 2), mk("gamma", 3)
	if a != "SPR-1" || c != "SPR-3" {
		t.Fatalf("keys %s %s", a, c)
	}

	sp := e.expect(e.do("POST", base+"/projects/SPR/sprints", alice, map[string]any{"goal": "Ship the thing", "days": 10}), 201, "create sprint")
	if sp.str("name") != "Sprint 1" || sp.str("days") != "10" || sp.str("state") != "planned" {
		t.Fatalf("sprint wrong: %s", sp.Raw)
	}
	id := sp.str("id")
	// plan: three items → sprint (bulk)
	e.expect(e.do("POST", base+"/projects/SPR/items/bulk", alice, map[string]any{"keys": []string{a, b, c}, "patch": map[string]any{"sprint_id": id}}), 200, "bulk to sprint")

	// a second sprint cannot start while one is active
	started := e.expect(e.do("POST", base+"/sprints/"+id+"/start", alice, nil), 200, "start")
	if started.str("state") != "active" || started.str("planned_points") != "8" {
		t.Fatalf("start snapshot wrong: %s", started.Raw)
	}
	sp2 := e.expect(e.do("POST", base+"/projects/SPR/sprints", alice, map[string]any{"days": 10}), 201, "second sprint")
	if code := e.do("POST", base+"/sprints/"+sp2.str("id")+"/start", alice, nil); code.Code != 409 || code.str("error", "code") != "sprint_active" {
		t.Fatalf("second active sprint should be refused: %d %s", code.Code, code.Raw)
	}

	// finish one item → burndown drops; progress is points-based
	e.expect(e.do("PATCH", base+"/items/"+a, alice, map[string]any{"status": "done"}), 200, "done")
	det := e.expect(e.do("GET", base+"/sprints/"+id, alice, nil), 200, "sprint detail")
	if det.str("progress", "basis") != "points" || det.str("totals", "done_points") != "3" || len(det.get("items").([]any)) != 3 {
		t.Fatalf("sprint detail wrong: %s", det.Raw)
	}
	bd := det.get("burndown").([]any)
	if len(bd) != 11 {
		t.Fatalf("10-day sprint should have 11 burndown points, got %d", len(bd))
	}
	if first := bd[0].(map[string]any); first["remaining"].(float64) != 8 {
		t.Fatalf("day 0 remaining should be 8: %v", first)
	}

	// close: carry one item to the next sprint, one to the backlog
	res := e.expect(e.do("POST", base+"/sprints/"+id+"/close", alice, map[string]any{"carry": "next", "per_item": map[string]string{c: "backlog"}}), 200, "close")
	if res.str("moved_to_next") != "1" || res.str("moved_to_backlog") != "1" || res.str("sprint", "state") != "closed" ||
		res.str("sprint", "completed_points") != "3" {
		t.Fatalf("close result wrong: %s", res.Raw)
	}
	// the pre-created planned sprint is reused as "next"
	if res.str("next_sprint", "id") != sp2.str("id") {
		t.Fatalf("expected the planned sprint to be reused: %s", res.Raw)
	}
	vel := e.expect(e.do("GET", base+"/projects/SPR/velocity", alice, nil), 200, "velocity")
	if len(vel.data()) != 1 || vel.str("average") != "3" {
		t.Fatalf("velocity wrong: %s", vel.Raw)
	}
	inNext := e.expect(e.do("GET", base+"/projects/SPR/items?sprint="+sp2.str("id"), alice, nil), 200, "items in next")
	if len(inNext.data()) != 1 {
		t.Fatalf("next sprint should hold 1 item: %s", inNext.Raw)
	}
	_ = time.Now
}

func TestJourneyTokens(t *testing.T) {
	e := newEnv(t)
	alice := e.signIn(e.email("tina"))
	ws := e.expect(e.do("POST", "/workspaces", alice, map[string]any{"name": "Tokens " + e.run}), 201, "ws")
	base := "/workspaces/" + ws.str("slug")
	e.expect(e.do("POST", base+"/projects", alice, map[string]any{"name": "Tok", "key": "TOK"}), 201, "project")

	rw := e.expect(e.do("POST", base+"/tokens", alice, map[string]any{"name": "claude", "scope": "read_write"}), 201, "rw token").str("token")
	ro := e.expect(e.do("POST", base+"/tokens", alice, map[string]any{"name": "viewer", "scope": "read"}), 201, "ro token").str("token")
	if !strings.HasPrefix(rw, "slate_") {
		t.Fatalf("token prefix: %q", rw)
	}
	it := e.expect(e.do("POST", base+"/projects/TOK/items", rw, map[string]any{"title": "From an AI tool"}), 201, "create via token")
	if it.str("source") != "api" {
		t.Fatalf("source should be api: %s", it.Raw)
	}
	e.expect(e.do("GET", base+"/projects/TOK/items", ro, nil), 200, "read via token")
	e.expect(e.do("POST", base+"/projects/TOK/items", ro, map[string]any{"title": "nope"}), 403, "read-only token writes")
	ag := e.expect(e.do("POST", base+"/tokens", alice, map[string]any{"name": "standup-agent", "scope": "agent"}), 201, "agent token").str("token")
	e.expect(e.do("GET", base+"/projects/TOK/items", ag, nil), 200, "agent token reads")
	e.expect(e.do("POST", base+"/projects/TOK/items", ag, map[string]any{"title": "nope"}), 403, "agent token cannot write until Phase 8b")
	e.expect(e.do("POST", base+"/tokens", alice, map[string]any{"name": "bad scope", "scope": "root"}), 400, "unknown scope")
	e.expect(e.do("POST", base+"/tokens", rw, map[string]any{"name": "escalate"}), 403, "tokens cannot mint tokens")
	det := e.expect(e.do("GET", base+"/items/TOK-1", alice, nil), 200, "detail")
	found := false
	for _, a := range det.get("activity").([]any) {
		if strings.Contains(a.(map[string]any)["actor"].(string), "via token 'claude'") {
			found = true
		}
	}
	if !found {
		t.Fatalf("activity should name the token: %s", det.Raw)
	}
	other := e.signIn(e.email("other"))
	ws2 := e.expect(e.do("POST", "/workspaces", other, map[string]any{"name": "Other " + e.run}), 201, "ws2")
	e.expect(e.do("GET", "/workspaces/"+ws2.str("slug")+"/projects", rw, nil), 404, "token from another workspace")
	e.expect(e.do("DELETE", base+"/tokens/"+e.do("GET", base+"/tokens", alice, nil).data()[0].(map[string]any)["id"].(string), alice, nil), 204, "revoke")
}
