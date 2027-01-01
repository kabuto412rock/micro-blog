package internal

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/kabuto412rock/microblog/internal/config"
	"github.com/kabuto412rock/microblog/internal/controller"
)

const testUserID = "alice"

var testSessionSecret = strings.Repeat("s", config.MinSecretLength)

// newTestServer 建立完整路由。登出和 CSRF token 不查資料庫，所以使用空的 Env。
func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	gin.SetMode(gin.TestMode)

	// NewServer 以專案根目錄的相對路徑載入模板
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(".."); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })

	cfg := &config.Config{}
	cfg.Security.SessionSecret = testSessionSecret
	cfg.Security.CSRFSecret = strings.Repeat("c", config.MinSecretLength)
	return NewServer(cfg, &controller.Env{}).engine
}

// browser 保存 cookie，模擬同一個瀏覽器的連續請求
type browser struct {
	t       *testing.T
	cookies map[string]*http.Cookie
}

func (b *browser) do(handler http.Handler, request *http.Request) *httptest.ResponseRecorder {
	b.t.Helper()
	for _, c := range b.cookies {
		request.AddCookie(c)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	for _, c := range recorder.Result().Cookies() {
		if c.MaxAge < 0 {
			delete(b.cookies, c.Name)
			continue
		}
		b.cookies[c.Name] = c
	}
	return recorder
}

// sessionHelper 用相同的簽章金鑰寫入和讀取 session，不需經過登入流程
func sessionHelper() http.Handler {
	r := gin.New()
	r.Use(sessions.Sessions("mysession", cookie.NewStore([]byte(testSessionSecret))))
	r.GET("/login", func(c *gin.Context) {
		s := sessions.Default(c)
		s.Set(controller.UserKey, testUserID)
		_ = s.Save()
		c.SetCookie(controller.UserNameKey, "Alice", 60, "/", "", false, true)
	})
	r.GET("/whoami", func(c *gin.Context) {
		id, _ := sessions.Default(c).Get(controller.UserKey).(string)
		c.String(http.StatusOK, id)
	})
	return r
}

func newLoggedInBrowser(t *testing.T) *browser {
	t.Helper()
	b := &browser{t: t, cookies: map[string]*http.Cookie{}}
	b.do(sessionHelper(), httptest.NewRequest(http.MethodGet, "/login", nil))
	if got := b.userID(); got != testUserID {
		t.Fatalf("test setup: logged in as %q, want %q", got, testUserID)
	}
	return b
}

func (b *browser) userID() string {
	b.t.Helper()
	return b.do(sessionHelper(), httptest.NewRequest(http.MethodGet, "/whoami", nil)).Body.String()
}

func (b *browser) csrfToken(server http.Handler) string {
	b.t.Helper()
	response := b.do(server, httptest.NewRequest(http.MethodGet, "/api/v1/csrf-token", nil))
	if response.Code != http.StatusOK {
		b.t.Fatalf("csrf-token status = %d, want 200", response.Code)
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		b.t.Errorf("csrf-token Cache-Control = %q, want no-store", got)
	}
	var body struct {
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		b.t.Fatalf("decode csrf-token: %v", err)
	}
	if body.CSRFToken == "" {
		b.t.Fatal("csrf-token returned an empty token")
	}
	return body.CSRFToken
}

func postLogout(token string) *http.Request {
	form := url.Values{}
	if token != "" {
		form.Set("_csrf", token)
	}
	request := httptest.NewRequest(http.MethodPost, "/logout", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return request
}

func TestLogoutWithValidCSRFTokenEndsSession(t *testing.T) {
	server := newTestServer(t)
	b := newLoggedInBrowser(t)

	response := b.do(server, postLogout(b.csrfToken(server)))

	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/" {
		t.Fatalf("got status %d, Location %q; want 303 to /", response.Code, response.Header().Get("Location"))
	}
	if got := b.userID(); got != "" {
		t.Errorf("still logged in as %q after logout", got)
	}
	if _, ok := b.cookies[controller.UserNameKey]; ok {
		t.Error("user name cookie was not removed")
	}
}

func TestLogoutRejectsMissingOrWrongCSRFToken(t *testing.T) {
	server := newTestServer(t)
	for name, token := range map[string]string{"missing": "", "wrong": "not-the-token"} {
		t.Run(name, func(t *testing.T) {
			b := newLoggedInBrowser(t)
			b.csrfToken(server) // session 已有 CSRF salt

			response := b.do(server, postLogout(token))

			if response.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400", response.Code)
			}
			if got := b.userID(); got != testUserID {
				t.Errorf("session user = %q, want %q", got, testUserID)
			}
		})
	}
}

func TestLogoutRejectsTokenFromAnotherSession(t *testing.T) {
	server := newTestServer(t)
	victim, attacker := newLoggedInBrowser(t), newLoggedInBrowser(t)
	victim.csrfToken(server)

	response := victim.do(server, postLogout(attacker.csrfToken(server)))

	if response.Code != http.StatusBadRequest || victim.userID() != testUserID {
		t.Fatalf("status = %d, user = %q; want 400 and still logged in", response.Code, victim.userID())
	}
}

func TestGetLogoutDoesNotEndSession(t *testing.T) {
	server := newTestServer(t)
	b := newLoggedInBrowser(t)

	response := b.do(server, httptest.NewRequest(http.MethodGet, "/logout", nil))

	if response.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", response.Code)
	}
	if got := b.userID(); got != testUserID {
		t.Errorf("session user = %q, want %q", got, testUserID)
	}
}

func TestLogoutWithoutLoginRedirectsHome(t *testing.T) {
	server := newTestServer(t)
	b := &browser{t: t, cookies: map[string]*http.Cookie{}}

	response := b.do(server, postLogout(b.csrfToken(server)))

	if response.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303", response.Code)
	}
}

func TestEveryResponseHasSecurityHeaders(t *testing.T) {
	server := newTestServer(t)
	for _, path := range []string{"/login", "/css/theme.css", "/missing", "/api/v1/articles"} {
		recorder := httptest.NewRecorder()
		server.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		header := recorder.Header()
		if policy := header.Get("Content-Security-Policy"); !strings.Contains(policy, "default-src 'self'") || !strings.Contains(policy, "frame-ancestors 'none'") || strings.Contains(policy, "unsafe") {
			t.Errorf("%s: Content-Security-Policy = %q", path, policy)
		}
		if header.Get("X-Content-Type-Options") != "nosniff" || header.Get("X-Frame-Options") != "DENY" {
			t.Errorf("%s: headers = %v", path, header)
		}
		if got := header.Get("Strict-Transport-Security"); got != "" {
			t.Errorf("%s: HSTS = %q without HTTPS", path, got)
		}
	}
}

func TestHTTPServerLimitsConnections(t *testing.T) {
	var readErr error
	server := newHTTPServer("localhost:0", http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, readErr = io.Copy(io.Discard, r.Body)
	}))
	if server.ReadHeaderTimeout <= 0 || server.ReadTimeout <= 0 || server.WriteTimeout <= 0 || server.IdleTimeout <= 0 {
		t.Errorf("server has an unlimited timeout: %+v", server)
	}
	server.Handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", strings.NewReader(strings.Repeat("a", maxRequestBody+1))))
	var tooLarge *http.MaxBytesError
	if !errors.As(readErr, &tooLarge) {
		t.Errorf("large body: error = %v, want a size limit", readErr)
	}
}
