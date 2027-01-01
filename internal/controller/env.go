package controller

import (
	"context"

	"github.com/kabuto412rock/microblog/internal/account"
	"github.com/kabuto412rock/microblog/internal/article"
	cfg "github.com/kabuto412rock/microblog/internal/config"
)

// Env 提供處理程式需要的用例。處理程式只能透過用例讀寫資料，不直接接觸資料庫。
type Env struct {
	articles           *article.Service
	accounts           *account.Service
	cookieSecure       bool // 是否為 cookie 加上 Secure 屬性(COOKIE_SECURE)
	registrationClosed bool // 不開放註冊時隱藏註冊連結
	mailpit            bool // 是否顯示本機開發信箱的連結
}

const (
	UserKey     = "user_id"   // Key for Session & Cookie
	UserNameKey = "user_name" // Key for Cookie
)

func NewEnv(config *cfg.Config, articles *article.Service, accounts *account.Service) *Env {
	return &Env{
		articles:           articles,
		accounts:           accounts,
		cookieSecure:       config.Security.CookieSecure,
		registrationClosed: config.Security.RegistrationClosed,
		mailpit:            config.Email.SMTPHost == "mailpit",
	}
}

func (e *Env) currentAuthVersion(ctx context.Context, userID string) (int64, error) {
	return e.accounts.AuthVersion(ctx, userID)
}
