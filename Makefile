# 定義變數
EXECUTABLE := micro-blog
SOURCES ?= $(shell find . -name "*.go" -type f)
GO ?= go
# 開發容器預設只用內建的 Go，改為依 go.mod 的 toolchain 下載含安全修正的版本
export GOTOOLCHAIN := auto
BIN_DIR := bin
WIRE := wire
SWAG := swag
AIR_VERSION := v1.68.0
AIR_BIN := $(CURDIR)/bin/air-$(AIR_VERSION)/air

# 標籤和鏈接標誌變數
TAGS ?= 
EXTLDFLAGS ?= 
LDFLAGS ?= -s -w

# 生成執行檔
build: 
	mkdir -p $(BIN_DIR)
	$(GO) build -o $(BIN_DIR)/$(EXECUTABLE) ./cmd/$(EXECUTABLE)

# 建立本機開發環境設定，已存在的 .env 會保留
.PHONY: setup
setup:
	@if [ -e .devcontainer/.env ]; then \
		echo ".devcontainer/.env already exists; keeping it"; \
	else \
		set -eu; \
		umask 077; \
		tmp=$$(mktemp .devcontainer/.env.XXXXXX); \
		trap 'rm -f "$$tmp"' 0 HUP INT TERM; \
		cp .devcontainer/.env.example "$$tmp"; \
		for key in MYSQL_ROOT_PASSWORD MYSQL_PASSWORD SESSION_SECRET CSRF_SECRET; do \
			secret=$$(openssl rand -hex 32); \
			sed -i "s/^$$key=$$/$$key=$$secret/" "$$tmp"; \
		done; \
		if ln -T "$$tmp" .devcontainer/.env 2>/dev/null; then \
			rm -f "$$tmp"; \
			trap - 0 HUP INT TERM; \
			echo "Created .devcontainer/.env with fresh development secrets"; \
		else \
			if [ -e .devcontainer/.env ] || [ -L .devcontainer/.env ]; then \
				echo ".devcontainer/.env already exists; keeping it"; \
			else \
				echo "could not create .devcontainer/.env" >&2; \
				exit 1; \
			fi; \
		fi; \
	fi

install:
	${GO} install github.com/google/wire/cmd/wire@latest
	$(GO) install github.com/swaggo/swag/cmd/swag@latest

# wire 目標
wire: 
	$(WIRE) ./...

# swag 目標
swag:
	$(SWAG) init

# 執行前的目標 (只運行 wire 和 swag)
prebuild: wire swag

# 運行目標，編譯後直接運行，不生成執行檔
run: prebuild
	$(GO) run -tags '$(TAGS)' -ldflags '$(EXTLDFLAGS) $(LDFLAGS)' .

# install air command
.PHONY: air
air:
	@if ! test -x "$(AIR_BIN)" || ! $(GO) version -m "$(AIR_BIN)" 2>/dev/null | grep -Eq 'mod[[:space:]]+github.com/air-verse/air[[:space:]]+$(AIR_VERSION)([[:space:]]|$$)'; then \
		mkdir -p "$(CURDIR)/bin/air-$(AIR_VERSION)"; \
		GOBIN="$(CURDIR)/bin/air-$(AIR_VERSION)" $(GO) install github.com/air-verse/air@$(AIR_VERSION); \
	fi

# run air
.PHONY: dev
dev: air
	GOFLAGS="$${GOFLAGS:+$$GOFLAGS }-buildvcs=false" "$(AIR_BIN)" --build.cmd "make build" --build.entrypoint "${BIN_DIR}/${EXECUTABLE}" --build.exclude_dir "assets,tmp,vendor,testdata,frontend,desktop,bin"

.PHONY: frontend
frontend:
	npm --prefix frontend ci
	npm --prefix frontend run build

# air --build.cmd "make build" --build.bin "bin/api-service" -build.exclude_dir=docs -build.exclude_file=wire_gen.go

# 清理執行檔
clean:
	rm -rf $(BIN_DIR)/$(EXECUTABLE)

# .PHONY 目標
.PHONY: build wire swag run clean 



# .PHONY: local
# wire:
# 	wire gen ./...

# local:
# 	make wire && go build -o bin/micro-blog ./cmd/micro-blog && ./bin/micro-blog
