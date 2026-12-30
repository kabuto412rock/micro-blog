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
