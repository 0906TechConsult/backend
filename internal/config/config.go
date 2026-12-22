// Package config loads and validates runtime configuration for 0906 Technologies services.
package config

import (
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds all runtime configuration for the API and worker processes.
type Config struct {
	App       AppConfig
	HTTP      HTTPConfig
	Log       LogConfig
	DB        DBConfig
	Redis     RedisConfig
	Security  SecurityConfig
	S3        S3Config
	Email     EmailConfig
	Rate      RateLimitConfig
	Bootstrap BootstrapConfig
	WhatsApp  WhatsAppConfig
	Webhooks  WebhooksConfig
}

// WebhooksConfig holds HMAC secrets for monitoring, payment gateways, and GitHub CI webhooks.
type WebhooksConfig struct {
	MonitorSecret  string
	PaystackSecret string
	StripeSecret   string
	GitHubSecret   string
}

// WhatsAppConfig holds Meta WhatsApp Cloud API credentials and webhook settings.
type WhatsAppConfig struct {
	AccessToken        string
	PhoneNumberID      string
	WebhookVerifyToken string
	AppSecret          string
	APIVersion         string
}

// IsConfigured reports whether outbound WhatsApp Cloud API messaging is enabled.
func (w WhatsAppConfig) IsConfigured() bool {
	return strings.TrimSpace(w.AccessToken) != "" && strings.TrimSpace(w.PhoneNumberID) != ""
}

// BootstrapConfig controls startup migrations and initial data/admin seeding.
type BootstrapConfig struct {
	AutoMigrate        bool
	AdminEmail         string
	AdminPassword      string
	AdminName          string
	SuperAdminSetupKey string
}

// AppConfig holds application identity and lifecycle settings.
type AppConfig struct {
	Name            string
	Env             string
	Version         string
	ShutdownTimeout time.Duration
}

// IsProd reports whether the application is running in a production environment.
func (a AppConfig) IsProd() bool {
	return strings.EqualFold(a.Env, "production") || strings.EqualFold(a.Env, "prod")
}

// HTTPConfig holds HTTP server binding and CORS settings.
type HTTPConfig struct {
	Host           string
	Port           int
	AllowedOrigins []string
}

// Addr returns the host:port listen address.
func (h HTTPConfig) Addr() string {
	return fmt.Sprintf("%s:%d", h.Host, h.Port)
}

// LogConfig holds structured logging settings.
type LogConfig struct {
	Level  string
	Format string
}

// DBConfig holds PostgreSQL connection pool settings.
type DBConfig struct {
	URL             string
	MaxConns        int32
	MinConns        int32
	MaxConnLifetime time.Duration
	MaxConnIdleTime time.Duration
}

// RedisConfig holds Redis connection settings.
type RedisConfig struct {
	Addr     string
	Password string
	DB       int
	TLS      bool
}

// SecurityConfig holds JWT, cookie, and field-level encryption settings.
type SecurityConfig struct {
	JWTSecret     string
	AccessTTL     time.Duration
	RefreshTTL    time.Duration
	CookieSecure  bool
	CookieDomain  string
	EncryptionKey string
}

// S3Config holds object storage credentials and presign settings.
type S3Config struct {
	Endpoint     string
	Region       string
	Bucket       string
	AccessKey    string
	SecretKey    string
	UsePathStyle bool
	PresignTTL   time.Duration
}

// EmailConfig holds SMTP transport and sender settings.
type EmailConfig struct {
	SMTPHost  string
	SMTPPort  int
	Username  string
	Password  string
	TLS       bool
	From      string
	TeamInbox string
}

// RateLimitConfig holds per-minute rate limits for public and auth endpoints.
type RateLimitConfig struct {
	InquiryRPM int
	AuthRPM    int
}

// Load reads configuration from environment variables and validates required invariants.
func Load() (*Config, error) {
	cfg := &Config{
		App: AppConfig{
			Name:            getEnv("APP_NAME", "0906-backend"),
			Env:             getEnv("APP_ENV", "development"),
			Version:         getEnv("APP_VERSION", "0.1.0"),
			ShutdownTimeout: getDuration("SHUTDOWN_TIMEOUT", 25*time.Second),
		},
		HTTP: HTTPConfig{
			Host:           getEnv("HTTP_HOST", "0.0.0.0"),
			Port:           getInt("HTTP_PORT", 8080),
			AllowedOrigins: getCSV("ALLOWED_ORIGINS", []string{"http://localhost:3000", "http://localhost:5173"}),
		},
		Log: LogConfig{
			Level:  getEnv("LOG_LEVEL", "info"),
			Format: getEnv("LOG_FORMAT", "json"),
		},
		DB: DBConfig{
			URL:             getEnv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/techconsult?sslmode=disable"),
			MaxConns:        clampInt32(getInt("DB_MAX_CONNS", 25)),
			MinConns:        clampInt32(getInt("DB_MIN_CONNS", 5)),
			MaxConnLifetime: getDuration("DB_MAX_CONN_LIFETIME", 30*time.Minute),
			MaxConnIdleTime: getDuration("DB_MAX_CONN_IDLE_TIME", 5*time.Minute),
		},
		Redis: RedisConfig{
			Addr:     getEnv("REDIS_ADDR", "localhost:6379"),
			Password: getEnv("REDIS_PASSWORD", ""),
			DB:       getInt("REDIS_DB", 0),
			TLS:      getBool("REDIS_TLS", false),
		},
		Security: SecurityConfig{
			JWTSecret:     getEnv("JWT_SECRET", "dev-only-jwt-secret-change-me-32chars"),
			AccessTTL:     getDuration("JWT_ACCESS_TTL", 15*time.Minute),
			RefreshTTL:    getDuration("JWT_REFRESH_TTL", 168*time.Hour),
			CookieSecure:  getBool("COOKIE_SECURE", false),
			CookieDomain:  getEnv("COOKIE_DOMAIN", "localhost"),
			EncryptionKey: getEnv("ENCRYPTION_KEY", "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"),
		},
		S3: S3Config{
			Endpoint:     getEnv("S3_ENDPOINT", ""),
			Region:       getEnv("S3_REGION", "us-east-1"),
			Bucket:       getEnv("S3_BUCKET", "techconsult-uploads"),
			AccessKey:    getEnv("S3_ACCESS_KEY", ""),
			SecretKey:    getEnv("S3_SECRET_KEY", ""),
			UsePathStyle: getBool("S3_USE_PATH_STYLE", false),
			PresignTTL:   getDuration("S3_PRESIGN_TTL", 15*time.Minute),
		},
		Email: EmailConfig{
			SMTPHost:  getEnv("SMTP_HOST", "localhost"),
			SMTPPort:  getInt("SMTP_PORT", 1025),
			Username:  getEnv("SMTP_USERNAME", ""),
			Password:  getEnv("SMTP_PASSWORD", ""),
			TLS:       getBool("SMTP_TLS", false),
			From:      getEnv("EMAIL_FROM", "no-reply@0906tech.com"),
			TeamInbox: getEnv("EMAIL_TEAM_INBOX", "founders@0906tech.com"),
		},
		Rate: RateLimitConfig{
			InquiryRPM: getInt("RATE_LIMIT_INQUIRY_RPM", 10),
			AuthRPM:    getInt("RATE_LIMIT_AUTH_RPM", 15),
		},
		Bootstrap: BootstrapConfig{
			AutoMigrate:        getBool("AUTO_MIGRATE", true),
			AdminEmail:         getEnv("BOOTSTRAP_ADMIN_EMAIL", ""),
			AdminPassword:      getEnv("BOOTSTRAP_ADMIN_PASSWORD", ""),
			AdminName:          getEnv("BOOTSTRAP_ADMIN_NAME", "0906 Admin"),
			SuperAdminSetupKey: getEnv("SUPER_ADMIN_SETUP_KEY", ""),
		},
		WhatsApp: WhatsAppConfig{
			AccessToken:        getEnv("WHATSAPP_ACCESS_TOKEN", ""),
			PhoneNumberID:      getEnv("WHATSAPP_PHONE_NUMBER_ID", ""),
			WebhookVerifyToken: getEnv("WHATSAPP_WEBHOOK_VERIFY_TOKEN", ""),
			AppSecret:          getEnv("WHATSAPP_APP_SECRET", ""),
			APIVersion:         getEnv("WHATSAPP_API_VERSION", "v21.0"),
		},
		Webhooks: WebhooksConfig{
			MonitorSecret:  getEnv("MONITOR_WEBHOOK_SECRET", ""),
			PaystackSecret: getEnv("PAYSTACK_SECRET_KEY", ""),
			StripeSecret:   getEnv("STRIPE_WEBHOOK_SECRET", ""),
			GitHubSecret:   getEnv("GITHUB_WEBHOOK_SECRET", ""),
		},
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// Validate enforces fail-fast configuration invariants.
func (c *Config) Validate() error {
	var errs []error

	if c.HTTP.Port <= 0 || c.HTTP.Port > 65535 {
		errs = append(errs, fmt.Errorf("invalid HTTP_PORT: %d", c.HTTP.Port))
	}
	if strings.TrimSpace(c.DB.URL) == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	if strings.TrimSpace(c.Redis.Addr) == "" {
		errs = append(errs, errors.New("REDIS_ADDR is required"))
	}
	if len(c.Security.JWTSecret) < 32 {
		errs = append(errs, errors.New("JWT_SECRET must be at least 32 characters"))
	}
	if len(c.Security.EncryptionKey) != 64 {
		errs = append(errs, errors.New("ENCRYPTION_KEY must be 64 hex characters (32 bytes)"))
	}
	if c.App.IsProd() {
		if strings.Contains(c.Security.JWTSecret, "dev-only") || strings.Contains(c.Security.JWTSecret, "replace-with") {
			errs = append(errs, errors.New("JWT_SECRET must be overridden in production"))
		}
		if !c.Security.CookieSecure {
			errs = append(errs, errors.New("COOKIE_SECURE must be true in production"))
		}
	}

	return errors.Join(errs...)
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return fallback
}

func getInt(key string, fallback int) int {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			return parsed
		}
	}
	return fallback
}

func getBool(key string, fallback bool) bool {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if parsed, err := strconv.ParseBool(v); err == nil {
			return parsed
		}
	}
	return fallback
}

func getDuration(key string, fallback time.Duration) time.Duration {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if parsed, err := time.ParseDuration(v); err == nil {
			return parsed
		}
	}
	return fallback
}

func getCSV(key string, fallback []string) []string {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return fallback
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func clampInt32(v int) int32 {
	if v < 1 {
		return 1
	}
	if v > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(v)
}
