package model

import (
	"time"
)

type User struct {
	UserID                     string  `gorm:"type:varchar(255);uniqueIndex"`
	Name                       string  `gorm:"type:varchar(255)"`
	Password                   string  `gorm:"type:varchar(255)"`
	AuthVersion                int64   `gorm:"not null;default:0"`
	Email                      *string `gorm:"type:varchar(254);uniqueIndex"`
	PendingEmail               *string `gorm:"type:varchar(254)"`
	EmailVerificationTokenHash *string `gorm:"type:char(64);uniqueIndex"`
	EmailVerificationExpiresAt *time.Time
	EmailVerifiedAt            *time.Time
	PasswordResetTokenHash     *string `gorm:"type:char(64);uniqueIndex"`
	PasswordResetExpiresAt     *time.Time
	PasswordResetSentAt        *time.Time
	Token                      string    `gorm:"type:varchar(255)"`
	Articles                   []Article `gorm:"foreignKey:UserID;references:UserID"`
	// `userID` varchar(30) NOT NULL DEFAULT '',
	// `name` varchar(255) DEFAULT NULL,
	// `password` varchar(255) DEFAULT NULL,
	// `token` varchar(255) DEFAULT NULL,
}

// GetUserByID 以帳號查詢使用者，查無此帳號時回傳 gorm.ErrRecordNotFound
func (db MyDB) GetUserByID(userID string) (*User, error) {
	var user User
	if err := db.Where("user_id = ?", userID).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

func (db MyDB) isUserIDValid(userID string) (ok bool) {
	// 使用者ID
	if len(userID) < 1 {
		return false
	}
	var count int64
	result := db.Model(&User{}).Where("user_id = ?", userID).Count(&count)
	if result.Error != nil || count != 0 {
		return false
	}
	return true

}
func (db MyDB) CreatePendingUser(userID, username, email, passwordHash, tokenHash string, expiresAt time.Time) error {
	user := User{
		UserID:                     userID,
		Name:                       username,
		Password:                   passwordHash,
		Email:                      &email,
		EmailVerificationTokenHash: &tokenHash,
		EmailVerificationExpiresAt: &expiresAt,
	}
	return db.Create(&user).Error
}

func (db MyDB) UpdatePendingEmailVerification(userID, email, tokenHash string, expiresAt time.Time) (bool, error) {
	result := db.Model(&User{}).
		Where("user_id = ? AND email = ? AND email_verified_at IS NULL", userID, email).
		Updates(map[string]any{
			"email_verification_token_hash": tokenHash,
			"email_verification_expires_at": expiresAt,
		})
	return result.RowsAffected == 1, result.Error
}

func (db MyDB) EmailVerificationTokenValid(tokenHash string, now time.Time) (bool, error) {
	var count int64
	result := db.Model(&User{}).
		Where("email_verification_token_hash = ? AND email_verification_expires_at > ? AND email IS NOT NULL AND email_verified_at IS NULL", tokenHash, now).
		Count(&count)
	return count == 1, result.Error
}

func (db MyDB) VerifyEmailToken(tokenHash string, now time.Time) (bool, error) {
	result := db.Model(&User{}).
		Where("email_verification_token_hash = ? AND email_verification_expires_at > ? AND email IS NOT NULL AND email_verified_at IS NULL", tokenHash, now).
		Updates(map[string]any{
			"email_verified_at":             now,
			"email_verification_token_hash": nil,
			"email_verification_expires_at": nil,
		})
	return result.RowsAffected == 1, result.Error
}
