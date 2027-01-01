// Package account contains the account use cases (registration, sign-in, email
// binding and password reset) and their storage and mail boundaries.
package account

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"net/mail"
	"net/url"
	"strings"
	"sync"
	"time"
)

var (
	// ErrNotFound 由 Repository 回傳，表示查無此帳號
	ErrNotFound = errors.New("account not found")
	// ErrDuplicate 由 Repository 回傳，表示帳號或電子郵件已被使用
	ErrDuplicate = errors.New("account name or email is already in use")
	// ErrRegistrationClosed 表示網站目前不開放註冊
	ErrRegistrationClosed = errors.New("registration is closed")
	// ErrLoginFailed 表示帳號或密碼不正確，不區分是哪一個
	ErrLoginFailed = errors.New("invalid credentials")
	// ErrEmailNotVerified 只在密碼正確時回傳，不會洩漏帳號是否存在
	ErrEmailNotVerified = errors.New("email is not verified")
	// ErrEmailDelivery 表示資料已儲存，但信件沒有寄出
	ErrEmailDelivery = errors.New("could not send verification email")
)

// Account 是帳號用例看到的使用者。Email 是註冊或已綁定的信箱，空字串代表沒有；
// PendingEmail 是等待確認的綁定信箱。
type Account struct {
	UserID        string
	Name          string
	PasswordHash  string
	AuthVersion   int64
	Email         string
	EmailVerified bool
	PendingEmail  string
}

// Registration 是等待 Email 驗證的新帳號
type Registration struct {
	UserID       string
	Name         string
	Email        string
	PasswordHash string
	TokenHash    string
	ExpiresAt    time.Time
}

// Repository 儲存帳號。只會收到 token 的雜湊，不會收到 token 原文。
// 回傳 bool 的方法以 false 表示沒有符合條件的帳號。
type Repository interface {
	Get(ctx context.Context, userID string) (Account, error)

	CreatePending(ctx context.Context, registration Registration) error
	RenewRegistrationToken(ctx context.Context, userID, email, tokenHash string, expiresAt time.Time) (bool, error)
	RegistrationTokenValid(ctx context.Context, tokenHash string, now time.Time) (bool, error)
	VerifyRegistration(ctx context.Context, tokenHash string, now time.Time) (bool, error)

	SetPendingEmail(ctx context.Context, userID, passwordHash, email, tokenHash string, expiresAt time.Time) (bool, error)
	PendingEmailTokenValid(ctx context.Context, tokenHash string, now time.Time) (bool, error)
	VerifyPendingEmail(ctx context.Context, tokenHash string, now time.Time) (bool, error)

	QueuePasswordReset(ctx context.Context, email, tokenHash string, now, expiresAt time.Time, cooldown time.Duration) (bool, error)
	PasswordResetTokenValid(ctx context.Context, tokenHash string, now time.Time) (bool, error)
	CompletePasswordReset(ctx context.Context, tokenHash, passwordHash string, now time.Time) (bool, error)
}

type Mailer interface {
	SendVerificationEmail(ctx context.Context, recipient, verificationURL string) error
	SendPasswordResetEmail(ctx context.Context, recipient, resetURL string) error
}

type Options struct {
	BaseURL    string // 信件連結使用的網站網址
	Production bool
	// RegistrationClosed 為 true 時不接受新帳號，既有帳號不受影響
	RegistrationClosed bool
}

type Service struct {
	repo    Repository
	mailer  Mailer
	baseURL string
	now     func() time.Time
	random  io.Reader

	resetRequests chan string
	resetMu       sync.Mutex
	resetIPLast   map[string]time.Time

	attempts           *rateLimiter
	registrationClosed bool
}

// NewService 建立帳號用例，並啟動寄送密碼重設信的背景工作
func NewService(repo Repository, mailer Mailer, options Options) (*Service, error) {
	if err := validateBaseURL(options); err != nil {
		return nil, err
	}
	service := &Service{
		repo:          repo,
		mailer:        mailer,
		baseURL:       strings.TrimRight(options.BaseURL, "/"),
		now:           time.Now,
		random:        rand.Reader,
		resetRequests: make(chan string, passwordResetQueueSize),
		resetIPLast:   make(map[string]time.Time),
		attempts:      newRateLimiter(),

		registrationClosed: options.RegistrationClosed,
	}
	go service.passwordResetWorker()
	return service, nil
}

func validateBaseURL(options Options) error {
	base, err := url.Parse(options.BaseURL)
	if err != nil || base.Host == "" || base.User != nil || (base.Path != "" && base.Path != "/") || base.RawQuery != "" || base.Fragment != "" || (base.Scheme != "http" && base.Scheme != "https") {
		return fmt.Errorf("APP_BASE_URL must be an absolute HTTP or HTTPS origin without credentials, path, query, or fragment")
	}
	isLocalHost := strings.EqualFold(base.Hostname(), "localhost") || net.ParseIP(base.Hostname()) != nil && net.ParseIP(base.Hostname()).IsLoopback()
	if base.Scheme != "https" && !isLocalHost {
		return fmt.Errorf("APP_BASE_URL must use HTTPS outside localhost")
	}
	if options.Production && base.Scheme != "https" {
		return fmt.Errorf("APP_BASE_URL must use HTTPS in production")
	}
	return nil
}

// Get 查詢帳號，查無此帳號時回傳 ErrNotFound
func (s *Service) Get(ctx context.Context, userID string) (Account, error) {
	return s.repo.Get(ctx, userID)
}

// AuthVersion 回傳帳號目前的登入版本。重設密碼後版本會增加，舊的 session 和 JWT 隨之失效。
func (s *Service) AuthVersion(ctx context.Context, userID string) (int64, error) {
	account, err := s.repo.Get(ctx, userID)
	return account.AuthVersion, err
}

func normalizeEmail(raw string) (string, bool) {
	value := strings.TrimSpace(raw)
	address, err := mail.ParseAddress(value)
	if err != nil || address.Address != value || len(value) > 254 || strings.ContainsAny(value, "\r\n") {
		return "", false
	}
	return strings.ToLower(value), true
}
