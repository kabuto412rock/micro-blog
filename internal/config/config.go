package config

import (
	"fmt"
	"os"
	"strconv"

	"gopkg.in/yaml.v2"
)

// 從環境變數讀取的機敏設定名稱
const (
	EnvSessionSecret = "SESSION_SECRET" // Cookie Session 簽章金鑰
	EnvCSRFSecret    = "CSRF_SECRET"    // CSRF token 的 secret
	EnvDBPassword    = "MYSQL_PASSWORD" // 資料庫使用者密碼(與 docker-compose 的 MySQL 設定共用)
	EnvCookieSecure  = "COOKIE_SECURE"  // 設為 true 時 cookie 加上 Secure 屬性(HTTPS 環境使用)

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
		SessionSecret string
		CSRFSecret    string
		CookieSecure  bool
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
	return nil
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
