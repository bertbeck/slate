package app_test

import "testing"

func TestDashboardsAndIntake(t *testing.T) {
	e := newEnv(t)
	al := e.signIn(e.email("dana"))
	ws := e.expect(e.do("POST", "/workspaces", al, map[string]any{"name": "Dash " + e.run}), 201, "ws")
	base := "/workspaces/" + ws.str("slug")
	e.expect(e.do("POST", base+"/projects", al, map[string]any{"name": "Dash P", "key": "DSH"}), 201, "p")
	e.expect(e.do("POST", base+"/projects/DSH/items/quick", al, map[string]any{"text": "Overdue thing !urgent @dana 2pts due:2020-01-01"}), 201, "q1")
	e.expect(e.do("POST", base+"/projects/DSH/items/quick", al, map[string]any{"text": "Crash on save #bug !high"}), 201, "q2")
	e.expect(e.do("POST", base+"/projects/DSH/items", al, map[string]any{"title": "Launch", "kind": "goal"}), 201, "goal")

	mw := e.expect(e.do("GET", base+"/my-work", al, nil), 200, "my-work")
	for _, k := range []string{"overdue", "blocked", "in_progress", "next_up", "waiting_on_me", "in_sprint", "urgent"} {
		if _, ok := mw.Body[k].([]any); !ok {
			t.Fatalf("my-work.%s should be a list: %s", k, mw.Raw)
		}
	}
	if len(mw.Body["urgent"].([]any)) != 1 {
		t.Fatalf("want 1 urgent item: %s", mw.Raw)
	}
	if len(mw.Body["overdue"].([]any)) != 1 {
		t.Fatalf("want 1 overdue: %s", mw.Raw)
	}
	if in, ok := mw.Body["inspiration"].([]any); !ok || len(in) != 1 {
		t.Fatalf("want 1 inspiration goal: %s", mw.Raw)
	}
	if me := e.expect(e.do("GET", "/me", al, nil), 200, "me"); me.str("token") == "" {
		t.Fatalf("/me should hand back a renewed token: %s", me.Raw)
	}
	e.expect(e.do("PATCH", base+"/projects/DSH", al, map[string]any{"weekly_goal": "Ship the beta"}), 200, "weekly goal")
	wg := e.expect(e.do("GET", base+"/my-work", al, nil), 200, "my-work 2")
	if g, ok := wg.Body["weekly_goals"].([]any); !ok || len(g) != 1 || g[0].(map[string]any)["goal"] != "Ship the beta" || g[0].(map[string]any)["current"] != true {
		t.Fatalf("want this week's goal for DSH: %s", wg.Raw)
	}
	e.expect(e.do("GET", base+"/dashboard", al, nil), 200, "dashboard")
	ov := e.expect(e.do("GET", base+"/projects/DSH/overview", al, nil), 200, "overview")
	if ov.str("bugs_by_sev", "s3") != "1" || len(ov.get("goals").([]any)) != 1 {
		t.Fatalf("overview wrong: %s", ov.Raw)
	}
	e.expect(e.do("GET", base+"/calendar", al, nil), 200, "calendar")

	// intake
	en := e.expect(e.do("POST", base+"/projects/DSH/intake", al, map[string]any{"enabled": true}), 200, "enable intake")
	tok := en.str("intake", "token")
	if tok == "" {
		t.Fatalf("no intake token: %s", en.Raw)
	}
	e.expect(e.do("GET", "/intake/"+tok, "", nil), 200, "public form")
	e.expect(e.do("POST", "/intake/"+tok, "", map[string]any{"title": "Please add dark mode", "name": "Visitor"}), 201, "submit")
	e.expect(e.do("POST", "/intake/"+tok, "", map[string]any{"title": ""}), 400, "empty")
	e.expect(e.do("GET", "/intake/nope", "", nil), 404, "bad token")
	inbox := e.expect(e.do("GET", base+"/projects/DSH/items?triage=inbox", al, nil), 200, "inbox")
	if len(inbox.data()) != 1 || inbox.data()[0].(map[string]any)["source"] != "form" {
		t.Fatalf("intake item missing: %s", inbox.Raw)
	}
}

func TestDigestSend(t *testing.T) {
	e := newEnv(t)
	al := e.signIn(e.email("dig"))
	ws := e.expect(e.do("POST", "/workspaces", al, map[string]any{"name": "Digest " + e.run}), 201, "ws")
	base := "/workspaces/" + ws.str("slug")
	e.expect(e.do("POST", base+"/projects", al, map[string]any{"name": "D", "key": "DIG"}), 201, "p")
	e.expect(e.do("POST", base+"/projects/DIG/items/quick", al, map[string]any{"text": "Late thing @dig due:2020-01-01"}), 201, "q")
	e.expect(e.do("PATCH", "/me", al, map[string]any{"digest_opt_in": true}), 200, "opt in")
	r := e.expect(e.do("POST", base+"/digest/send", al, nil), 200, "send")
	if r.str("emails") != "1" {
		t.Fatalf("want 1 email: %s", r.Raw)
	}
}
