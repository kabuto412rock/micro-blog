package notes

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var ctx = context.Background()

// openTest 的時鐘每次前進一秒，讓排序固定
func openTest(t *testing.T, path string) *Store {
	t.Helper()
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	clock := time.Date(2027, 1, 1, 12, 0, 0, 0, time.Local)
	store.now = func() time.Time { clock = clock.Add(time.Second); return clock }
	return store
}

func save(t *testing.T, store *Store, id, title, content string) Note {
	t.Helper()
	note, err := store.Save(ctx, id, title, content)
	if err != nil {
		t.Fatal(err)
	}
	return note
}

func titles(t *testing.T, store *Store, query string) string {
	t.Helper()
	list, err := store.List(ctx, query)
	if err != nil {
		t.Fatal(err)
	}
	var result []string
	for _, item := range list {
		result = append(result, item.Title)
	}
	return strings.Join(result, ",")
}

func TestNotesSurviveReopening(t *testing.T) {
	// 空白和中文路徑在 Windows 很常見
	path := filepath.Join(t.TempDir(), "我的 資料", "notes.db")
	store := openTest(t, path)
	first := save(t, store, "", " 標題 ", "第一行\n\n- 項目 😀")
	updated := save(t, store, first.ID, "標題", "改過的內容")
	if updated.ID != first.ID || !updated.CreatedAt.Equal(first.CreatedAt) || !updated.UpdatedAt.After(first.UpdatedAt) {
		t.Fatalf("update changed identity or time: %+v -> %+v", first, updated)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	// 備份只需要這一個檔案
	files, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(files) != 1 {
		t.Fatalf("files = %v, %v; want only the data file", files, err)
	}
	got, err := openTest(t, path).Get(ctx, first.ID)
	if err != nil || got != updated {
		t.Fatalf("got %+v, %v; want %+v", got, err, updated)
	}
}

func TestListAndSearch(t *testing.T) {
	store := openTest(t, filepath.Join(t.TempDir(), "notes.db"))
	a := save(t, store, "", "A", "今天學了 **Go** 語言")
	save(t, store, "", "B", "進度 100% 完成")
	save(t, store, "", "C", "進度 100 分")
	save(t, store, a.ID, "A", "今天學了 **Go** 語言")
	for query, want := range map[string]string{
		"": "A,C,B", "go": "A", "今天 語言": "A", "今天 進度": "", "100%": "B", "b": "B", "_": "", `\`: "", "' OR 1=1 --": "",
	} {
		if got := titles(t, store, query); got != want {
			t.Errorf("List(%q) = %q, want %q", query, got, want)
		}
	}
	list, _ := store.List(ctx, "go")
	if list[0].Excerpt != "今天學了 Go 語言" {
		t.Errorf("excerpt = %q", list[0].Excerpt)
	}
}

func TestEmptyAndMissingNotes(t *testing.T) {
	store := openTest(t, filepath.Join(t.TempDir(), "notes.db"))
	if _, err := store.Save(ctx, "", " ", "\n"); !errors.Is(err, ErrEmpty) {
		t.Errorf("save empty: %v", err)
	}
	note := save(t, store, "", "", "x")
	save(t, store, note.ID, "", "") // 清空後重寫時仍可自動儲存
	if err := store.Delete(ctx, note.ID); err != nil {
		t.Fatal(err)
	}
	_, getErr := store.Get(ctx, note.ID)
	_, saveErr := store.Save(ctx, note.ID, "", "y")
	for _, err := range []error{getErr, saveErr, store.Delete(ctx, note.ID)} {
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("after delete: %v", err)
		}
	}
}

func TestOpenRefusesOtherFiles(t *testing.T) {
	newer := filepath.Join(t.TempDir(), "newer.db")
	store := openTest(t, newer)
	if _, err := store.db.Exec("PRAGMA user_version = 99"); err != nil {
		t.Fatal(err)
	}
	store.Close()
	if _, err := Open(newer); err == nil || !strings.Contains(err.Error(), "較新的版本") {
		t.Errorf("newer file: %v", err)
	}
	damaged := filepath.Join(t.TempDir(), "damaged.db")
	content := strings.Repeat("not a database ", 100)
	if err := os.WriteFile(damaged, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(damaged); err == nil {
		t.Error("damaged file was opened")
	}
	if after, _ := os.ReadFile(damaged); string(after) != content {
		t.Error("damaged file was changed")
	}
}

func TestExport(t *testing.T) {
	store := openTest(t, filepath.Join(t.TempDir(), "notes.db"))
	save(t, store, "", `a/b: "c"?`, "內容\n")
	save(t, store, "", "Same", "1")
	save(t, store, "", "same", "2")
	save(t, store, "", "", "## 沒有標題 ../../x")
	save(t, store, "", strings.Repeat("長", 200), "3")
	result, err := store.Export(ctx, t.TempDir())
	if err != nil || result.Count != 5 {
		t.Fatalf("export: %+v, %v", result, err)
	}
	for _, name := range []string{"a b c", "Same", "same (2)", "沒有標題 .. .. x", strings.Repeat("長", 50)} {
		if _, err := os.Stat(filepath.Join(result.Folder, "2027-01-01 "+name+".md")); err != nil {
			t.Error(err)
		}
	}
	data, _ := os.ReadFile(filepath.Join(result.Folder, "2027-01-01 a b c.md"))
	if text := string(data); !strings.Contains(text, `title: "a/b: \"c\"?"`) || !strings.HasSuffix(text, "---\n\n內容\n") {
		t.Errorf("exported text:\n%s", text)
	}
}
