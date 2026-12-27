package controller

import (
	"net/http"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

const (
	// LoginSessionMaxAge 登入後 session cookie 的有效時間(秒)
	LoginSessionMaxAge = 3600 * 8
	// DefaultSessionMaxAge 未登入時(例如只存 CSRF 資料) session cookie 的有效時間(秒)
	DefaultSessionMaxAge = 86400 * 30
	// UserNameCookieMaxAge 使用者暱稱 cookie 的有效時間(秒)
	UserNameCookieMaxAge = 36000
)

// SessionOptions 產生 session cookie 的屬性：HttpOnly、SameSite=Lax，secure 為 true 時加上 Secure
func SessionOptions(secure bool, maxAge int) sessions.Options {
	return sessions.Options{
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	}
}

// setUserNameCookie 設定使用者暱稱 cookie(HttpOnly、SameSite=Lax，secure 為 true 時加上 Secure)
func setUserNameCookie(c *gin.Context, username string, secure bool) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(UserNameKey, username, UserNameCookieMaxAge, "/", Domain, secure, true)
}
