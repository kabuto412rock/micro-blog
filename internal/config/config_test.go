package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testYAML = `server:
  host: "localhost"
  port: 8080
database:
  user: "dbuser"
  pass: "should-be-ignored"
  dbname: "UserDB"
  host: "db"
  port: 3306
`

var (
	validSession = strings.Repeat("s", MinSecretLength)
	validCSRF    = strings.Repeat("c", MinSecretLength)
	validDBPass  = strings.Repeat("p", MinSecretLength)
)

func writeYAML(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(testYAML), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func envFrom(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

func validEnv() map[string]string {
	return map[string]string{
		EnvSessionSecret: validSession,
		EnvCSRFSecret:    validCSRF,
		EnvDBPassword:    validDBPass,
	}
}

func TestLoadReadsSecretsFromEnv(t *testing.T) {
	cfg, err := Load(writeYAML(t), envFrom(validEnv()))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Security.SessionSecret != validSession {
		t.Errorf("SessionSecret = %q", cfg.Security.SessionSecret)
	}
	if cfg.Security.CSRFSecret != validCSRF {
		t.Errorf("CSRFSecret = %q", cfg.Security.CSRFSecret)
	}
	if cfg.Database.Pass != validDBPass {
		t.Errorf("Database.Pass = %q, want value from %s (yaml pass must be ignored)", cfg.Database.Pass, EnvDBPassword)
	}
	if cfg.Security.CookieSecure {
		t.Error("CookieSecure should default to false")
	}
	if cfg.Database.User != "dbuser" || cfg.Server.Port != "8080" {
		t.Errorf("yaml values not loaded: %+v", cfg)
	}
}

func TestLoadFailsOnMissingOrShortSecret(t *testing.T) {
	for _, name := range []string{EnvSessionSecret, EnvCSRFSecret, EnvDBPassword} {
		cases := map[string]func(m map[string]string){
			"missing": func(m map[string]string) { delete(m, name) },
			"empty":   func(m map[string]string) { m[name] = "" },
			"short":   func(m map[string]string) { m[name] = strings.Repeat("x", MinSecretLength-1) },
		}
		for caseName, mutate := range cases {
			t.Run(name+"/"+caseName, func(t *testing.T) {
				env := validEnv()
				mutate(env)
				cfg, err := Load(writeYAML(t), envFrom(env))
				if err == nil {
					t.Fatalf("Load() = %+v, want error", cfg)
				}
				if !strings.Contains(err.Error(), name) {
					t.Errorf("error %q should mention %s", err, name)
				}
			})
		}
	}
}

func TestLoadCookieSecure(t *testing.T) {
	tests := []struct {
		value   string
		want    bool
		wantErr bool
	}{
		{"true", true, false},
		{"1", true, false},
		{"false", false, false},
		{"", false, false},
		{"yes-please", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			env := validEnv()
			env[EnvCookieSecure] = tt.value
			cfg, err := Load(writeYAML(t), envFrom(env))
			if tt.wantErr {
				if err == nil {
					t.Fatal("want error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Security.CookieSecure != tt.want {
				t.Errorf("CookieSecure = %v, want %v", cfg.Security.CookieSecure, tt.want)
			}
		})
	}
}

func TestLoadEmailDefaults(t *testing.T) {
	cfg, err := Load(writeYAML(t), envFrom(validEnv()))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Email.BaseURL != "http://localhost:8080" || cfg.Email.SMTPHost != "mailpit" || cfg.Email.SMTPPort != "1025" {
		t.Fatalf("unexpected email defaults: %+v", cfg.Email)
	}
	if cfg.Email.SMTPFrom != "no-reply@micro-blog.local" || cfg.Email.SMTPTLS {
		t.Fatalf("unexpected SMTP defaults: %+v", cfg.Email)
	}
}

func TestLoadEmailRequiresTLSForSMTPAuthenticationAndProduction(t *testing.T) {
	tests := []struct {
		name string
		set  func(map[string]string)
	}{
		{"authenticated SMTP", func(env map[string]string) {
			env[EnvSMTPUsername] = "user"
			env[EnvSMTPPassword] = "password"
		}},
		{"production", func(env map[string]string) {
			env[EnvAppEnvironment] = "production"
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := validEnv()
			tt.set(env)
			if _, err := Load(writeYAML(t), envFrom(env)); err == nil || !strings.Contains(err.Error(), EnvSMTPTLS) {
				t.Fatalf("Load() error = %v, want %s requirement", err, EnvSMTPTLS)
			}
			env[EnvSMTPTLS] = "true"
			if _, err := Load(writeYAML(t), envFrom(env)); err != nil {
				t.Fatalf("Load() with TLS enabled error = %v", err)
			}
		})
	}
}

func TestLoadMissingFile(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "nope.yaml"), envFrom(validEnv())); err == nil {
		t.Fatal("want error for missing config file")
	}
}

func TestLoadTrustedProxies(t *testing.T) {
	for value, want := range map[string]string{
		"": "", " 10.0.0.0/8, 192.0.2.1 ,": "10.0.0.0/8 192.0.2.1/32", "2001:db8::1": "2001:db8::1/128",
	} {
		env := validEnv()
		env[EnvTrustedProxies] = value
		cfg, err := Load(writeYAML(t), envFrom(env))
		if err != nil {
			t.Errorf("%q: error = %v", value, err)
			continue
		}
		if got := strings.Join(cfg.Security.TrustedProxies, " "); got != want {
			t.Errorf("%q: proxies = %q, want %q", value, got, want)
		}
	}
	for _, value := range []string{"proxy.example.com", "10.0.0.0/99", "0.0.0.0/0", "::/0"} {
		env := validEnv()
		env[EnvTrustedProxies] = value
		if _, err := Load(writeYAML(t), envFrom(env)); err == nil || !strings.Contains(err.Error(), EnvTrustedProxies) {
			t.Errorf("%q: error = %v, want it rejected", value, err)
		}
	}
}

func TestLoadRegistrationSetting(t *testing.T) {
	for value, closed := range map[string]bool{"": false, "true": false, "false": true} {
		env := validEnv()
		env[EnvRegistrationEnabled] = value
		cfg, err := Load(writeYAML(t), envFrom(env))
		if err != nil || cfg.Security.RegistrationClosed != closed {
			t.Errorf("%q: closed = %v, error = %v; want %v", value, cfg != nil && cfg.Security.RegistrationClosed, err, closed)
		}
	}
	env := validEnv()
	env[EnvRegistrationEnabled] = "maybe"
	if _, err := Load(writeYAML(t), envFrom(env)); err == nil {
		t.Error("invalid value was accepted")
	}
}

func TestLoadEnvironmentOverridesYAML(t *testing.T) {
	env := validEnv()
	env[EnvServerHost] = "0.0.0.0"
	env[EnvDBHost] = "database"
	env[EnvDBName] = "" // 空白視為沒有設定
	cfg, err := Load(writeYAML(t), envFrom(env))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.Host != "0.0.0.0" || cfg.Database.Host != "database" {
		t.Errorf("hosts = %q, %q; want the environment values", cfg.Server.Host, cfg.Database.Host)
	}
	if cfg.Server.Port != "8080" || cfg.Database.User != "dbuser" || cfg.Database.DBName != "UserDB" {
		t.Errorf("unset values changed: %+v %+v", cfg.Server, cfg.Database)
	}
}
