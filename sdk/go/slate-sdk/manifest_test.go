package slatesdk

import (
	"strings"
	"testing"
)

const goodManifest = `{
  "id": "demo", "name": "Demo", "version": "1.0.0", "sdkVersion": "0.1.0",
  "scopes": ["items:read", "storage", "settings:read"],
  "events": ["item.status_changed"],
  "routes": [{"method": "GET", "path": "/hello/{name}"}],
  "ui": [{"slot": "project.tab", "id": "demo-tab", "label": "Demo"}],
  "settings": [{"key": "greeting", "type": "string", "label": "Greeting", "default": "hi"}]
}`

func TestParseManifestOK(t *testing.T) {
	m, err := ParseManifest([]byte(goodManifest))
	if err != nil {
		t.Fatal(err)
	}
	if !m.HasScope(ScopeStorage) || !m.HasEvent(EventItemStatusChanged) || !m.HasRoute("GET", "/hello/{name}") {
		t.Fatalf("declared things not found: %+v", m)
	}
	if m.HasRoute("POST", "/hello/{name}") || m.HasScope(ScopeMembersRead) {
		t.Fatal("undeclared things reported as declared")
	}
}

func TestParseManifestRejects(t *testing.T) {
	cases := map[string]string{
		"unknown field":  `{"id":"demo","name":"D","version":"1.0.0","sdkVersion":"0.1.0","extra":1}`,
		"bad id":         `{"id":"Demo!","name":"D","version":"1.0.0","sdkVersion":"0.1.0"}`,
		"unknown scope":  `{"id":"demo","name":"D","version":"1.0.0","sdkVersion":"0.1.0","scopes":["db:write"]}`,
		"unknown event":  `{"id":"demo","name":"D","version":"1.0.0","sdkVersion":"0.1.0","events":["user.deleted"]}`,
		"bad route":      `{"id":"demo","name":"D","version":"1.0.0","sdkVersion":"0.1.0","routes":[{"method":"GET","path":"../x"}]}`,
		"bad method":     `{"id":"demo","name":"D","version":"1.0.0","sdkVersion":"0.1.0","routes":[{"method":"TRACE","path":"/x"}]}`,
		"unknown slot":   `{"id":"demo","name":"D","version":"1.0.0","sdkVersion":"0.1.0","ui":[{"slot":"header","id":"x1"}]}`,
		"settings scope": `{"id":"demo","name":"D","version":"1.0.0","sdkVersion":"0.1.0","settings":[{"key":"a","type":"bool","label":"A"}]}`,
		"newer sdk":      `{"id":"demo","name":"D","version":"1.0.0","sdkVersion":"0.1.9"}`,
		"other minor":    `{"id":"demo","name":"D","version":"1.0.0","sdkVersion":"0.2.0"}`,
	}
	for name, raw := range cases {
		if _, err := ParseManifest([]byte(raw)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestCheckSDKCompatible(t *testing.T) {
	if err := CheckSDKCompatible("0.1.0"); err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"1.0.0", "0.2.0", "0.1.1", "x"} {
		if err := CheckSDKCompatible(v); err == nil {
			t.Errorf("%s: expected incompatible", v)
		}
	}
}

func TestEventRoundTrip(t *testing.T) {
	e, err := NewEvent(EventItemStatusChanged, "ws1", StatusChangedData{ItemKey: "A-1", From: "doing", To: "done"})
	if err != nil {
		t.Fatal(err)
	}
	d, err := e.DecodeStatusChanged()
	if err != nil || d.ItemKey != "A-1" || d.To != "done" {
		t.Fatalf("got %+v, %v", d, err)
	}
	if !strings.Contains(string(e.Data), `"from":"doing"`) {
		t.Fatalf("payload: %s", e.Data)
	}
}
