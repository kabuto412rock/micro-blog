package account

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func newLoginTestService(t *testing.T) *Service {
	t.Helper()
	hash := mustHash(t, "s3cret")
	return newTestService(t, newMemoryRepository(
		Account{UserID: "alice", PasswordHash: hash}, Account{UserID: "bob", PasswordHash: hash},
	), newMemoryMailer())
}

func login(s *Service, userID, password, ip string) error {
	_, err := s.Authenticate(context.Background(), userID, password, ip)
	return err
}

func isLimited(err error) bool {
	var limited *RateLimitError
	return errors.As(err, &limited)
}

func TestLoginLimitBlocksRepeatedFailuresUntilWindowEnds(t *testing.T) {
	service := newLoginTestService(t)
	for i := range loginAccountLimit {
		// 變換大小寫和空白不能繞過限制
		if err := login(service, []string{"alice", "ALICE", "alice "}[i%3], "wrong", "192.0.2.1"); !errors.Is(err, ErrLoginFailed) {
			t.Fatalf("attempt %d: error = %v, want ErrLoginFailed", i+1, err)
		}
	}
	var limited *RateLimitError
	if err := login(service, "alice", "s3cret", "192.0.2.1"); !errors.As(err, &limited) || limited.RetryAfter != loginWindow {
		t.Fatalf("error = %v, want a limit for %v even with the right password", err, loginWindow)
	}
	if err := login(service, "alice", "s3cret", "192.0.2.2"); err != nil {
		t.Errorf("other source: error = %v, want login to work", err)
	}
	if err := login(service, "bob", "s3cret", "192.0.2.1"); err != nil {
		t.Errorf("other account: error = %v, want login to work", err)
	}
	service.now = func() time.Time { return testNow.Add(loginWindow) }
	if err := login(service, "alice", "s3cret", "192.0.2.1"); err != nil {
		t.Errorf("after the window: error = %v, want login to work", err)
	}
}

func TestLoginLimitResetsAfterSuccess(t *testing.T) {
	service := newLoginTestService(t)
	for range 3 {
		for range loginAccountLimit - 1 {
			if err := login(service, "alice", "wrong", "192.0.2.1"); !errors.Is(err, ErrLoginFailed) {
				t.Fatalf("error = %v, want ErrLoginFailed", err)
			}
		}
		if err := login(service, "alice", "s3cret", "192.0.2.1"); err != nil {
			t.Fatalf("error = %v, want login to work", err)
		}
	}
}

func TestLoginLimitCountsSourceAcrossAccounts(t *testing.T) {
	service := newLoginTestService(t)
	// 同一個 IPv6 /64 網段視為同一來源
	for i := range loginSourceLimit {
		if err := login(service, fmt.Sprintf("user-%d", i), "wrong", fmt.Sprintf("2001:db8::%x", i+1)); !errors.Is(err, ErrLoginFailed) {
			t.Fatalf("attempt %d: error = %v, want ErrLoginFailed", i+1, err)
		}
	}
	if err := login(service, "alice", "s3cret", "2001:db8::ffff"); !isLimited(err) {
		t.Errorf("error = %v, want a limit", err)
	}
	if err := login(service, "alice", "s3cret", "2001:db8:0:1::1"); err != nil {
		t.Errorf("other network: error = %v, want login to work", err)
	}
}

func TestLoginLimitHoldsForConcurrentRequests(t *testing.T) {
	service := newLoginTestService(t)
	var checked atomic.Int32
	var group sync.WaitGroup
	for range 20 {
		group.Go(func() {
			if errors.Is(login(service, "alice", "wrong", "192.0.2.1"), ErrLoginFailed) {
				checked.Add(1)
			}
		})
	}
	group.Wait()
	if got := checked.Load(); got != loginAccountLimit {
		t.Errorf("checked %d passwords, want %d", got, loginAccountLimit)
	}
}

type failingRepository struct{ Repository }

func (failingRepository) Get(context.Context, string) (Account, error) {
	return Account{}, errors.New("database unavailable")
}

func TestLoginLimitIgnoresStorageErrors(t *testing.T) {
	service := newTestService(t, failingRepository{}, newMemoryMailer())
	for range loginSourceLimit + 1 {
		if err := login(service, "alice", "s3cret", "192.0.2.1"); err == nil || isLimited(err) || errors.Is(err, ErrLoginFailed) {
			t.Fatalf("error = %v, want the storage error", err)
		}
	}
}

func TestRateLimiterBoundsMemory(t *testing.T) {
	limiter := newRateLimiter()
	for i := range limiterMaxRecords + 10 {
		if err := limiter.reserve(testNow, registrationRule(fmt.Sprintf("source-%d", i))); err != nil {
			t.Fatal(err)
		}
	}
	if got := len(limiter.records); got > limiterMaxRecords {
		t.Errorf("kept %d records, want at most %d", got, limiterMaxRecords)
	}
}

func TestRegistrationLimitsEachSource(t *testing.T) {
	mailer := newMemoryMailer()
	service := newTestService(t, newMemoryRepository(), mailer)
	register := func(i int, ip string) error {
		return service.Register(context.Background(), fmt.Sprintf("user-%d", i), "User", fmt.Sprintf("user-%d@example.com", i), "long-enough password", ip)
	}
	// 沒有通過檢查的輸入不會寄信，不計入次數
	for range registrationLimit + 1 {
		if err := service.Register(context.Background(), "user", "User", "user@example.com", "short", "192.0.2.1"); !errors.Is(err, ErrPasswordTooShort) {
			t.Fatalf("error = %v, want ErrPasswordTooShort", err)
		}
	}
	for i := range registrationLimit {
		if err := register(i, "192.0.2.1"); err != nil {
			t.Fatal(err)
		}
	}
	mailer.url = ""
	if err := register(100, "192.0.2.1"); !isLimited(err) || mailer.url != "" {
		t.Errorf("error = %v, mail = %q; want a limit and no mail", err, mailer.url)
	}
	if err := register(101, "192.0.2.2"); err != nil {
		t.Errorf("other source: error = %v, want registration to work", err)
	}
	service.now = func() time.Time { return testNow.Add(registrationWindow) }
	if err := register(102, "192.0.2.1"); err != nil {
		t.Errorf("after the window: error = %v, want registration to work", err)
	}
}

func TestClosedRegistrationRejectsEveryone(t *testing.T) {
	service, err := NewService(newMemoryRepository(), newMemoryMailer(), Options{BaseURL: "http://localhost:8080", RegistrationClosed: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Register(context.Background(), "alice", "Alice", "alice@example.com", "long-enough password", "192.0.2.1"); !errors.Is(err, ErrRegistrationClosed) {
		t.Errorf("error = %v, want ErrRegistrationClosed", err)
	}
}
