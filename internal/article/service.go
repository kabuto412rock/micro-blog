// Package article contains the article use cases and their storage boundary.
package article

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrInvalid  = errors.New("invalid article")
	ErrNotFound = errors.New("article not found")
)

type Article struct {
	ID         int
	OwnerID    string
	Title      string
	Content    string
	Public     bool // 未登入的訪客也能閱讀
	CreateTime time.Time
	EditTime   time.Time
	AuthorName string
}

// Draft 是作者送出的內容。Public 為 nil 時，新文章不公開，既有文章維持原狀。
type Draft struct {
	Title   string
	Content string
	Public  *bool
	Note    string // 這次為什麼修改，選填
}

type Page struct {
	Articles   []Article
	Index      int
	Size       int
	TotalCount int64
}

type Repository interface {
	List(context.Context, int, int) (Page, error)
	Get(context.Context, int) (Article, error)
	ListPublic(context.Context, int, int) (Page, error)
	GetPublic(context.Context, int) (Article, error)
	Create(context.Context, string, Draft) (Article, error)
	UpdateOwned(context.Context, int, string, Draft) (Article, bool, error)
	DeleteOwned(context.Context, int, string) (bool, error)

	// ListRevisions 由舊到新列出所有版本，不含內容
	ListRevisions(context.Context, int) ([]Revision, error)
	GetRevision(ctx context.Context, articleID, number int) (Revision, error)
	// DeleteRevisionOwned 不能刪除最新的版本，會回傳 ErrLatestRevision
	DeleteRevisionOwned(ctx context.Context, articleID, number int, ownerID string) error
}

type Service struct{ repo Repository }

func NewService(repo Repository) *Service { return &Service{repo: repo} }

func (s *Service) List(ctx context.Context, index, size int) (Page, error) {
	if index < 1 || size < 1 || size > 25 {
		return Page{}, fmt.Errorf("%w: pageIndex must be positive and pageSize between 1 and 25", ErrInvalid)
	}
	return s.repo.List(ctx, index, size)
}

func (s *Service) Get(ctx context.Context, id int) (Article, error) {
	if id < 1 {
		return Article{}, fmt.Errorf("%w: article id must be positive", ErrInvalid)
	}
	value, err := s.repo.Get(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return Article{}, ErrNotFound
	}
	return value, err
}

// ListPublic 依撰寫時間由新到舊列出公開文章。
func (s *Service) ListPublic(ctx context.Context, index, size int) (Page, error) {
	if index < 1 || size < 1 || size > 25 {
		return Page{}, fmt.Errorf("%w: page index must be positive and page size between 1 and 25", ErrInvalid)
	}
	return s.repo.ListPublic(ctx, index, size)
}

// GetPublic 讀取公開文章。未公開的文章視為不存在，避免洩漏它的存在。
func (s *Service) GetPublic(ctx context.Context, id int) (Article, error) {
	if id < 1 {
		return Article{}, ErrNotFound
	}
	value, err := s.repo.GetPublic(ctx, id)
	if err != nil {
		return Article{}, err
	}
	if !value.Public {
		return Article{}, ErrNotFound
	}
	return value, nil
}

func (s *Service) Create(ctx context.Context, ownerID string, draft Draft) (Article, error) {
	if err := validate(draft); err != nil {
		return Article{}, err
	}
	return s.repo.Create(ctx, ownerID, draft)
}

func (s *Service) Update(ctx context.Context, id int, ownerID string, draft Draft) (Article, error) {
	if id < 1 {
		return Article{}, fmt.Errorf("%w: article id must be positive", ErrInvalid)
	}
	if err := validate(draft); err != nil {
		return Article{}, err
	}
	draft.Note = strings.TrimSpace(draft.Note)
	value, found, err := s.repo.UpdateOwned(ctx, id, ownerID, draft)
	if err != nil {
		return Article{}, err
	}
	if !found {
		return Article{}, ErrNotFound
	}
	return value, nil
}

func (s *Service) Delete(ctx context.Context, id int, ownerID string) error {
	if id < 1 {
		return fmt.Errorf("%w: article id must be positive", ErrInvalid)
	}
	found, err := s.repo.DeleteOwned(ctx, id, ownerID)
	if err != nil {
		return err
	}
	if !found {
		return ErrNotFound
	}
	return nil
}

func validate(draft Draft) error {
	if strings.TrimSpace(draft.Title) == "" {
		return fmt.Errorf("%w: title is required", ErrInvalid)
	}
	if len(draft.Title) > 255 {
		return fmt.Errorf("%w: title must be at most 255 bytes", ErrInvalid)
	}
	if strings.TrimSpace(draft.Content) == "" {
		return fmt.Errorf("%w: content is required", ErrInvalid)
	}
	if utf8.RuneCountInString(draft.Note) > MaxNoteRunes {
		return fmt.Errorf("%w: note must be at most %d characters", ErrInvalid, MaxNoteRunes)
	}
	return nil
}
