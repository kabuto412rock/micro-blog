package controller

import (
	"errors"
	"net/http"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"github.com/kabuto412rock/microblog/internal/account"
)

// LoginPage 顯示登入表單，已登入的使用者直接前往文章列表
func (e *Env) LoginPage(c *gin.Context) {
	session := sessions.Default(c)
	userID := session.Get(UserKey)

	// 前往登入頁面
	userIDString, ok := userID.(string)
	if !ok || userIDString == "" {
		e.renderLogin(c, http.StatusOK, gin.H{})
		return
	}
	currentVersion, err := e.currentAuthVersion(c.Request.Context(), userIDString)
	if err != nil {
		if !errors.Is(err, account.ErrNotFound) {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "authentication is temporarily unavailable"})
			return
		}
		clearLoginSession(c, session, e.cookieSecure)
		e.renderLogin(c, http.StatusOK, gin.H{})
		return
	}
	if sessionAuthVersion(session) != currentVersion {
		clearLoginSession(c, session, e.cookieSecure)
		e.renderLogin(c, http.StatusOK, gin.H{})
		return
	}
	// 已登入，前往文章列表頁面
	c.Redirect(http.StatusFound, "list")
}
