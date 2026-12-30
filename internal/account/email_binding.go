package account

import (
	"context"
	"errors"
	"fmt"
)

var (
	ErrInvalidEmailBinding = errors.New("a valid email address and the current password are required")
	ErrInvalidCredentials  = errors.New("current password is incorrect or the account cannot be updated")
	ErrEmailAlreadySet     = errors.New("account already has an email address")
	ErrAccountChanged      = errors.New("account changed while the email was being set")
)

// RequestEmailBinding 為沒有信箱的舊帳號寄出綁定確認信。
// 回傳的 Account.PendingEmail 是正規化後的信箱；回傳 ErrEmailAlreadySet 時，Email 是現有的信箱。
func (s *Service) RequestEmailBinding(ctx context.Context, userID string, authVersion int64, rawEmail, password string) (Account, error) {
	email, ok := normalizeEmail(rawEmail)
	if !ok || password == "" {
		return Account{}, ErrInvalidEmailBinding
	}
	account, err := s.repo.Get(ctx, userID)
	if err != nil || account.AuthVersion != authVersion || !CheckPassword(account.PasswordHash, password) {
		return Account{PendingEmail: email}, ErrInvalidCredentials
	}
	if account.Email != "" {
		return account, ErrEmailAlreadySet
	}
	account.PendingEmail = email

	plainToken, tokenHash, expiresAt, err := s.newToken(emailVerificationLifetime)
	if err != nil {
		return account, fmt.Errorf("create email binding token: %w", err)
	}
	updated, err := s.repo.SetPendingEmail(ctx, userID, account.PasswordHash, email, tokenHash, expiresAt)
	if err != nil || !updated {
		return account, ErrAccountChanged
	}
	if err := s.mailer.SendVerificationEmail(ctx, email, s.tokenURL("/account/email/verify", plainToken)); err != nil {
		return account, fmt.Errorf("%w: %v", ErrEmailDelivery, err)
	}
	return account, nil
}

func (s *Service) EmailBindingTokenValid(ctx context.Context, token string) (bool, error) {
	if !plausibleToken(token) {
		return false, nil
	}
	return s.repo.PendingEmailTokenValid(ctx, hashToken(token), s.now().UTC())
}

// ConfirmEmailBinding 完成綁定並用掉 token。信箱已被其他帳號使用時回傳 ErrDuplicate。
func (s *Service) ConfirmEmailBinding(ctx context.Context, token string) (bool, error) {
	if !plausibleToken(token) {
		return false, nil
	}
	return s.repo.VerifyPendingEmail(ctx, hashToken(token), s.now().UTC())
}
