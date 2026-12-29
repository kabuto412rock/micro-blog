package model

import (
	"time"

	"gorm.io/gorm"
)

// QueuePasswordReset replaces the outstanding reset token for a verified email.
// A persisted sent-at timestamp limits repeated mail requests across processes.
func (db MyDB) QueuePasswordReset(email, tokenHash string, now, expiresAt time.Time, cooldown time.Duration) (bool, error) {
	cutoff := now.Add(-cooldown)
	result := db.Model(&User{}).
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
func (db MyDB) CompletePasswordReset(tokenHash, passwordHash string, now time.Time) (bool, error) {
	result := db.Model(&User{}).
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

func (db MyDB) PasswordResetTokenValid(tokenHash string, now time.Time) (bool, error) {
	var count int64
	result := db.Model(&User{}).
		Where("password_reset_token_hash = ? AND password_reset_expires_at > ? AND email_verified_at IS NOT NULL", tokenHash, now).
		Count(&count)
	return count == 1, result.Error
}
