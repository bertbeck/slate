package app_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"slate/internal/plugins"
)

// TestPluginContractsAgainstRealCore runs every compiled-in plugin against the
// real core (real auth, permissions, database and event bus):
//
//   - every declared route answers without a 5xx, as owner, member and guest,
//     and a 2xx is JSON;
//   - real item, comment and sprint changes deliver events without handler
//     errors or panics;
//   - the plugin never uses a scope, event or route its plugin.json does not declare.
//
// CI links plugins from slate_dev into the build (scripts/link-plugin.sh), so
// this checks outside plugins against the real core, not just the mock.
func TestPluginContractsAgainstRealCore(t *testing.T) {
	for id := range plugins.Available() {
		id := id
		t.Run(id, func(t *testing.T) {
			e := newPluginEnvWith(t, []string{id})
			reg := e.app.Plugins
			if reg == nil || len(reg.IDs()) != 1 {
				t.Fatalf("plugin %s did not load (see the log for its manifest or Init error)", id)
			}
			m := reg.Manifest(id)

			owner := e.signIn(e.email("owner"))
			ws := e.expect(e.do("POST", "/workspaces", owner, map[string]any{"name": "Contract " + id + " " + e.run}), 201, "workspace")
			base := "/workspaces/" + ws.str("slug")
			proj := e.expect(e.do("POST", base+"/projects", owner, map[string]any{"name": "Contract", "key": "CT"}), 201, "project")
			item := e.expect(e.do("POST", base+"/projects/CT/items", owner, map[string]any{"title": "Contract item"}), 201, "item").str("key")
			other := e.expect(e.do("POST", base+"/projects/CT/items", owner, map[string]any{"title": "Second item"}), 201, "item 2").str("key")

			inv := e.expect(e.do("POST", base+"/invitations", owner, map[string]any{"emails": []string{e.email("member")}, "role": "member"}), 201, "invite member")
			member := e.signIn(e.email("member"))
			e.expect(e.do("POST", "/invitations/accept", member, map[string]any{"token": inviteToken(inv.data()[0].(map[string]any)["dev_link"].(string))}), 200, "member accepts")
			ginv := e.expect(e.do("POST", base+"/invitations", owner, map[string]any{"emails": []string{e.email("guest")}, "role": "guest", "project_ids": []string{proj.str("id")}}), 201, "invite guest")
			guest := e.signIn(e.email("guest"))
			e.expect(e.do("POST", "/invitations/accept", guest, map[string]any{"token": inviteToken(ginv.data()[0].(map[string]any)["dev_link"].(string))}), 200, "guest accepts")

			// Routes, as three roles.
			for _, who := range []struct{ name, token string }{{"owner", owner}, {"member", member}, {"guest", guest}} {
				for _, r := range m.Routes {
					path := fillRoute(r.Path, item, "CT")
					res := e.do(r.Method, base+"/plugins/"+id+path, who.token, map[string]any{})
					if res.Code >= 500 {
						t.Errorf("%s %s as %s: HTTP %d %s", r.Method, path, who.name, res.Code, res.Raw)
					}
					if res.Code < 300 && len(res.Raw) > 0 && res.Body == nil && strings.TrimSpace(string(res.Raw)) != "null" {
						t.Errorf("%s %s as %s: a success response must be a JSON object, got %q", r.Method, path, who.name, truncate(string(res.Raw), 120))
					}
				}
			}

			// Real changes that produce every event type.
			e.expect(e.do("PATCH", base+"/items/"+other, member, map[string]any{"status": "doing"}), 200, "status → doing")
			e.expect(e.do("PATCH", base+"/items/"+other, member, map[string]any{"status": "done"}), 200, "status → done")
			e.expect(e.do("POST", base+"/items/"+item+"/comments", member, map[string]any{"body": "contract comment"}), 201, "comment")
			e.expect(e.do("POST", base+"/projects/CT/items", owner, map[string]any{"title": "Third item"}), 201, "item 3")
			today := time.Now().UTC().Format("2006-01-02")
			sp := e.expect(e.do("POST", base+"/projects/CT/sprints", owner, map[string]any{"start_date": today, "days": 14}), 201, "sprint")
			e.expect(e.do("POST", base+"/sprints/"+sp.str("id")+"/start", owner, nil), 200, "start sprint")
			e.expect(e.do("POST", base+"/sprints/"+sp.str("id")+"/close", owner, map[string]any{"carry": "backlog"}), 200, "close sprint")
			if !e.app.Events.Wait(10 * time.Second) {
				t.Fatal("events were not delivered within 10s")
			}

			for _, p := range reg.Problems(id) {
				t.Error(p)
			}
		})
	}
}

var routeParam = regexp.MustCompile(`\{([a-zA-Z_][a-zA-Z0-9_]*)(\.\.\.)?\}`)

// fillRoute replaces {params}: an item key after /items/, a project key after /projects/.
func fillRoute(pattern, item, project string) string {
	return routeParam.ReplaceAllStringFunc(pattern, func(m string) string {
		before := pattern[:strings.Index(pattern, m)]
		switch name := routeParam.FindStringSubmatch(m)[1]; {
		case strings.HasSuffix(before, "/projects/") || name == "project":
			return project
		case strings.HasSuffix(before, "/items/") || name == "key" || name == "item":
			return item
		}
		return "x"
	})
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return fmt.Sprintf("%s…", s[:n])
}
