package account

import (
	"context"
	"errors"
	"sync"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

// ErrPasswordTooLong bcrypt 只接受 72 bytes 以內的密碼
var ErrPasswordTooLong = bcrypt.ErrPasswordTooLong

// MinPasswordLength 是新密碼的最短長度(字數)。既有帳號仍可用原本的密碼登入。
const MinPasswordLength = 10

// ErrPasswordTooShort 表示新密碼少於 MinPasswordLength 個字
var ErrPasswordTooShort = errors.New("password is too short")

// validateNewPassword 檢查註冊和重設密碼時設定的新密碼
func validateNewPassword(password string) error {
	if utf8.RuneCountInString(password) < MinPasswordLength {
		return ErrPasswordTooShort
	}
	if len(password) > 72 {
		return ErrPasswordTooLong
	}
	return nil
}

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
// 同一來源 ip 失敗太多次時回傳 *RateLimitError，此時不會比對密碼。
func (s *Service) Authenticate(ctx context.Context, userID, password, ip string) (Account, error) {
	if userID == "" || password == "" {
		return Account{}, ErrLoginFailed
	}
	byAccount, bySource := loginRules(userID, ip)
	if err := s.attempts.reserve(s.now(), byAccount, bySource); err != nil {
		return Account{}, err
	}
	account, err := s.repo.Get(ctx, userID)
	if err != nil {
		if !errors.Is(err, ErrNotFound) {
			s.attempts.release(byAccount, bySource)
			return Account{}, err
		}
		CheckPassword(getDummyHash(), password)
		return Account{}, ErrLoginFailed
	}
	if !CheckPassword(account.PasswordHash, password) {
		return Account{}, ErrLoginFailed
	}
	// 密碼正確，這個帳號的失敗次數歸零
	s.attempts.clear(byAccount)
	s.attempts.release(bySource)
	if account.Email != "" && !account.EmailVerified {
		return Account{}, ErrEmailNotVerified
	}
	return account, nil
}
