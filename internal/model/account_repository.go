package model

import (
	"context"
	"errors"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"github.com/kabuto412rock/microblog/internal/account"
	"gorm.io/gorm"
)

const mysqlDuplicateEntry = 1062

// AccountRepository adapts the users table to the account use-case boundary.
type AccountRepository struct{ db *MyDB }

func NewAccountRepository(db *MyDB) *AccountRepository {
	return &AccountRepository{db: db}
}

// accountError 將資料庫錯誤轉成帳號用例認得的錯誤
func accountError(err error) error {
	var mysqlErr *mysqlDriver.MySQLError
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return account.ErrNotFound
	case errors.As(err, &mysqlErr) && mysqlErr.Number == mysqlDuplicateEntry:
		return account.ErrDuplicate
	default:
		return err
	}
}

func (r *AccountRepository) Get(ctx context.Context, userID string) (account.Account, error) {
	var user User
	if err := r.db.WithContext(ctx).Where("user_id = ?", userID).First(&user).Error; err != nil {
		return account.Account{}, accountError(err)
	}
	return accountFromUser(user), nil
}

func accountFromUser(user User) account.Account {
	value := account.Account{
		UserID: user.UserID, Name: user.Name, PasswordHash: user.Password, AuthVersion: user.AuthVersion,
		EmailVerified: user.EmailVerifiedAt != nil,
	}
	if user.Email != nil {
		value.Email = *user.Email
	}
	if user.PendingEmail != nil {
		value.PendingEmail = *user.PendingEmail
	}
	return value
}

func (r *AccountRepository) CreatePending(ctx context.Context, value account.Registration) error {
	return accountError(r.db.WithContext(ctx).Create(&User{
		UserID:                     value.UserID,
		Name:                       value.Name,
		Password:                   value.PasswordHash,
		Email:                      &value.Email,
		EmailVerificationTokenHash: &value.TokenHash,
		EmailVerificationExpiresAt: &value.ExpiresAt,
	}).Error)
}

func (r *AccountRepository) RenewRegistrationToken(ctx context.Context, userID, email, tokenHash string, expiresAt time.Time) (bool, error) {
	result := r.db.WithContext(ctx).Model(&User{}).
		Where("user_id = ? AND email = ? AND email_verified_at IS NULL", userID, email).
		Updates(map[string]any{
			"email_verification_token_hash": tokenHash,
			"email_verification_expires_at": expiresAt,
		})
	return result.RowsAffected == 1, result.Error
}

func (r *AccountRepository) RegistrationTokenValid(ctx context.Context, tokenHash string, now time.Time) (bool, error) {
	var count int64
	result := r.db.WithContext(ctx).Model(&User{}).
		Where("email_verification_token_hash = ? AND email_verification_expires_at > ? AND email IS NOT NULL AND email_verified_at IS NULL", tokenHash, now).
		Count(&count)
	return count == 1, result.Error
}

func (r *AccountRepository) VerifyRegistration(ctx context.Context, tokenHash string, now time.Time) (bool, error) {
	result := r.db.WithContext(ctx).Model(&User{}).
		Where("email_verification_token_hash = ? AND email_verification_expires_at > ? AND email IS NOT NULL AND email_verified_at IS NULL", tokenHash, now).
		Updates(map[string]any{
			"email_verified_at":             now,
			"email_verification_token_hash": nil,
			"email_verification_expires_at": nil,
		})
	return result.RowsAffected == 1, result.Error
}

// SetPendingEmail stores a one-time verification token only while the
// account still has the password hash the user just proved and has no email.
func (r *AccountRepository) SetPendingEmail(ctx context.Context, userID, passwordHash, email, tokenHash string, expiresAt time.Time) (bool, error) {
	result := r.db.WithContext(ctx).Model(&User{}).
		Where("user_id = ? AND password = ? AND email IS NULL", userID, passwordHash).
		Updates(map[string]any{
			"pending_email":                 email,
			"email_verification_token_hash": tokenHash,
			"email_verification_expires_at": expiresAt,
		})
	return result.RowsAffected == 1, result.Error
}

// PendingEmailTokenValid checks a legacy account email-binding token.
func (r *AccountRepository) PendingEmailTokenValid(ctx context.Context, tokenHash string, now time.Time) (bool, error) {
	var count int64
	result := r.db.WithContext(ctx).Model(&User{}).
		Where("email IS NULL AND pending_email IS NOT NULL AND email_verification_token_hash = ? AND email_verification_expires_at > ?", tokenHash, now).
		Count(&count)
	return count == 1, result.Error
}

// VerifyPendingEmail atomically binds the email and consumes its token.
func (r *AccountRepository) VerifyPendingEmail(ctx context.Context, tokenHash string, now time.Time) (bool, error) {
	result := r.db.WithContext(ctx).Model(&User{}).
		Where("email IS NULL AND pending_email IS NOT NULL AND email_verification_token_hash = ? AND email_verification_expires_at > ?", tokenHash, now).
		Updates(map[string]any{
			"email":                         gorm.Expr("pending_email"),
			"pending_email":                 nil,
			"email_verified_at":             now,
			"email_verification_token_hash": nil,
			"email_verification_expires_at": nil,
		})
	return result.RowsAffected == 1, accountError(result.Error)
}

// QueuePasswordReset replaces the outstanding reset token for a verified email.
// A persisted sent-at timestamp limits repeated mail requests across processes.
func (r *AccountRepository) QueuePasswordReset(ctx context.Context, email, tokenHash string, now, expiresAt time.Time, cooldown time.Duration) (bool, error) {
	cutoff := now.Add(-cooldown)
	result := r.db.WithContext(ctx).Model(&User{}).
		Where("email = ? AND email_verified_at IS NOT NULL AND (password_reset_sent_at IS NULL OR password_reset_sent_at <= ?)", email, cutoff).
		Updates(map[string]interface{}{
			"password_reset_token_hash": tokenHash,
			"password_reset_expires_at": expiresAt,
			"password_reset_sent_at":    now,
		})
	return result.RowsAffected == 1, result.Error
}

// CompletePasswordReset atomically replaces the password, consumes the token,
// and revokes sessions and JWTs issued before this reset.
func (r *AccountRepository) CompletePasswordReset(ctx context.Context, tokenHash, passwordHash string, now time.Time) (bool, error) {
	result := r.db.WithContext(ctx).Model(&User{}).
		Where("password_reset_token_hash = ? AND password_reset_expires_at > ? AND email_verified_at IS NOT NULL", tokenHash, now).
		Updates(map[string]interface{}{
			"password":                  passwordHash,
			"password_reset_token_hash": nil,
			"password_reset_expires_at": nil,
			"password_reset_sent_at":    nil,
			"auth_version":              gorm.Expr("auth_version + 1"),
		})
	return result.RowsAffected == 1, result.Error
}

func (r *AccountRepository) PasswordResetTokenValid(ctx context.Context, tokenHash string, now time.Time) (bool, error) {
	var count int64
	result := r.db.WithContext(ctx).Model(&User{}).
		Where("password_reset_token_hash = ? AND password_reset_expires_at > ? AND email_verified_at IS NOT NULL", tokenHash, now).
		Count(&count)
	return count == 1, result.Error
}
