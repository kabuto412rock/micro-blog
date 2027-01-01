package main

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"sync/atomic"

	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/kabuto412rock/microblog/desktop/internal/notes"
	"github.com/kabuto412rock/microblog/internal/markdown"
)

// App 的公開方法由畫面呼叫，對應 frontend/src/backend.ts
type App struct {
	ctx      context.Context
	store    *notes.Store
	path     string
	startErr error
	closing  atomic.Bool
}

// newApp 開啟資料檔失敗時仍會啟動，讓畫面顯示原因
func newApp() *App {
	app := &App{}
	if app.path, app.startErr = dataPath(); app.startErr == nil {
		app.store, app.startErr = notes.Open(app.path)
	}
	return app
}

func dataPath() (string, error) {
	folder := os.Getenv("MICROBLOG_DATA_DIR")
	if folder == "" {
		config, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		folder = filepath.Join(config, "micro-blog")
	}
	return filepath.Join(folder, "notes.db"), nil
}

func (a *App) startup(ctx context.Context) { a.ctx = ctx }

func (a *App) shutdown(context.Context) {
	if a.store != nil {
		a.store.Close()
	}
}

func (a *App) secondInstance(options.SecondInstanceData) {
	runtime.WindowUnminimise(a.ctx)
	runtime.Show(a.ctx)
}

// beforeClose 第一次關閉時先請畫面儲存，完成後由畫面呼叫 Quit。
// 若畫面沒有回應或儲存失敗，再關閉一次就會直接結束。
func (a *App) beforeClose(ctx context.Context) (prevent bool) {
	if a.startErr != nil || a.closing.Swap(true) {
		return false
	}
	go runtime.EventsEmit(ctx, "closing")
	return true
}

// Quit 在最後的內容已儲存後呼叫
func (a *App) Quit() {
	a.closing.Store(true)
	runtime.Quit(a.ctx)
}

// KeepOpen 在關閉前儲存失敗，而使用者繼續編輯時呼叫
func (a *App) KeepOpen() { a.closing.Store(false) }

// DataPath 回傳資料檔的位置，無法開啟時回傳原因
func (a *App) DataPath() (string, error) { return a.path, a.startErr }

func (a *App) List(query string) ([]notes.Summary, error) {
	if a.startErr != nil {
		return nil, a.startErr
	}
	return a.store.List(a.ctx, query)
}

func (a *App) Get(id string) (notes.Note, error) {
	if a.startErr != nil {
		return notes.Note{}, a.startErr
	}
	return a.store.Get(a.ctx, id)
}

func (a *App) Save(id, title, content string) (notes.Note, error) {
	if a.startErr != nil {
		return notes.Note{}, a.startErr
	}
	return a.store.Save(a.ctx, id, title, content)
}

func (a *App) Delete(id string) error {
	if a.startErr != nil {
		return a.startErr
	}
	return a.store.Delete(a.ctx, id)
}

func (a *App) Preview(source string) (string, error) {
	rendered, err := markdown.Render(source)
	return string(rendered), err
}

// Export 讓使用者選擇資料夾，取消時 folder 是空字串
func (a *App) Export() (notes.ExportResult, error) {
	if a.startErr != nil {
		return notes.ExportResult{}, a.startErr
	}
	parent, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "選擇匯出位置"})
	if err != nil || parent == "" {
		return notes.ExportResult{}, err
	}
	return a.store.Export(a.ctx, parent)
}

// OpenLink 用瀏覽器開啟紀錄裡的連結，避免連結取代程式畫面
func (a *App) OpenLink(link string) error {
	parsed, err := url.Parse(link)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http" && parsed.Scheme != "mailto") {
		return errors.New("無法開啟這個連結")
	}
	runtime.BrowserOpenURL(a.ctx, link)
	return nil
}
