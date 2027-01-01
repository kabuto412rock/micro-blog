package model

import (
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
)

type ArticlePage struct {
	Articles     []ArticleResult
	CurrentIndex int
	PageSize     int
	TotalCount   int64
}

/*
Article 資料表是MySQL資料庫UserDB中的資料表，
儲存使用者撰寫的文章
*/
type Article struct {
	ArticleID int       `gorm:"primaryKey" json:"article_id"`
	UserID    string    `gorm:"type:varchar(255);index" json:"user_id"`
	Title     string    `json:"title"`
	Content   string    `json:"content"`
	Public    bool      `gorm:"not null;default:false" json:"public"`
	CreatedAt time.Time `json:"created_at"`
	EditTime  time.Time `json:"edit_time"`
}
type ArticleResult struct {
	ArticleID int       `gorm:"article_id" json:"article_id"`
	UserID    string    `gorm:"user_id" json:"user_id"`
	Title     string    `gorm:"title" json:"title"`
	Content   string    `gorm:"content" json:"content"`
	Public    bool      `gorm:"public" json:"public"`
	CreatedAt time.Time `gorm:"created_at" json:"created_at"`
	EditTime  time.Time `gorm:"edit_time" json:"edit_time"`
	UserName  string    `gorm:"user_name" json:"user_name"`
}

const articleColumns = "articles.article_id, articles.user_id, articles.title, articles.content, articles.public, articles.created_at, articles.edit_time, users.name as user_name"

func (db MyDB) GetArticlesCount() (count int64, ok bool) {
	result := db.Model(&Article{}).Count(&count)
	if result.Error != nil {
		return count, false
	}
	return count, true
}

// ListArticlesByPage returns a stable page of all articles, most recently edited first.
func (db MyDB) ListArticlesByPage(currentPageIndex int, onePageSize int) (*ArticlePage, error) {
	return db.listArticles(currentPageIndex, onePageSize, false)
}

// ListPublicArticlesByPage returns a stable page of public articles, newest first.
func (db MyDB) ListPublicArticlesByPage(currentPageIndex int, onePageSize int) (*ArticlePage, error) {
	return db.listArticles(currentPageIndex, onePageSize, true)
}

func (db MyDB) listArticles(currentPageIndex, onePageSize int, publicOnly bool) (*ArticlePage, error) {
	if onePageSize < 1 || currentPageIndex < 1 {
		return nil, fmt.Errorf("page index and page size must be positive")
	}
	maxOffset := int64(^uint(0) >> 1)
	if int64(currentPageIndex-1) > maxOffset/int64(onePageSize) {
		return nil, fmt.Errorf("page offset is too large")
	}
	indexStart := int64(currentPageIndex-1) * int64(onePageSize)
	var count int64
	order := "articles.edit_time desc, articles.article_id desc"
	scope := func(tx *gorm.DB) *gorm.DB { return tx }
	if publicOnly {
		order = "articles.created_at desc, articles.article_id desc"
		scope = func(tx *gorm.DB) *gorm.DB { return tx.Where("articles.public = ?", true) }
	}
	if err := db.Model(&Article{}).Scopes(scope).Count(&count).Error; err != nil {
		return nil, err
	}
	articles := []ArticleResult{}

	// 執行查詢
	err := db.Model(&Article{}).
		Scopes(scope).
		Select(articleColumns).
		Joins("left join users on articles.user_id = users.user_id").
		Order(order).
		Limit(onePageSize).
		Offset(int(indexStart)).
		Scan(&articles).Error
	if err != nil {
		return nil, err
	}
	// 回傳的文章頁面資料
	page := &ArticlePage{
		Articles:     articles,
		CurrentIndex: currentPageIndex,
		PageSize:     onePageSize,
		TotalCount:   count,
	}
	return page, nil
}

// GetArticleByID loads an article and its author's display name.
func (db MyDB) GetArticleByID(articleID int) (*ArticleResult, error) {
	var article ArticleResult
	err := db.Model(&Article{}).
		Select(articleColumns).
		Joins("left join users on articles.user_id = users.user_id").
		Where("articles.article_id = ?", articleID).
		First(&article).Error
	if err != nil {
		return nil, err
	}
	return &article, nil
}

// CreateArticle inserts a new article and returns its database-assigned ID.
func (db MyDB) CreateArticle(userID, title, content string, public bool) (*Article, error) {
	now := time.Now()
	article := &Article{UserID: userID, Title: title, Content: content, Public: public, CreatedAt: now, EditTime: now}
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(article).Error; err != nil {
			return err
		}
		return saveRevision(tx, *article, true, "")
	})
	if err != nil {
		return nil, err
	}
	return article, nil
}

// UpdateArticleOwned updates the article and records a revision only when the user owns it.
// A nil public keeps the current visibility. The edit time changes only with the title or content.
func (db MyDB) UpdateArticleOwned(articleID int, userID, title, content string, public *bool, note string) (bool, error) {
	err := db.Transaction(func(tx *gorm.DB) error {
		current, err := lockOwnedArticle(tx, articleID, userID)
		if err != nil {
			return err
		}
		changed := current.Title != title || current.Content != content
		current.Title, current.Content = title, content
		if changed {
			current.EditTime = time.Now()
		}
		if public != nil {
			current.Public = *public
		}
		err = tx.Model(&Article{}).Where("article_id = ?", articleID).Updates(map[string]interface{}{
			"title": title, "content": content, "public": current.Public, "edit_time": current.EditTime,
		}).Error
		if err != nil {
			return err
		}
		return saveRevision(tx, current, changed, note)
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	return err == nil, err
}

// DeleteArticleOwned deletes the article and its revisions only when the user owns it.
func (db MyDB) DeleteArticleOwned(articleID int, userID string) (bool, error) {
	deleted := false
	err := db.Transaction(func(tx *gorm.DB) error {
		result := tx.Where("article_id = ? AND user_id = ?", articleID, userID).Delete(&Article{})
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		deleted = true
		return tx.Where("article_id = ?", articleID).Delete(&ArticleRevision{}).Error
	})
	return deleted && err == nil, err
}
