package controller

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"github.com/kabuto412rock/microblog/internal/config"
	"github.com/kabuto412rock/microblog/internal/model"
	"gorm.io/gorm"
)

type memoryRegistrationStore struct {
	users map[string]*model.User
}

func newMemoryRegistrationStore() *memoryRegistrationStore {
	return &memoryRegistrationStore{users: make(map[string]*model.User)}
}

func (s *memoryRegistrationStore) CreatePendingUser(userID, username, email, passwordHash, tokenHash string, expiresAt time.Time) error {
	if _, exists := s.users[userID]; exists {
		return &mysqlDriver.MySQLError{Number: 1062, Message: "duplicate entry"}
	}
	for _, user := range s.users {
		if user.Email != nil && *user.Email == email {
			return &mysqlDriver.MySQLError{Number: 1062, Message: "duplicate entry"}
		}
	}
	storedEmail, storedToken := email, tokenHash
	storedExpiry := expiresAt
	s.users[userID] = &model.User{
		UserID: userID, Name: username, Email: &storedEmail, Password: passwordHash,
		EmailVerificationTokenHash: &storedToken, EmailVerificationExpiresAt: &storedExpiry,
	}
	return nil
}

func (s *memoryRegistrationStore) GetUserByID(userID string) (*model.User, error) {
	user, exists := s.users[userID]
	if !exists {
		return nil, gorm.ErrRecordNotFound
	}
	return user, nil
}

func (s *memoryRegistrationStore) UpdatePendingEmailVerification(userID, email, tokenHash string, expiresAt time.Time) (bool, error) {
	user, exists := s.users[userID]
	if !exists || user.Email == nil || *user.Email != email || user.EmailVerifiedAt != nil {
		return false, nil
	}
	user.EmailVerificationTokenHash = &tokenHash
	user.EmailVerificationExpiresAt = &expiresAt
	return true, nil
}

func (s *memoryRegistrationStore) EmailVerificationTokenValid(tokenHash string, now time.Time) (bool, error) {
	for _, user := range s.users {
		if user.EmailVerificationTokenHash != nil && *user.EmailVerificationTokenHash == tokenHash &&
			user.EmailVerificationExpiresAt != nil && user.EmailVerificationExpiresAt.After(now) && user.EmailVerifiedAt == nil {
			return true, nil
		}
	}
	return false, nil
}

func (s *memoryRegistrationStore) VerifyEmailToken(tokenHash string, now time.Time) (bool, error) {
	for _, user := range s.users {
		if user.EmailVerificationTokenHash != nil && *user.EmailVerificationTokenHash == tokenHash &&
			user.EmailVerificationExpiresAt != nil && user.EmailVerificationExpiresAt.After(now) && user.EmailVerifiedAt == nil {
			user.EmailVerifiedAt = &now
			user.EmailVerificationTokenHash = nil
			user.EmailVerificationExpiresAt = nil
			return true, nil
		}
	}
	return false, nil
}

type memoryVerificationSender struct {
	url string
	err error
}

func (s *memoryVerificationSender) SendVerificationEmail(_ context.Context, _, verificationURL string) error {
	s.url = verificationURL
	return s.err
}

func newTestEmailVerificationService(t *testing.T, store *memoryRegistrationStore, sender *memoryVerificationSender) *emailVerificationService {
	t.Helper()
	settings := config.Config{}
	settings.Email.BaseURL = "http://localhost:8080"
	service, err := newEmailVerificationService(store, sender, settings)
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return time.Date(2025, time.January, 2, 3, 4, 5, 0, time.UTC) }
	return service
}

func TestEmailRegistrationVerificationIsOneUse(t *testing.T) {
	store := newMemoryRegistrationStore()
	sender := &memoryVerificationSender{}
	service := newTestEmailVerificationService(t, store, sender)
	if err := service.register(context.Background(), "alice", "Alice", "Alice@Example.com", "long-enough password"); err != nil {
		t.Fatal(err)
	}

	link, err := url.Parse(sender.url)
	if err != nil {
		t.Fatal(err)
	}
	token := link.Query().Get("token")
	if token == "" {
		t.Fatal("verification email does not include a token")
	}
	user := store.users["alice"]
	if user.Email == nil || *user.Email != "alice@example.com" || user.EmailVerifiedAt != nil {
		t.Fatalf("unexpected pending user: %+v", user)
	}
	if *user.EmailVerificationTokenHash == token {
		t.Fatal("plaintext verification token was stored")
	}
	valid, err := service.tokenValid(token)
	if err != nil || !valid {
		t.Fatalf("tokenValid() = %v, %v", valid, err)
	}
	service.now = func() time.Time { return time.Date(2025, time.January, 3, 3, 4, 5, 0, time.UTC) }
	valid, err = service.tokenValid(token)
	if err != nil || valid {
		t.Fatalf("expired tokenValid() = %v, %v, want false", valid, err)
	}
	service.now = func() time.Time { return time.Date(2025, time.January, 2, 3, 4, 5, 0, time.UTC) }
	verified, err := service.verify(token)
	if err != nil || !verified {
		t.Fatalf("verify() = %v, %v", verified, err)
	}
	verified, err = service.verify(token)
	if err != nil || verified {
		t.Fatalf("second verify() = %v, %v, want false", verified, err)
	}
}

func TestEmailRegistrationRetryRotatesPendingToken(t *testing.T) {
	store := newMemoryRegistrationStore()
	sender := &memoryVerificationSender{err: errors.New("mail server unavailable")}
	service := newTestEmailVerificationService(t, store, sender)
	if err := service.register(context.Background(), "alice", "Alice", "alice@example.com", "long-enough password"); !errors.Is(err, ErrEmailDelivery) {
		t.Fatalf("first register error = %v", err)
	}
	firstLink := sender.url
	sender.err = nil
	if err := service.register(context.Background(), "alice", "Alice", "alice@example.com", "long-enough password"); err != nil {
		t.Fatal(err)
	}
	if firstLink == sender.url {
		t.Fatal("retry must rotate the old verification token")
	}
	firstToken, err := url.Parse(firstLink)
	if err != nil {
		t.Fatal(err)
	}
	valid, err := service.tokenValid(firstToken.Query().Get("token"))
	if err != nil || valid {
		t.Fatalf("old token valid after retry = %v, %v", valid, err)
	}
}

func TestEmailRegistrationValidationAndConflict(t *testing.T) {
	store := newMemoryRegistrationStore()
	sender := &memoryVerificationSender{}
	service := newTestEmailVerificationService(t, store, sender)
	for _, email := range []string{"", "name with spaces", "Name <name@example.com>"} {
		if err := service.register(context.Background(), "alice", "Alice", email, "long-enough password"); !errors.Is(err, ErrInvalidRegistration) {
			t.Errorf("register email %q error = %v, want invalid registration", email, err)
		}
	}
	if err := service.register(context.Background(), "alice", "Alice", "alice@example.com", "long-enough password"); err != nil {
		t.Fatal(err)
	}
	if err := service.register(context.Background(), "alice", "Alice", "alice@example.com", "different password"); !errors.Is(err, ErrRegistrationConflict) {
		t.Fatalf("mismatched pending credentials error = %v", err)
	}
	if strings.Contains(sender.url, "Alice") {
		t.Fatal("verification link should not contain account details")
	}
}

func TestEmailVerificationServiceRequiresSafeURL(t *testing.T) {
	for _, baseURL := range []string{"", "http://example.com", "https://example.com/path", "https://example.com?next=/", "https://user@example.com"} {
		settings := config.Config{}
		settings.Email.BaseURL = baseURL
		if _, err := newEmailVerificationService(newMemoryRegistrationStore(), &memoryVerificationSender{}, settings); err == nil {
			t.Errorf("newEmailVerificationService(%q) succeeded", baseURL)
		}
	}
}
