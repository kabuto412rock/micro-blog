package controller

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/kabuto412rock/microblog/internal/account"
)

type loginRepositoryFake struct {
	account.Repository
	value account.Account
	err   error
}

func (r loginRepositoryFake) Get(_ context.Context, userID string) (account.Account, error) {
	if r.err == nil && userID != r.value.UserID {
		return account.Account{}, account.ErrNotFound
	}
	return r.value, r.err
}

func newLoginEngine(t *testing.T, repo account.Repository) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	accounts, err := account.NewService(repo, nil, account.Options{BaseURL: "http://localhost:8080"})
	if err != nil {
		t.Fatal(err)
	}
	env := &Env{accounts: accounts}
	r := gin.New()
	r.LoadHTMLGlob("../template/*")
	r.Use(sessions.Sessions("mysession", cookie.NewStore([]byte(strings.Repeat("k", 32)))), func(c *gin.Context) {
		c.Set("csrfSecret", "test")
	})
	r.POST("/login", env.Login)
	r.POST("/api/v1/login", env.apiLogin("secret"))
	return r
}

func TestLoginLimitUsesForwardedAddressOnlyFromTrustedProxies(t *testing.T) {
	for _, test := range []struct {
		name    string
		proxies []string
		want    int // 更換 X-Forwarded-For 後的狀態碼
	}{
		{"no proxy", nil, http.StatusTooManyRequests},
		{"trusted proxy", []string{"192.0.2.0/24"}, http.StatusUnauthorized},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := newLoginEngine(t, loginRepositoryFake{value: account.Account{UserID: "alice"}})
			if err := r.SetTrustedProxies(test.proxies); err != nil {
				t.Fatal(err)
			}
			attempt := func(forwarded string) int {
				request := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader("userID=alice&password=wrong"))
				request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				request.Header.Set("X-Forwarded-For", forwarded)
				recorder := httptest.NewRecorder()
				r.ServeHTTP(recorder, request)
				return recorder.Code
			}
			for range 5 {
				// 代理會把真正的來源加在最後，前面由訪客自行填寫的位址不可採用
				attempt("203.0.113.99, 198.51.100.1")
			}
			if got := attempt("203.0.113.1, 198.51.100.1"); got != http.StatusTooManyRequests {
				t.Errorf("same visitor: status = %d, want 429", got)
			}
			if got := attempt("198.51.100.2"); got != test.want {
				t.Errorf("other forwarded address: status = %d, want %d", got, test.want)
			}
		})
	}
}

func TestClosedRegistrationHidesLinksAndRejectsRequests(t *testing.T) {
	gin.SetMode(gin.TestMode)
	accounts, err := account.NewService(loginRepositoryFake{}, nil, account.Options{BaseURL: "http://localhost:8080", RegistrationClosed: true})
	if err != nil {
		t.Fatal(err)
	}
	env := &Env{accounts: accounts, registrationClosed: true}
	r := gin.New()
	r.LoadHTMLGlob("../template/*")
	r.Use(sessions.Sessions("mysession", cookie.NewStore([]byte(strings.Repeat("k", 32)))), func(c *gin.Context) {
		c.Set("csrfSecret", "test")
	})
	r.GET("/login", env.LoginPage)
	r.GET("/register", env.RegisterGET)
	r.POST("/register", env.RegisterPOST)
	r.POST("/api/v1/register", env.RegisterUserAPI)
	send := func(method, path, contentType, body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Content-Type", contentType)
		recorder := httptest.NewRecorder()
		r.ServeHTTP(recorder, request)
		return recorder
	}
	if body := send(http.MethodGet, "/login", "", "").Body.String(); strings.Contains(body, "/register") {
		t.Error("login page links to closed registration")
	}
	const form = "application/x-www-form-urlencoded"
	for name, response := range map[string]*httptest.ResponseRecorder{
		"page": send(http.MethodGet, "/register", "", ""),
		"form": send(http.MethodPost, "/register", form, "userID=a&username=A&email=a@example.com&password=long-enough"),
	} {
		if response.Code != http.StatusForbidden || strings.Contains(response.Body.String(), "<form action=\"/register\"") {
			t.Errorf("%s: status = %d, want 403 without a form", name, response.Code)
		}
		assertContains(t, response.Body.String(), "不開放註冊", "</html>")
	}
	if response := send(http.MethodPost, "/api/v1/register", "application/json", `{"userID":"a","username":"A","email":"a@example.com","password":"long-enough"}`); response.Code != http.StatusForbidden {
		t.Errorf("API: status = %d, want 403", response.Code)
	}
}

func postLogin(r http.Handler, userID, password string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(url.Values{"userID": {userID}, "password": {password}}.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()
	r.ServeHTTP(recorder, request)
	return recorder
}

func TestLoginShowsErrorsOnThePage(t *testing.T) {
	hash, err := account.HashPassword("s3cret")
	if err != nil {
		t.Fatal(err)
	}
	pending := account.Account{UserID: "alice", PasswordHash: hash, Email: "alice@example.com"}
	for name, test := range map[string]struct {
		repo             loginRepositoryFake
		userID, password string
		status           int
		message          string
	}{
		"wrong password":   {loginRepositoryFake{value: pending}, "alice", "typed-secret", http.StatusUnauthorized, "帳號或密碼不正確"},
		"unknown account":  {loginRepositoryFake{value: pending}, `"><b>x`, "typed-secret", http.StatusUnauthorized, "帳號或密碼不正確"},
		"unverified email": {loginRepositoryFake{value: pending}, "alice", "s3cret", http.StatusUnauthorized, "電子郵件尚未驗證"},
		"storage error":    {loginRepositoryFake{err: errors.New("db detail")}, "alice", "typed-secret", http.StatusServiceUnavailable, "目前無法登入"},
	} {
		t.Run(name, func(t *testing.T) {
			response := postLogin(newLoginEngine(t, test.repo), test.userID, test.password)
			body := response.Body.String()
			if response.Code != test.status {
				t.Errorf("status = %d, want %d", response.Code, test.status)
			}
			assertContains(t, body, test.message, `role="alert"`, `action="/login"`, "</html>")
			for _, unwanted := range []string{"typed-secret", "db detail", "<b>x"} {
				if strings.Contains(body, unwanted) {
					t.Errorf("page must not contain %q", unwanted)
				}
			}
		})
	}
}

func TestLoginLimitIsSharedByPageAndAPI(t *testing.T) {
	r := newLoginEngine(t, loginRepositoryFake{value: account.Account{UserID: "alice"}})
	for range 5 {
		if response := postLogin(r, "alice", "wrong"); response.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", response.Code)
		}
	}
	response := postLogin(r, "alice", "wrong")
	if response.Code != http.StatusTooManyRequests {
		t.Fatalf("page status = %d, want 429", response.Code)
	}
	assertContains(t, response.Body.String(), "15 分鐘後再試", `value="alice"`)

	api := httptest.NewRecorder()
	r.ServeHTTP(api, httptest.NewRequest(http.MethodPost, "/api/v1/login", strings.NewReader(`{"userID":"alice","password":"wrong"}`)))
	if api.Code != http.StatusTooManyRequests || api.Header().Get("Retry-After") == "" || !strings.Contains(api.Body.String(), "too many login attempts") {
		t.Errorf("API response = %d %v %s; want 429 with Retry-After", api.Code, api.Header(), api.Body.String())
	}
}
