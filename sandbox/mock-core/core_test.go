package mockcore

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	sdk "github.com/bertbeck/slate_dev/sdk/go/slate-sdk"
)

// echoPlugin is a tiny test plugin: it counts status changes per item in
// storage and exposes them over one route.
type echoPlugin struct {
	host     sdk.Host
	manifest string
	shutdown bool
}

func (p *echoPlugin) ID() string         { return "echo" }
func (p *echoPlugin) Name() string       { return "Echo" }
func (p *echoPlugin) Version() string    { return "1.0.0" }
func (p *echoPlugin) SDKVersion() string { return "0.1.0" }
func (p *echoPlugin) Manifest() []byte   { return []byte(p.manifest) }
func (p *echoPlugin) Shutdown(context.Context) error {
	p.shutdown = true
	return nil
}
func (p *echoPlugin) Init(_ context.Context, h sdk.Host) error {
	p.host = h
	if err := h.Routes().Handle("GET", "/count/{key}", func(w http.ResponseWriter, r *http.Request) {
		it, err := h.Items().Get(r.Context(), r.PathValue("key"))
		if err != nil {
			sdk.WriteHostError(w, err)
			return
		}
		v, _, _ := h.Storage().Get(r.Context(), "n:"+it.Key)
		sdk.WriteJSON(w, 200, map[string]any{"key": it.Key, "count": len(v)})
	}); err != nil {
		return err
	}
	return h.Events().Subscribe(sdk.EventItemStatusChanged, func(ctx context.Context, e sdk.Event) error {
		d, _ := e.DecodeStatusChanged()
		v, _, err := h.Storage().Get(ctx, "n:"+d.ItemKey)
		if err != nil {
			return err
		}
		return h.Storage().Set(ctx, "n:"+d.ItemKey, append(v, 'x'))
	})
}

const echoManifest = `{"id":"echo","name":"Echo","version":"1.0.0","sdkVersion":"0.1.0",
 "scopes":["items:read","storage"],"events":["item.status_changed"],
 "routes":[{"method":"GET","path":"/count/{key}"}],"ui":[],"settings":[]}`

func TestSeedShape(t *testing.T) {
	d := DefaultSeed()
	if len(d.Workspaces) != 2 || len(d.Users) != 4 || len(d.Projects) != 3 || len(d.Sprints) != 2 {
		t.Fatalf("seed shape: %d ws, %d users, %d projects, %d sprints", len(d.Workspaces), len(d.Users), len(d.Projects), len(d.Sprints))
	}
	if len(d.Items) < 38 || len(d.Items) > 45 {
		t.Fatalf("items = %d, want about 40", len(d.Items))
	}
	statuses, kinds, subs := map[string]bool{}, map[string]bool{}, 0
	keys := map[string]bool{}
	for _, it := range d.Items {
		statuses[it.Status], kinds[it.Kind] = true, true
		if it.ParentKey != "" {
			subs++
		}
		if keys[it.WorkspaceID+it.Key] {
			t.Fatalf("duplicate key %s", it.Key)
		}
		keys[it.WorkspaceID+it.Key] = true
	}
	if len(statuses) != 5 || len(kinds) != 6 || subs < 5 || len(d.Comments) < 10 {
		t.Fatalf("statuses %v kinds %v subs %d comments %d", statuses, kinds, subs, len(d.Comments))
	}
	for _, u := range d.Users {
		if !strings.HasSuffix(u.Email, "@example.test") {
			t.Fatalf("non-fake email %s", u.Email)
		}
	}
	for _, it := range d.Items { // parents exist in the same workspace
		if it.ParentKey != "" && !keys[it.WorkspaceID+it.ParentKey] {
			t.Fatalf("%s has missing parent %s", it.Key, it.ParentKey)
		}
	}
}

func TestPermissions(t *testing.T) {
	c := New()
	p := &echoPlugin{manifest: echoManifest}
	if err := c.Register(p); err != nil {
		t.Fatal(err)
	}
	items := p.host.Items()
	devNW, _ := c.RequestContext(context.Background(), WorkspaceNorthwind, UserDev)
	if _, err := items.Get(devNW, "WEB-1"); !errors.Is(err, sdk.ErrNotFound) {
		t.Fatalf("member not on private WEB sees it: %v", err)
	}
	benNW, _ := c.RequestContext(context.Background(), WorkspaceNorthwind, UserBen)
	if _, err := items.Get(benNW, "WEB-1"); err != nil {
		t.Fatalf("admin cannot see WEB-1: %v", err)
	}
	devHB, _ := c.RequestContext(context.Background(), WorkspaceHarbor, UserDev)
	if _, err := items.Get(devHB, "LAB-1"); err != nil {
		t.Fatalf("guest on LAB cannot see LAB-1: %v", err)
	}
	if _, err := items.Get(devHB, "BAKE-1"); !errors.Is(err, sdk.ErrNotFound) {
		t.Fatal("workspaces must be isolated")
	}
	if _, err := c.RequestContext(context.Background(), WorkspaceHarbor, UserBen); !errors.Is(err, sdk.ErrForbidden) {
		t.Fatal("non-member must be refused")
	}
	// undeclared scope is refused and recorded as a violation
	if _, err := p.host.Members().List(benNW); !errors.Is(err, sdk.ErrNotDeclared) {
		t.Fatalf("members:read not declared, got %v", err)
	}
	if len(c.Violations("echo")) != 1 {
		t.Fatalf("violations = %v", c.Violations("echo"))
	}
	// a plugin-made caller is not trusted
	forged := sdk.WithCaller(context.Background(), sdk.Caller{UserID: UserAva, WorkspaceID: WorkspaceNorthwind, Role: "owner"})
	if _, err := items.Get(forged, "BAKE-1"); !errors.Is(err, sdk.ErrNoWorkspace) {
		t.Fatalf("forged caller accepted: %v", err)
	}
}

func TestEventsAndHTTP(t *testing.T) {
	c := New()
	p := &echoPlugin{manifest: echoManifest}
	if err := c.Register(p); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(c.Handler())
	defer srv.Close()
	do := func(method, path, token, body string) (int, map[string]any) {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		return res.StatusCode, m
	}
	if code, _ := do("GET", "/api/v1/workspaces", "", ""); code != 401 {
		t.Fatalf("no token: %d", code)
	}
	if code, m := do("GET", "/api/v1/workspaces", "sandbox-chloe", ""); code != 200 || len(m["data"].([]any)) != 2 {
		t.Fatalf("chloe workspaces: %d %v", code, m)
	}
	if code, _ := do("GET", "/api/v1/workspaces/harbor", "sandbox-ben", ""); code != 404 {
		t.Fatalf("ben is not in harbor: %d", code)
	}
	if code, _ := do("PATCH", "/api/v1/workspaces/harbor/items/LAB-2", "sandbox-dev", `{"status":"done"}`); code != 403 {
		t.Fatalf("guest edit: %d", code)
	}
	for _, s := range []string{"review", "done"} {
		if code, m := do("PATCH", "/api/v1/workspaces/northwind/items/BAKE-6", "sandbox-dev", `{"status":"`+s+`"}`); code != 200 {
			t.Fatalf("patch: %d %v", code, m)
		}
	}
	code, m := do("GET", "/api/v1/workspaces/northwind/plugins/echo/count/BAKE-6", "sandbox-dev", "")
	if code != 200 || m["count"].(float64) != 2 {
		t.Fatalf("event count: %d %v", code, m)
	}
	if code, m := do("GET", "/api/v1/workspaces/northwind/plugins", "sandbox-dev", ""); code != 200 || len(m["data"].([]any)) != 1 {
		t.Fatalf("plugins list: %d %v", code, m)
	}
	if code, _ := do("GET", "/api/v1/workspaces/northwind/plugins/echo/nope", "sandbox-dev", ""); code != 404 {
		t.Fatalf("undeclared plugin route: %d", code)
	}
	if code, m := do("POST", "/_sandbox/events", "", `{"type":"item.status_changed","workspace":"northwind","data":{"item_key":"BAKE-6","from":"done","to":"todo"}}`); code != 200 {
		t.Fatalf("fire: %d %v", code, m)
	}
	if _, m := do("GET", "/api/v1/workspaces/northwind/plugins/echo/count/BAKE-6", "sandbox-dev", ""); m["count"].(float64) != 3 {
		t.Fatalf("after fire: %v", m)
	}
	if code, m := do("POST", "/_sandbox/reset", "", ""); code != 200 || m["items"].(float64) != 42 {
		t.Fatalf("reset: %d %v", code, m)
	}
	if _, m := do("GET", "/api/v1/workspaces/northwind/plugins/echo/count/BAKE-6", "sandbox-dev", ""); m["count"].(float64) != 0 {
		t.Fatalf("reset must clear plugin storage: %v", m)
	}
	if _, m := do("GET", "/api/v1/workspaces/northwind/items/BAKE-6", "sandbox-dev", ""); m["item"].(map[string]any)["status"] != "doing" {
		t.Fatalf("reset must restore items: %v", m)
	}
	if errs := c.Shutdown(context.Background()); len(errs) != 0 || !p.shutdown {
		t.Fatalf("shutdown: %v %v", errs, p.shutdown)
	}
}

func TestRegisterRejectsMismatchedManifest(t *testing.T) {
	bad := strings.Replace(echoManifest, `"version":"1.0.0"`, `"version":"2.0.0"`, 1)
	if err := New().Register(&echoPlugin{manifest: bad}); err == nil {
		t.Fatal("expected mismatch error")
	}
}
