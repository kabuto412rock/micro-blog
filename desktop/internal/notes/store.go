// Package notes 將紀錄存在本機的 SQLite 檔案
package notes

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"

	"github.com/kabuto412rock/microblog/internal/markdown"
)

var (
	ErrNotFound = errors.New("找不到這篇紀錄")
	ErrEmpty    = errors.New("紀錄沒有內容")
)

const excerptLength = 60

// 每次修改資料表就在最後加一項，已經發佈的項目不可更改
var migrations = []string{
	`CREATE TABLE notes (
		id         TEXT PRIMARY KEY,
		title      TEXT NOT NULL,
		content    TEXT NOT NULL,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	) STRICT;
	CREATE INDEX notes_updated_at ON notes (updated_at DESC);`,
}

// Note 的 ID 是 UUID，日後和網站同步時不會和其他裝置重複
type Note struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type Summary struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Excerpt   string    `json:"excerpt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type Store struct {
	db  *sql.DB
	now func() time.Time
}

// Open 開啟資料檔，不存在時建立。
// 不使用 WAL，所有資料都在同一個檔案裡，關閉程式後複製它就是完整的備份。
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("建立資料夾: %w", err)
	}
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=synchronous(FULL)")
	if err != nil {
		return nil, fmt.Errorf("開啟資料檔: %w", err)
	}
	db.SetMaxOpenConns(1)
	if err := migrate(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("開啟資料檔 %s: %w", path, err)
	}
	return &Store{db: db, now: time.Now}, nil
}

func migrate(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version > len(migrations) {
		return errors.New("資料檔由較新的版本建立，請更新程式")
	}
	if version == len(migrations) {
		return nil
	}
	for _, statement := range migrations[version:] {
		if _, err := tx.Exec(statement); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", len(migrations))); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) Close() error { return s.db.Close() }

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// List 由最近修改的開始列出。query 以空白分隔，每個詞都要出現在標題或內容裡。
func (s *Store) List(ctx context.Context, query string) ([]Summary, error) {
	// 摘要只需要開頭，不必讀出整篇長文
	statement := "SELECT id, title, substr(content, 1, 2000), updated_at FROM notes WHERE 1 = 1"
	var args []any
	for _, word := range strings.Fields(query) {
		statement += ` AND (title LIKE ? ESCAPE '\' OR content LIKE ? ESCAPE '\')`
		pattern := "%" + likeEscaper.Replace(word) + "%"
		args = append(args, pattern, pattern)
	}
	rows, err := s.db.QueryContext(ctx, statement+" ORDER BY updated_at DESC, id DESC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Summary{}
	for rows.Next() {
		var item Summary
		var content string
		var updated int64
		if err := rows.Scan(&item.ID, &item.Title, &content, &updated); err != nil {
			return nil, err
		}
		item.Excerpt = markdown.Excerpt(content, excerptLength)
		item.UpdatedAt = time.UnixMilli(updated).UTC()
		result = append(result, item)
	}
	return result, rows.Err()
}

func (s *Store) Get(ctx context.Context, id string) (Note, error) {
	return scanNote(s.db.QueryRowContext(ctx, "SELECT id, title, content, created_at, updated_at FROM notes WHERE id = ?", id))
}

// Save 新增或更新紀錄，id 是空字串時新增
func (s *Store) Save(ctx context.Context, id, title, content string) (Note, error) {
	title = strings.TrimSpace(title)
	now := s.now().UnixMilli()
	if id != "" {
		return scanNote(s.db.QueryRowContext(ctx,
			"UPDATE notes SET title = ?, content = ?, updated_at = ? WHERE id = ? RETURNING id, title, content, created_at, updated_at",
			title, content, now, id))
	}
	if title == "" && strings.TrimSpace(content) == "" {
		return Note{}, ErrEmpty
	}
	newID, err := uuid.NewV7()
	if err != nil {
		return Note{}, err
	}
	return scanNote(s.db.QueryRowContext(ctx,
		"INSERT INTO notes (id, title, content, created_at, updated_at) VALUES (?, ?, ?, ?, ?) RETURNING id, title, content, created_at, updated_at",
		newID.String(), title, content, now, now))
}

func (s *Store) Delete(ctx context.Context, id string) error {
	result, err := s.db.ExecContext(ctx, "DELETE FROM notes WHERE id = ?", id)
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err != nil || count == 0 {
		return errors.Join(err, ErrNotFound)
	}
	return nil
}

func scanNote(row *sql.Row) (Note, error) {
	var note Note
	var created, updated int64
	err := row.Scan(&note.ID, &note.Title, &note.Content, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return Note{}, ErrNotFound
	}
	if err != nil {
		return Note{}, err
	}
	note.CreatedAt = time.UnixMilli(created).UTC()
	note.UpdatedAt = time.UnixMilli(updated).UTC()
	return note, nil
}
