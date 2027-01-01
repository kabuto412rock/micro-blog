package account

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestEmailRegistrationVerificationIsOneUse(t *testing.T) {
	store := newMemoryRepository()
	sender := newMemoryMailer()
	service := newTestService(t, store, sender)
	if err := service.Register(context.Background(), "alice", "Alice", "Alice@Example.com", "long-enough password", "192.0.2.1"); err != nil {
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
	user := store.accounts["alice"]
	if user.Email != "alice@example.com" || user.EmailVerified {
		t.Fatalf("unexpected pending user: %+v", user)
	}
	if user.tokenHash == token {
		t.Fatal("plaintext verification token was stored")
	}
	valid, err := service.RegistrationTokenValid(context.Background(), token)
	if err != nil || !valid {
		t.Fatalf("tokenValid() = %v, %v", valid, err)
	}
	service.now = func() time.Time { return time.Date(2025, time.January, 3, 3, 4, 5, 0, time.UTC) }
	valid, err = service.RegistrationTokenValid(context.Background(), token)
	if err != nil || valid {
		t.Fatalf("expired tokenValid() = %v, %v, want false", valid, err)
	}
	service.now = func() time.Time { return time.Date(2025, time.January, 2, 3, 4, 5, 0, time.UTC) }
	verified, err := service.VerifyRegistration(context.Background(), token)
	if err != nil || !verified {
		t.Fatalf("verify() = %v, %v", verified, err)
	}
	verified, err = service.VerifyRegistration(context.Background(), token)
	if err != nil || verified {
		t.Fatalf("second verify() = %v, %v, want false", verified, err)
	}
}

func TestEmailRegistrationRetryRotatesPendingToken(t *testing.T) {
	store := newMemoryRepository()
	sender := newMemoryMailer()
	sender.err = errors.New("mail server unavailable")
	service := newTestService(t, store, sender)
	if err := service.Register(context.Background(), "alice", "Alice", "alice@example.com", "long-enough password", "192.0.2.1"); !errors.Is(err, ErrEmailDelivery) {
		t.Fatalf("first register error = %v", err)
	}
	firstLink := sender.url
	sender.err = nil
	if err := service.Register(context.Background(), "alice", "Alice", "alice@example.com", "long-enough password", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if firstLink == sender.url {
		t.Fatal("retry must rotate the old verification token")
	}
	firstToken, err := url.Parse(firstLink)
	if err != nil {
		t.Fatal(err)
	}
	valid, err := service.RegistrationTokenValid(context.Background(), firstToken.Query().Get("token"))
	if err != nil || valid {
		t.Fatalf("old token valid after retry = %v, %v", valid, err)
	}
}

func TestEmailRegistrationValidationAndConflict(t *testing.T) {
	store := newMemoryRepository()
	sender := newMemoryMailer()
	service := newTestService(t, store, sender)
	for _, email := range []string{"", "name with spaces", "Name <name@example.com>"} {
		if err := service.Register(context.Background(), "alice", "Alice", email, "long-enough password", "192.0.2.1"); !errors.Is(err, ErrInvalidRegistration) {
			t.Errorf("register email %q error = %v, want invalid registration", email, err)
		}
	}
	if err := service.Register(context.Background(), "alice", "Alice", "alice@example.com", "long-enough password", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if err := service.Register(context.Background(), "alice", "Alice", "alice@example.com", "different password", "192.0.2.1"); !errors.Is(err, ErrRegistrationConflict) {
		t.Fatalf("mismatched pending credentials error = %v", err)
	}
	if strings.Contains(sender.url, "Alice") {
		t.Fatal("verification link should not contain account details")
	}
}

func TestNewServiceRequiresSafeURL(t *testing.T) {
	for _, options := range []Options{
		{BaseURL: ""}, {BaseURL: "http://example.com"}, {BaseURL: "https://example.com/path"},
		{BaseURL: "https://example.com?next=/"}, {BaseURL: "https://user@example.com"},
		{BaseURL: "http://localhost:8080", Production: true},
	} {
		if _, err := NewService(newMemoryRepository(), newMemoryMailer(), options); err == nil {
			t.Errorf("NewService(%+v) succeeded", options)
		}
	}
}

func TestCreateVerifiedWorksWhileRegistrationIsClosed(t *testing.T) {
	store := newMemoryRepository()
	sender := newMemoryMailer()
	service, err := NewService(store, sender, Options{BaseURL: "http://localhost:8080", RegistrationClosed: true})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := service.CreateVerified(ctx, "owner", "Owner", "Owner@Example.com", "short"); !errors.Is(err, ErrPasswordTooShort) {
		t.Errorf("short password: error = %v", err)
	}
	if err := service.CreateVerified(ctx, "owner", "Owner", "Owner@Example.com", "long-enough password"); err != nil {
		t.Fatal(err)
	}
	if sender.url != "" {
		t.Errorf("an email was sent: %s", sender.url)
	}
	if _, err := service.Authenticate(ctx, "owner", "long-enough password", "192.0.2.1"); err != nil {
		t.Errorf("new account cannot log in: %v", err)
	}
	if err := service.CreateVerified(ctx, "owner", "Owner", "owner@example.com", "another password"); !errors.Is(err, ErrRegistrationConflict) {
		t.Errorf("duplicate: error = %v, want ErrRegistrationConflict", err)
	}
}
