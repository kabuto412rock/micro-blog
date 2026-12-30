package account

import (
	"context"
	"sync"
	"testing"
	"time"
)

type memoryAccount struct {
	Account
	tokenHash string // 註冊驗證與信箱綁定共用，和資料表相同
	expiresAt time.Time

	resetHash    string
	resetExpires time.Time
	resetSent    time.Time
}

// memoryRepository 以和 MySQL 實作相同的條件儲存帳號
type memoryRepository struct {
	mu       sync.Mutex
	accounts map[string]*memoryAccount
}

func newMemoryRepository(accounts ...Account) *memoryRepository {
	r := &memoryRepository{accounts: make(map[string]*memoryAccount)}
	for _, account := range accounts {
		r.accounts[account.UserID] = &memoryAccount{Account: account}
	}
	return r
}

func (r *memoryRepository) find(match func(*memoryAccount) bool) *memoryAccount {
	for _, account := range r.accounts {
		if match(account) {
			return account
		}
	}
	return nil
}

func (r *memoryRepository) Get(_ context.Context, userID string) (Account, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if account, ok := r.accounts[userID]; ok {
		return account.Account, nil
	}
	return Account{}, ErrNotFound
}

func (r *memoryRepository) CreatePending(_ context.Context, value Registration) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.accounts[value.UserID] != nil || r.find(func(a *memoryAccount) bool { return a.Email == value.Email }) != nil {
		return ErrDuplicate
	}
	r.accounts[value.UserID] = &memoryAccount{
		Account:   Account{UserID: value.UserID, Name: value.Name, Email: value.Email, PasswordHash: value.PasswordHash},
		tokenHash: value.TokenHash, expiresAt: value.ExpiresAt,
	}
	return nil
}

func (r *memoryRepository) RenewRegistrationToken(_ context.Context, userID, email, tokenHash string, expiresAt time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	account := r.accounts[userID]
	if account == nil || account.Email != email || account.EmailVerified {
		return false, nil
	}
	account.tokenHash, account.expiresAt = tokenHash, expiresAt
	return true, nil
}

func (r *memoryRepository) pendingRegistration(tokenHash string, now time.Time) *memoryAccount {
	return r.find(func(a *memoryAccount) bool {
		return a.tokenHash == tokenHash && a.expiresAt.After(now) && a.Email != "" && !a.EmailVerified
	})
}

func (r *memoryRepository) RegistrationTokenValid(_ context.Context, tokenHash string, now time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.pendingRegistration(tokenHash, now) != nil, nil
}

func (r *memoryRepository) VerifyRegistration(_ context.Context, tokenHash string, now time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	account := r.pendingRegistration(tokenHash, now)
	if account == nil {
		return false, nil
	}
	account.EmailVerified, account.tokenHash = true, ""
	return true, nil
}

func (r *memoryRepository) SetPendingEmail(_ context.Context, userID, passwordHash, email, tokenHash string, expiresAt time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	account := r.accounts[userID]
	if account == nil || account.PasswordHash != passwordHash || account.Email != "" {
		return false, nil
	}
	account.PendingEmail, account.tokenHash, account.expiresAt = email, tokenHash, expiresAt
	return true, nil
}

func (r *memoryRepository) pendingBinding(tokenHash string, now time.Time) *memoryAccount {
	return r.find(func(a *memoryAccount) bool {
		return a.tokenHash == tokenHash && a.expiresAt.After(now) && a.Email == "" && a.PendingEmail != ""
	})
}

func (r *memoryRepository) PendingEmailTokenValid(_ context.Context, tokenHash string, now time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.pendingBinding(tokenHash, now) != nil, nil
}

func (r *memoryRepository) VerifyPendingEmail(_ context.Context, tokenHash string, now time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	account := r.pendingBinding(tokenHash, now)
	if account == nil {
		return false, nil
	}
	if r.find(func(a *memoryAccount) bool { return a.Email == account.PendingEmail }) != nil {
		return false, ErrDuplicate
	}
	account.Email, account.EmailVerified, account.PendingEmail, account.tokenHash = account.PendingEmail, true, "", ""
	return true, nil
}

func (r *memoryRepository) QueuePasswordReset(_ context.Context, email, tokenHash string, now, expiresAt time.Time, cooldown time.Duration) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	account := r.find(func(a *memoryAccount) bool { return a.Email == email && a.EmailVerified })
	if account == nil || !account.resetSent.IsZero() && account.resetSent.After(now.Add(-cooldown)) {
		return false, nil
	}
	account.resetHash, account.resetExpires, account.resetSent = tokenHash, expiresAt, now
	return true, nil
}

func (r *memoryRepository) pendingReset(tokenHash string, now time.Time) *memoryAccount {
	return r.find(func(a *memoryAccount) bool {
		return a.EmailVerified && a.resetHash == tokenHash && a.resetExpires.After(now)
	})
}

func (r *memoryRepository) PasswordResetTokenValid(_ context.Context, tokenHash string, now time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.pendingReset(tokenHash, now) != nil, nil
}

func (r *memoryRepository) CompletePasswordReset(_ context.Context, tokenHash, passwordHash string, now time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	account := r.pendingReset(tokenHash, now)
	if account == nil {
		return false, nil
	}
	account.PasswordHash, account.resetHash, account.resetSent = passwordHash, "", time.Time{}
	account.AuthVersion++
	return true, nil
}

type memoryMailer struct {
	url    string // 最後一封驗證信的連結
	err    error
	resets chan string
}

func newMemoryMailer() *memoryMailer { return &memoryMailer{resets: make(chan string, 2)} }

func (m *memoryMailer) SendVerificationEmail(_ context.Context, _, verificationURL string) error {
	m.url = verificationURL
	return m.err
}

func (m *memoryMailer) SendPasswordResetEmail(_ context.Context, _, resetURL string) error {
	m.resets <- resetURL
	return nil
}

var testNow = time.Date(2025, time.January, 2, 3, 4, 5, 0, time.UTC)

func newTestService(t *testing.T, repo Repository, mailer Mailer) *Service {
	t.Helper()
	service, err := NewService(repo, mailer, Options{BaseURL: "http://localhost:8080"})
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return testNow }
	return service
}

func mustHash(t *testing.T, password string) string {
	t.Helper()
	hash, err := HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	return hash
}
