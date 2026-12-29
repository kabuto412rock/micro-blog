package controller

import (
	"context"

	"github.com/gin-gonic/gin"
	cfg "github.com/kabuto412rock/microblog/internal/config"
	"github.com/kabuto412rock/microblog/internal/model"
)

type Env struct {
	*model.MyDB
	cookieSecure  bool // 是否為 cookie 加上 Secure 屬性(COOKIE_SECURE)
	registration  *emailVerificationService
	passwordReset *passwordResetService
	mailpit       bool
}

const (
	UserKey     = "user_id"   // Key for Session & Cookie
	UserNameKey = "user_name" // Key for Cookie
)

func NewEnv(config *cfg.Config) (*Env, error) {
	mydb, err := model.New(config)
	if err != nil {
		return nil, err
	}
	sender, err := newSMTPVerificationSender(*config)
	if err != nil {
		return nil, err
	}
	registration, err := newEmailVerificationService(mydb, sender, *config)
	if err != nil {
		return nil, err
	}
	return &Env{
		MyDB: mydb, cookieSecure: config.Security.CookieSecure,
		registration: registration, mailpit: config.Email.SMTPHost == "mailpit",
		passwordReset: newPasswordResetService(mydb, sender, registration.baseURL),
	}, nil
}

func (e *Env) RegisterUser(ctx context.Context, userID, username, email, password string) error {
	return e.registration.register(ctx, userID, username, email, password)
}

func (e *Env) EmailVerificationTokenValid(token string) (bool, error) {
	return e.registration.tokenValid(token)
}

func (e *Env) VerifyEmailToken(token string) (bool, error) {
	return e.registration.verify(token)
}

func NotFoundHandler(c *gin.Context, err error) {
	c.JSON(404, gin.H{
		"error": "兄弟，你的錯誤是:" + err.Error(),
	})
	c.Abort()
}
