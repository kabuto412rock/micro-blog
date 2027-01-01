package controller

import (
	"errors"
	"net/http"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"github.com/kabuto412rock/microblog/internal/account"
	csrf "github.com/utrack/gin-csrf"
)

// LoginPage 顯示登入表單，已登入的使用者直接前往文章列表
func (e *Env) LoginPage(c *gin.Context) {
	session := sessions.Default(c)
	userID := session.Get(UserKey)

	// 前往登入頁面
	userIDString, ok := userID.(string)
	if !ok || userIDString == "" {
		c.HTML(200, "login.html", gin.H{
			"csrfToken": csrf.GetToken(c),
		})
		return
	}
	currentVersion, err := e.currentAuthVersion(c.Request.Context(), userIDString)
	if err != nil {
		if !errors.Is(err, account.ErrNotFound) {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "authentication is temporarily unavailable"})
			return
		}
		clearLoginSession(c, session, e.cookieSecure)
		c.HTML(http.StatusOK, "login.html", gin.H{"csrfToken": csrf.GetToken(c)})
		return
	}
	if sessionAuthVersion(session) != currentVersion {
		clearLoginSession(c, session, e.cookieSecure)
		c.HTML(http.StatusOK, "login.html", gin.H{"csrfToken": csrf.GetToken(c)})
		return
	}
	// 已登入，前往文章列表頁面
	c.Redirect(http.StatusFound, "list")
}
