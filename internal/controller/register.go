package controller

import (
	"errors"
	"net/http"

	csrf "github.com/utrack/gin-csrf"

	"github.com/gin-gonic/gin"
)

// RegisterGET 返回一個註冊頁面
func (e Env) RegisterGET(c *gin.Context) {
	c.HTML(200, "register.html", gin.H{
		"csrfToken": csrf.GetToken(c),
	})
}

// RegisterPOST 處理由reigster.html發送的POST註冊請求
func (e Env) RegisterPOST(c *gin.Context) {
	// 取得 Post請求內的帳號
	userID := c.PostForm("userID")
	// 取得 Post請求內的暱稱
	username := c.PostForm("username")
	// 取得 Post請求內的密碼並以 bcrypt 雜湊
	passwordHash, err := HashPassword(c.PostForm("password"))
	if err != nil {
		msg := "無法新建此帳號"
		if errors.Is(err, ErrPasswordTooLong) {
			msg = "密碼不可超過 72 bytes"
		}
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": msg})
		return
	}

	// 根據帳號、密碼雜湊新增一個User
	if ok := e.CreateUser(userID, username, passwordHash); !ok {
		c.AbortWithStatusJSON(http.StatusPermanentRedirect,
			gin.H{
				"error": "無法新建此帳號",
			})
		return
	}
	// 成功建立User帳號，轉址到主頁面讓使用者自己登入。
	c.Redirect(http.StatusFound, "/")
	c.Abort()
}
