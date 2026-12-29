package controller

import (
	"errors"
	"sync"

	"github.com/kabuto412rock/microblog/internal/model"
	"golang.org/x/crypto/bcrypt"
)

// ErrPasswordTooLong bcrypt 只接受 72 bytes 以內的密碼
var ErrPasswordTooLong = bcrypt.ErrPasswordTooLong

// passwordCost 為 bcrypt 的計算成本，測試時可調低以加快速度
var passwordCost = bcrypt.DefaultCost

// HashPassword 以 bcrypt 產生密碼雜湊(已內含隨機鹽值)
func HashPassword(password string) (string, error) {
	if password == "" {
		return "", errors.New("password must not be empty")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), passwordCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// CheckPassword 比對明文密碼與 bcrypt 雜湊是否相符
func CheckPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

var (
	dummyHashOnce sync.Once
	dummyHash     string
)

// getDummyHash 回傳一個固定的雜湊，帳號不存在時仍做一次 bcrypt 比對，
// 讓回應時間不會洩漏帳號是否存在。
func getDummyHash() string {
	dummyHashOnce.Do(func() {
		h, _ := bcrypt.GenerateFromPassword([]byte("dummy-password-for-timing"), passwordCost)
		dummyHash = string(h)
	})
	return dummyHash
}

// authenticate 先用帳號查詢使用者，再以 bcrypt 比對密碼
func authenticate(lookup func(userID string) (*model.User, error), userID, password string) (*model.User, bool) {
	if userID == "" || password == "" {
		return nil, false
	}
	user, err := lookup(userID)
	if err != nil || user == nil {
		CheckPassword(getDummyHash(), password)
		return nil, false
	}
	if !CheckPassword(user.Password, password) {
		return nil, false
	}
	if user.Email != nil && user.EmailVerifiedAt == nil {
		return nil, false
	}
	return user, true
}
