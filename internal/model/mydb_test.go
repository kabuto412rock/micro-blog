package model

import (
	"testing"

	cfg "github.com/kabuto412rock/microblog/internal/config"
	"gorm.io/gorm/logger"
)

func TestNewReturnsErrorWhenDBUnreachable(t *testing.T) {
	logger.Default = logger.Discard // 避免連線失敗的 log 干擾測試輸出

	config := &cfg.Config{}
	config.Database.User = "dbuser"
	config.Database.Pass = "password"
	config.Database.DBName = "UserDB"
	config.Database.Host = "127.0.0.1"
	config.Database.Port = "1" // 沒有服務在聽的 port

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("New() panicked: %v", r)
		}
	}()
	db, err := New(config)
	if err == nil {
		t.Fatal("New() error = nil, want connection error")
	}
	if db != nil {
		t.Errorf("New() db = %v, want nil on error", db)
	}
}
