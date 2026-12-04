package app_test

import (
	"fmt"
	"os"
	"testing"
	"time"

	"slate/internal/app"
	"slate/internal/config"
	"slate/internal/database"
	"slate/internal/mail"
)

// newPluginEnv is newEnv with the Time Tracker plugin switched on (PLUGINS=time-tracker).
func newPluginEnv(t *testing.T) *env { return newPluginEnvWith(t, []string{"time-tracker"}) }

// newPluginEnvWith is newEnv with the given plugins switched on (the PLUGINS list).
func newPluginEnvWith(t *testing.T, ids []string) *env {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	cfg := &config.Config{Port: "0", Env: "development", DatabaseURL: dsn, JWTSecret: "test-secret", AppBaseURL: "http://app.test",
		CORSOrigins: []string{"*"}, MailProvider: "log", AttachmentsDir: t.TempDir(), Plugins: ids}
	db, err := database.Connect(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := database.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	a := app.New(cfg, db, &mail.LogMailer{})
	t.Cleanup(a.StopBackground)
	return &env{t: t, app: a, run: fmt.Sprintf("%d", time.Now().UnixNano()%1e9)}
}

func TestPluginsOffByDefault(t *testing.T) {
	e := newEnv(t)
	alice := e.signIn(e.email("alice"))
	ws := e.expect(e.do("POST", "/workspaces", alice, map[string]any{"name": "NoPlugins " + e.run}), 201, "create workspace")
	e.expect(e.do("GET", "/workspaces/"+ws.str("slug")+"/plugins", alice, nil), 404, "plugin routes absent when PLUGINS is empty")
}

func TestTimeTrackerEndToEnd(t *testing.T) {
	e := newPluginEnv(t)
	alice := e.signIn(e.email("alice"))
	ws := e.expect(e.do("POST", "/workspaces", alice, map[string]any{"name": "Plugins " + e.run}), 201, "create workspace")
	base := "/workspaces/" + ws.str("slug")
	tt := base + "/plugins/time-tracker"
	e.expect(e.do("POST", base+"/projects", alice, map[string]any{"name": "Bagels", "key": "BAG"}), 201, "create project")
	one := e.expect(e.do("POST", base+"/projects/BAG/items", alice, map[string]any{"title": "Fix the oven"}), 201, "item 1").str("key")
	two := e.expect(e.do("POST", base+"/projects/BAG/items", alice, map[string]any{"title": "Order flour"}), 201, "item 2").str("key")

	// bob joins as a member
	inv := e.expect(e.do("POST", base+"/invitations", alice, map[string]any{"emails": []string{e.email("bob")}, "role": "member"}), 201, "invite bob")
	bob := e.signIn(e.email("bob"))
	e.expect(e.do("POST", "/invitations/accept", bob, map[string]any{"token": inviteToken(inv.data()[0].(map[string]any)["dev_link"].(string))}), 200, "bob accepts")

	// discovery
	list := e.expect(e.do("GET", base+"/plugins", bob, nil), 200, "list plugins")
	if len(list.data()) != 1 || list.data()[0].(map[string]any)["id"] != "time-tracker" {
		t.Fatalf("plugins = %s", list.Raw)
	}
	e.expect(e.do("GET", base+"/plugins", "", nil), 401, "plugins need sign-in")
	e.expect(e.do("GET", base+"/plugins/nope/x", alice, nil), 404, "unknown plugin")
	e.expect(e.do("GET", tt+"/not-declared", alice, nil), 404, "undeclared route")

	// start, see it running, auto-stop when the item is done
	e.expect(e.do("POST", tt+"/items/"+one+"/start", alice, nil), 201, "alice starts")
	if got := e.expect(e.do("GET", tt+"/me/running", alice, nil), 200, "running").str("running", "item_key"); got != one {
		t.Fatalf("running item = %q", got)
	}
	e.expect(e.do("PATCH", base+"/items/"+one, alice, map[string]any{"status": "done"}), 200, "move to done")
	deadline := time.Now().Add(5 * time.Second)
	for {
		r := e.expect(e.do("GET", tt+"/me/running", alice, nil), 200, "running after done")
		if r.get("running") == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("timer was not auto-stopped: %s", r.Raw)
		}
		time.Sleep(50 * time.Millisecond)
	}
	item := e.expect(e.do("GET", tt+"/items/"+one, alice, nil), 200, "item totals")
	if item.get("by_member") == nil {
		t.Fatalf("owner should see by_member: %s", item.Raw)
	}
	e.expect(e.do("POST", tt+"/items/"+one+"/start", alice, nil), 409, "cannot start on a done item")

	// bob tracks his own time; members see only their own totals
	e.expect(e.do("POST", tt+"/items/"+two+"/start", bob, nil), 201, "bob starts")
	e.expect(e.do("POST", tt+"/items/"+two+"/stop", alice, nil), 409, "alice cannot stop bob's timer")
	e.expect(e.do("POST", tt+"/items/"+two+"/stop", bob, nil), 200, "bob stops")
	if s := e.expect(e.do("GET", tt+"/projects/BAG/totals", bob, nil), 200, "bob totals").str("scope"); s != "mine" {
		t.Fatalf("bob scope = %q", s)
	}
	if s := e.expect(e.do("GET", tt+"/projects/BAG/totals", alice, nil), 200, "alice totals").str("scope"); s != "everyone" {
		t.Fatalf("alice scope = %q", s)
	}

	// settings: schema + defaults, admin-only, validated against the manifest
	set := e.expect(e.do("GET", tt+"/_settings", bob, nil), 200, "read settings")
	if v := set.get("values", "max_hours_per_entry"); v != float64(12) {
		t.Fatalf("default = %v", v)
	}
	e.expect(e.do("PUT", tt+"/_settings", bob, map[string]any{"max_hours_per_entry": 3}), 403, "member cannot change settings")
	e.expect(e.do("PUT", tt+"/_settings", alice, map[string]any{"max_hours_per_entry": "lots"}), 400, "wrong type")
	e.expect(e.do("PUT", tt+"/_settings", alice, map[string]any{"color": "red"}), 400, "unknown setting")
	if v := e.expect(e.do("PUT", tt+"/_settings", alice, map[string]any{"max_hours_per_entry": 3}), 200, "admin saves").get("values", "max_hours_per_entry"); v != float64(3) {
		t.Fatalf("saved = %v", v)
	}

	// storage is per workspace: another workspace sees nothing
	ws2 := e.expect(e.do("POST", "/workspaces", alice, map[string]any{"name": "Other " + e.run}), 201, "second workspace")
	base2 := "/workspaces/" + ws2.str("slug")
	e.expect(e.do("POST", base2+"/projects", alice, map[string]any{"name": "Bagels 2", "key": "BAG"}), 201, "project in ws2")
	if tot := e.expect(e.do("GET", base2+"/plugins/time-tracker/projects/BAG/totals", alice, nil), 200, "ws2 totals").get("total_seconds"); tot != float64(0) {
		t.Fatalf("ws2 sees ws1 time: %v", tot)
	}
}
