# 產出 Windows 執行檔：build/bin/micro-blog-notes.exe
# 版本和 go.mod 裡的 Wails 一致
export GOTOOLCHAIN := auto
WAILS := go run github.com/wailsapp/wails/v2/cmd/wails@$(shell go list -m -f '{{.Version}}' github.com/wailsapp/wails/v2)

.PHONY: build test
build:
	$(WAILS) build -platform windows/amd64 -skipbindings -trimpath -m -nosyncgomod

test:
	npm --prefix frontend test
	go test ./internal/...
