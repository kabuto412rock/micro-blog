package controller

import (
	"errors"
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
	c.HTML(http.StatusOK, "register.html", gin.H{
		"csrfToken": csrf.GetToken(c),
	})
}

func (e *Env) RegisterPOST(c *gin.Context) {
	request := registrationRequest{
		UserID: c.PostForm("userID"), Username: c.PostForm("username"),
		Email: c.PostForm("email"), Password: c.PostForm("password"),
	}
	if err := e.accounts.Register(c.Request.Context(), request.UserID, request.Username, request.Email, request.Password); err != nil {
		status, message := registrationError(err)
		c.HTML(status, "register.html", gin.H{
			"csrfToken": csrf.GetToken(c),
			"userID":    request.UserID,
			"username":  request.Username,
			"email":     request.Email,
			"error":     message,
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
	if err := e.accounts.Register(c.Request.Context(), request.UserID, request.Username, request.Email, request.Password); err != nil {
		status, message := registrationError(err)
		c.AbortWithStatusJSON(status, gin.H{"error": message})
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"message": "Check your email for a verification link."})
}

func registrationError(err error) (int, string) {
	switch {
	case errors.Is(err, account.ErrInvalidRegistration), errors.Is(err, account.ErrPasswordTooLong):
		if errors.Is(err, account.ErrPasswordTooLong) {
			return http.StatusBadRequest, "Password cannot be longer than 72 bytes."
		}
		return http.StatusBadRequest, "Enter a valid account name, display name, email address, and password."
	case errors.Is(err, account.ErrRegistrationConflict):
		return http.StatusConflict, "That account name or email address cannot be registered."
	case errors.Is(err, account.ErrEmailDelivery):
		return http.StatusServiceUnavailable, "The verification email could not be sent. Submit the same registration details again to retry."
	default:
		return http.StatusInternalServerError, "Registration is temporarily unavailable. Try again later."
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
