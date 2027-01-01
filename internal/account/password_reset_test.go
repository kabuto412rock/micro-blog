package account

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestPasswordResetIsVerifiedExpiringOneUseAndRevokesAuth(t *testing.T) {
	store := newMemoryRepository(Account{UserID: "person", Email: "person@example.test", EmailVerified: true})
	mailer := newMemoryMailer()
	service := newTestService(t, store, mailer)
	service.RequestPasswordReset("person@example.test", "192.0.2.10")
	var resetURL string
	select {
	case resetURL = <-mailer.resets:
	case <-time.After(time.Second):
		t.Fatal("reset email was not queued")
	}
	token, err := url.ParseQuery(strings.SplitN(resetURL, "?", 2)[1])
	if err != nil {
		t.Fatal(err)
	}
	plainToken := token.Get("token")
	if len(plainToken) != 43 {
		t.Fatalf("reset token has unexpected length %d", len(plainToken))
	}
	valid, err := service.PasswordResetTokenValid(context.Background(), plainToken)
	if err != nil || !valid {
		t.Fatalf("new token valid = %v, err = %v", valid, err)
	}
	if reset, err := service.ResetPassword(context.Background(), plainToken, "new-password", "different"); reset || err != ErrPasswordResetInput {
		t.Fatalf("mismatched confirmation reset = %v, err = %v", reset, err)
	}
	if reset, err := service.ResetPassword(context.Background(), plainToken, "short", "short"); reset || err != ErrPasswordTooShort {
		t.Fatalf("short password reset = %v, err = %v", reset, err)
	}
	reset, err := service.ResetPassword(context.Background(), plainToken, "new-password", "new-password")
	if err != nil || !reset {
		t.Fatalf("reset = %v, err = %v", reset, err)
	}
	if person := store.accounts["person"]; !CheckPassword(person.PasswordHash, "new-password") || person.AuthVersion != 1 {
		t.Fatal("new password was not saved or auth version was not incremented")
	}
	valid, err = service.PasswordResetTokenValid(context.Background(), plainToken)
	if err != nil || valid {
		t.Fatalf("consumed token valid = %v, err = %v", valid, err)
	}
	if reset, err := service.ResetPassword(context.Background(), plainToken, "another-password", "another-password"); err != nil || reset {
		t.Fatalf("replayed token reset = %v, err = %v", reset, err)
	}
}

func TestPasswordResetOnlyQueuesVerifiedAccountsAndAppliesCooldown(t *testing.T) {
	store := newMemoryRepository(Account{UserID: "person", Email: "person@example.test"})
	mailer := newMemoryMailer()
	service := newTestService(t, store, mailer)
	service.RequestPasswordReset("person@example.test", "192.0.2.20")
	select {
	case <-mailer.resets:
		t.Fatal("unverified account received a reset email")
	case <-time.After(30 * time.Millisecond):
	}

	store.mu.Lock()
	store.accounts["person"].EmailVerified = true
	store.mu.Unlock()
	service.RequestPasswordReset("person@example.test", "192.0.2.21")
	select {
	case <-mailer.resets:
	case <-time.After(time.Second):
		t.Fatal("verified account did not receive a reset email")
	}
	service.RequestPasswordReset("person@example.test", "192.0.2.22")
	select {
	case <-mailer.resets:
		t.Fatal("per-email cooldown did not limit reset messages")
	case <-time.After(30 * time.Millisecond):
	}
}

func TestPasswordResetTokenExpires(t *testing.T) {
	store := newMemoryRepository(Account{UserID: "person", Email: "person@example.test", EmailVerified: true})
	service := newTestService(t, store, newMemoryMailer())
	service.now = func() time.Time { return time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC) }
	token, tokenHash, expiresAt, err := service.newToken(passwordResetLifetime)
	if err != nil {
		t.Fatal(err)
	}
	store.accounts["person"].resetHash = tokenHash
	store.accounts["person"].resetExpires = expiresAt
	if valid, err := service.PasswordResetTokenValid(context.Background(), token); err != nil || !valid {
		t.Fatalf("fresh token valid = %v, err = %v", valid, err)
	}
	service.now = func() time.Time { return expiresAt }
	valid, err := service.PasswordResetTokenValid(context.Background(), token)
	if err != nil || valid {
		t.Fatalf("expired token valid = %v, err = %v", valid, err)
	}
}
