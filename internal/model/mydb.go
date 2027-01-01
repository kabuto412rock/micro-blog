package model

import (
	"fmt"
	"log"
	"os"
	"time"

	cfg "github.com/kabuto412rock/microblog/internal/config"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	// Mysql的Driver
	_ "github.com/go-sql-driver/mysql"
)

type MyDB struct {
	*gorm.DB
}

/*New 產生一個MyDB實例*/
func New(config *cfg.Config) (*MyDB, error) {
	dbConfig := &config.Database
	dataSourceName := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?parseTime=true",
		dbConfig.User,
		dbConfig.Pass,
		dbConfig.Host,
		dbConfig.Port,
		dbConfig.DBName)

	// 連接本地的MySQL資料庫
	db, err := gorm.Open(mysql.Open(dataSourceName), gormConfig(log.New(os.Stdout, "\r\n", log.LstdFlags)))
	if err != nil {
		return nil, fmt.Errorf("failed to connect database: %w", err)
	}

	// Migrate the schema
	if err := db.AutoMigrate(&User{}, &Article{}, &ArticleRevision{}); err != nil {
		return nil, fmt.Errorf("failed to migrate database: %w", err)
	}
	// 舊文章沒有記錄撰寫時間，以最後編輯時間代替
	if err := db.Exec("UPDATE articles SET created_at = edit_time WHERE created_at IS NULL").Error; err != nil {
		return nil, fmt.Errorf("failed to backfill article creation times: %w", err)
	}
	if err := backfillRevisions(db); err != nil {
		return nil, fmt.Errorf("failed to backfill article revisions: %w", err)
	}
	return &MyDB{db}, nil
}

// gormConfig 沿用 GORM 預設的記錄方式，但不記錄實際的值，避免密碼雜湊、token 雜湊和信箱外洩
func gormConfig(output logger.Writer) *gorm.Config {
	return &gorm.Config{
		Logger: logger.New(output, logger.Config{
			SlowThreshold: 200 * time.Millisecond,
			LogLevel:      logger.Warn,
			Colorful:      true,
			// SQL 只顯示 ? 佔位符
			ParameterizedQueries: true,
		}),
		// MySQL 的重複鍵訊息含有重複的值，轉成 gorm.ErrDuplicatedKey 後才記錄
		TranslateError: true,
	}
}
