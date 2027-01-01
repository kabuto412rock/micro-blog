package config

import (
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v2"
)

// 從環境變數讀取的機敏設定名稱
const (
	EnvSessionSecret = "SESSION_SECRET" // Cookie Session 簽章金鑰
	EnvCSRFSecret    = "CSRF_SECRET"    // CSRF token 的 secret
	EnvDBPassword    = "MYSQL_PASSWORD" // 資料庫使用者密碼(與 docker-compose 的 MySQL 設定共用)
	// 以下有設定時取代 config.yaml 的值
	EnvServerHost = "SERVER_HOST" // 監聽的位址，在容器中對外服務時設為 0.0.0.0
	EnvServerPort = "SERVER_PORT"
	EnvDBUser     = "MYSQL_USER"
	EnvDBName     = "MYSQL_DATABASE"
	EnvDBHost     = "MYSQL_DATABASE_HOST"

	EnvCookieSecure = "COOKIE_SECURE" // 設為 true 時 cookie 加上 Secure 屬性(HTTPS 環境使用)
	// 可以提供訪客真實 IP 的反向代理，以逗號分隔的 IP 或 CIDR。未設定時只採用直接連線的位址。
	EnvTrustedProxies = "TRUSTED_PROXIES"
	// 設為 false 時關閉註冊
	EnvRegistrationEnabled = "REGISTRATION_ENABLED"
	EnvAppBaseURL          = "APP_BASE_URL"
	EnvAppEnvironment      = "APP_ENV"
	EnvSMTPHost            = "SMTP_HOST"
	EnvSMTPPort            = "SMTP_PORT"
	EnvSMTPUsername        = "SMTP_USERNAME"
	EnvSMTPPassword        = "SMTP_PASSWORD"
	EnvSMTPFrom            = "SMTP_FROM"
	EnvSMTPTLS             = "SMTP_TLS"

	// MinSecretLength 機敏設定的最小長度(bytes)
	MinSecretLength = 32
)

type Config struct {
	Server struct {
		Host string `yaml:"host"`
		Port string `yaml:"port"`
	} `yaml:"server"`

	Database struct {
		User   string `yaml:"user"`
		Pass   string `yaml:"-"` // 只從環境變數 MYSQL_PASSWORD 讀取
		DBName string `yaml:"dbname"`
		Host   string `yaml:"host"`
		Port   string `yaml:"port"`
	} `yaml:"database"`

	// Security 只從環境變數讀取，不寫在 config.yaml
	Security struct {
		SessionSecret      string
		CSRFSecret         string
		TrustedProxies     []string
		RegistrationClosed bool
		CookieSecure       bool
	} `yaml:"-"`

	Email struct {
		BaseURL      string
		Environment  string
		SMTPHost     string
		SMTPPort     string
		SMTPUsername string
		SMTPPassword string
		SMTPFrom     string
		SMTPTLS      bool
	} `yaml:"-"`
}

// ReadConfig 讀取 ./config.yaml 與環境變數，設定缺少或不合法時回傳錯誤
func ReadConfig() (*Config, error) {
	return Load("./config.yaml", os.LookupEnv)
}

// Load 從指定的 yaml 檔與 lookupEnv(通常是 os.LookupEnv)建立設定
func Load(path string, lookupEnv func(string) (string, bool)) (*Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("can't read %s: %w", path, err)
	}
	defer f.Close()

	var cfg Config
	if err := yaml.NewDecoder(f).Decode(&cfg); err != nil {
		return nil, fmt.Errorf("can't parse %s: %w", path, err)
	}
	if err := cfg.loadEnv(lookupEnv); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (cfg *Config) loadEnv(lookupEnv func(string) (string, bool)) error {
	for name, target := range map[string]*string{
		EnvServerHost: &cfg.Server.Host,
		EnvServerPort: &cfg.Server.Port,
		EnvDBUser:     &cfg.Database.User,
		EnvDBName:     &cfg.Database.DBName,
		EnvDBHost:     &cfg.Database.Host,
	} {
		if value := envValue(lookupEnv, name, ""); value != "" {
			*target = value
		}
	}

	var err error
	if cfg.Security.SessionSecret, err = requireSecret(lookupEnv, EnvSessionSecret); err != nil {
		return err
	}
	if cfg.Security.CSRFSecret, err = requireSecret(lookupEnv, EnvCSRFSecret); err != nil {
		return err
	}
	if cfg.Database.Pass, err = requireSecret(lookupEnv, EnvDBPassword); err != nil {
		return err
	}

	if v, ok := lookupEnv(EnvCookieSecure); ok && v != "" {
		secure, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("environment variable %s must be true or false, got %q", EnvCookieSecure, v)
		}
		cfg.Security.CookieSecure = secure
	}
	if cfg.Security.TrustedProxies, err = parseTrustedProxies(envValue(lookupEnv, EnvTrustedProxies, "")); err != nil {
		return err
	}
	if v := envValue(lookupEnv, EnvRegistrationEnabled, ""); v != "" {
		enabled, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("environment variable %s must be true or false, got %q", EnvRegistrationEnabled, v)
		}
		cfg.Security.RegistrationClosed = !enabled
	}
	cfg.Email.BaseURL = envValue(lookupEnv, EnvAppBaseURL, "http://localhost:8080")
	cfg.Email.Environment = envValue(lookupEnv, EnvAppEnvironment, "development")
	cfg.Email.SMTPHost = envValue(lookupEnv, EnvSMTPHost, "mailpit")
	cfg.Email.SMTPPort = envValue(lookupEnv, EnvSMTPPort, "1025")
	cfg.Email.SMTPUsername = envValue(lookupEnv, EnvSMTPUsername, "")
	cfg.Email.SMTPPassword = envValue(lookupEnv, EnvSMTPPassword, "")
	cfg.Email.SMTPFrom = envValue(lookupEnv, EnvSMTPFrom, "no-reply@micro-blog.local")
	if value := envValue(lookupEnv, EnvSMTPTLS, "false"); value != "" {
		cfg.Email.SMTPTLS, err = strconv.ParseBool(value)
		if err != nil {
			return fmt.Errorf("environment variable %s must be true or false", EnvSMTPTLS)
		}
	}
	if cfg.Email.SMTPUsername != "" && cfg.Email.SMTPPassword == "" {
		return fmt.Errorf("environment variable %s is required when %s is set", EnvSMTPPassword, EnvSMTPUsername)
	}
	if cfg.Email.SMTPUsername == "" && cfg.Email.SMTPPassword != "" {
		return fmt.Errorf("environment variable %s is required when %s is set", EnvSMTPUsername, EnvSMTPPassword)
	}
	if (cfg.Email.SMTPUsername != "" || strings.EqualFold(cfg.Email.Environment, "production")) && !cfg.Email.SMTPTLS {
		return fmt.Errorf("environment variable %s must be true when SMTP authentication is configured or APP_ENV is production", EnvSMTPTLS)
	}
	return nil
}

// parseTrustedProxies 拒絕涵蓋所有位址的網段，否則任何訪客都能偽造自己的 IP
func parseTrustedProxies(value string) ([]string, error) {
	var proxies []string
	for _, item := range strings.Split(value, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(item)
		if err != nil {
			address, addressErr := netip.ParseAddr(item)
			if addressErr != nil {
				return nil, fmt.Errorf("environment variable %s has an invalid IP or CIDR: %q", EnvTrustedProxies, item)
			}
			prefix = netip.PrefixFrom(address, address.BitLen())
		}
		if prefix.Bits() == 0 {
			return nil, fmt.Errorf("environment variable %s must not trust every address: %q", EnvTrustedProxies, item)
		}
		proxies = append(proxies, prefix.String())
	}
	return proxies, nil
}

func envValue(lookupEnv func(string) (string, bool), key, fallback string) string {
	if value, ok := lookupEnv(key); ok {
		return value
	}
	return fallback
}

func requireSecret(lookupEnv func(string) (string, bool), name string) (string, error) {
	v, ok := lookupEnv(name)
	if !ok || v == "" {
		return "", fmt.Errorf("environment variable %s is required", name)
	}
	if len(v) < MinSecretLength {
		return "", fmt.Errorf("environment variable %s must be at least %d bytes, got %d",
			name, MinSecretLength, len(v))
	}
	return v, nil
}
