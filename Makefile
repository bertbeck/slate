DATABASE_URL ?= postgres://bert:bert-tenfins@localhost:5433/slate?sslmode=disable

.PHONY: seed-demo api api-test web-setup web web-lan web-build macos analyze test
api:
	cd backend && DATABASE_URL='$(DATABASE_URL)' go run ./cmd/server
# Fill a workspace with a 5,000-item project to check speed:  make seed-demo WS=<workspace-slug>
seed-demo:
	cd backend && DATABASE_URL='$(DATABASE_URL)' go run ./cmd/seed-demo -workspace '$(WS)' -items $(or $(ITEMS),5000)
api-test:
	cd backend && TEST_DATABASE_URL='$(DATABASE_URL)' go test ./...
web-setup:
	cd frontend && $(MAKE) setup
web:
	cd frontend && flutter run -d web-server --web-hostname localhost --web-port 3030
web-lan:
	cd frontend && flutter run -d web-server --web-hostname 0.0.0.0 --web-port 3030 --dart-define=API_BASE_URL=http://$$(ipconfig getifaddr en0):8030/api/v1
web-build:
	cd frontend && flutter build web --dart-define=API_BASE_URL=/api/v1
macos:
	cd frontend && flutter run -d macos
analyze:
	cd backend && go vet ./... && cd ../frontend && flutter analyze
test:
	cd backend && go test ./... && cd ../frontend && flutter test

# Plugin SDK, sandbox and plugin targets (also the Makefile of Slate_dev).
include plugins.mk
