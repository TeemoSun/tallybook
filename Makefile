GO ?= $(HOME)/.local/go/bin/go
ifeq ($(wildcard $(GO)),)
GO := go
endif

FRONTEND_DIR := frontend
BACKEND_DIR  := backend
BIN          := bin/tallybook

.PHONY: check test vet build run image migrate-new tidy

## check: vet + test + 前端构建（M1 起含前端）
check: vet test

vet:
	cd $(BACKEND_DIR) && $(GO) vet ./...

test:
	cd $(BACKEND_DIR) && $(GO) test -p 1 ./...

build:
	cd $(FRONTEND_DIR) && (pnpm install --frozen-lockfile || pnpm install) && pnpm build
	cd $(BACKEND_DIR) && CGO_ENABLED=0 $(GO) build -ldflags "-s -w" -o ../$(BIN) ./cmd/tallybook

run:
	cd $(BACKEND_DIR) && DATA_DIR=./data LISTEN_ADDR=:8080 $(GO) run ./cmd/tallybook

image:
	docker build -f deploy/Dockerfile -t tallybook:local .

tidy:
	cd $(BACKEND_DIR) && $(GO) mod tidy

## migrate-new: 创建空迁移文件，如 make migrate-new NAME=add_tags
migrate-new:
ifndef NAME
	$(error NAME is required, e.g. make migrate-new NAME=add_tags)
endif
	$(eval TS := $(shell date +%Y%m%d%H%M%S))
	printf -- '-- %s: TODO\n' "$(NAME)" > $(BACKEND_DIR)/internal/db/migrations/$(TS)_$(NAME).sql
	@echo "created $(BACKEND_DIR)/internal/db/migrations/$(TS)_$(NAME).sql"
