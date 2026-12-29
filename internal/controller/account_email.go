package controller

import (
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/gin-gonic/gin"
	mysqlDriver "github.com/go-sql-driver/mysql"
	csrf "github.com/utrack/gin-csrf"
)

func (e *Env) AccountEmailGET(c *gin.Context) {
	setVerificationResponseHeaders(c)
	userID, authVersion, ok := sessionsUserID(c)
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	user, err := e.GetUserByID(userID)
	if err != nil || user == nil || user.AuthVersion != authVersion {
		c.HTML(http.StatusInternalServerError, "accountEmail.html", gin.H{
			"csrfToken": csrf.GetToken(c),
			"error":     "目前無法讀取帳號設定，請稍後再試。",
		})
		return
	}
	data := gin.H{"csrfToken": csrf.GetToken(c)}
	if user.Email != nil {
		data["email"] = *user.Email
		data["verified"] = user.EmailVerifiedAt != nil
	} else if user.PendingEmail != nil {
		data["pendingEmail"] = *user.PendingEmail
	}
	c.HTML(http.StatusOK, "accountEmail.html", data)
}

func (e *Env) AccountEmailPOST(c *gin.Context) {
	setVerificationResponseHeaders(c)
	userID, authVersion, ok := sessionsUserID(c)
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	currentPassword := c.PostForm("password")
	email, normalizeErr := normalizeEmail(c.PostForm("email"))
	if currentPassword == "" || normalizeErr != nil {
		c.HTML(http.StatusBadRequest, "accountEmail.html", gin.H{
			"csrfToken":  csrf.GetToken(c),
			"emailInput": c.PostForm("email"),
			"error":      "請輸入有效的電子郵件地址和目前密碼。",
		})
		return
	}
	user, err := e.GetUserByID(userID)
	if err != nil || user == nil || user.AuthVersion != authVersion || !CheckPassword(user.Password, currentPassword) {
		c.HTML(http.StatusBadRequest, "accountEmail.html", gin.H{
			"csrfToken":  csrf.GetToken(c),
			"emailInput": email,
			"error":      "目前密碼不正確，或帳號目前無法更新。",
		})
		return
	}
	if user.Email != nil {
		c.HTML(http.StatusConflict, "accountEmail.html", gin.H{
			"csrfToken": csrf.GetToken(c),
			"email":     *user.Email,
			"verified":  user.EmailVerifiedAt != nil,
			"error":     "此帳號已設定電子郵件。",
		})
		return
	}

	plainToken, tokenHash, expiresAt, err := e.registration.newToken()
	if err != nil {
		c.HTML(http.StatusInternalServerError, "accountEmail.html", gin.H{
			"csrfToken":  csrf.GetToken(c),
			"emailInput": email,
			"error":      "目前無法建立驗證連結，請稍後再試。",
		})
		return
	}
	updated, err := e.SetPendingAccountEmail(userID, user.Password, email, tokenHash, expiresAt)
	if err != nil || !updated {
		c.HTML(http.StatusConflict, "accountEmail.html", gin.H{
			"csrfToken":  csrf.GetToken(c),
			"emailInput": email,
			"error":      "帳號資料剛剛有更新，請重新載入頁面後再試。",
		})
		return
	}
	verificationURL := e.registration.baseURL + "/account/email/verify?token=" + url.QueryEscape(plainToken)
	if err := e.registration.sender.SendVerificationEmail(c.Request.Context(), email, verificationURL); err != nil {
		c.HTML(http.StatusServiceUnavailable, "accountEmail.html", gin.H{
			"csrfToken":    csrf.GetToken(c),
			"pendingEmail": email,
			"error":        "驗證信寄送失敗。請重新送出相同的電子郵件地址以再試一次。",
		})
		return
	}
	c.HTML(http.StatusAccepted, "accountEmail.html", gin.H{
		"csrfToken":    csrf.GetToken(c),
		"pendingEmail": email,
		"notice":       "驗證信已寄出，請開啟信件中的連結完成綁定。",
		"mailpit":      e.mailpit,
	})
}

func (e *Env) AccountEmailVerifyGET(c *gin.Context) {
	setVerificationResponseHeaders(c)
	token := c.Query("token")
	valid, err := e.PendingAccountEmailTokenValid(hashVerificationToken(token), time.Now().UTC())
	if err != nil || !valid {
		c.HTML(http.StatusBadRequest, "accountEmailVerify.html", gin.H{
			"csrfToken": csrf.GetToken(c),
			"error":     "驗證連結無效或已過期。登入後可重新綁定電子郵件。",
		})
		return
	}
	c.HTML(http.StatusOK, "accountEmailVerify.html", gin.H{
		"csrfToken": csrf.GetToken(c),
		"token":     token,
	})
}

func (e *Env) AccountEmailVerifyPOST(c *gin.Context) {
	setVerificationResponseHeaders(c)
	tokenHash := hashVerificationToken(c.PostForm("token"))
	verified, err := e.VerifyPendingAccountEmail(tokenHash, time.Now().UTC())
	if err != nil {
		var mysqlErr *mysqlDriver.MySQLError
		if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
			c.HTML(http.StatusConflict, "accountEmailVerify.html", gin.H{
				"csrfToken": csrf.GetToken(c),
				"error":     "此電子郵件已綁定其他帳號。請登入原帳號，或使用其他電子郵件地址。",
			})
			return
		}
		c.HTML(http.StatusInternalServerError, "accountEmailVerify.html", gin.H{
			"csrfToken": csrf.GetToken(c),
			"error":     "目前無法完成驗證，請稍後再試。",
		})
		return
	}
	if !verified {
		c.HTML(http.StatusBadRequest, "accountEmailVerify.html", gin.H{
			"csrfToken": csrf.GetToken(c),
			"error":     "驗證連結無效、已過期或已使用。",
		})
		return
	}
	c.HTML(http.StatusOK, "accountEmailVerify.html", gin.H{
		"csrfToken": csrf.GetToken(c),
		"verified":  true,
	})
}
