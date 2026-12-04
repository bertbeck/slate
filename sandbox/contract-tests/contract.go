// Package contract is the Slate plugin contract test suite. Any plugin can run
// it to check it follows the SDK rules before it is reviewed for Slate:
//
//	func TestContract(t *testing.T) {
//	    contract.Run(t, func() slatesdk.Plugin { return myplugin.New() }, contract.Options{
//	        SourceDir: "..", // the plugin's Go module
//	        FlutterDir: "../flutter", // optional
//	    })
//	}
//
// It runs the plugin against the mock core (sandbox/mock-core) with seed data.
package contract

import (
	"context"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	mockcore "github.com/bertbeck/slate_dev/sandbox/mock-core"
	sdk "github.com/bertbeck/slate_dev/sdk/go/slate-sdk"
)

// SDKModule is the only non-standard-library Go import a plugin may use.
const SDKModule = "github.com/bertbeck/slate_dev/sdk/go/slate-sdk"

// Options configures Run.
type Options struct {
	// SourceDir is the plugin's Go module directory, scanned for forbidden
	// imports. Nested modules (directories with their own go.mod) are skipped.
	SourceDir string
	// FlutterDir is the plugin's Flutter package directory (optional), scanned
	// for imports of Slate app code and for dependencies other than flutter
	// and slate_sdk.
	FlutterDir string
	// PathValues fills route parameters for the smoke requests, e.g.
	// {"key": "BAKE-2"}. Unset parameters get a value from the seed: an item
	// key for {key}/{item} under /items/, a project key under /projects/.
	PathValues map[string]string
	// ShutdownTimeout bounds Shutdown (default 5s).
	ShutdownTimeout time.Duration
}

// Result is the outcome of one contract check.
type Result struct {
	Name     string   // what was checked
	Problems []string // empty means the check passed
	Notes    []string // advice that does not fail the check
}

// Run runs every contract check as a subtest of t.
func Run(t *testing.T, newPlugin func() sdk.Plugin, opts Options) {
	t.Helper()
	for _, r := range Check(newPlugin, opts) {
		r := r
		t.Run(r.Name, func(t *testing.T) {
			for _, n := range r.Notes {
				t.Log("note: " + n)
			}
			for _, p := range r.Problems {
				t.Error(p)
			}
		})
	}
}

// Check runs every contract check and returns the results. A check that
// cannot run because an earlier one failed is left out.
func Check(newPlugin func() sdk.Plugin, opts Options) []Result {
	if opts.ShutdownTimeout == 0 {
		opts.ShutdownTimeout = 5 * time.Second
	}
	var out []Result
	add := func(name string, problems, notes []string) bool {
		out = append(out, Result{Name: name, Problems: problems, Notes: notes})
		return len(problems) == 0
	}

	p := newPlugin()
	m, err := sdk.ParseManifest(p.Manifest())
	var probs []string
	switch {
	case err != nil:
		probs = append(probs, err.Error())
	case m.ID != p.ID() || m.Name != p.Name() || m.Version != p.Version() || m.SDKVersion != p.SDKVersion():
		probs = append(probs, fmt.Sprintf("plugin.json says %s/%s/%s/sdk %s, the plugin says %s/%s/%s/sdk %s",
			m.ID, m.Name, m.Version, m.SDKVersion, p.ID(), p.Name(), p.Version(), p.SDKVersion()))
	}
	if e := sdk.CheckSDKCompatible(p.SDKVersion()); e != nil {
		probs = append(probs, e.Error())
	}
	if !add("manifest is valid and matches the plugin", probs, nil) {
		return out
	}

	core := mockcore.New()
	probs = nil
	done := make(chan error, 1)
	go func() { done <- core.Register(p) }()
	select {
	case e := <-done:
		if e != nil {
			probs = append(probs, e.Error())
		}
	case <-time.After(30 * time.Second):
		probs = append(probs, "Init did not return within 30s")
	}
	if !add("Init succeeds against the mock core", probs, nil) {
		return out
	}

	probs = nil
	got := map[string]bool{}
	for _, r := range core.RegisteredRoutes(m.ID) {
		got[r] = true
	}
	for _, r := range m.Routes {
		if !got[r.Method+" "+r.Path] {
			probs = append(probs, fmt.Sprintf("route %s %s is declared but Init did not register it", r.Method, r.Path))
		}
		lower := strings.ToLower(r.Path)
		if strings.HasPrefix(lower, "/api/") || strings.HasPrefix(lower, "/workspaces/") || strings.HasPrefix(lower, "/_") {
			probs = append(probs, fmt.Sprintf("route %s looks like a Slate path; plugin routes are relative to /api/v1/workspaces/{ws}/plugins/%s", r.Path, m.ID))
		}
	}
	add("every declared route is registered, under the plugin prefix", probs, nil)

	var notes []string
	subs := map[string]bool{}
	for _, e := range core.Subscriptions(m.ID) {
		subs[e] = true
	}
	for _, e := range m.Events {
		if !subs[e] {
			notes = append(notes, fmt.Sprintf("event %s is declared but not subscribed in Init (remove it from plugin.json if unused)", e))
		}
	}
	add("declared events are subscribed", nil, notes)

	probs = smokeRoutes(core, m, opts)
	add("routes answer without server errors", probs, nil)

	probs = nil
	for _, e := range m.Events {
		for _, ws := range []string{mockcore.WorkspaceNorthwind, mockcore.WorkspaceHarbor} {
			core.Fire(core.SamplePayload(e, ws))
		}
	}
	for _, e := range core.HandlerErrors(m.ID) {
		probs = append(probs, e.Error())
	}
	add("declared events are handled without errors", probs, nil)

	probs = nil
	for _, v := range core.Violations(m.ID) {
		probs = append(probs, fmt.Sprintf("%s(%s): %v", v.Method, v.Detail, v.Err))
	}
	add("only declared scopes, events and routes are used", probs, nil)

	if opts.SourceDir != "" {
		probs, err := forbiddenGoImports(opts.SourceDir)
		if err != nil {
			probs = append(probs, err.Error())
		}
		add("Go code imports only the standard library and the SDK", probs, nil)
	}
	if opts.FlutterDir != "" {
		add("Flutter code uses only flutter and slate_sdk", forbiddenDart(opts.FlutterDir), nil)
		add("Flutter package exports slatePlugin() from its main library", flutterEntryPoint(opts.FlutterDir, m.ID), nil)
	}
	if opts.SourceDir != "" {
		add("Go package exports New()", goEntryPoint(opts.SourceDir), nil)
	}

	probs = nil
	ctx, cancel := context.WithTimeout(context.Background(), opts.ShutdownTimeout)
	defer cancel()
	sd := make(chan []error, 1)
	go func() { sd <- core.Shutdown(ctx) }()
	select {
	case errs := <-sd:
		for _, e := range errs {
			probs = append(probs, e.Error())
		}
	case <-time.After(opts.ShutdownTimeout + time.Second):
		probs = append(probs, fmt.Sprintf("Shutdown did not return within %s", opts.ShutdownTimeout))
	}
	add("Shutdown returns promptly without error", probs, nil)
	return out
}

// smokeRoutes calls every declared route as an owner, a member and a guest.
func smokeRoutes(core *mockcore.Core, m *sdk.Manifest, opts Options) []string {
	var probs []string
	srv := httptest.NewServer(core.Handler())
	defer srv.Close()
	for _, who := range []struct{ token, ws string }{
		{"sandbox-ava", "northwind"}, // owner
		{"sandbox-dev", "northwind"}, // member
		{"sandbox-dev", "harbor"},    // guest
	} {
		for _, r := range m.Routes {
			path := fillPath(r.Path, who.ws, opts.PathValues)
			url := fmt.Sprintf("%s/api/v1/workspaces/%s/plugins/%s%s", srv.URL, who.ws, m.ID, path)
			req, _ := http.NewRequest(r.Method, url, strings.NewReader("{}"))
			req.Header.Set("Authorization", "Bearer "+who.token)
			req.Header.Set("Content-Type", "application/json")
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				probs = append(probs, err.Error())
				continue
			}
			res.Body.Close()
			if res.StatusCode >= 500 {
				probs = append(probs, fmt.Sprintf("%s %s as %s in %s: HTTP %d", r.Method, path, who.token, who.ws, res.StatusCode))
			}
			if res.StatusCode < 300 && !strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") {
				probs = append(probs, fmt.Sprintf("%s %s: a success response must be JSON, got %q", r.Method, path, res.Header.Get("Content-Type")))
			}
		}
	}
	for _, e := range core.HandlerErrors(m.ID) {
		probs = append(probs, "route panic: "+e.Error())
	}
	return probs
}

var paramRe = regexp.MustCompile(`\{([a-zA-Z_][a-zA-Z0-9_]*)(\.\.\.)?\}`)

// fillPath replaces {params} with explicit values or seed data for workspace ws.
func fillPath(pattern, ws string, values map[string]string) string {
	item, project := "BAKE-2", "BAKE"
	if ws == "harbor" {
		item, project = "LAB-2", "LAB"
	}
	return paramRe.ReplaceAllStringFunc(pattern, func(m string) string {
		name := paramRe.FindStringSubmatch(m)[1]
		if v, ok := values[name]; ok {
			return v
		}
		before := pattern[:strings.Index(pattern, m)]
		switch {
		case strings.HasSuffix(before, "/projects/"):
			return project
		case strings.HasSuffix(before, "/items/"):
			return item
		case name == "key" || name == "item":
			return item
		case name == "project":
			return project
		}
		return "x"
	})
}

func forbiddenGoImports(root string) ([]string, error) {
	var bad []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root {
				if _, e := os.Stat(filepath.Join(path, "go.mod")); e == nil {
					return filepath.SkipDir // nested module (e.g. contract/)
				}
				if name := d.Name(); name == "flutter" || strings.HasPrefix(name, ".") || name == "node_modules" {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			if p == SDKModule || strings.HasPrefix(p, SDKModule+"/") {
				continue
			}
			if first := strings.SplitN(p, "/", 2)[0]; strings.Contains(first, ".") || p == "slate" || strings.HasPrefix(p, "slate/") {
				bad = append(bad, fmt.Sprintf("%s imports %q (allowed: standard library and %s)", path, p, SDKModule))
			}
		}
		return nil
	})
	return bad, err
}

var dartImportRe = regexp.MustCompile(`(?m)^\s*(?:import|export)\s+['"]([^'"]+)['"]`)

func forbiddenDart(dir string) []string {
	var bad []string
	for _, sub := range []string{"lib", "test"} {
		_ = filepath.WalkDir(filepath.Join(dir, sub), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".dart") {
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, m := range dartImportRe.FindAllStringSubmatch(string(raw), -1) {
				imp := m[1]
				switch {
				case strings.HasPrefix(imp, "package:slate/"):
					bad = append(bad, fmt.Sprintf("%s imports Slate app code: %s", path, imp))
				case strings.HasPrefix(imp, "../../"):
					abs, _ := filepath.Abs(filepath.Join(filepath.Dir(path), imp))
					root, _ := filepath.Abs(dir)
					if !strings.HasPrefix(abs, root+string(filepath.Separator)) {
						bad = append(bad, fmt.Sprintf("%s imports a file outside the package: %s", path, imp))
					}
				}
			}
			return nil
		})
	}
	raw, err := os.ReadFile(filepath.Join(dir, "pubspec.yaml"))
	if err != nil {
		return append(bad, "pubspec.yaml not found in "+dir)
	}
	// Direct dependencies are the two-space-indented keys under "dependencies:".
	depRe := regexp.MustCompile(`^  ([a-zA-Z0-9_]+):`)
	inDeps := false
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimRight(line, " \r")
		if line == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		if !strings.HasPrefix(line, " ") { // a top-level key starts or ends the block
			inDeps = line == "dependencies:"
			continue
		}
		if m := depRe.FindStringSubmatch(line); inDeps && m != nil && m[1] != "flutter" && m[1] != "slate_sdk" {
			bad = append(bad, fmt.Sprintf("%s/pubspec.yaml depends on %s (allowed: flutter, slate_sdk)", dir, m[1]))
		}
	}
	return bad
}

var (
	pubNameRe   = regexp.MustCompile(`(?m)^name:\s*(\S+)`)
	entryDartRe = regexp.MustCompile(`SlatePlugin\s+slatePlugin\s*\(\s*\)`)
	idDartRe    = regexp.MustCompile(`String\s+get\s+id\s*=>\s*'([^']+)'`)
	newGoRe     = regexp.MustCompile(`(?m)^func\s+New\s*\(\s*\)`)
)

// flutterEntryPoint checks the convention Slate's build uses to register a
// plugin: lib/<package>.dart exists and the package defines a top-level
// `SlatePlugin slatePlugin()`; and the Dart id matches plugin.json.
func flutterEntryPoint(dir, wantID string) []string {
	raw, err := os.ReadFile(filepath.Join(dir, "pubspec.yaml"))
	if err != nil {
		return []string{"pubspec.yaml not found in " + dir}
	}
	m := pubNameRe.FindSubmatch(raw)
	if m == nil {
		return []string{dir + "/pubspec.yaml has no name"}
	}
	name := string(m[1])
	var probs []string
	if _, err := os.Stat(filepath.Join(dir, "lib", name+".dart")); err != nil {
		probs = append(probs, fmt.Sprintf("main library lib/%s.dart is missing", name))
	}
	found, ids := false, map[string]bool{}
	_ = filepath.WalkDir(filepath.Join(dir, "lib"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".dart") {
			return nil
		}
		src, _ := os.ReadFile(path)
		if entryDartRe.Match(src) {
			found = true
		}
		for _, mm := range idDartRe.FindAllSubmatch(src, -1) {
			ids[string(mm[1])] = true
		}
		return nil
	})
	if !found {
		probs = append(probs, "no top-level `SlatePlugin slatePlugin()` in lib/ (Slate registers plugins through it)")
	}
	if len(ids) > 0 && !ids[wantID] {
		probs = append(probs, fmt.Sprintf("the Dart plugin's id is not %q from plugin.json", wantID))
	}
	return probs
}

// goEntryPoint checks the module root package defines func New().
func goEntryPoint(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []string{err.Error()}
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		src, _ := os.ReadFile(filepath.Join(dir, e.Name()))
		if newGoRe.Match(src) {
			return nil
		}
	}
	return []string{"the plugin's root package has no `func New()` (Slate's build calls New() to create the plugin)"}
}
