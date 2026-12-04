package contract

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	sdk "github.com/bertbeck/slate_dev/sdk/go/slate-sdk"
)

func TestFillPath(t *testing.T) {
	cases := map[string]string{
		"/items/{key}/start":     "/items/BAKE-2/start",
		"/projects/{key}/totals": "/projects/BAKE/totals",
		"/me/running":            "/me/running",
		"/x/{id}":                "/x/x",
	}
	for in, want := range cases {
		if got := fillPath(in, "northwind", nil); got != want {
			t.Errorf("%s → %s, want %s", in, got, want)
		}
	}
	if got := fillPath("/items/{key}", "harbor", nil); got != "/items/LAB-2" {
		t.Errorf("harbor: %s", got)
	}
	if got := fillPath("/items/{key}", "northwind", map[string]string{"key": "BAKE-9"}); got != "/items/BAKE-9" {
		t.Errorf("explicit: %s", got)
	}
}

func TestForbiddenDart(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "lib"), 0o755)
	os.WriteFile(filepath.Join(dir, "pubspec.yaml"), []byte("name: x\ndependencies:\n  flutter:\n    sdk: flutter\n  slate_sdk:\n    path: ../sdk\n  dio: ^5.0.0\ndev_dependencies:\n  flutter_test:\n    sdk: flutter\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "lib", "a.dart"), []byte("import 'package:slate/core/api_client.dart';\nimport 'package:flutter/material.dart';\n"), 0o644)
	bad := forbiddenDart(dir)
	if len(bad) != 2 {
		t.Fatalf("want 2 problems (dio dependency, slate import), got %v", bad)
	}
}

// goodPlugin follows every rule.
type goodPlugin struct{}

func (goodPlugin) ID() string                     { return "good" }
func (goodPlugin) Name() string                   { return "Good" }
func (goodPlugin) Version() string                { return "1.0.0" }
func (goodPlugin) SDKVersion() string             { return "0.1.0" }
func (goodPlugin) Shutdown(context.Context) error { return nil }
func (goodPlugin) Manifest() []byte {
	return []byte(`{"id":"good","name":"Good","version":"1.0.0","sdkVersion":"0.1.0","scopes":["items:read"],
"events":["item.created"],"routes":[{"method":"GET","path":"/items/{key}"}]}`)
}
func (goodPlugin) Init(_ context.Context, h sdk.Host) error {
	if err := h.Routes().Handle("GET", "/items/{key}", func(w http.ResponseWriter, r *http.Request) {
		it, err := h.Items().Get(r.Context(), r.PathValue("key"))
		if err != nil {
			sdk.WriteHostError(w, err)
			return
		}
		sdk.WriteJSON(w, 200, it)
	}); err != nil {
		return err
	}
	return h.Events().Subscribe(sdk.EventItemCreated, func(context.Context, sdk.Event) error { return nil })
}

func TestGoodPluginPasses(t *testing.T) {
	Run(t, func() sdk.Plugin { return goodPlugin{} }, Options{})
}

// sneakyPlugin reads members without declaring members:read.
type sneakyPlugin struct{ goodPlugin }

func (sneakyPlugin) Init(_ context.Context, h sdk.Host) error {
	if err := h.Routes().Handle("GET", "/items/{key}", func(w http.ResponseWriter, r *http.Request) {
		if _, err := h.Members().List(r.Context()); err != nil {
			sdk.WriteHostError(w, err)
			return
		}
		sdk.WriteJSON(w, 200, map[string]any{})
	}); err != nil {
		return err
	}
	return h.Events().Subscribe(sdk.EventItemCreated, func(context.Context, sdk.Event) error { return nil })
}

func TestSneakyPluginIsCaught(t *testing.T) {
	var found bool
	for _, r := range Check(func() sdk.Plugin { return sneakyPlugin{} }, Options{}) {
		if r.Name == "only declared scopes, events and routes are used" && len(r.Problems) > 0 {
			found = true
		}
	}
	if !found {
		t.Fatal("expected the undeclared members:read use to be reported")
	}
}

// lazyPlugin declares a route but never registers it.
type lazyPlugin struct{ goodPlugin }

func (lazyPlugin) Init(context.Context, sdk.Host) error { return nil } // registers nothing

func TestLazyPluginIsCaught(t *testing.T) {
	problems := 0
	for _, r := range Check(func() sdk.Plugin { return lazyPlugin{} }, Options{}) {
		if r.Name == "every declared route is registered, under the plugin prefix" {
			problems += len(r.Problems)
		}
	}
	if problems != 1 {
		t.Fatalf("expected 1 unregistered-route problem, got %d", problems)
	}
}

func TestForbiddenGoImports(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\nimport (\n\"fmt\"\n\"slate/internal/common\"\n_ \"github.com/gin-gonic/gin\"\n\""+SDKModule+"\"\n)\n"), 0o644)
	os.MkdirAll(filepath.Join(dir, "contract"), 0o755)
	os.WriteFile(filepath.Join(dir, "contract", "go.mod"), []byte("module x\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "contract", "b.go"), []byte("package b\nimport _ \"github.com/other/thing\"\n"), 0o644)
	bad, err := forbiddenGoImports(dir)
	if err != nil || len(bad) != 2 {
		t.Fatalf("want 2 problems (slate/internal, gin), nested module skipped; got %v %v", bad, err)
	}
}
