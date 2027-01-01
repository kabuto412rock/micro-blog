package notes

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/kabuto412rock/microblog/internal/markdown"
)

type ExportResult struct {
	Folder string `json:"folder"`
	Count  int    `json:"count"`
}

// Export 在 parent 裡建立新資料夾，每篇紀錄存成一個 Markdown 檔，不會覆蓋既有檔案
func (s *Store) Export(ctx context.Context, parent string) (ExportResult, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, title, content, created_at, updated_at FROM notes ORDER BY created_at, id")
	if err != nil {
		return ExportResult{}, err
	}
	defer rows.Close()

	folder := filepath.Join(parent, "micro-blog-"+s.now().Format("20060102-150405"))
	if err := os.Mkdir(folder, 0o700); err != nil {
		return ExportResult{}, err
	}
	result := ExportResult{Folder: folder}
	used := map[string]bool{}
	for rows.Next() {
		var note Note
		var created, updated int64
		if err := rows.Scan(&note.ID, &note.Title, &note.Content, &created, &updated); err != nil {
			return result, err
		}
		note.CreatedAt, note.UpdatedAt = time.UnixMilli(created), time.UnixMilli(updated)
		if err := writeNote(filepath.Join(folder, fileName(note, used)), note); err != nil {
			return result, err
		}
		result.Count++
	}
	return result, rows.Err()
}

func writeNote(path string, note Note) error {
	// JSON 字串也是有效的 YAML 字串，標題裡的引號和冒號不會破壞格式
	title, err := json.Marshal(note.Title)
	if err != nil {
		return err
	}
	text := fmt.Sprintf("---\nid: %s\ntitle: %s\ncreated: %s\nupdated: %s\n---\n\n%s\n", note.ID, title,
		note.CreatedAt.Format(time.RFC3339), note.UpdatedAt.Format(time.RFC3339), strings.TrimRight(note.Content, "\r\n"))
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := file.WriteString(text); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

// fileName 以日期開頭，因此不會碰到 CON、NUL 等 Windows 保留名稱。
// Windows 和 macOS 的檔名不分大小寫，比對重複時也不分。
func fileName(note Note, used map[string]bool) string {
	title := note.Title
	if title == "" {
		title = markdown.Excerpt(note.Content, 30)
	}
	title = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`<>:"/\|?*`, r) {
			return ' '
		}
		return r
	}, title)
	title = strings.Join(strings.Fields(title), " ")
	if runes := []rune(title); len(runes) > 50 {
		title = string(runes[:50])
	}
	base := strings.TrimRight(note.CreatedAt.Format("2006-01-02")+" "+title, " .")
	name := base
	for n := 2; used[strings.ToLower(name)]; n++ {
		name = fmt.Sprintf("%s (%d)", base, n)
	}
	used[strings.ToLower(name)] = true
	return name + ".md"
}
