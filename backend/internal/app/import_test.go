package app_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func (e *env) importCSV(path, token string, data []byte, dry bool) resp {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "x.csv")
	fw.Write(data)
	if !dry {
		mw.WriteField("dry_run", "false")
	}
	mw.Close()
	req := httptest.NewRequest("POST", "/api/v1"+path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	e.app.Router.ServeHTTP(w, req)
	out := resp{Code: w.Code, Raw: w.Body.Bytes()}
	_ = json.Unmarshal(w.Body.Bytes(), &out.Body)
	return out
}

func TestJiraImportExport(t *testing.T) {
	e := newEnv(t)
	tok := e.signIn(e.email("jules"))
	ws := e.expect(e.do("POST", "/workspaces", tok, map[string]any{"name": "Jira " + e.run}), 201, "ws")
	base := "/workspaces/" + ws.str("slug")
	e.expect(e.do("POST", base+"/projects", tok, map[string]any{"name": "Madison", "key": "MAD"}), 201, "p")

	data, err := os.ReadFile("../../testdata/jira-sample.csv")
	if err != nil {
		t.Fatal(err)
	}
	dry := e.expect(e.importCSV(base+"/projects/MAD/import", tok, data, true), 200, "dry run")
	if dry.str("rows") != "20" || dry.str("counts", "sprints") != "2" || dry.str("counts", "kind_goal") != "1" {
		t.Fatalf("dry-run report wrong: %s", dry.Raw)
	}
	if len(dry.get("unknown_statuses").([]any)) != 1 || len(dry.get("unknown_types").([]any)) != 1 {
		t.Fatalf("expected On Hold and Spike flagged: %s", dry.Raw)
	}
	if n := len(e.expect(e.do("GET", base+"/projects/MAD/items", tok, nil), 200, "list").data()); n != 0 {
		t.Fatalf("dry run must not write, found %d items", n)
	}
	done := e.expect(e.importCSV(base+"/projects/MAD/import", tok, data, false), 200, "import")
	if done.str("counts", "created") != "20" || done.str("counts", "sprints_created") != "2" {
		t.Fatalf("import counts wrong: %s", done.Raw)
	}
	// re-import is an upsert, not duplicates
	again := e.expect(e.importCSV(base+"/projects/MAD/import", tok, data, false), 200, "re-import")
	if again.str("counts", "created") != "" || again.str("counts", "updated") != "20" {
		t.Fatalf("re-import should update: %s", again.Raw)
	}
	list := e.expect(e.do("GET", base+"/projects/MAD/items?page_size=100", tok, nil), 200, "list")
	if len(list.data()) != 20 {
		t.Fatalf("want 20 items, got %d", len(list.data()))
	}
	// parent link + conversions
	var bug map[string]any
	for _, x := range list.data() {
		m := x.(map[string]any)
		if m["jira_key"] == "MAD-6" {
			bug = m
		}
	}
	det := e.expect(e.do("GET", base+"/items/"+bug["key"].(string), tok, nil), 200, "bug")
	if det.str("kind") != "bug" || det.str("priority") != "urgent" || det.str("status") != "done" ||
		!strings.Contains(det.str("description"), "### Steps") || !strings.Contains(det.str("description"), "1. Open the app") {
		t.Fatalf("bug conversion wrong: %s", det.Raw)
	}
	if len(det.get("comments").([]any)) != 2 {
		t.Fatalf("expected 2 comments: %s", det.Raw)
	}

	// export CSV → import into a second project; counts must match
	req := httptest.NewRequest("GET", "/api/v1"+base+"/projects/MAD/export.csv", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	e.app.Router.ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Issue key") {
		t.Fatalf("export failed: %d", w.Code)
	}
	e.expect(e.do("POST", base+"/projects", tok, map[string]any{"name": "Madison Copy", "key": "MAD2"}), 201, "p2")
	d2 := e.expect(e.importCSV(base+"/projects/MAD2/import", tok, w.Body.Bytes(), true), 200, "dry p2")
	if d2.str("rows") != "20" || d2.str("counts", "sprints") != "2" {
		t.Fatalf("round-trip dry-run wrong: %s", d2.Raw)
	}
	e.expect(e.importCSV(base+"/projects/MAD2/import", tok, w.Body.Bytes(), false), 200, "import p2")
	l2 := e.expect(e.do("GET", base+"/projects/MAD2/items?page_size=100", tok, nil), 200, "list p2")
	if len(l2.data()) != 20 {
		t.Fatalf("round trip lost items: %d", len(l2.data()))
	}
	for _, p := range []string{"export.json", "export.md"} {
		r := httptest.NewRequest("GET", "/api/v1"+base+"/projects/MAD/"+p, nil)
		r.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		e.app.Router.ServeHTTP(rec, r)
		if rec.Code != 200 || rec.Body.Len() < 100 {
			t.Fatalf("%s failed: %d", p, rec.Code)
		}
	}
}
