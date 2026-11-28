.PHONY: build test vet check compose-config

build:
	mkdir -p bin
	go build -o bin/vikunja-bot ./cmd/bot

test:
	go test ./...

vet:
	go vet ./...

check: test vet
	go build ./...

compose-config:
	docker compose --env-file .env -f deployments/docker-compose.yml config --quiet
