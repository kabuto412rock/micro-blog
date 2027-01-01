# 桌面版

在電腦上記下日常想法。打開就能寫，停下來就自動儲存，不需要網站、帳號或網路。

資料只存在這台電腦，目前不會和網站同步。

## 功能

- 自動儲存，關閉視窗前也會存好最後的修改
- Markdown 編輯與即時預覽，顯示方式和網站相同
- 搜尋標題和內容，以空白分隔多個詞
- 將全部紀錄匯出成 Markdown 檔

快捷鍵：`Ctrl+N` 新紀錄、`Ctrl+F` 搜尋、`Ctrl+S` 立即儲存。

## 取得執行檔

自己建置，會產生 `build/bin/micro-blog-notes.exe`。開發容器已有需要的工具：

```bash
make -C desktop build
```

或從 GitHub Actions 的 CI 執行結果下載 `desktop-windows`（需登入 GitHub）。

執行檔沒有數位簽章，第一次開啟時 Windows 可能會顯示警告。需要 WebView2，Windows 11 已內建；缺少時程式會詢問是否下載。

## 資料與備份

資料檔在 `%AppData%\micro-blog\notes.db`，程式左下角也會顯示位置。

- **備份**：先關閉程式，再複製 `notes.db`。
- **還原**：先關閉程式，再用備份取代 `notes.db`。

資料檔沒有加密，能使用你的 Windows 帳號的人就能讀取。刪除的紀錄無法復原。

設定環境變數 `MICROBLOG_DATA_DIR` 可以改用其他資料夾。

## 開發

使用 [Wails](https://wails.io)、Vue 和 SQLite。這是獨立的 Go 模組，網站不會因此多出套件。Markdown 轉換（`internal/markdown`）、編輯器（`frontend/src/MarkdownEditor.vue`）和樣式與網站共用。

| 位置 | 內容 |
| --- | --- |
| `internal/notes/` | 儲存、搜尋和匯出 |
| `app.go` | 畫面可以呼叫的功能 |
| `frontend/src/` | 畫面和自動儲存 |

```bash
make -C desktop test
```

開發容器無法顯示視窗。CI 會在 Windows 啟動程式，實際操作一遍並保留截圖。
