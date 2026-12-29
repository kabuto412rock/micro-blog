package controller

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/mail"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"github.com/kabuto412rock/microblog/internal/config"
	"github.com/kabuto412rock/microblog/internal/model"
	"gorm.io/gorm"
)

var (
	ErrInvalidRegistration  = errors.New("invalid registration details")
	ErrRegistrationConflict = errors.New("account name or email is already registered")
	ErrEmailDelivery        = errors.New("could not send verification email")
)

const emailVerificationLifetime = 24 * time.Hour

type registrationStore interface {
	CreatePendingUser(userID, username, email, passwordHash, tokenHash string, expiresAt time.Time) error
	GetUserByID(userID string) (*model.User, error)
	UpdatePendingEmailVerification(userID, email, tokenHash string, expiresAt time.Time) (bool, error)
	EmailVerificationTokenValid(tokenHash string, now time.Time) (bool, error)
	VerifyEmailToken(tokenHash string, now time.Time) (bool, error)
}

type emailVerificationSender interface {
	SendVerificationEmail(ctx context.Context, recipient, verificationURL string) error
}

type emailVerificationService struct {
	users   registrationStore
	sender  emailVerificationSender
	baseURL string
	now     func() time.Time
	random  io.Reader
}

func newEmailVerificationService(users registrationStore, sender emailVerificationSender, settings config.Config) (*emailVerificationService, error) {
	base, err := url.Parse(settings.Email.BaseURL)
	if err != nil || base.Host == "" || base.User != nil || (base.Path != "" && base.Path != "/") || base.RawQuery != "" || base.Fragment != "" || (base.Scheme != "http" && base.Scheme != "https") {
		return nil, fmt.Errorf("APP_BASE_URL must be an absolute HTTP or HTTPS origin without credentials, path, query, or fragment")
	}
	isLocalHost := strings.EqualFold(base.Hostname(), "localhost") || net.ParseIP(base.Hostname()) != nil && net.ParseIP(base.Hostname()).IsLoopback()
	if base.Scheme != "https" && !isLocalHost {
		return nil, fmt.Errorf("APP_BASE_URL must use HTTPS outside localhost")
	}
	if strings.EqualFold(settings.Email.Environment, "production") && base.Scheme != "https" {
		return nil, fmt.Errorf("APP_BASE_URL must use HTTPS in production")
	}
	return &emailVerificationService{
		users:   users,
		sender:  sender,
		baseURL: strings.TrimRight(settings.Email.BaseURL, "/"),
		now:     time.Now,
		random:  rand.Reader,
	}, nil
}

func (s *emailVerificationService) register(ctx context.Context, userID, username, rawEmail, password string) error {
	userID = strings.TrimSpace(userID)
	username = strings.TrimSpace(username)
	email, err := normalizeEmail(rawEmail)
	if err != nil || userID == "" || len(userID) > 255 || username == "" || len(username) > 255 || password == "" {
		return ErrInvalidRegistration
	}
	passwordHash, err := HashPassword(password)
	if err != nil {
		return err
	}
	plainToken, tokenHash, expiresAt, err := s.newToken()
	if err != nil {
		return fmt.Errorf("create email verification token: %w", err)
	}

	if err := s.users.CreatePendingUser(userID, username, email, passwordHash, tokenHash, expiresAt); err != nil {
		if !isDuplicateRegistrationError(err) {
			return fmt.Errorf("create pending account: %w", err)
		}
		// A matching pending account can safely request another verification link.
		// This recovers from expired links or SMTP outages without exposing a token.
		user, lookupErr := s.users.GetUserByID(userID)
		if errors.Is(lookupErr, gorm.ErrRecordNotFound) {
			return ErrRegistrationConflict
		}
		if lookupErr != nil {
			return fmt.Errorf("find pending account: %w", lookupErr)
		}
		if user == nil || user.Email == nil || *user.Email != email || user.EmailVerifiedAt != nil || !CheckPassword(user.Password, password) {
			return ErrRegistrationConflict
		}
		updated, updateErr := s.users.UpdatePendingEmailVerification(userID, email, tokenHash, expiresAt)
		if updateErr != nil {
			return fmt.Errorf("update email verification token: %w", updateErr)
		}
		if !updated {
			return ErrRegistrationConflict
		}
	}

	verificationURL := s.baseURL + "/verify-email?token=" + url.QueryEscape(plainToken)
	if err := s.sender.SendVerificationEmail(ctx, email, verificationURL); err != nil {
		return fmt.Errorf("%w: %v", ErrEmailDelivery, err)
	}
	return nil
}

func isDuplicateRegistrationError(err error) bool {
	var mysqlErr *mysqlDriver.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}

func (s *emailVerificationService) tokenValid(token string) (bool, error) {
	if token == "" || len(token) > 128 {
		return false, nil
	}
	return s.users.EmailVerificationTokenValid(hashVerificationToken(token), s.now().UTC())
}

func (s *emailVerificationService) verify(token string) (bool, error) {
	if token == "" || len(token) > 128 {
		return false, nil
	}
	return s.users.VerifyEmailToken(hashVerificationToken(token), s.now().UTC())
}

func (s *emailVerificationService) newToken() (plain, hash string, expiresAt time.Time, err error) {
	bytes := make([]byte, 32)
	if _, err = io.ReadFull(s.random, bytes); err != nil {
		return "", "", time.Time{}, err
	}
	plain = base64.RawURLEncoding.EncodeToString(bytes)
	return plain, hashVerificationToken(plain), s.now().UTC().Add(emailVerificationLifetime), nil
}

func normalizeEmail(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	address, err := mail.ParseAddress(value)
	if err != nil || address.Address != value || len(value) > 254 || strings.ContainsAny(value, "\r\n") {
		return "", ErrInvalidRegistration
	}
	return strings.ToLower(value), nil
}

func hashVerificationToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}

type smtpVerificationSender struct {
	host       string
	port       int
	username   string
	password   string
	from       string
	requireTLS bool
}

func newSMTPVerificationSender(settings config.Config) (*smtpVerificationSender, error) {
	port, err := strconv.Atoi(settings.Email.SMTPPort)
	if err != nil || port < 1 || port > 65535 || strings.TrimSpace(settings.Email.SMTPHost) == "" {
		return nil, fmt.Errorf("SMTP_HOST and SMTP_PORT must identify a valid server")
	}
	from, err := mail.ParseAddress(settings.Email.SMTPFrom)
	if err != nil || from.Address != settings.Email.SMTPFrom || strings.ContainsAny(settings.Email.SMTPFrom, "\r\n") {
		return nil, fmt.Errorf("SMTP_FROM must be a valid email address")
	}
	return &smtpVerificationSender{
		host:       settings.Email.SMTPHost,
		port:       port,
		username:   settings.Email.SMTPUsername,
		password:   settings.Email.SMTPPassword,
		from:       settings.Email.SMTPFrom,
		requireTLS: settings.Email.SMTPTLS,
	}, nil
}

func (s *smtpVerificationSender) SendVerificationEmail(ctx context.Context, recipient, verificationURL string) error {
	return s.sendEmail(ctx, recipient, "Verify your MicroBlog email",
		"Open this link to verify your email address. It expires in 24 hours.\r\n\r\n"+verificationURL)
}

func (s *smtpVerificationSender) SendPasswordResetEmail(ctx context.Context, recipient, resetURL string) error {
	return s.sendEmail(ctx, recipient, "Reset your MicroBlog password",
		"Open this link to reset your password. It expires in 30 minutes and can only be used once.\r\n"+
			"If you did not request this change, you can ignore this email.\r\n\r\n"+resetURL)
}

func (s *smtpVerificationSender) sendEmail(ctx context.Context, recipient, subject, text string) error {
	address, err := mail.ParseAddress(recipient)
	if err != nil || address.Address != recipient {
		return fmt.Errorf("invalid recipient email address")
	}
	to := net.JoinHostPort(s.host, strconv.Itoa(s.port))
	dialer := net.Dialer{Timeout: 10 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", to)
	if err != nil {
		return fmt.Errorf("connect to SMTP server: %w", err)
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	}
	client, err := smtp.NewClient(conn, s.host)
	if err != nil {
		return fmt.Errorf("start SMTP session: %w", err)
	}
	defer client.Close()
	if s.requireTLS {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return fmt.Errorf("SMTP server does not offer required STARTTLS")
		}
		if err := client.StartTLS(&tls.Config{MinVersion: tls.VersionTLS12, ServerName: s.host}); err != nil {
			return fmt.Errorf("enable SMTP TLS: %w", err)
		}
	}
	if s.username != "" {
		state, ok := client.TLSConnectionState()
		if !ok || !state.HandshakeComplete {
			return fmt.Errorf("SMTP authentication requires TLS")
		}
		if err := client.Auth(smtp.PlainAuth("", s.username, s.password, s.host)); err != nil {
			return fmt.Errorf("authenticate to SMTP server: %w", err)
		}
	}
	from, err := mail.ParseAddress(s.from)
	if err != nil {
		return fmt.Errorf("invalid sender address")
	}
	if err := client.Mail(from.Address); err != nil {
		return fmt.Errorf("set SMTP sender: %w", err)
	}
	if err := client.Rcpt(address.Address); err != nil {
		return fmt.Errorf("set SMTP recipient: %w", err)
	}
	body, err := client.Data()
	if err != nil {
		return fmt.Errorf("start SMTP message: %w", err)
	}
	message := "From: " + (&mail.Address{Address: from.Address}).String() + "\r\n" +
		"To: " + (&mail.Address{Address: address.Address}).String() + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"\r\n" +
		text + "\r\n"
	if _, err := io.WriteString(body, message); err != nil {
		_ = body.Close()
		return fmt.Errorf("write SMTP message: %w", err)
	}
	if err := body.Close(); err != nil {
		return fmt.Errorf("send SMTP message: %w", err)
	}
	if err := client.Quit(); err != nil {
		return fmt.Errorf("finish SMTP session: %w", err)
	}
	return nil
}
