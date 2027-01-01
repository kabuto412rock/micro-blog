package account

import (
	"context"
	"errors"
	"time"
)

const (
	passwordResetLifetime      = 30 * time.Minute
	passwordResetEmailCooldown = 2 * time.Minute
	passwordResetIPCooldown    = 10 * time.Second
	passwordResetQueueSize     = 32
	passwordResetIPLimit       = 4096
)

var ErrPasswordResetInput = errors.New("password confirmation does not match or password is invalid")

// RequestPasswordReset queues delivery so account lookup and SMTP timing do not
// reveal whether an address belongs to a verified account.
func (s *Service) RequestPasswordReset(email, ip string) {
	normalized, ok := normalizeEmail(email)
	if !ok || !s.allowResetIP(ip) {
		return
	}
	select {
	case s.resetRequests <- normalized:
	default:
	}
}

func (s *Service) allowResetIP(ip string) bool {
	if ip == "" {
		ip = "unknown"
	}
	now := s.now()
	s.resetMu.Lock()
	defer s.resetMu.Unlock()
	for knownIP, last := range s.resetIPLast {
		if now.Sub(last) >= passwordResetIPCooldown {
			delete(s.resetIPLast, knownIP)
		}
	}
	if last, exists := s.resetIPLast[ip]; exists && now.Sub(last) < passwordResetIPCooldown {
		return false
	}
	if len(s.resetIPLast) >= passwordResetIPLimit {
		return false
	}
	s.resetIPLast[ip] = now
	return true
}

func (s *Service) passwordResetWorker() {
	for email := range s.resetRequests {
		s.sendPasswordReset(email)
	}
}

func (s *Service) sendPasswordReset(email string) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	plainToken, tokenHash, expiresAt, err := s.newToken(passwordResetLifetime)
	if err != nil {
		return
	}
	issued, err := s.repo.QueuePasswordReset(ctx, email, tokenHash, s.now().UTC(), expiresAt, passwordResetEmailCooldown)
	if err != nil || !issued {
		return
	}
	_ = s.mailer.SendPasswordResetEmail(ctx, email, s.tokenURL("/reset-password", plainToken))
}

func (s *Service) PasswordResetTokenValid(ctx context.Context, token string) (bool, error) {
	if !plausibleToken(token) {
		return false, nil
	}
	return s.repo.PasswordResetTokenValid(ctx, hashToken(token), s.now().UTC())
}

// ResetPassword 更新密碼並用掉 token，既有的 session 和 JWT 會一併失效
func (s *Service) ResetPassword(ctx context.Context, token, password, confirmation string) (bool, error) {
	if password == "" || password != confirmation {
		return false, ErrPasswordResetInput
	}
	if err := validateNewPassword(password); err != nil {
		return false, err
	}
	valid, err := s.PasswordResetTokenValid(ctx, token)
	if err != nil || !valid {
		return false, err
	}
	passwordHash, err := HashPassword(password)
	if err != nil {
		return false, err
	}
	return s.repo.CompletePasswordReset(ctx, hashToken(token), passwordHash, s.now().UTC())
}
