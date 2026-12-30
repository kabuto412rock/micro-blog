package account

import (
	"context"
	"errors"
	"sync"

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

// Authenticate 先用帳號查詢使用者，再以 bcrypt 比對密碼。信箱尚未驗證的新帳號不能登入。
func (s *Service) Authenticate(ctx context.Context, userID, password string) (Account, bool) {
	if userID == "" || password == "" {
		return Account{}, false
	}
	account, err := s.repo.Get(ctx, userID)
	if err != nil {
		CheckPassword(getDummyHash(), password)
		return Account{}, false
	}
	if !CheckPassword(account.PasswordHash, password) {
		return Account{}, false
	}
	if account.Email != "" && !account.EmailVerified {
		return Account{}, false
	}
	return account, true
}
