.PHONY: assets build dev test test-race coverage lint format migrate benchmark
assets:
	npm ci
	npm run build
build: assets
	mkdir -p bin
	go build -trimpath -ldflags="-s -w" -o bin/supportops ./cmd/supportops
dev:
	APP_ENV=development go run ./cmd/supportops
test:
	go test ./...
test-race:
	go test -race ./...
coverage:
	go test -coverpkg=./... -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out
lint:
	go vet ./...
	test -z "$$(gofmt -l cmd internal web)"
format:
	gofmt -w cmd internal web
migrate:
	go run ./cmd/supportops migrate
benchmark:
	go test -run '^$$' -bench . -benchmem ./...

.PHONY: vulncheck test-integration docker-build docker-scan
vulncheck:
	go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...
test-integration:
	go test -count=1 ./internal/server
docker-build:
	docker build -t supportops:local .
docker-scan: docker-build
	trivy image --severity HIGH,CRITICAL --exit-code 1 supportops:local

.PHONY: backup
backup:
	test -n "$(BACKUP_FILE)"
	go run ./cmd/supportops backup "$(BACKUP_FILE)"

.PHONY: test-e2e
test-e2e:
	npm exec -- playwright test

.PHONY: security
security: vulncheck
	go run github.com/securego/gosec/v2/cmd/gosec@v2.30.0 ./...
	go run github.com/google/osv-scanner/v2/cmd/osv-scanner@v2.7.1 scan source --recursive .

.PHONY: docker-package docker-smoke
docker-package:
	@test -n "$(BINARY)" || (echo "Définir BINARY avec le chemin du binaire SupportOps vérifié." >&2; exit 1)
	@set -eu; context=$$(mktemp -d); trap 'rm -rf "$$context"' EXIT; \
		install -m 0755 "$(BINARY)" "$$context/supportops"; \
		docker build --target package --build-context "supportops_binary=$$context" -t "$${IMAGE:-supportops:local}" .

docker-smoke:
	sh scripts/docker-smoke.sh "$${IMAGE:-supportops:local}"
