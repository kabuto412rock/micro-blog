package controller

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kabuto412rock/microblog/internal/model"
	csrf "github.com/utrack/gin-csrf"
)

const (
	passwordResetLifetime      = 30 * time.Minute
	passwordResetEmailCooldown = 2 * time.Minute
	passwordResetIPCooldown    = 10 * time.Second
	passwordResetQueueSize     = 32
	passwordResetIPLimit       = 4096
)

type passwordResetStore interface {
	QueuePasswordReset(email, tokenHash string, now, expiresAt time.Time, cooldown time.Duration) (bool, error)
	CompletePasswordReset(tokenHash, passwordHash string, now time.Time) (bool, error)
	PasswordResetTokenValid(tokenHash string, now time.Time) (bool, error)
}

type passwordResetMailer interface {
	SendPasswordResetEmail(ctx context.Context, recipient, resetURL string) error
}

type passwordResetService struct {
	users   passwordResetStore
	sender  passwordResetMailer
	baseURL string
	now     func() time.Time
	random  io.Reader

	requests chan passwordResetRequest
	mu       sync.Mutex
	ipLast   map[string]time.Time
}

type passwordResetRequest struct {
	email string
}

func newPasswordResetService(db *model.MyDB, sender *smtpVerificationSender, baseURL string) *passwordResetService {
	return newPasswordResetServiceWithStore(db, sender, baseURL)
}

func newPasswordResetServiceWithStore(users passwordResetStore, sender passwordResetMailer, baseURL string) *passwordResetService {
	service := &passwordResetService{
		users:    users,
		sender:   sender,
		baseURL:  strings.TrimRight(baseURL, "/"),
		now:      time.Now,
		random:   rand.Reader,
		requests: make(chan passwordResetRequest, passwordResetQueueSize),
		ipLast:   make(map[string]time.Time),
	}
	go service.mailWorker()
	return service
}

// Request queues delivery so account lookup and SMTP timing do not reveal
// whether an address belongs to a verified account.
func (s *passwordResetService) Request(email, ip string) {
	normalized, err := normalizeEmail(email)
	if err != nil || !s.allowIP(ip) {
		return
	}
	select {
	case s.requests <- passwordResetRequest{email: normalized}:
	default:
	}
}

func (s *passwordResetService) allowIP(ip string) bool {
	if ip == "" {
		ip = "unknown"
	}
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for knownIP, last := range s.ipLast {
		if now.Sub(last) >= passwordResetIPCooldown {
			delete(s.ipLast, knownIP)
		}
	}
	if last, exists := s.ipLast[ip]; exists && now.Sub(last) < passwordResetIPCooldown {
		return false
	}
	if len(s.ipLast) >= passwordResetIPLimit {
		return false
	}
	s.ipLast[ip] = now
	return true
}

func (s *passwordResetService) mailWorker() {
	for request := range s.requests {
		plainToken, tokenHash, expiresAt, err := s.newToken()
		if err != nil {
			continue
		}
		now := s.now().UTC()
		issued, err := s.users.QueuePasswordReset(request.email, tokenHash, now, expiresAt, passwordResetEmailCooldown)
		if err != nil || !issued {
			continue
		}
		resetURL := s.baseURL + "/reset-password?token=" + url.QueryEscape(plainToken)
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		_ = s.sender.SendPasswordResetEmail(ctx, request.email, resetURL)
		cancel()
	}
}

func (s *passwordResetService) TokenValid(token string) (bool, error) {
	if token == "" || len(token) > 128 {
		return false, nil
	}
	return s.users.PasswordResetTokenValid(hashPasswordResetToken(token), s.now().UTC())
}

func (s *passwordResetService) Reset(token, password, confirmation string) (bool, error) {
	if password == "" || password != confirmation {
		return false, ErrPasswordResetInput
	}
	if token == "" || len(token) > 128 {
		return false, nil
	}
	valid, err := s.TokenValid(token)
	if err != nil || !valid {
		return false, err
	}
	passwordHash, err := HashPassword(password)
	if err != nil {
		return false, err
	}
	return s.users.CompletePasswordReset(hashPasswordResetToken(token), passwordHash, s.now().UTC())
}

func (s *passwordResetService) newToken() (plain, hash string, expiresAt time.Time, err error) {
	bytes := make([]byte, 32)
	if _, err = io.ReadFull(s.random, bytes); err != nil {
		return "", "", time.Time{}, err
	}
	plain = base64.RawURLEncoding.EncodeToString(bytes)
	return plain, hashPasswordResetToken(plain), s.now().UTC().Add(passwordResetLifetime), nil
}

func hashPasswordResetToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}

var ErrPasswordResetInput = errors.New("password confirmation does not match or password is invalid")

func (e *Env) ForgotPasswordGET(c *gin.Context) {
	setPasswordResetHeaders(c)
	c.HTML(http.StatusOK, "forgotPassword.html", gin.H{"csrfToken": csrf.GetToken(c)})
}

func (e *Env) ForgotPasswordPOST(c *gin.Context) {
	setPasswordResetHeaders(c)
	if e.passwordReset != nil {
		e.passwordReset.Request(c.PostForm("email"), clientRemoteIP(c))
	}
	c.HTML(http.StatusOK, "forgotPassword.html", gin.H{
		"csrfToken": csrf.GetToken(c),
		"message":   "如果這個電子郵件地址有已驗證的帳號，我們會寄出密碼重設連結。請檢查信箱。",
	})
}

func (e *Env) ResetPasswordGET(c *gin.Context) {
	setPasswordResetHeaders(c)
	token := c.Query("token")
	valid := false
	if e.passwordReset != nil {
		valid, _ = e.passwordReset.TokenValid(token)
	}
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
	if e.passwordReset == nil {
		renderPasswordResetError(c, http.StatusServiceUnavailable, token, false, "目前無法重設密碼，請稍後再試。")
		return
	}
	password := c.PostForm("password")
	confirmation := c.PostForm("confirmPassword")
	if password != confirmation {
		renderPasswordResetError(c, http.StatusBadRequest, token, true, "兩次輸入的密碼不一致。")
		return
	}
	reset, err := e.passwordReset.Reset(token, password, confirmation)
	if err != nil || !reset {
		status := http.StatusBadRequest
		message := "這個重設連結無效、已過期或已使用。請重新申請密碼重設。"
		if errors.Is(err, ErrPasswordTooLong) {
			message = "密碼不可超過 72 bytes。"
		}
		if errors.Is(err, ErrPasswordResetInput) {
			message = "請輸入有效的新密碼並再次確認。"
		}
		if err != nil && !errors.Is(err, ErrPasswordTooLong) && !errors.Is(err, ErrPasswordResetInput) {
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

func clientRemoteIP(c *gin.Context) string {
	host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
	if err != nil {
		return c.Request.RemoteAddr
	}
	return host
}
