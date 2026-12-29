package model

import (
	"fmt"
	"time"
)

type ArticlePage struct {
	Articles           []ArticleResult
	CurrentIndex       int
	AnotherPageIndices []int
	PageSize           int
	TotalCount         int64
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
	EditTime  time.Time `json:"edit_time"`
}
type ArticleResult struct {
	ArticleID int       `gorm:"article_id" json:"article_id"`
	UserID    string    `gorm:"user_id" json:"user_id"`
	Title     string    `gorm:"title" json:"title"`
	Content   string    `gorm:"content" json:"content"`
	EditTime  time.Time `gorm:"edit_time" json:"edit_time"`
	UserName  string    `gorm:"user_name" json:"user_name"`
}

func (db MyDB) GetArticlesCount() (count int64, ok bool) {
	result := db.Model(&Article{}).Count(&count)
	if result.Error != nil {
		return count, false
	}
	return count, true
}

// GetArticlesByPage 利用取得 某一頁的文章
// currentPageIndex 指定要的頁數文章，從1開始
// onePageSize 一個頁面所呈現的文章個數，Ex: onePageSize=10，回傳的articles數量最多不超過10個
func (db MyDB) GetArticlePageByIndex(currentPageIndex int, onePageSize int) (page *ArticlePage, ok bool) {
	page, err := db.ListArticlesByPage(currentPageIndex, onePageSize)
	return page, err == nil
}

// ListArticlesByPage returns a stable page of articles and its total count.
func (db MyDB) ListArticlesByPage(currentPageIndex int, onePageSize int) (*ArticlePage, error) {
	if onePageSize < 1 || currentPageIndex < 1 {
		return nil, fmt.Errorf("page index and page size must be positive")
	}
	maxOffset := int64(^uint(0) >> 1)
	if int64(currentPageIndex-1) > maxOffset/int64(onePageSize) {
		return nil, fmt.Errorf("page offset is too large")
	}
	indexStart := int64(currentPageIndex-1) * int64(onePageSize)
	var count int64
	if err := db.Model(&Article{}).Count(&count).Error; err != nil {
		return nil, err
	}
	articles := []ArticleResult{}

	// 執行查詢
	err := db.Model(&Article{}).
		Select("articles.article_id, articles.user_id, articles.title, articles.content, articles.edit_time, users.name as user_name").
		Joins("left join users on articles.user_id = users.user_id").
		Order("articles.edit_time desc, articles.article_id desc").
		Limit(onePageSize).
		Offset(int(indexStart)).
		Scan(&articles).Error
	if err != nil {
		return nil, err
	}
	allPageCount := int(count) / onePageSize
	if count%int64(onePageSize) != 0 {
		allPageCount++
	}
	// 產生ArticlePage底部文章列表的連結索引值
	var anotherPageIndices []int

	// 底部文章連結最小頁數的索引
	var anotherPageIndexStart int = currentPageIndex - 2
	if anotherPageIndexStart < 1 {
		anotherPageIndexStart = 1
	}
	// 底部文章連結最大頁數的索引
	var anotherPageIndexEnd int = currentPageIndex + 2
	if anotherPageIndexEnd > allPageCount {
		anotherPageIndexEnd = allPageCount
	}
	for i := anotherPageIndexStart; i <= anotherPageIndexEnd; i++ {
		anotherPageIndices = append(anotherPageIndices, i)
	}

	// 回傳的文章頁面資料
	page := &ArticlePage{
		Articles:           articles,
		CurrentIndex:       currentPageIndex,
		AnotherPageIndices: anotherPageIndices,
		PageSize:           onePageSize,
		TotalCount:         count,
	}
	return page, nil
}

// GetArticleByID loads an article and its author's display name.
func (db MyDB) GetArticleByID(articleID int) (*ArticleResult, error) {
	var article ArticleResult
	err := db.Model(&Article{}).
		Select("articles.article_id, articles.user_id, articles.title, articles.content, articles.edit_time, users.name as user_name").
		Joins("left join users on articles.user_id = users.user_id").
		Where("articles.article_id = ?", articleID).
		First(&article).Error
	if err != nil {
		return nil, err
	}
	return &article, nil
}

// CreateArticle inserts a new article and returns its database-assigned ID.
func (db MyDB) CreateArticle(userID, title, content string) (*Article, error) {
	article := &Article{UserID: userID, Title: title, Content: content, EditTime: time.Now()}
	if err := db.Create(article).Error; err != nil {
		return nil, err
	}
	return article, nil
}

// UpdateArticleOwned updates the article only when the user owns it.
func (db MyDB) UpdateArticleOwned(articleID int, userID, title, content string) (bool, error) {
	result := db.Model(&Article{}).
		Where("article_id = ? AND user_id = ?", articleID, userID).
		Updates(map[string]interface{}{"title": title, "content": content, "edit_time": time.Now()})
	if result.Error != nil || result.RowsAffected > 0 {
		return result.RowsAffected > 0, result.Error
	}
	var count int64
	err := db.Model(&Article{}).Where("article_id = ? AND user_id = ?", articleID, userID).Count(&count).Error
	return count > 0, err
}

// DeleteArticleOwned deletes the article only when the user owns it.
func (db MyDB) DeleteArticleOwned(articleID int, userID string) (bool, error) {
	result := db.Where("article_id = ? AND user_id = ?", articleID, userID).Delete(&Article{})
	return result.RowsAffected > 0, result.Error
}

/*插入(新增)一個Article*/
func (db MyDB) InsertArticle(a Article) (ok bool) {
	_, err := db.CreateArticle(a.UserID, a.Title, a.Content)
	return err == nil
}

// 更新一個Article
func (db MyDB) UpdateArticle(a Article) (ok bool) {
	ok, err := db.UpdateArticleOwned(a.ArticleID, a.UserID, a.Title, a.Content)
	return ok && err == nil
}

// 刪除一個Article
func (db MyDB) DeleteArticle(articleID int, userID string) (ok bool) {
	ok, err := db.DeleteArticleOwned(articleID, userID)
	return ok && err == nil
}
