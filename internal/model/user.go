package model

type User struct {
	UserID   string    `gorm:"type:varchar(255);uniqueIndex"`
	Name     string    `gorm:"type:varchar(255)"`
	Password string    `gorm:"type:varchar(255)"`
	Token    string    `gorm:"type:varchar(255)"`
	Articles []Article `gorm:"foreignKey:UserID;references:UserID"`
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
func (db MyDB) CreateUser(userID, username, passwordHash string) (ok bool) {
	if len(username) < 1 {
		return false
	}
	if ok := db.isUserIDValid(userID); !ok {
		return false
	}
	user := User{
		UserID:   userID,
		Name:     username,
		Password: passwordHash,
	}
	result := db.Create(&user)
	if result.Error != nil || result.RowsAffected < 1 {
		return false
	}
	return true
}
