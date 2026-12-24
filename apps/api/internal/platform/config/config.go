// Package config reads the process environment once at start (ADR 0031 §9).
// A missing or invalid value stops the process: Load returns an error and main exits.
package config

import (
	"bytes"
	"crypto/ecdh"
	"encoding/base64"
	"fmt"
	"log/slog"
	"net/url"
	"regexp"
	"strings"
	"time"
	_ "time/tzdata" // the zone check must not depend on the host zone database

	"github.com/caarlos0/env/v11"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
)

// Config holds every setting the API and the worker read. The variable names match the
// TypeScript API, so an existing .env keeps working.
type Config struct {
	Env     string `env:"NODE_ENV" envDefault:"development"`
	AppName string `env:"APP_NAME" envDefault:"HRIS"`
	// Host is the bind address. The API listens on loopback only: the BFF is its one client (ADR 0031 §8).
	Host string `env:"LISTEN_HOST" envDefault:"127.0.0.1"`
	Port int    `env:"PORT" envDefault:"3000"`

	DatabaseURL string `env:"DATABASE_URL,notEmpty"`
	// DatabaseMaxConns caps the pgx pool. Zero keeps the pgx default.
	DatabaseMaxConns int32 `env:"DATABASE_MAX_CONNS" envDefault:"0"`

	LogLevel string `env:"LOG_LEVEL" envDefault:"info"`

	// BusinessTimeZone is the IANA zone of the business date when no active location gives one
	// (docs/modules/settings/flow.md). Load fails on an unknown zone.
	BusinessTimeZone string `env:"BUSINESS_TIME_ZONE" envDefault:"Asia/Jakarta"`

	// SettingsApproveRateMax and SettingsApproveRateWindowSec set the limiter of the approval password
	// check: at most Max calls per account in each window (AB9, docs/modules/settings/api.md).
	SettingsApproveRateMax       int `env:"SETTINGS_APPROVE_RATE_MAX" envDefault:"10"`
	SettingsApproveRateWindowSec int `env:"SETTINGS_APPROVE_RATE_WINDOW_SEC" envDefault:"300"`

	RedisHost     string `env:"REDIS_HOST" envDefault:"127.0.0.1"`
	RedisPort     int    `env:"REDIS_PORT" envDefault:"6379"`
	RedisPassword string `env:"REDIS_PASSWORD"`
	RedisDB       int    `env:"REDIS_DB" envDefault:"0"`

	// BFFSecret is the shared secret the BFF sends in the X-BFF-Secret header (BR3, ADR 0031 §8).
	// Only cmd/api needs it: LoadAPI requires it, Load does not.
	BFFSecret string `env:"BFF_SECRET"`

	// NewAccountDefaultPassword is the legacy default password of the accounts that were made before account links
	// (AA-BR16). No process needs it: a new account holds an unusable hash and the owner redeems a link. The
	// change-password route still compares a new password with it for an old account. Load checks it only when
	// set: it must pass the password policy. No log, response, or error holds it (S25): String and LogValue leave
	// it out, and a refusal names the variable, never the value.
	NewAccountDefaultPassword string `env:"NEW_ACCOUNT_DEFAULT_PASSWORD"`

	// ImportCredentialKey is the key that encrypts the credential file of an import (employee BR55): 32 bytes in
	// standard base64. It is optional: when it is empty the API and the worker start, and an import action that needs
	// it answers 503 IMPORT_CREDENTIAL_KEY_MISSING. A value that is set must decode to 32 bytes, or Load fails. No
	// log or error holds it (S03): String and LogValue leave it out, and a refusal names the variable only.
	ImportCredentialKey string `env:"IMPORT_CREDENTIAL_KEY"`

	// CORSOrigins is the comma-separated list of origins that the origin guard of refresh and logout
	// accepts (x-guards: origin). Read it through AllowedOrigins.
	CORSOrigins string `env:"CORS_ORIGINS"`
	// CookieDomain is the Domain of the refresh cookie. Empty means a host-only cookie.
	CookieDomain string `env:"COOKIE_DOMAIN"`

	PasetoLocalKey            string `env:"PASETO_LOCAL_KEY,notEmpty"`
	AccessTokenTTLSec         int    `env:"ACCESS_TOKEN_TTL_SEC" envDefault:"900"`
	RefreshTokenTTLSec        int    `env:"REFRESH_TOKEN_TTL_SEC" envDefault:"2592000"`
	RefreshCookieName         string `env:"REFRESH_COOKIE_NAME" envDefault:"REFRESH-TOKEN"`
	RefreshTokenRetentionDays int    `env:"REFRESH_TOKEN_RETENTION_DAYS" envDefault:"30"`

	// Object storage (internal/platform/storage). S3_ENDPOINT empty means AWS S3; a URL means R2, MinIO, or Spaces.
	S3Bucket          string `env:"S3_BUCKET" envDefault:"hris"`
	S3Region          string `env:"S3_REGION" envDefault:"auto"`
	S3AccessKeyID     string `env:"S3_ACCESS_KEY_ID"`
	S3SecretAccessKey string `env:"S3_SECRET_ACCESS_KEY"`
	S3Endpoint        string `env:"S3_ENDPOINT"`
	// S3PresignedTTLSec is the life of a signed download URL.
	S3PresignedTTLSec int `env:"S3_PRESIGNED_TTL_SEC" envDefault:"3600"`

	// VAPID identifies the application server to a push service (RFC 8292, BR42). The keys are a
	// base64url P-256 pair. The subject is a mailto: or https: URI. All three empty means push is off:
	// use PushEnabled. Some set and some empty stops Load. Never log the keys (S03).
	VAPIDPublicKey  string `env:"VAPID_PUBLIC_KEY"`
	VAPIDPrivateKey string `env:"VAPID_PRIVATE_KEY"`
	VAPIDSubject    string `env:"VAPID_SUBJECT"`

	// HolidaySourceURL is the full https URL of the public holiday file (an ICS calendar). Empty means the source is
	// not configured and the runs end SKIPPED. It is process configuration, never a Settings value (S21, D01).
	HolidaySourceURL string `env:"HOLIDAY_SOURCE_BASE_URL"`
	// HolidaySourceTimeout is the time limit of one fetch.
	HolidaySourceTimeout time.Duration `env:"HOLIDAY_SOURCE_TIMEOUT" envDefault:"10s"`
	// HolidaySourceMaxBytes caps the response body. The Google file is about 73 KB and grows each year.
	HolidaySourceMaxBytes int64 `env:"HOLIDAY_SOURCE_MAX_BYTES" envDefault:"1048576"`
}

// ImportCredentialKeyEnabled reports whether the key of the credential file is set. Load has already checked it.
// An import action that needs the key answers 503 with IMPORT_CREDENTIAL_KEY_MISSING when it is not set.
func (c Config) ImportCredentialKeyEnabled() bool { return c.ImportCredentialKey != "" }

// ImportCredentialKeyBytes decodes the key of the credential file. The error names the variable, never the value.
func (c Config) ImportCredentialKeyBytes() ([]byte, error) {
	key, err := base64.StdEncoding.Strict().DecodeString(c.ImportCredentialKey)
	if err != nil || len(key) != importCredentialKeyBytes {
		return nil, fmt.Errorf("IMPORT_CREDENTIAL_KEY must be %d bytes encoded as standard base64", importCredentialKeyBytes)
	}
	return key, nil
}

// PushEnabled reports whether the VAPID settings are present. Load has already checked them.
func (c Config) PushEnabled() bool { return c.VAPIDPublicKey != "" }

const minBFFSecretLen = 32

// importCredentialKeyBytes is the size of the key of the credential file (AES-256).
const importCredentialKeyBytes = 32

var pasetoKeyPattern = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)

var allowedEnvs = map[string]bool{"development": true, "test": true, "production": true}

var allowedLogLevels = map[string]bool{"debug": true, "info": true, "warn": true, "error": true}

// Load parses the environment and checks it.
func Load() (Config, error) {
	var cfg Config
	if err := env.Parse(&cfg); err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}
	if err := cfg.validate(); err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}
	return cfg, nil
}

// LoadAPI is Load for cmd/api. It also requires BFF_SECRET with at least 32 characters (BR3): the
// API refuses to start without the credential it demands of every caller. It does not require
// NEW_ACCOUNT_DEFAULT_PASSWORD (AA-BR16).
func LoadAPI() (Config, error) {
	cfg, err := Load()
	if err != nil {
		return Config{}, err
	}
	if len(cfg.BFFSecret) < minBFFSecretLen {
		return Config{}, fmt.Errorf("config: BFF_SECRET must be at least %d characters", minBFFSecretLen)
	}
	return cfg, nil
}

// checkDefaultPassword applies the password policy to a default password that is set. The error names the
// variable and the broken rules; it never holds the value (S25).
func (c Config) checkDefaultPassword() error {
	if c.NewAccountDefaultPassword == "" {
		return nil
	}
	if violations := auth.PasswordPolicyViolations(c.NewAccountDefaultPassword); len(violations) > 0 {
		return fmt.Errorf("NEW_ACCOUNT_DEFAULT_PASSWORD does not pass the password policy: %s", strings.Join(violations, "; "))
	}
	return nil
}

func (c Config) validate() error {
	if !allowedEnvs[c.Env] {
		return fmt.Errorf("NODE_ENV must be development, test, or production, got %q", c.Env)
	}
	if !allowedLogLevels[strings.ToLower(c.LogLevel)] {
		return fmt.Errorf("LOG_LEVEL must be debug, info, warn, or error, got %q", c.LogLevel)
	}
	// "Local" loads without error but depends on the host, so it is not a business zone.
	if _, err := time.LoadLocation(c.BusinessTimeZone); err != nil || c.BusinessTimeZone == "Local" {
		return fmt.Errorf("BUSINESS_TIME_ZONE must be an IANA zone name such as Asia/Jakarta, got %q", c.BusinessTimeZone)
	}
	if c.SettingsApproveRateMax < 1 || c.SettingsApproveRateWindowSec < 1 {
		return fmt.Errorf("SETTINGS_APPROVE_RATE_MAX and SETTINGS_APPROVE_RATE_WINDOW_SEC must be 1 or more, got %d and %d", c.SettingsApproveRateMax, c.SettingsApproveRateWindowSec)
	}
	if c.HolidaySourceTimeout < time.Second || c.HolidaySourceTimeout > 2*time.Minute {
		return fmt.Errorf("HOLIDAY_SOURCE_TIMEOUT must be between 1s and 2m, got %s", c.HolidaySourceTimeout)
	}
	if c.HolidaySourceMaxBytes < 1024 || c.HolidaySourceMaxBytes > 16<<20 {
		return fmt.Errorf("HOLIDAY_SOURCE_MAX_BYTES must be between 1024 and 16777216, got %d", c.HolidaySourceMaxBytes)
	}
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("PORT must be between 1 and 65535, got %d", c.Port)
	}
	if !pasetoKeyPattern.MatchString(c.PasetoLocalKey) {
		return fmt.Errorf("PASETO_LOCAL_KEY must be exactly 32 bytes encoded as 64 hexadecimal characters")
	}
	if c.AccessTokenTTLSec <= 0 {
		return fmt.Errorf("ACCESS_TOKEN_TTL_SEC must be positive")
	}
	if c.RefreshTokenTTLSec <= 0 {
		return fmt.Errorf("REFRESH_TOKEN_TTL_SEC must be positive")
	}
	// A retention below one day would purge fresh data (#341).
	if c.RefreshTokenRetentionDays < 1 {
		return fmt.Errorf("REFRESH_TOKEN_RETENTION_DAYS must be a whole number of at least 1")
	}
	if c.S3PresignedTTLSec <= 0 {
		return fmt.Errorf("S3_PRESIGNED_TTL_SEC must be positive")
	}
	// The key is optional so that an existing deployment starts without it. A value that is set must be valid.
	if c.ImportCredentialKey != "" {
		if _, err := c.ImportCredentialKeyBytes(); err != nil {
			return err
		}
	}
	if err := c.checkDefaultPassword(); err != nil {
		return err
	}
	return c.validateVAPID()
}

// validateVAPID checks the three VAPID variables together (BR42). No message holds a key value.
func (c Config) validateVAPID() error {
	set := 0
	for _, v := range []string{c.VAPIDPublicKey, c.VAPIDPrivateKey, c.VAPIDSubject} {
		if v != "" {
			set++
		}
	}
	switch set {
	case 0:
		return nil
	case 3:
	default:
		return fmt.Errorf("VAPID_PUBLIC_KEY, VAPID_PRIVATE_KEY, and VAPID_SUBJECT must be all set or all empty")
	}
	pub, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(c.VAPIDPublicKey, "="))
	if err != nil {
		return fmt.Errorf("VAPID_PUBLIC_KEY must be base64url")
	}
	priv, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(c.VAPIDPrivateKey, "="))
	if err != nil {
		return fmt.Errorf("VAPID_PRIVATE_KEY must be base64url")
	}
	privateKey, err := ecdh.P256().NewPrivateKey(priv)
	if err != nil {
		return fmt.Errorf("VAPID_PRIVATE_KEY must be a P-256 private key of 32 bytes")
	}
	if _, err := ecdh.P256().NewPublicKey(pub); err != nil {
		return fmt.Errorf("VAPID_PUBLIC_KEY must be an uncompressed P-256 public key of 65 bytes")
	}
	if !bytes.Equal(privateKey.PublicKey().Bytes(), pub) {
		return fmt.Errorf("VAPID_PUBLIC_KEY does not belong to VAPID_PRIVATE_KEY")
	}
	if !validVAPIDSubject(c.VAPIDSubject) {
		return fmt.Errorf("VAPID_SUBJECT must be a mailto: or https: URI")
	}
	return nil
}

// validVAPIDSubject accepts mailto:<address> and https://<host>[/path] (RFC 8292 §2.1).
func validVAPIDSubject(s string) bool {
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	switch u.Scheme {
	case "mailto":
		return u.Opaque != "" && strings.Contains(u.Opaque, "@")
	case "https":
		return u.Host != ""
	}
	return false
}

// defaultCORSOrigins is the default of CORS_ORIGINS in the TypeScript API.
const defaultCORSOrigins = "http://localhost:3001,http://localhost:3002"

// AllowedOrigins returns the trimmed, non-empty entries of CORS_ORIGINS. An empty value gives the
// default of the TypeScript API.
func (c Config) AllowedOrigins() []string {
	raw := c.CORSOrigins
	if raw == "" {
		raw = defaultCORSOrigins
	}
	var out []string
	for _, o := range strings.Split(raw, ",") {
		if o = strings.TrimSpace(o); o != "" {
			out = append(out, o)
		}
	}
	return out
}

// IsProduction reports whether the process runs in production.
func (c Config) IsProduction() bool { return c.Env == "production" }

// Addr is the listen address of the HTTP server.
func (c Config) Addr() string { return fmt.Sprintf("%s:%d", c.Host, c.Port) }

// String hides every secret, so a log line or a %v never leaks one.
func (c Config) String() string {
	return fmt.Sprintf("Config{env=%s listen=%s redis=%s:%d/%d log=%s}",
		c.Env, c.Addr(), c.RedisHost, c.RedisPort, c.RedisDB, c.LogLevel)
}

// LogValue makes slog print the same safe form.
func (c Config) LogValue() slog.Value { return slog.StringValue(c.String()) }
