package controller

import (
	"errors"
	"strings"
	"testing"

	"github.com/kabuto412rock/microblog/internal/model"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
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
	hash, err := HashPassword("s3cret")
	if err != nil {
		t.Fatal(err)
	}
	users := map[string]*model.User{
		"alice": {UserID: "alice", Name: "Alice", Password: hash},
	}
	var lookedUp []string
	lookup := func(id string) (*model.User, error) {
		lookedUp = append(lookedUp, id)
		if u, ok := users[id]; ok {
			return u, nil
		}
		return nil, gorm.ErrRecordNotFound
	}

	tests := []struct {
		name, userID, password string
		wantOK                 bool
	}{
		{"correct password", "alice", "s3cret", true},
		{"wrong password", "alice", "nope", false},
		{"unknown user", "bob", "s3cret", false},
		{"empty password", "alice", "", false},
		{"empty user", "", "s3cret", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			user, ok := authenticate(lookup, tt.userID, tt.password)
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tt.wantOK)
			}
			if ok && user.Name != "Alice" {
				t.Errorf("user = %+v", user)
			}
			if !ok && user != nil {
				t.Errorf("user should be nil on failure, got %+v", user)
			}
		})
	}

	// 帳號查詢只帶帳號，不帶密碼
	for _, id := range lookedUp {
		if id == "s3cret" {
			t.Error("lookup must be called with the user ID only")
		}
	}
}
