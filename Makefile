.PHONY: build test test-race lint e2e e2e-full docker-build docker-up docker-down clean

BIN     := docker-session
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
LDFLAGS := -ldflags "-X main.Version=$(VERSION) -X 'main.BuildTime=$(shell date -u +%Y-%m-%dT%H:%M:%SZ)'"

build:
	go build $(LDFLAGS) -o $(BIN) .

test:
	go test ./config/... ./protect/... ./session/... ./service/... ./proxy/... ./hub/... ./internal/...

test-race:
	CGO_ENABLED=1 go test -race ./config/... ./protect/... ./session/... ./service/... ./proxy/... ./hub/... ./internal/...

lint:
	golangci-lint run ./...

e2e:
	bash e2e-test.sh --skip-build

e2e-full:
	bash e2e-test.sh

PROFILE ?= hub

docker-build:
	docker compose build docker-session

docker-up:
	docker compose --profile $(PROFILE) up -d

docker-down:
	docker compose --profile $(PROFILE) down

clean:
	rm -f $(BIN) $(BIN).exe
