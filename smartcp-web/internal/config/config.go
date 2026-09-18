// Package config loads Smart CP runtime configuration from environment
// variables (optionally seeded from a .env file).
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config is the fully resolved application configuration.
type Config struct {
	App      App
	HTTP     HTTP
	Database Database
	Auth     Auth
	Mail     Mail
	Storage  Storage
	Cron     Cron
	WHMCS    WHMCS
}

// App holds general product level settings.
type App struct {
	Name        string
	Version     string // stamped by the binary at start-up
	URL         string
	ClientURL   string
	Env         string // development | staging | production
	Debug       bool
	Locale      string
	Timezone    string
	Currency    string // default currency code
	CompanyName string
	SupportMail string
	LogLevel    string
	EncKey      string // 32 byte key for module credential encryption
}

// HTTP holds web server settings.
type HTTP struct {
	Host            string
	Port            int
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	IdleTimeout     time.Duration
	ShutdownTimeout time.Duration
	TrustedProxies  []string
	CORSOrigins     []string
	RateLimit       int // requests per minute per IP for auth endpoints
	WebRoot         string
}

// Database holds the primary datastore connection settings.
type Database struct {
	Driver   string // postgres | mysql | sqlite
	Host     string
	Port     int
	User     string
	Password string
	Name     string
	SSLMode  string
	Path     string // sqlite file
	MaxOpen  int
	MaxIdle  int
	LogSQL   bool
}

// Auth holds token and session policy.
type Auth struct {
	JWTSecret       string
	AccessTTL       time.Duration
	RefreshTTL      time.Duration
	Issuer          string
	BcryptCost      int
	MaxLoginTries   int
	LockoutDuration time.Duration
	Require2FAAdmin bool
}

// Mail holds outbound e-mail transport settings.
type Mail struct {
	Driver     string // smtp | log | sendmail
	Host       string
	Port       int
	Username   string
	Password   string
	Encryption string // none | tls | ssl
	FromName   string
	FromEmail  string
}

// Storage holds file storage settings.
type Storage struct {
	Driver     string // local | s3
	LocalPath  string
	MaxUpload  int64
	S3Bucket   string
	S3Region   string
	S3Key      string
	S3Secret   string
	S3Endpoint string
}

// Cron holds automation settings.
type Cron struct {
	Enabled  bool
	Timezone string
	Key      string // shared secret to trigger cron over HTTP
}

// WHMCS holds source-system settings used by the migration tooling.
type WHMCS struct {
	DSN     string // mysql DSN of the source WHMCS database
	CCHash  string // WHMCS cc_encryption_hash for decrypting stored secrets
	RootDir string // WHMCS filesystem root, used to copy attachments
}

// DSN renders a driver specific connection string.
func (d Database) DSN() string {
	switch d.Driver {
	case "postgres":
		return fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s TimeZone=UTC",
			d.Host, d.Port, d.User, d.Password, d.Name, d.SSLMode)
	case "mysql":
		return fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=UTC",
			d.User, d.Password, d.Host, d.Port, d.Name)
	default:
		return d.Path
	}
}

// Addr is the listen address for the HTTP server.
func (h HTTP) Addr() string { return fmt.Sprintf("%s:%d", h.Host, h.Port) }

// IsProduction reports whether the app runs with production safeguards.
func (a App) IsProduction() bool { return a.Env == "production" }

// Load reads configuration from the environment, applying defaults.
// A .env file in the working directory is loaded first when present.
func Load() (*Config, error) {
	_ = godotenv.Load()

	c := &Config{
		App: App{
			Name:        env("APP_NAME", "Smart CP"),
			URL:         strings.TrimRight(env("APP_URL", "http://localhost:8080"), "/"),
			ClientURL:   strings.TrimRight(env("CLIENT_URL", "http://localhost:5173"), "/"),
			Env:         env("APP_ENV", "development"),
			Debug:       envBool("APP_DEBUG", true),
			Locale:      env("APP_LOCALE", "tr"),
			Timezone:    env("APP_TIMEZONE", "Europe/Istanbul"),
			Currency:    env("APP_CURRENCY", "TRY"),
			CompanyName: env("COMPANY_NAME", "Smart CP Hosting"),
			SupportMail: env("SUPPORT_EMAIL", "destek@example.com"),
			LogLevel:    env("LOG_LEVEL", "info"),
			EncKey:      env("APP_ENCRYPTION_KEY", ""),
		},
		HTTP: HTTP{
			Host:            env("HTTP_HOST", "0.0.0.0"),
			Port:            envInt("HTTP_PORT", 8080),
			ReadTimeout:     envDur("HTTP_READ_TIMEOUT", 30*time.Second),
			WriteTimeout:    envDur("HTTP_WRITE_TIMEOUT", 60*time.Second),
			IdleTimeout:     envDur("HTTP_IDLE_TIMEOUT", 120*time.Second),
			ShutdownTimeout: envDur("HTTP_SHUTDOWN_TIMEOUT", 20*time.Second),
			TrustedProxies:  envList("TRUSTED_PROXIES", nil),
			CORSOrigins:     envList("CORS_ORIGINS", []string{"http://localhost:5173"}),
			RateLimit:       envInt("RATE_LIMIT_PER_MIN", 60),
			WebRoot:         env("WEB_ROOT", "web/dist"),
		},
		Database: Database{
			Driver:   env("DB_DRIVER", "sqlite"),
			Host:     env("DB_HOST", "127.0.0.1"),
			Port:     envInt("DB_PORT", 5432),
			User:     env("DB_USER", "smartcp"),
			Password: env("DB_PASSWORD", ""),
			Name:     env("DB_NAME", "smartcp"),
			SSLMode:  env("DB_SSLMODE", "disable"),
			Path:     env("DB_PATH", "smartcp.db"),
			MaxOpen:  envInt("DB_MAX_OPEN", 25),
			MaxIdle:  envInt("DB_MAX_IDLE", 5),
			LogSQL:   envBool("DB_LOG_SQL", false),
		},
		Auth: Auth{
			JWTSecret:       env("JWT_SECRET", ""),
			AccessTTL:       envDur("JWT_ACCESS_TTL", 30*time.Minute),
			RefreshTTL:      envDur("JWT_REFRESH_TTL", 720*time.Hour),
			Issuer:          env("JWT_ISSUER", "smartcp"),
			BcryptCost:      envInt("BCRYPT_COST", 12),
			MaxLoginTries:   envInt("MAX_LOGIN_TRIES", 5),
			LockoutDuration: envDur("LOGIN_LOCKOUT", 15*time.Minute),
			Require2FAAdmin: envBool("REQUIRE_2FA_ADMIN", false),
		},
		Mail: Mail{
			Driver:     env("MAIL_DRIVER", "log"),
			Host:       env("MAIL_HOST", "127.0.0.1"),
			Port:       envInt("MAIL_PORT", 587),
			Username:   env("MAIL_USERNAME", ""),
			Password:   env("MAIL_PASSWORD", ""),
			Encryption: env("MAIL_ENCRYPTION", "tls"),
			FromName:   env("MAIL_FROM_NAME", "Smart CP"),
			FromEmail:  env("MAIL_FROM_EMAIL", "no-reply@example.com"),
		},
		Storage: Storage{
			Driver:     env("STORAGE_DRIVER", "local"),
			LocalPath:  env("STORAGE_PATH", "storage/uploads"),
			MaxUpload:  int64(envInt("STORAGE_MAX_UPLOAD_MB", 25)) << 20,
			S3Bucket:   env("S3_BUCKET", ""),
			S3Region:   env("S3_REGION", ""),
			S3Key:      env("S3_KEY", ""),
			S3Secret:   env("S3_SECRET", ""),
			S3Endpoint: env("S3_ENDPOINT", ""),
		},
		Cron: Cron{
			Enabled:  envBool("CRON_ENABLED", true),
			Timezone: env("CRON_TIMEZONE", env("APP_TIMEZONE", "Europe/Istanbul")),
			Key:      env("CRON_KEY", ""),
		},
		WHMCS: WHMCS{
			DSN:     env("WHMCS_DSN", ""),
			CCHash:  env("WHMCS_CC_HASH", ""),
			RootDir: env("WHMCS_ROOT", ""),
		},
	}

	if err := c.validate(); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Config) validate() error {
	if c.Auth.JWTSecret == "" {
		if c.App.IsProduction() {
			return fmt.Errorf("JWT_SECRET is required in production")
		}
		c.Auth.JWTSecret = "smartcp-insecure-development-secret-change-me"
	}
	if len(c.Auth.JWTSecret) < 32 && c.App.IsProduction() {
		return fmt.Errorf("JWT_SECRET must be at least 32 characters")
	}
	if c.App.EncKey == "" {
		if c.App.IsProduction() {
			return fmt.Errorf("APP_ENCRYPTION_KEY is required in production")
		}
		c.App.EncKey = "smartcp-dev-encryption-key-32byte"
	}
	switch c.Database.Driver {
	case "postgres", "mysql", "sqlite":
	default:
		return fmt.Errorf("unsupported DB_DRIVER %q (postgres|mysql|sqlite)", c.Database.Driver)
	}
	if c.Database.Driver == "mysql" && os.Getenv("DB_PORT") == "" {
		c.Database.Port = 3306
	}
	if c.Auth.BcryptCost < 10 {
		c.Auth.BcryptCost = 10
	}
	return nil
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v, ok := os.LookupEnv(key); ok {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return n
		}
	}
	return def
}

func envBool(key string, def bool) bool {
	if v, ok := os.LookupEnv(key); ok {
		if b, err := strconv.ParseBool(strings.TrimSpace(v)); err == nil {
			return b
		}
	}
	return def
}

func envDur(key string, def time.Duration) time.Duration {
	if v, ok := os.LookupEnv(key); ok {
		if d, err := time.ParseDuration(strings.TrimSpace(v)); err == nil {
			return d
		}
	}
	return def
}

func envList(key string, def []string) []string {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return def
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
