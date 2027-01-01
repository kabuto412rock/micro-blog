package model

import (
	"context"
	"errors"

	"github.com/kabuto412rock/microblog/internal/article"
	"gorm.io/gorm"
)

// ArticleRepository adapts the GORM models to the article use-case boundary.
type ArticleRepository struct{ db *MyDB }

func NewArticleRepository(db *MyDB) *ArticleRepository {
	return &ArticleRepository{db: db}
}

func (r *ArticleRepository) List(ctx context.Context, index, size int) (article.Page, error) {
	page, err := (&MyDB{DB: r.db.WithContext(ctx)}).ListArticlesByPage(index, size)
	if err != nil {
		return article.Page{}, err
	}
	return fromPage(page), nil
}

func (r *ArticleRepository) ListPublic(ctx context.Context, index, size int) (article.Page, error) {
	page, err := (&MyDB{DB: r.db.WithContext(ctx)}).ListPublicArticlesByPage(index, size)
	if err != nil {
		return article.Page{}, err
	}
	return fromPage(page), nil
}

func fromPage(page *ArticlePage) article.Page {
	result := article.Page{Articles: make([]article.Article, 0, len(page.Articles)), Index: page.CurrentIndex, Size: page.PageSize, TotalCount: page.TotalCount}
	for _, value := range page.Articles {
		result.Articles = append(result.Articles, fromResult(value))
	}
	return result
}

// GetPublic 將未公開的文章當成不存在
func (r *ArticleRepository) GetPublic(ctx context.Context, id int) (article.Article, error) {
	value, err := r.Get(ctx, id)
	if err == nil && !value.Public {
		return article.Article{}, article.ErrNotFound
	}
	return value, err
}

func (r *ArticleRepository) Get(ctx context.Context, id int) (article.Article, error) {
	value, err := (&MyDB{DB: r.db.WithContext(ctx)}).GetArticleByID(id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return article.Article{}, article.ErrNotFound
	}
	if err != nil {
		return article.Article{}, err
	}
	return fromResult(*value), nil
}

func (r *ArticleRepository) Create(ctx context.Context, ownerID string, draft article.Draft) (article.Article, error) {
	value, err := (&MyDB{DB: r.db.WithContext(ctx)}).CreateArticle(ownerID, draft.Title, draft.Content, draft.Public != nil && *draft.Public)
	if err != nil {
		return article.Article{}, err
	}
	return fromModel(*value), nil
}

func (r *ArticleRepository) UpdateOwned(ctx context.Context, id int, ownerID string, draft article.Draft) (article.Article, bool, error) {
	db := &MyDB{DB: r.db.WithContext(ctx)}
	updated, err := db.UpdateArticleOwned(id, ownerID, draft.Title, draft.Content, draft.Public, draft.Note)
	if err != nil || !updated {
		return article.Article{}, updated, err
	}
	value, err := db.GetArticleByID(id)
	if err != nil {
		return article.Article{}, false, err
	}
	return fromResult(*value), true, nil
}

func (r *ArticleRepository) DeleteOwned(ctx context.Context, id int, ownerID string) (bool, error) {
	return (&MyDB{DB: r.db.WithContext(ctx)}).DeleteArticleOwned(id, ownerID)
}

func fromModel(value Article) article.Article {
	return article.Article{ID: value.ArticleID, OwnerID: value.UserID, Title: value.Title, Content: value.Content, Public: value.Public, CreateTime: value.CreatedAt, EditTime: value.EditTime}
}

func fromResult(value ArticleResult) article.Article {
	return article.Article{ID: value.ArticleID, OwnerID: value.UserID, Title: value.Title, Content: value.Content, Public: value.Public, CreateTime: value.CreatedAt, EditTime: value.EditTime, AuthorName: value.UserName}
}
