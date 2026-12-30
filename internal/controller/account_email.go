package controller

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/kabuto412rock/microblog/internal/account"
	csrf "github.com/utrack/gin-csrf"
)

func (e *Env) AccountEmailGET(c *gin.Context) {
	setVerificationResponseHeaders(c)
	userID, authVersion, ok := sessionsUserID(c)
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	user, err := e.accounts.Get(c.Request.Context(), userID)
	if err != nil || user.AuthVersion != authVersion {
		c.HTML(http.StatusInternalServerError, "accountEmail.html", gin.H{
			"csrfToken": csrf.GetToken(c),
			"error":     "目前無法讀取帳號設定，請稍後再試。",
		})
		return
	}
	data := gin.H{"csrfToken": csrf.GetToken(c)}
	if user.Email != "" {
		data["email"] = user.Email
		data["verified"] = user.EmailVerified
	} else if user.PendingEmail != "" {
		data["pendingEmail"] = user.PendingEmail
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
	result, err := e.accounts.RequestEmailBinding(c.Request.Context(), userID, authVersion, c.PostForm("email"), c.PostForm("password"))
	if err != nil {
		renderEmailBindingError(c, result, err)
		return
	}
	c.HTML(http.StatusAccepted, "accountEmail.html", gin.H{
		"csrfToken":    csrf.GetToken(c),
		"pendingEmail": result.PendingEmail,
		"notice":       "驗證信已寄出，請開啟信件中的連結完成綁定。",
		"mailpit":      e.mailpit,
	})
}

func renderEmailBindingError(c *gin.Context, result account.Account, err error) {
	status := http.StatusInternalServerError
	data := gin.H{"csrfToken": csrf.GetToken(c)}
	switch {
	case errors.Is(err, account.ErrInvalidEmailBinding):
		status = http.StatusBadRequest
		data["emailInput"] = c.PostForm("email")
		data["error"] = "請輸入有效的電子郵件地址和目前密碼。"
	case errors.Is(err, account.ErrInvalidCredentials):
		status = http.StatusBadRequest
		data["emailInput"] = result.PendingEmail
		data["error"] = "目前密碼不正確，或帳號目前無法更新。"
	case errors.Is(err, account.ErrEmailAlreadySet):
		status = http.StatusConflict
		data["email"] = result.Email
		data["verified"] = result.EmailVerified
		data["error"] = "此帳號已設定電子郵件。"
	case errors.Is(err, account.ErrAccountChanged):
		status = http.StatusConflict
		data["emailInput"] = result.PendingEmail
		data["error"] = "帳號資料剛剛有更新，請重新載入頁面後再試。"
	case errors.Is(err, account.ErrEmailDelivery):
		status = http.StatusServiceUnavailable
		data["pendingEmail"] = result.PendingEmail
		data["error"] = "驗證信寄送失敗。請重新送出相同的電子郵件地址以再試一次。"
	default:
		data["emailInput"] = result.PendingEmail
		data["error"] = "目前無法建立驗證連結，請稍後再試。"
	}
	c.HTML(status, "accountEmail.html", data)
}

func (e *Env) AccountEmailVerifyGET(c *gin.Context) {
	setVerificationResponseHeaders(c)
	token := c.Query("token")
	valid, err := e.accounts.EmailBindingTokenValid(c.Request.Context(), token)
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
	verified, err := e.accounts.ConfirmEmailBinding(c.Request.Context(), c.PostForm("token"))
	if err != nil {
		if errors.Is(err, account.ErrDuplicate) {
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
