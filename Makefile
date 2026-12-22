include .env

MODULE := $(shell go list -m)
APP_VERSION := v0.1.0

BIN_DIR  := ./bin
OUT_DIR  := ./out
DOCS_DIR := ./docs

COV_FILE      := $(OUT_DIR)/coverage.out
COV_FILE_HTML := $(OUT_DIR)/coverage.html

GOOSE_DBSTRING := "postgres://$(DATABASE_USER):$(DATABASE_PASS)@$(DATABASE_HOST):$(DATABASE_PORT)/$(DATABASE_NAME)?sslmode=disable"
GOOSE_MIGRATION_DIR := internal/impl/database/migrations
GOOSE_DRIVER := postgres


EXTRA_ARGS += $(ARGS)

# or ARGS="-tags integration"
GOFLAGS=-tags integration

LDFLAGS := \
	-X $(MODULE)/internal/shared/metainfo.BuildVersion=$(APP_VERSION) \
	-X $(MODULE)/internal/shared/metainfo.BuildDate=$$(date -u "+%Y-%m-%dT%H:%M:%SZ") \
	-X $(MODULE)/internal/shared/metainfo.BuildCommit=$$(git rev-parse --short HEAD)


all: build

release: build
release: LDFLAGS += -s -w


.SUFFIXES:

.PHONY: .FORCE
.FORCE:

.env: .env.example
	cp $< $@

server.config.yaml: server.config.example.yaml
	cp $< $@

# ========== Command ========== #

.PHONY: lint
lint: _check_golangci_lint_cmd _check_buf_cmd
	golangci-lint run
	deadcode ./...
	sqlc compile
	buf lint

.PHONY: fmt format
fmt format: _check_golangci_lint_cmd _check_buf_cmd
	golangci-lint fmt
	buf format -w

.PHONY: test
test: | $(OUT_DIR)
	go test $(EXTRA_ARGS) $$(go list ./... | grep -v internal/testing | grep -v internal/gen)

.PHONY: cover
cover: $(COV_FILE)
	grep -vE '/internal/(impl/(database|service)/generated|testing|gen)/' \
		$(COV_FILE) > $(COV_FILE).filtered && \
	mv $(COV_FILE).filtered $(COV_FILE) && \
	go tool cover -func=$(COV_FILE)

.PHONY: cover-html
cover-html: $(COV_FILE_HTML)

$(COV_FILE): EXTRA_ARGS += -coverpkg=./... -coverprofile=$(COV_FILE)
$(COV_FILE): test | $(OUT_DIR)

$(COV_FILE_HTML): $(COV_FILE) | $(OUT_DIR)
	go tool cover -html=$< -o $@

.PHONY: migrate-up migrate-down migrate-status
migrate-up migrate-down migrate-status: migrate-%: _check_goose_cmd
	GOOSE_DBSTRING=$(GOOSE_DBSTRING) \
	GOOSE_MIGRATION_DIR=$(GOOSE_MIGRATION_DIR) \
	GOOSE_DRIVER=$(GOOSE_DRIVER) \
	goose $* $(EXTRA_ARGS)

.PHONY: river-goose-generate
river-goose-generate:
	go run ./tools/river-goose-generate -dir $(GOOSE_MIGRATION_DIR)

.PHONY: up down logs
up: EXTRA_ARGS+=-d
logs: EXTRA_ARGS+=-f
up down logs pull:
	docker compose $@ $(EXTRA_ARGS)

.PHONY: clean-volume
clean-volume:
	docker volume rm $$(docker volume ls -f name="$${PWD##*/}" -q)

.PHONY: clean
clean:
	rm -rf $(BIN_DIR) $(OUT_DIR)
	go clean -testcache

$(BIN_DIR) $(OUT_DIR) $(DOCS_DIR):
	mkdir -p $@

# ========== Compile ========== #

.PHONY: build
build: $(BIN_DIR)/smart-meets-server $(BIN_DIR)/smart-meets-client

$(BIN_DIR)/smart-meets-server \
$(BIN_DIR)/smart-meets-client: $(BIN_DIR)/%: cmd/% .FORCE
	CGO_ENABLED=0 go build  -trimpath -ldflags="$(LDFLAGS)" -o $@ ./$<

.PHONY: run-server
run-server: server.config.yaml
run-server run-client: run-%: $(BIN_DIR)/smart-meets-%
	./$< $(EXTRA_ARGS)

# ========== Generate ========== #

.PHONY: gen generate
gen generate: _check_buf_cmd
	sqlc generate
	buf generate

.PHONY: mocks
mocks:
	mockery

# ========== checks ========== #

.PHONY: _check_golangci_lint_cmd
_check_golangci_lint_cmd:
	@if ! command -v golangci-lint $&> /dev/null; then \
		echo "[ERROR]: command 'golangci-lint' not found"; \
		echo "install using \"go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest\""; \
		exit 1; \
	fi

.PHONY: _check_goose_cmd
_check_goose_cmd:
	@if ! command -v goose $&> /dev/null; then \
		echo "[ERROR]: command 'goose' not found"; \
		echo "install using \"go install github.com/pressly/goose/v3/cmd/goose@latest\""; \
		exit 1; \
	fi

# https://buf.build/docs/cli/installation/
.PHONY: _check_buf_cmd
_check_buf_cmd: _check_protoc_gen_go_cmd _check_protoc_gen_go_grpc_cmd
	@if ! command -v buf $&> /dev/null; then \
		echo "[ERROR]: command 'buf' not found"; \
		echo "install using \"go install github.com/bufbuild/buf/cmd/buf@latest\""; \
		exit 1; \
	fi

.PHONY: _check_protoc_gen_go_cmd
_check_protoc_gen_go_cmd:
	@if ! command -v protoc-gen-go $&> /dev/null; then \
		echo "[ERROR]: command 'protoc-gen-go' not found"; \
		echo "install using \"go install google.golang.org/protobuf/cmd/protoc-gen-go@latest\""; \
		exit 1; \
	fi

.PHONY: _check_protoc_gen_go_grpc_cmd
_check_protoc_gen_go_grpc_cmd:
	@if ! command -v protoc-gen-go-grpc $&> /dev/null; then \
		echo "[ERROR]: command 'protoc-gen-go-grpc' not found"; \
		echo "install using \"go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest\""; \
		exit 1; \
	fi
