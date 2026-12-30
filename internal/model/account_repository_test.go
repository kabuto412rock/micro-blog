package model

import (
	"errors"
	"fmt"
	"testing"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"github.com/kabuto412rock/microblog/internal/account"
	"gorm.io/gorm"
)

func TestAccountErrorTranslatesDatabaseErrors(t *testing.T) {
	other := &mysqlDriver.MySQLError{Number: 1045}
	for _, test := range []struct{ err, want error }{
		{nil, nil},
		{gorm.ErrRecordNotFound, account.ErrNotFound},
		{fmt.Errorf("insert: %w", &mysqlDriver.MySQLError{Number: 1062}), account.ErrDuplicate},
		{other, other},
	} {
		if got := accountError(test.err); !errors.Is(got, test.want) {
			t.Errorf("accountError(%v) = %v, want %v", test.err, got, test.want)
		}
	}
}

func TestAccountFromUserMapsOptionalEmails(t *testing.T) {
	email, pending, now := "a@example.com", "b@example.com", time.Now()
	if got, want := accountFromUser(User{UserID: "u", Name: "U", Password: "hash", AuthVersion: 3}),
		(account.Account{UserID: "u", Name: "U", PasswordHash: "hash", AuthVersion: 3}); got != want {
		t.Errorf("without emails = %+v, want %+v", got, want)
	}
	if got, want := accountFromUser(User{Email: &email, PendingEmail: &pending, EmailVerifiedAt: &now}),
		(account.Account{Email: email, PendingEmail: pending, EmailVerified: true}); got != want {
		t.Errorf("with emails = %+v, want %+v", got, want)
	}
}
