DATABASE_URL ?= postgres://bert:bert-tenfins@localhost:5433/slate?sslmode=disable

.PHONY: api api-test web-setup web web-lan web-build macos analyze test
api:
	cd backend && DATABASE_URL='$(DATABASE_URL)' go run ./cmd/server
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
