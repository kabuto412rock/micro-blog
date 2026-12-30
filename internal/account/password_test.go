package account

import (
	"context"
	"errors"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func init() {
	passwordCost = bcrypt.MinCost // 加快測試
}

func TestHashPasswordUsesBcrypt(t *testing.T) {
	hash, err := HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$2a$") {
		t.Errorf("hash %q is not a bcrypt hash", hash)
	}
	if !CheckPassword(hash, "correct horse") {
		t.Error("CheckPassword should accept the right password")
	}
	if CheckPassword(hash, "wrong") {
		t.Error("CheckPassword should reject a wrong password")
	}

	again, _ := HashPassword("correct horse")
	if again == hash {
		t.Error("bcrypt hashes of the same password should differ (random salt)")
	}
}

func TestHashPasswordRejectsInvalid(t *testing.T) {
	if _, err := HashPassword(""); err == nil {
		t.Error("empty password should be rejected")
	}
	if _, err := HashPassword(strings.Repeat("a", 73)); !errors.Is(err, ErrPasswordTooLong) {
		t.Errorf("73-byte password err = %v, want ErrPasswordTooLong", err)
	}
}

func TestCheckPasswordRejectsLegacyMD5(t *testing.T) {
	// 舊版存的 MD5 hex 字串不是合法的 bcrypt 雜湊，必須比對失敗
	if CheckPassword("5f4dcc3b5aa765d61d8327deb882cf99", "password") {
		t.Error("non-bcrypt hash must not match")
	}
}

func TestAuthenticate(t *testing.T) {
	hash := mustHash(t, "s3cret")
	service := newTestService(t, newMemoryRepository(
		Account{UserID: "alice", Name: "Alice", PasswordHash: hash},
		Account{UserID: "pending", Name: "Pending", PasswordHash: hash, Email: "pending@example.com"},
		Account{UserID: "binding", Name: "Binding", PasswordHash: hash, PendingEmail: "binding@example.com"},
		Account{UserID: "verified", Name: "Verified", PasswordHash: hash, Email: "verified@example.com", EmailVerified: true},
	), newMemoryMailer())

	for _, tt := range []struct {
		name, userID, password, wantName string
		wantOK                           bool
	}{
		{"legacy account without email", "alice", "s3cret", "Alice", true},
		{"legacy account binding an email", "binding", "s3cret", "Binding", true},
		{"verified email", "verified", "s3cret", "Verified", true},
		{"unverified email", "pending", "s3cret", "", false},
		{"wrong password", "alice", "nope", "", false},
		{"unknown user", "bob", "s3cret", "", false},
		{"empty password", "alice", "", "", false},
		{"empty user", "", "s3cret", "", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := service.Authenticate(context.Background(), tt.userID, tt.password)
			if ok != tt.wantOK || got.Name != tt.wantName {
				t.Fatalf("Authenticate() = %+v, %v; want %q, %v", got, ok, tt.wantName, tt.wantOK)
			}
		})
	}
}
