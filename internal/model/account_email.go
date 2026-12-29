package model

import (
	"time"

	"gorm.io/gorm"
)

// SetPendingAccountEmail stores a one-time verification token only while the
// account still has the password hash the user just proved and has no email.
func (db MyDB) SetPendingAccountEmail(userID, passwordHash, email, tokenHash string, expiresAt time.Time) (bool, error) {
	result := db.Model(&User{}).
		Where("user_id = ? AND password = ? AND email IS NULL", userID, passwordHash).
		Updates(map[string]any{
			"pending_email":                 email,
			"email_verification_token_hash": tokenHash,
			"email_verification_expires_at": expiresAt,
		})
	return result.RowsAffected == 1, result.Error
}

// PendingAccountEmailTokenValid checks a legacy account email-binding token.
func (db MyDB) PendingAccountEmailTokenValid(tokenHash string, now time.Time) (bool, error) {
	var count int64
	result := db.Model(&User{}).
		Where("email IS NULL AND pending_email IS NOT NULL AND email_verification_token_hash = ? AND email_verification_expires_at > ?", tokenHash, now).
		Count(&count)
	return count == 1, result.Error
}

// VerifyPendingAccountEmail atomically binds the email and consumes its token.
func (db MyDB) VerifyPendingAccountEmail(tokenHash string, now time.Time) (bool, error) {
	result := db.Model(&User{}).
		Where("email IS NULL AND pending_email IS NOT NULL AND email_verification_token_hash = ? AND email_verification_expires_at > ?", tokenHash, now).
		Updates(map[string]any{
			"email":                         gorm.Expr("pending_email"),
			"pending_email":                 nil,
			"email_verified_at":             now,
			"email_verification_token_hash": nil,
			"email_verification_expires_at": nil,
		})
	return result.RowsAffected == 1, result.Error
}
