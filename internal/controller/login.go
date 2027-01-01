package controller

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"github.com/kabuto412rock/microblog/internal/account"
	csrf "github.com/utrack/gin-csrf"
)

func (e *Env) Login(c *gin.Context) {
	userID := c.PostForm("userID")
	password := c.PostForm("password")

	// 先用帳號查使用者，再用 bcrypt 比對密碼
	user, err := e.accounts.Authenticate(c.Request.Context(), userID, password, clientRemoteIP(c))
	if err != nil {
		status, message := loginFailure(c, err)
		c.HTML(status, "login.html", gin.H{
			"title":     "登入 - MicroBlog",
			"csrfToken": csrf.GetToken(c),
			"error":     message.page,
			"loginID":   userID,
		})
		c.Abort()
		return
	}

	// 成功登入
	session := sessions.Default(c)
	session.Set(UserKey, user.UserID)
	setSessionAuthVersion(session, user.AuthVersion)
	session.Options(SessionOptions(e.cookieSecure, LoginSessionMaxAge))
	if err := session.Save(); err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
			"Fail": "Your session can't save",
		})
		return
	}
	setUserNameCookie(c, user.Name, e.cookieSecure)
	c.Redirect(http.StatusFound, "list")
	c.Abort()
}

// loginMessage 是同一個登入錯誤在網頁和 API 的說明
type loginMessage struct{ page, api string }

// loginFailure 將登入錯誤轉成狀態碼與說明。次數過多時另設定 Retry-After。
func loginFailure(c *gin.Context, err error) (int, loginMessage) {
	var limited *account.LoginLimitError
	switch {
	case errors.As(err, &limited):
		c.Header("Retry-After", strconv.Itoa(int(math.Ceil(limited.RetryAfter.Seconds()))))
		minutes := int(math.Ceil(limited.RetryAfter.Minutes()))
		return http.StatusTooManyRequests, loginMessage{fmt.Sprintf("登入失敗次數過多，請在 %d 分鐘後再試。", minutes), "too many login attempts"}
	case errors.Is(err, account.ErrEmailNotVerified):
		return http.StatusUnauthorized, loginMessage{"電子郵件尚未驗證，請先開啟驗證信中的連結。用相同資料重新註冊可以補寄驗證信。", "email is not verified"}
	case errors.Is(err, account.ErrLoginFailed):
		return http.StatusUnauthorized, loginMessage{"帳號或密碼不正確。", "invalid credentials"}
	default:
		return http.StatusServiceUnavailable, loginMessage{"目前無法登入，請稍後再試。", "authentication is temporarily unavailable"}
	}
}
