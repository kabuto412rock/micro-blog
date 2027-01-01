package controller

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/kabuto412rock/microblog/internal/account"
	csrf "github.com/utrack/gin-csrf"
)

func (e *Env) ForgotPasswordGET(c *gin.Context) {
	setPasswordResetHeaders(c)
	c.HTML(http.StatusOK, "forgotPassword.html", gin.H{"csrfToken": csrf.GetToken(c)})
}

func (e *Env) ForgotPasswordPOST(c *gin.Context) {
	setPasswordResetHeaders(c)
	e.accounts.RequestPasswordReset(c.PostForm("email"), clientRemoteIP(c))
	c.HTML(http.StatusOK, "forgotPassword.html", gin.H{
		"csrfToken": csrf.GetToken(c),
		"message":   "如果這個電子郵件地址有已驗證的帳號，我們會寄出密碼重設連結。請檢查信箱。",
	})
}

func (e *Env) ResetPasswordGET(c *gin.Context) {
	setPasswordResetHeaders(c)
	token := c.Query("token")
	valid, _ := e.accounts.PasswordResetTokenValid(c.Request.Context(), token)
	status := http.StatusOK
	if !valid {
		status = http.StatusGone
	}
	c.HTML(status, "resetPassword.html", gin.H{
		"csrfToken": csrf.GetToken(c), "token": token, "valid": valid,
	})
}

func (e *Env) ResetPasswordPOST(c *gin.Context) {
	setPasswordResetHeaders(c)
	token := c.PostForm("token")
	password := c.PostForm("password")
	confirmation := c.PostForm("confirmPassword")
	if password != confirmation {
		renderPasswordResetError(c, http.StatusBadRequest, token, true, "兩次輸入的密碼不一致。")
		return
	}
	reset, err := e.accounts.ResetPassword(c.Request.Context(), token, password, confirmation)
	if err != nil || !reset {
		status := http.StatusBadRequest
		message := "這個重設連結無效、已過期或已使用。請重新申請密碼重設。"
		if errors.Is(err, account.ErrPasswordTooLong) {
			message = "密碼不可超過 72 bytes。"
		}
		if errors.Is(err, account.ErrPasswordTooShort) {
			message = passwordTooShortMessage
		}
		if errors.Is(err, account.ErrPasswordResetInput) {
			message = "請輸入有效的新密碼並再次確認。"
		}
		if err != nil && !errors.Is(err, account.ErrPasswordTooLong) && !errors.Is(err, account.ErrPasswordTooShort) && !errors.Is(err, account.ErrPasswordResetInput) {
			status = http.StatusInternalServerError
			message = "目前無法重設密碼，請稍後再試。"
		}
		renderPasswordResetError(c, status, token, true, message)
		return
	}
	c.HTML(http.StatusOK, "resetPassword.html", gin.H{
		"csrfToken": csrf.GetToken(c),
		"success":   "密碼已更新，請使用新密碼登入。",
	})
}

func renderPasswordResetError(c *gin.Context, status int, token string, valid bool, message string) {
	c.HTML(status, "resetPassword.html", gin.H{
		"csrfToken": csrf.GetToken(c), "token": token, "valid": valid, "error": message,
	})
}

func setPasswordResetHeaders(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "no-referrer")
	c.Header("X-Content-Type-Options", "nosniff")
}

// clientRemoteIP 是訪客的 IP。只有來自 TRUSTED_PROXIES 的連線才會採用 X-Forwarded-For，
// 其他情況使用直接連線的位址，訪客無法自行偽造。
func clientRemoteIP(c *gin.Context) string {
	return c.ClientIP()
}
