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
	userID = strings.TrimSpace(userID)
	name = strings.TrimSpace(name)
	email, ok := normalizeEmail(rawEmail)
	if !ok || userID == "" || len(userID) > 255 || name == "" || len(name) > 255 || password == "" {
		return ErrInvalidRegistration
	}
	if err := validateNewPassword(password); err != nil {
		return err
	}
	if err := s.attempts.reserve(s.now(), registrationRule(ip)); err != nil {
		return err
	}
	passwordHash, err := HashPassword(password)
	if err != nil {
		return err
	}
	plainToken, tokenHash, expiresAt, err := s.newToken(emailVerificationLifetime)
	if err != nil {
		return fmt.Errorf("create email verification token: %w", err)
	}

	err = s.repo.CreatePending(ctx, Registration{
		UserID: userID, Name: name, Email: email, PasswordHash: passwordHash,
		TokenHash: tokenHash, ExpiresAt: expiresAt,
	})
	if errors.Is(err, ErrDuplicate) {
		err = s.renewRegistration(ctx, userID, email, password, tokenHash, expiresAt)
	} else if err != nil {
		err = fmt.Errorf("create pending account: %w", err)
	}
	if err != nil {
		return err
	}

	if err := s.mailer.SendVerificationEmail(ctx, email, s.tokenURL("/verify-email", plainToken)); err != nil {
		return fmt.Errorf("%w: %v", ErrEmailDelivery, err)
	}
	return nil
}

// renewRegistration lets a matching pending account request another link. This
// recovers from expired links or SMTP outages without exposing a token.
func (s *Service) renewRegistration(ctx context.Context, userID, email, password, tokenHash string, expiresAt time.Time) error {
	existing, err := s.repo.Get(ctx, userID)
	if errors.Is(err, ErrNotFound) {
		return ErrRegistrationConflict
	}
	if err != nil {
		return fmt.Errorf("find pending account: %w", err)
	}
	if existing.Email != email || existing.EmailVerified || !CheckPassword(existing.PasswordHash, password) {
		return ErrRegistrationConflict
	}
	renewed, err := s.repo.RenewRegistrationToken(ctx, userID, email, tokenHash, expiresAt)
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
