package timetracker

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	sdk "github.com/bertbeck/slate_dev/sdk/go/slate-sdk"
	"github.com/bertbeck/slate_dev/sdk/go/slate-sdk/sdktest"
)

const ws = "ws-1"

var (
	alice = sdk.Caller{UserID: "u-alice", Name: "Alice Example", WorkspaceID: ws, Role: sdk.RoleMember}
	bob   = sdk.Caller{UserID: "u-bob", Name: "Bob Example", WorkspaceID: ws, Role: sdk.RoleMember}
	admin = sdk.Caller{UserID: "u-admin", Name: "Ada Admin", WorkspaceID: ws, Role: sdk.RoleAdmin}
	guest = sdk.Caller{UserID: "u-guest", Name: "Gus Guest", WorkspaceID: ws, Role: sdk.RoleGuest}
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }

func setup(t *testing.T) (*sdktest.Host, *Plugin, *clock) {
	t.Helper()
	p := New()
	h, err := sdktest.New(p.Manifest())
	if err != nil {
		t.Fatal(err)
	}
	clk := &clock{t: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}
	p.Now = clk.now
	if err := p.Init(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	h.AddProject(ws, sdk.Project{ID: "p1", Key: "BAG", Name: "Bagels"})
	h.AddItem(ws, sdk.Item{ID: "i1", Key: "BAG-1", ProjectKey: "BAG", Title: "Fix oven", Status: sdk.StatusDoing})
	h.AddItem(ws, sdk.Item{ID: "i10", Key: "BAG-10", ProjectKey: "BAG", Title: "Order flour", Status: sdk.StatusTodo})
	return h, p, clk
}

func decode(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("bad json %s: %v", raw, err)
	}
	return m
}

func TestManifestMatchesPlugin(t *testing.T) {
	p := New()
	m, err := sdk.ParseManifest(p.Manifest())
	if err != nil {
		t.Fatal(err)
	}
	if m.ID != p.ID() || m.Name != p.Name() || m.Version != p.Version() || m.SDKVersion != p.SDKVersion() {
		t.Fatalf("manifest %+v does not match plugin", m)
	}
}

func TestInitRegistersRoutesAndEvents(t *testing.T) {
	h, _, _ := setup(t)
	if h.RouteCount() != 5 {
		t.Fatalf("routes = %d, want 5", h.RouteCount())
	}
	if h.Subscribers(sdk.EventItemStatusChanged) != 1 {
		t.Fatal("expected one item.status_changed subscriber")
	}
}

func TestStartStopRecordsEntry(t *testing.T) {
	h, _, clk := setup(t)
	if rec := h.Do(alice, http.MethodPost, "/items/BAG-1/start", nil); rec.Code != http.StatusCreated {
		t.Fatalf("start: %d %s", rec.Code, rec.Body)
	}
	clk.advance(25 * time.Minute)
	rec := h.Do(alice, http.MethodPost, "/items/BAG-1/stop", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("stop: %d %s", rec.Code, rec.Body)
	}
	entry := decode(t, rec.Body.Bytes())["entry"].(map[string]any)
	if entry["seconds"].(float64) != 1500 || entry["stopped_by"] != "user" {
		t.Fatalf("entry = %v", entry)
	}
	got := decode(t, h.Do(alice, http.MethodGet, "/items/BAG-1", nil).Body.Bytes())
	if got["total_seconds"].(float64) != 1500 || got["my_seconds"].(float64) != 1500 || got["running"] != nil {
		t.Fatalf("totals = %v", got)
	}
	if _, ok := got["by_member"]; ok {
		t.Fatal("members must not see the per-member breakdown")
	}
}

func TestStartingAnotherItemStopsTheFirst(t *testing.T) {
	h, _, clk := setup(t)
	h.Do(alice, http.MethodPost, "/items/BAG-1/start", nil)
	clk.advance(10 * time.Minute)
	rec := h.Do(alice, http.MethodPost, "/items/BAG-10/start", nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("start 2: %d %s", rec.Code, rec.Body)
	}
	if decode(t, rec.Body.Bytes())["stopped"] == nil {
		t.Fatal("expected the first timer to be stopped")
	}
	run := decode(t, h.Do(alice, http.MethodGet, "/me/running", nil).Body.Bytes())["running"].(map[string]any)
	if run["item_key"] != "BAG-10" {
		t.Fatalf("running = %v", run)
	}
	// BAG-1 has 10 minutes; BAG-10's prefix must not swallow BAG-1 or vice versa.
	one := decode(t, h.Do(alice, http.MethodGet, "/items/BAG-1", nil).Body.Bytes())
	ten := decode(t, h.Do(alice, http.MethodGet, "/items/BAG-10", nil).Body.Bytes())
	if one["total_seconds"].(float64) != 600 || ten["total_seconds"].(float64) != 0 {
		t.Fatalf("BAG-1 %v, BAG-10 %v", one, ten)
	}
}

func TestAutoStopWhenItemDone(t *testing.T) {
	h, _, clk := setup(t)
	h.Do(alice, http.MethodPost, "/items/BAG-1/start", nil)
	h.Do(bob, http.MethodPost, "/items/BAG-1/start", nil)
	h.Do(admin, http.MethodPost, "/items/BAG-10/start", nil)
	clk.advance(30 * time.Minute)
	if err := h.SetStatus(ws, "BAG-1", sdk.StatusDone); err != nil {
		t.Fatal(err)
	}
	for _, c := range []sdk.Caller{alice, bob} {
		if run := decode(t, h.Do(c, http.MethodGet, "/me/running", nil).Body.Bytes())["running"]; run != nil {
			t.Fatalf("%s still running: %v", c.Name, run)
		}
	}
	if run := decode(t, h.Do(admin, http.MethodGet, "/me/running", nil).Body.Bytes())["running"]; run == nil {
		t.Fatal("timer on another item must keep running")
	}
	got := decode(t, h.Do(admin, http.MethodGet, "/items/BAG-1", nil).Body.Bytes())
	if got["total_seconds"].(float64) != 3600 {
		t.Fatalf("total = %v, want 3600", got["total_seconds"])
	}
	if len(got["by_member"].([]any)) != 2 {
		t.Fatalf("by_member = %v", got["by_member"])
	}
	for _, k := range h.StorageKeys(ws) {
		if k == "runidx:BAG-1:u-alice" || k == "runidx:BAG-1:u-bob" {
			t.Fatalf("index key %s not cleaned up", k)
		}
	}
	// A non-done status change does nothing.
	if err := h.SetStatus(ws, "BAG-10", sdk.StatusReview); err != nil {
		t.Fatal(err)
	}
	if run := decode(t, h.Do(admin, http.MethodGet, "/me/running", nil).Body.Bytes())["running"]; run == nil {
		t.Fatal("review must not stop the timer")
	}
}

func TestProjectTotalsMembersSeeOnlyTheirOwn(t *testing.T) {
	h, _, clk := setup(t)
	h.Do(alice, http.MethodPost, "/items/BAG-1/start", nil)
	h.Do(bob, http.MethodPost, "/items/BAG-10/start", nil)
	clk.advance(time.Hour)
	h.Do(alice, http.MethodPost, "/items/BAG-1/stop", nil)
	clk.advance(time.Hour)
	h.Do(bob, http.MethodPost, "/items/BAG-10/stop", nil)

	mine := decode(t, h.Do(alice, http.MethodGet, "/projects/BAG/totals", nil).Body.Bytes())
	if mine["total_seconds"].(float64) != 3600 || mine["scope"] != "mine" || len(mine["by_member"].([]any)) != 1 {
		t.Fatalf("alice sees %v", mine)
	}
	all := decode(t, h.Do(admin, http.MethodGet, "/projects/BAG/totals", nil).Body.Bytes())
	if all["total_seconds"].(float64) != 3600+7200 || all["scope"] != "everyone" {
		t.Fatalf("admin sees %v", all)
	}
	top := all["by_member"].([]any)[0].(map[string]any)
	if top["user_name"] != "Bob Example" {
		t.Fatalf("expected Bob first, got %v", top)
	}
}

func TestRules(t *testing.T) {
	h, _, _ := setup(t)
	if rec := h.Do(guest, http.MethodPost, "/items/BAG-1/start", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("guest start: %d", rec.Code)
	}
	if rec := h.Do(alice, http.MethodPost, "/items/NOPE-1/start", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown item: %d", rec.Code)
	}
	if rec := h.Do(alice, http.MethodPost, "/items/BAG-1/stop", nil); rec.Code != http.StatusConflict {
		t.Fatalf("stop without timer: %d", rec.Code)
	}
	h.Do(bob, http.MethodPost, "/items/BAG-1/start", nil)
	if rec := h.Do(alice, http.MethodPost, "/items/BAG-1/stop", nil); rec.Code != http.StatusConflict {
		t.Fatalf("alice stopping bob's timer: %d", rec.Code)
	}
	h.AddItem(ws, sdk.Item{Key: "BAG-2", ProjectKey: "BAG", Status: sdk.StatusDone})
	if rec := h.Do(alice, http.MethodPost, "/items/BAG-2/start", nil); rec.Code != http.StatusConflict {
		t.Fatalf("start on done item: %d", rec.Code)
	}
	system := sdk.Caller{WorkspaceID: ws, System: true, Role: sdk.RoleAdmin}
	if rec := h.Do(system, http.MethodGet, "/me/running", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("system caller: %d", rec.Code)
	}
}

func TestEntryIsCappedBySetting(t *testing.T) {
	h, _, clk := setup(t)
	h.SetSettings(ws, map[string]any{"max_hours_per_entry": 2})
	h.Do(alice, http.MethodPost, "/items/BAG-1/start", nil)
	clk.advance(9 * time.Hour) // forgot to stop it
	entry := decode(t, h.Do(alice, http.MethodPost, "/items/BAG-1/stop", nil).Body.Bytes())["entry"].(map[string]any)
	if entry["seconds"].(float64) != 7200 || entry["capped"] != true {
		t.Fatalf("entry = %v", entry)
	}
}

func TestWorkspacesAreIsolated(t *testing.T) {
	h, _, clk := setup(t)
	h.AddProject("ws-2", sdk.Project{Key: "BAG", Name: "Other bagels"})
	h.AddItem("ws-2", sdk.Item{Key: "BAG-1", ProjectKey: "BAG", Status: sdk.StatusDoing})
	h.Do(alice, http.MethodPost, "/items/BAG-1/start", nil)
	clk.advance(time.Hour)
	h.Do(alice, http.MethodPost, "/items/BAG-1/stop", nil)
	other := sdk.Caller{UserID: "u-alice", Name: "Alice Example", WorkspaceID: "ws-2", Role: sdk.RoleAdmin}
	got := decode(t, h.Do(other, http.MethodGet, "/items/BAG-1", nil).Body.Bytes())
	if got["total_seconds"].(float64) != 0 {
		t.Fatalf("ws-2 sees ws-1 time: %v", got)
	}
}
