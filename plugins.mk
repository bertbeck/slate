# Plugin SDK, sandbox and plugin targets. Included by Slate's Makefile, and
# used as the Makefile of the Slate_dev repository (docs/plugin-sdk/04).
.PHONY: sdk-check sdk-test plugin-test sandbox-up sandbox-down sandbox-run sandbox-seed sandbox-test slate-dev-check
PLUGIN ?= time-tracker
SANDBOX_URL ?= http://localhost:8040

# Fails if the SDK, the sandbox or a plugin imports Slate core code.
sdk-check:
	./scripts/check-plugin-boundaries.sh

sdk-test: sdk-check
	cd sdk/go/slate-sdk && go test ./...
	cd sdk/flutter/slate_sdk && flutter test

# Everything for one plugin: boundary check, unit tests, contract tests, Flutter tests.
#   make plugin-test PLUGIN=time-tracker
plugin-test: sdk-check
	cd plugins/$(PLUGIN) && go test ./...
	cd plugins/$(PLUGIN)/contract && go test ./...
	@if [ -f plugins/$(PLUGIN)/flutter/pubspec.yaml ]; then cd plugins/$(PLUGIN)/flutter && flutter test; fi

# Staging API (mock core + seed data + compiled-in plugins) on $(SANDBOX_URL).
sandbox-up:
	docker compose -f sandbox/staging/docker-compose.yml up -d --build
	@echo "Sandbox: $(SANDBOX_URL)  (users and tokens: $(SANDBOX_URL)/_sandbox/users)"
sandbox-down:
	docker compose -f sandbox/staging/docker-compose.yml down
# Same server without Docker (needs Go 1.22+).
sandbox-run:
	cd sandbox/staging && go run ./cmd/staging
# Restore the seed data and clear plugin storage.
sandbox-seed:
	SANDBOX_URL=$(SANDBOX_URL) ./sandbox/staging/seed.sh

# Tests for the sandbox itself.
sandbox-test:
	cd sandbox/mock-core && go test ./...
	cd sandbox/contract-tests && go test ./...
	cd sandbox/staging && go vet ./...

# Confirms the folders copied to Slate_dev contain no core source (docs/plugin-sdk/04).
slate-dev-check:
	./scripts/check-slate-dev-contents.sh
