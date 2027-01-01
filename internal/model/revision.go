package model

import (
	"context"
	"errors"
	"time"

	"github.com/kabuto412rock/microblog/internal/article"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ArticleRevision 保存文章每次儲存後的內容。Number 從 1 開始，每篇文章各自遞增。
type ArticleRevision struct {
	ID        int    `gorm:"primaryKey"`
	ArticleID int    `gorm:"not null;uniqueIndex:idx_article_revision,priority:1"`
	Number    int    `gorm:"not null;uniqueIndex:idx_article_revision,priority:2"`
	Title     string `gorm:"not null"`
	Content   string `gorm:"not null"`
	Note      string `gorm:"type:varchar(255);not null;default:''"`
	Public    bool   `gorm:"not null;default:false"`
	CreatedAt time.Time
}

// backfillRevisions 將還沒有版本紀錄的文章目前的內容存成第 1 版
func backfillRevisions(db *gorm.DB) error {
	return db.Exec(`INSERT INTO article_revisions (article_id, number, title, content, note, public, created_at)
		SELECT a.article_id, 1, COALESCE(a.title, ''), COALESCE(a.content, ''), '', a.public, COALESCE(a.edit_time, a.created_at, NOW(3))
		FROM articles a LEFT JOIN article_revisions r ON r.article_id = a.article_id
		WHERE r.id IS NULL`).Error
}

// lockOwnedArticle 鎖定作者自己的文章，讓同時送出的修改依序編號
func lockOwnedArticle(tx *gorm.DB, articleID int, userID string) (Article, error) {
	var current Article
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("article_id = ? AND user_id = ?", articleID, userID).First(&current).Error
	return current, err
}

func latestRevision(tx *gorm.DB, articleID int) (ArticleRevision, error) {
	var latest ArticleRevision
	err := tx.Where("article_id = ?", articleID).Order("number desc").First(&latest).Error
	return latest, err
}

// saveRevision 在文章更新後留下紀錄。內容沒有改變時不新增版本，只更新最新版本的公開狀態與說明。
func saveRevision(tx *gorm.DB, value Article, changed bool, note string) error {
	latest, err := latestRevision(tx, value.ArticleID)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if changed || latest.ID == 0 {
		return tx.Create(&ArticleRevision{
			ArticleID: value.ArticleID, Number: latest.Number + 1, Title: value.Title, Content: value.Content,
			Note: note, Public: value.Public, CreatedAt: value.EditTime,
		}).Error
	}
	updates := map[string]any{}
	if value.Public && !latest.Public {
		updates["public"] = true
	}
	if note != "" {
		updates["note"] = note
	}
	if len(updates) == 0 {
		return nil
	}
	return tx.Model(&latest).Updates(updates).Error
}

func (r *ArticleRepository) ListRevisions(ctx context.Context, articleID int) ([]article.Revision, error) {
	var rows []ArticleRevision
	err := r.db.WithContext(ctx).Select("number", "title", "note", "public", "created_at").
		Where("article_id = ?", articleID).Order("number").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	result := make([]article.Revision, 0, len(rows))
	for _, row := range rows {
		result = append(result, fromRevision(row))
	}
	return result, nil
}

func (r *ArticleRepository) GetRevision(ctx context.Context, articleID, number int) (article.Revision, error) {
	var row ArticleRevision
	err := r.db.WithContext(ctx).Where("article_id = ? AND number = ?", articleID, number).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return article.Revision{}, article.ErrNotFound
	}
	return fromRevision(row), err
}

func (r *ArticleRepository) DeleteRevisionOwned(ctx context.Context, articleID, number int, ownerID string) error {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := lockOwnedArticle(tx, articleID, ownerID); err != nil {
			return err
		}
		latest, err := latestRevision(tx, articleID)
		if err != nil {
			return err
		}
		if latest.Number == number {
			return article.ErrLatestRevision
		}
		result := tx.Where("article_id = ? AND number = ?", articleID, number).Delete(&ArticleRevision{})
		if result.Error == nil && result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return result.Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return article.ErrNotFound
	}
	return err
}

func fromRevision(row ArticleRevision) article.Revision {
	return article.Revision{Number: row.Number, Title: row.Title, Content: row.Content, Note: row.Note, Public: row.Public, CreateTime: row.CreatedAt}
}
