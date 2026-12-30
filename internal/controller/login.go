package controller

import (
	"net/http"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

func (e *Env) Login(c *gin.Context) {
	userID := c.PostForm("userID")
	password := c.PostForm("password")

	// 先用帳號查使用者，再用 bcrypt 比對密碼
	user, ok := e.accounts.Authenticate(c.Request.Context(), userID, password)
	if !ok {
		// 登入失敗
		c.JSON(200, gin.H{
			"Login": "Fail",
		})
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
