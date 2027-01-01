package account

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

const emailVerificationLifetime = 24 * time.Hour

var (
	ErrInvalidRegistration  = errors.New("invalid registration details")
	ErrRegistrationConflict = errors.New("account name or email is already registered")
)

// Register 建立待驗證的帳號並寄出驗證信。以相同資料重新註冊可以補寄。
func (s *Service) Register(ctx context.Context, userID, name, rawEmail, password, ip string) error {
	if s.registrationClosed {
		return ErrRegistrationClosed
	}
	registration, err := newRegistration(userID, name, rawEmail, password)
	if err != nil {
		return err
	}
	if err := s.attempts.reserve(s.now(), registrationRule(ip)); err != nil {
		return err
	}
	plainToken, err := s.prepareRegistration(&registration, password)
	if err != nil {
		return err
	}

	err = s.repo.CreatePending(ctx, registration)
	if errors.Is(err, ErrDuplicate) {
		err = s.renewRegistration(ctx, registration, password)
	} else if err != nil {
		err = fmt.Errorf("create pending account: %w", err)
	}
	if err != nil {
		return err
	}

	if err := s.mailer.SendVerificationEmail(ctx, registration.Email, s.tokenURL("/verify-email", plainToken)); err != nil {
		return fmt.Errorf("%w: %v", ErrEmailDelivery, err)
	}
	return nil
}

// CreateVerified 直接建立可以登入的帳號，不寄驗證信，也不受關閉註冊影響。
// 只供能在伺服器上執行指令的管理者使用，不可提供給網頁或 API。
func (s *Service) CreateVerified(ctx context.Context, userID, name, rawEmail, password string) error {
	registration, err := newRegistration(userID, name, rawEmail, password)
	if err != nil {
		return err
	}
	plainToken, err := s.prepareRegistration(&registration, password)
	if err != nil {
		return err
	}
	if err := s.repo.CreatePending(ctx, registration); err != nil {
		if errors.Is(err, ErrDuplicate) {
			return ErrRegistrationConflict
		}
		return fmt.Errorf("create account: %w", err)
	}
	verified, err := s.VerifyRegistration(ctx, plainToken)
	if err != nil {
		return fmt.Errorf("verify account: %w", err)
	}
	if !verified {
		return errors.New("the new account could not be verified")
	}
	return nil
}

// newRegistration 整理並檢查註冊資料
func newRegistration(userID, name, rawEmail, password string) (Registration, error) {
	userID = strings.TrimSpace(userID)
	name = strings.TrimSpace(name)
	email, ok := normalizeEmail(rawEmail)
	if !ok || userID == "" || len(userID) > 255 || name == "" || len(name) > 255 || password == "" {
		return Registration{}, ErrInvalidRegistration
	}
	if err := validateNewPassword(password); err != nil {
		return Registration{}, err
	}
	return Registration{UserID: userID, Name: name, Email: email}, nil
}

// prepareRegistration 填入密碼雜湊和驗證 token，並回傳 token 的原文
func (s *Service) prepareRegistration(registration *Registration, password string) (string, error) {
	passwordHash, err := HashPassword(password)
	if err != nil {
		return "", err
	}
	plainToken, tokenHash, expiresAt, err := s.newToken(emailVerificationLifetime)
	if err != nil {
		return "", fmt.Errorf("create email verification token: %w", err)
	}
	registration.PasswordHash, registration.TokenHash, registration.ExpiresAt = passwordHash, tokenHash, expiresAt
	return plainToken, nil
}

// renewRegistration lets a matching pending account request another link. This
// recovers from expired links or SMTP outages without exposing a token.
func (s *Service) renewRegistration(ctx context.Context, registration Registration, password string) error {
	existing, err := s.repo.Get(ctx, registration.UserID)
	if errors.Is(err, ErrNotFound) {
		return ErrRegistrationConflict
	}
	if err != nil {
		return fmt.Errorf("find pending account: %w", err)
	}
	if existing.Email != registration.Email || existing.EmailVerified || !CheckPassword(existing.PasswordHash, password) {
		return ErrRegistrationConflict
	}
	renewed, err := s.repo.RenewRegistrationToken(ctx, registration.UserID, registration.Email, registration.TokenHash, registration.ExpiresAt)
	if err != nil {
		return fmt.Errorf("update email verification token: %w", err)
	}
	if !renewed {
		return ErrRegistrationConflict
	}
	return nil
}

func (s *Service) RegistrationTokenValid(ctx context.Context, token string) (bool, error) {
	if !plausibleToken(token) {
		return false, nil
	}
	return s.repo.RegistrationTokenValid(ctx, hashToken(token), s.now().UTC())
}

// VerifyRegistration 啟用帳號並用掉 token，token 無效時回傳 false
func (s *Service) VerifyRegistration(ctx context.Context, token string) (bool, error) {
	if !plausibleToken(token) {
		return false, nil
	}
	return s.repo.VerifyRegistration(ctx, hashToken(token), s.now().UTC())
}
