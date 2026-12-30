package controller

import (
	"net/http"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	csrf "github.com/utrack/gin-csrf"
)

// Logout 清除登入狀態。CSRF 中介層會先驗證 token；session 已失效時同樣導回首頁。
func (e *Env) Logout(c *gin.Context) {
	clearLoginSession(c, sessions.Default(c), e.cookieSecure)
	c.Redirect(http.StatusSeeOther, "/")
	c.Abort()
}

// CSRFToken 提供目前 session 的 CSRF token，給沒有經過 Go 模板的 Vue 頁使用
func (e *Env) CSRFToken(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"csrf_token": csrf.GetToken(c)})
}
