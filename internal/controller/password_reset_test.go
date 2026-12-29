package controller

import (
	"context"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

type resetTestStore struct {
	mu          sync.Mutex
	verified    bool
	lastSent    time.Time
	tokenHash   string
	expiresAt   time.Time
	password    string
	authVersion int64
}

func (s *resetTestStore) QueuePasswordReset(_ string, tokenHash string, now, expiresAt time.Time, cooldown time.Duration) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.verified || !s.lastSent.IsZero() && s.lastSent.After(now.Add(-cooldown)) {
		return false, nil
	}
	s.lastSent = now
	s.tokenHash = tokenHash
	s.expiresAt = expiresAt
	return true, nil
}

func (s *resetTestStore) PasswordResetTokenValid(tokenHash string, now time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.verified && s.tokenHash == tokenHash && s.expiresAt.After(now), nil
}

func (s *resetTestStore) CompletePasswordReset(tokenHash, passwordHash string, now time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.verified || s.tokenHash != tokenHash || !s.expiresAt.After(now) {
		return false, nil
	}
	s.password = passwordHash
	s.authVersion++
	s.tokenHash = ""
	s.expiresAt = time.Time{}
	s.lastSent = time.Time{}
	return true, nil
}

type resetTestMailer struct {
	messages chan string
}

func (m resetTestMailer) SendPasswordResetEmail(_ context.Context, _, resetURL string) error {
	m.messages <- resetURL
	return nil
}

func TestPasswordResetIsVerifiedExpiringOneUseAndRevokesAuth(t *testing.T) {
	store := &resetTestStore{verified: true}
	mailer := resetTestMailer{messages: make(chan string, 2)}
	service := newPasswordResetServiceWithStore(store, mailer, "https://example.test")
	service.Request("person@example.test", "192.0.2.10")
	var resetURL string
	select {
	case resetURL = <-mailer.messages:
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
	valid, err := service.TokenValid(plainToken)
	if err != nil || !valid {
		t.Fatalf("new token valid = %v, err = %v", valid, err)
	}
	if reset, err := service.Reset(plainToken, "new-password", "different"); reset || err != ErrPasswordResetInput {
		t.Fatalf("mismatched confirmation reset = %v, err = %v", reset, err)
	}
	reset, err := service.Reset(plainToken, "new-password", "new-password")
	if err != nil || !reset {
		t.Fatalf("reset = %v, err = %v", reset, err)
	}
	if CheckPassword(store.password, "new-password") == false || store.authVersion != 1 {
		t.Fatal("new password was not saved or auth version was not incremented")
	}
	valid, err = service.TokenValid(plainToken)
	if err != nil || valid {
		t.Fatalf("consumed token valid = %v, err = %v", valid, err)
	}
	if reset, err := service.Reset(plainToken, "another-password", "another-password"); err != nil || reset {
		t.Fatalf("replayed token reset = %v, err = %v", reset, err)
	}
}

func TestPasswordResetOnlyQueuesVerifiedAccountsAndAppliesCooldown(t *testing.T) {
	store := &resetTestStore{}
	mailer := resetTestMailer{messages: make(chan string, 2)}
	service := newPasswordResetServiceWithStore(store, mailer, "https://example.test")
	service.Request("person@example.test", "192.0.2.20")
	select {
	case <-mailer.messages:
		t.Fatal("unverified account received a reset email")
	case <-time.After(30 * time.Millisecond):
	}

	store.verified = true
	service.Request("person@example.test", "192.0.2.21")
	select {
	case <-mailer.messages:
	case <-time.After(time.Second):
		t.Fatal("verified account did not receive a reset email")
	}
	service.Request("person@example.test", "192.0.2.22")
	select {
	case <-mailer.messages:
		t.Fatal("per-email cooldown did not limit reset messages")
	case <-time.After(30 * time.Millisecond):
	}
}

func TestPasswordResetTokenExpires(t *testing.T) {
	store := &resetTestStore{verified: true}
	service := newPasswordResetServiceWithStore(store, resetTestMailer{messages: make(chan string, 1)}, "https://example.test")
	service.now = func() time.Time { return time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC) }
	_, tokenHash, expiresAt, err := service.newToken()
	if err != nil {
		t.Fatal(err)
	}
	store.tokenHash = tokenHash
	store.expiresAt = expiresAt
	service.now = func() time.Time { return expiresAt }
	valid, err := service.TokenValid("a-token")
	if err != nil || valid {
		t.Fatalf("expired token valid = %v, err = %v", valid, err)
	}
}
