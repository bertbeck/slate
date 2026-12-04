// Command staging runs the Slate plugin sandbox: the mock core with seed data,
// the plugins compiled into it, and the /api/v1 shapes the Flutter sandbox
// app and plugin UIs use.
//
//	go run ./cmd/staging                  # http://localhost:8040
//	go run ./cmd/staging -plugins time-tracker
//	go run ./cmd/staging -dump-seed > seed.json
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"

	mockcore "github.com/bertbeck/slate_dev/sandbox/mock-core"
)

func main() {
	addr := flag.String("addr", envOr("SANDBOX_ADDR", ":8040"), "listen address")
	only := flag.String("plugins", os.Getenv("PLUGINS"), "comma-separated plugin IDs to load (default: all compiled in)")
	seedFile := flag.String("seed", os.Getenv("SANDBOX_SEED"), "JSON seed file (default: the built-in seed)")
	dump := flag.Bool("dump-seed", false, "print the built-in seed as JSON and exit")
	flag.Parse()

	if *dump {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(mockcore.DefaultSeed()); err != nil {
			fail(err)
		}
		return
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	opts := []mockcore.Option{mockcore.WithLogger(logger)}
	if *seedFile != "" {
		raw, err := os.ReadFile(*seedFile)
		if err != nil {
			fail(err)
		}
		var d mockcore.Dataset
		if err := json.Unmarshal(raw, &d); err != nil {
			fail(fmt.Errorf("seed %s: %w", *seedFile, err))
		}
		opts = append(opts, mockcore.WithSeed(&d))
	}
	core := mockcore.New(opts...)

	ids := make([]string, 0, len(compiledIn))
	for id := range compiledIn {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	if *only != "" {
		ids = strings.Split(*only, ",")
	}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		f, ok := compiledIn[id]
		if !ok {
			fail(fmt.Errorf("plugin %q is not compiled into the staging server (see cmd/staging/plugins.go)", id))
		}
		if err := core.Register(f()); err != nil {
			fail(fmt.Errorf("plugin %s: %w", id, err))
		}
		logger.Info("plugin loaded", "plugin", id)
	}

	srv := &http.Server{Addr: *addr, Handler: core.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		logger.Info("slate sandbox listening", "addr", *addr, "users", "GET /_sandbox/users")
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			fail(err)
		}
	}()
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, err := range core.Shutdown(ctx) {
		logger.Error("plugin shutdown", "err", err)
	}
	_ = srv.Shutdown(ctx)
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "staging:", err)
	os.Exit(1)
}
