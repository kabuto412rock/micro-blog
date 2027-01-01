package controller

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/kabuto412rock/microblog/internal/account"
	csrf "github.com/utrack/gin-csrf"
)

type registrationRequest struct {
	UserID   string `json:"userID" binding:"required"`
	Username string `json:"username" binding:"required"`
	Email    string `json:"email" binding:"required"`
	Password string `json:"password" binding:"required"`
}

func (e *Env) RegisterGET(c *gin.Context) {
	if e.registrationClosed {
		_, message := registrationError(c, account.ErrRegistrationClosed)
		c.HTML(http.StatusForbidden, "register.html", gin.H{"error": message.page, "closed": true})
		return
	}
	c.HTML(http.StatusOK, "register.html", gin.H{
		"csrfToken": csrf.GetToken(c),
	})
}

func (e *Env) RegisterPOST(c *gin.Context) {
	request := registrationRequest{
		UserID: c.PostForm("userID"), Username: c.PostForm("username"),
		Email: c.PostForm("email"), Password: c.PostForm("password"),
	}
	if err := e.accounts.Register(c.Request.Context(), request.UserID, request.Username, request.Email, request.Password, clientRemoteIP(c)); err != nil {
		status, message := registrationError(c, err)
		c.HTML(status, "register.html", gin.H{
			"csrfToken": csrf.GetToken(c),
			"userID":    request.UserID,
			"username":  request.Username,
			"email":     request.Email,
			"error":     message.page,
			"closed":    errors.Is(err, account.ErrRegistrationClosed),
		})
		return
	}
	c.HTML(http.StatusAccepted, "emailVerificationSent.html", gin.H{
		"email":   request.Email,
		"mailpit": e.mailpit,
	})
}

func (e *Env) RegisterUserAPI(c *gin.Context) {
	var request registrationRequest
	if err := bindAPIJSON(c, &request); err != nil || request.UserID == "" || request.Username == "" || request.Email == "" || request.Password == "" {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "userID, username, email, and password are required"})
		return
	}
	if err := e.accounts.Register(c.Request.Context(), request.UserID, request.Username, request.Email, request.Password, clientRemoteIP(c)); err != nil {
		status, message := registrationError(c, err)
		c.AbortWithStatusJSON(status, gin.H{"error": message.api})
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"message": "Check your email for a verification link."})
}

var passwordTooShortMessage = fmt.Sprintf("密碼至少需要 %d 個字。", account.MinPasswordLength)

// registrationError 將註冊錯誤轉成狀態碼與說明。次數過多時另設定 Retry-After。
func registrationError(c *gin.Context, err error) (int, accountMessage) {
	var limited *account.RateLimitError
	switch {
	case errors.As(err, &limited):
		return http.StatusTooManyRequests, accountMessage{fmt.Sprintf("註冊次數過多，請在 %d 分鐘後再試。", setRetryAfter(c, limited)), "Too many registration attempts."}
	case errors.Is(err, account.ErrRegistrationClosed):
		return http.StatusForbidden, accountMessage{"這個網站目前不開放註冊。", "Registration is closed."}
	case errors.Is(err, account.ErrPasswordTooShort):
		return http.StatusBadRequest, accountMessage{passwordTooShortMessage, fmt.Sprintf("Password must be at least %d characters.", account.MinPasswordLength)}
	case errors.Is(err, account.ErrPasswordTooLong):
		return http.StatusBadRequest, accountMessage{"密碼不可超過 72 bytes。", "Password cannot be longer than 72 bytes."}
	case errors.Is(err, account.ErrInvalidRegistration):
		return http.StatusBadRequest, accountMessage{"請輸入有效的帳號、暱稱、電子郵件和密碼。", "Enter a valid account name, display name, email address, and password."}
	case errors.Is(err, account.ErrRegistrationConflict):
		return http.StatusConflict, accountMessage{"這個帳號或電子郵件無法註冊。", "That account name or email address cannot be registered."}
	case errors.Is(err, account.ErrEmailDelivery):
		return http.StatusServiceUnavailable, accountMessage{"驗證信沒有寄出。請用相同資料再註冊一次。", "The verification email could not be sent. Submit the same registration details again to retry."}
	default:
		return http.StatusInternalServerError, accountMessage{"目前無法註冊，請稍後再試。", "Registration is temporarily unavailable. Try again later."}
	}
}

func (e *Env) VerifyEmailGET(c *gin.Context) {
	setVerificationResponseHeaders(c)
	token := c.Query("token")
	valid, err := e.accounts.RegistrationTokenValid(c.Request.Context(), token)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "emailVerification.html", gin.H{"csrfToken": csrf.GetToken(c), "error": "Email verification is temporarily unavailable. Try again later."})
		return
	}
	if !valid {
		c.HTML(http.StatusBadRequest, "emailVerification.html", gin.H{"csrfToken": csrf.GetToken(c), "error": "This verification link is invalid or expired. Register again with the same account details to request another link."})
		return
	}
	c.HTML(http.StatusOK, "emailVerification.html", gin.H{"csrfToken": csrf.GetToken(c), "token": token})
}

func (e *Env) VerifyEmailPOST(c *gin.Context) {
	setVerificationResponseHeaders(c)
	token := c.PostForm("token")
	verified, err := e.accounts.VerifyRegistration(c.Request.Context(), token)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "emailVerification.html", gin.H{"csrfToken": csrf.GetToken(c), "error": "Email verification is temporarily unavailable. Try again later."})
		return
	}
	if !verified {
		c.HTML(http.StatusBadRequest, "emailVerification.html", gin.H{"csrfToken": csrf.GetToken(c), "error": "This verification link is invalid, expired, or already used."})
		return
	}
	c.HTML(http.StatusOK, "emailVerified.html", gin.H{"csrfToken": csrf.GetToken(c)})
}

func setVerificationResponseHeaders(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "no-referrer")
	c.Header("X-Content-Type-Options", "nosniff")
}
