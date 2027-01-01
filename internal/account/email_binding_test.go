package account

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"
)

func tokenFrom(t *testing.T, link, path string) string {
	t.Helper()
	parsed, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	if token := parsed.Query().Get("token"); parsed.Path == path && token != "" {
		return token
	}
	t.Fatalf("link %q does not carry a token for %s", link, path)
	return ""
}

func TestEmailBindingIsOneUseAndExpires(t *testing.T) {
	ctx := context.Background()
	repo := newMemoryRepository(Account{UserID: "legacy", PasswordHash: mustHash(t, "s3cret"), AuthVersion: 2})
	mailer := newMemoryMailer()
	service := newTestService(t, repo, mailer)

	pending, err := service.RequestEmailBinding(ctx, "legacy", 2, " Legacy@Example.com ", "s3cret")
	if err != nil || pending.PendingEmail != "legacy@example.com" {
		t.Fatalf("RequestEmailBinding() = %+v, %v", pending, err)
	}
	token := tokenFrom(t, mailer.url, "/account/email/verify")
	if repo.accounts["legacy"].tokenHash == token {
		t.Fatal("plaintext token was stored")
	}

	service.now = func() time.Time { return testNow.Add(emailVerificationLifetime) }
	if valid, err := service.EmailBindingTokenValid(ctx, token); valid || err != nil {
		t.Fatalf("expired token valid = %v, %v", valid, err)
	}
	service.now = func() time.Time { return testNow }
	if valid, err := service.EmailBindingTokenValid(ctx, token); !valid || err != nil {
		t.Fatalf("token valid = %v, %v", valid, err)
	}
	if bound, err := service.ConfirmEmailBinding(ctx, token); !bound || err != nil {
		t.Fatalf("ConfirmEmailBinding() = %v, %v", bound, err)
	}
	if got, _ := service.Get(ctx, "legacy"); got.Email != "legacy@example.com" || !got.EmailVerified {
		t.Fatalf("account after binding = %+v", got)
	}
	if bound, err := service.ConfirmEmailBinding(ctx, token); bound || err != nil {
		t.Fatalf("replayed token = %v, %v, want false", bound, err)
	}
}

func TestEmailBindingRejectsInvalidRequests(t *testing.T) {
	hash := mustHash(t, "s3cret")
	for _, test := range []struct {
		name, userID, email, password string
		version                       int64
		want                          error
	}{
		{"invalid email", "legacy", "not an email", "s3cret", 0, ErrInvalidEmailBinding},
		{"missing password", "legacy", "a@example.com", "", 0, ErrInvalidEmailBinding},
		{"wrong password", "legacy", "a@example.com", "wrong", 0, ErrInvalidCredentials},
		{"revoked session", "legacy", "a@example.com", "s3cret", 1, ErrInvalidCredentials},
		{"missing account", "nobody", "a@example.com", "s3cret", 0, ErrInvalidCredentials},
		{"email already set", "bound", "a@example.com", "s3cret", 0, ErrEmailAlreadySet},
	} {
		t.Run(test.name, func(t *testing.T) {
			mailer := newMemoryMailer()
			service := newTestService(t, newMemoryRepository(
				Account{UserID: "legacy", PasswordHash: hash},
				Account{UserID: "bound", PasswordHash: hash, Email: "bound@example.com", EmailVerified: true},
			), mailer)
			if _, err := service.RequestEmailBinding(context.Background(), test.userID, test.version, test.email, test.password); !errors.Is(err, test.want) {
				t.Fatalf("error = %v, want %v", err, test.want)
			}
			if mailer.url != "" {
				t.Fatal("rejected request sent an email")
			}
		})
	}
}

func TestEmailBindingReportsDeliveryFailure(t *testing.T) {
	mailer := newMemoryMailer()
	mailer.err = errors.New("mail server unavailable")
	service := newTestService(t, newMemoryRepository(Account{UserID: "legacy", PasswordHash: mustHash(t, "s3cret")}), mailer)
	pending, err := service.RequestEmailBinding(context.Background(), "legacy", 0, "a@example.com", "s3cret")
	if !errors.Is(err, ErrEmailDelivery) || pending.PendingEmail != "a@example.com" {
		t.Fatalf("got %+v, %v; want ErrEmailDelivery with the pending email", pending, err)
	}
}

func TestEmailBindingRejectsEmailTakenByAnotherAccount(t *testing.T) {
	ctx := context.Background()
	repo := newMemoryRepository(Account{UserID: "legacy", PasswordHash: mustHash(t, "s3cret")})
	mailer := newMemoryMailer()
	service := newTestService(t, repo, mailer)
	if _, err := service.RequestEmailBinding(ctx, "legacy", 0, "taken@example.com", "s3cret"); err != nil {
		t.Fatal(err)
	}
	repo.accounts["other"] = &memoryAccount{Account: Account{UserID: "other", Email: "taken@example.com", EmailVerified: true}}
	if bound, err := service.ConfirmEmailBinding(ctx, tokenFrom(t, mailer.url, "/account/email/verify")); bound || !errors.Is(err, ErrDuplicate) {
		t.Fatalf("ConfirmEmailBinding() = %v, %v, want ErrDuplicate", bound, err)
	}
}

func TestImplausibleTokensNeverReachTheRepository(t *testing.T) {
	ctx := context.Background()
	service := newTestService(t, nil, newMemoryMailer()) // 呼叫 repository 會 panic
	for _, token := range []string{"", strings.Repeat("a", maxTokenLength+1)} {
		for name, check := range map[string]func() (bool, error){
			"registration valid": func() (bool, error) { return service.RegistrationTokenValid(ctx, token) },
			"registration use":   func() (bool, error) { return service.VerifyRegistration(ctx, token) },
			"binding valid":      func() (bool, error) { return service.EmailBindingTokenValid(ctx, token) },
			"binding use":        func() (bool, error) { return service.ConfirmEmailBinding(ctx, token) },
			"reset valid":        func() (bool, error) { return service.PasswordResetTokenValid(ctx, token) },
			"reset use": func() (bool, error) {
				return service.ResetPassword(ctx, token, "long-enough password", "long-enough password")
			},
		} {
			if ok, err := check(); ok || err != nil {
				t.Errorf("%s with %d-byte token = %v, %v, want false", name, len(token), ok, err)
			}
		}
	}
}
