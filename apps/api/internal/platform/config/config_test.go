package config_test

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
)

const goodKey = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

const goodBFFSecret = "bff-secret-of-at-least-32-characters!"

// goodDefaultPassword passes the whole password policy of the change-password route (BR11).
const goodDefaultPassword = "Default-Pass-2026!"

const defaultPasswordVar = "NEW_ACCOUNT_DEFAULT_PASSWORD"

const importKeyVar = "IMPORT_CREDENTIAL_KEY"

// goodImportKey is 32 bytes (0 to 31) in standard base64.
const goodImportKey = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8="

func setRequired(t *testing.T) {
	t.Helper()
	t.Setenv(importKeyVar, "") // optional: a test that needs the key sets it itself
	t.Setenv("DATABASE_URL", "postgresql://u@localhost:5432/db")
	t.Setenv("PASETO_LOCAL_KEY", goodKey)
	t.Setenv("BFF_SECRET", goodBFFSecret)
	t.Setenv(defaultPasswordVar, goodDefaultPassword)
}

// AA-BR16, EA-AC1: the API starts with NEW_ACCOUNT_DEFAULT_PASSWORD unset. New accounts hold an unusable hash,
// so nothing reads the variable to make an account.
func TestAA_BR16_LoadAPIStartsWithTheDefaultPasswordUnset(t *testing.T) {
	setRequired(t)
	if err := os.Unsetenv(defaultPasswordVar); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadAPI()
	if err != nil {
		t.Fatalf("err = %v; want a start with no default password", err)
	}
	if cfg.NewAccountDefaultPassword != "" {
		// s29-F1, S25: name the variable only. A set value must not reach the CI log.
		t.Fatalf("%s holds a value after a start with the variable unset; want empty", defaultPasswordVar)
	}
	t.Setenv(defaultPasswordVar, "")
	if _, err := config.LoadAPI(); err != nil {
		t.Fatalf("empty value: %v", err)
	}
}

// E-AC18 (BR11): a value that is set still has to pass the password policy: the change-password route compares a
// new password with it for an old account. The refusal names the variable and never holds the value.
func TestE_AC18_LoadAPIRefusesAnInvalidDefaultPasswordThatIsSet(t *testing.T) {
	for _, tc := range []struct {
		name, value string
	}{
		{"fewer than 8 characters", "Aa1!xyz"},
		{"more than 128 characters", "Aa1!" + strings.Repeat("x", 125)},
		{"no upper case letter", "default-pass-2026!"},
		{"no lower case letter", "DEFAULT-PASS-2026!"},
		{"no digit", "Default-Pass-Year!"},
		{"no special character", "DefaultPass2026"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setRequired(t)
			t.Setenv(defaultPasswordVar, tc.value)
			_, err := config.LoadAPI()
			if err == nil || !strings.Contains(err.Error(), defaultPasswordVar) {
				t.Fatalf("err = %v, want a refusal that names %s", err, defaultPasswordVar)
			}
			if tc.value != "" && strings.Contains(err.Error(), tc.value) {
				t.Fatalf("the refusal holds the value: %v", err)
			}
		})
	}
}

// AC117 (BR55, ARC decision 2026-12-23): the key of the credential file is optional. An empty key starts the
// process with the feature off (ImportCredentialKeyEnabled is false).
func TestAC117_LoadStartsWithoutTheCredentialKey(t *testing.T) {
	setRequired(t)
	cfg, err := config.Load()
	if err != nil || cfg.ImportCredentialKeyEnabled() {
		t.Fatalf("enabled = %v, err = %v; want a start with the feature off", cfg.ImportCredentialKeyEnabled(), err)
	}
}

// AC117: a key that is set must be base64 of 32 bytes, or the process refuses to start. The refusal names the
// variable and never holds the value.
func TestAC117_LoadRefusesAnInvalidCredentialKey(t *testing.T) {
	for _, tc := range []struct {
		name, value string
	}{
		{"not base64", "this is not base64 !!!"},
		{"31 bytes", "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHg=="},
		{"short", "c2hvcnQ="},
		{"33 bytes", "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8g"},
		// The last character carries two padding bits that must be zero: this text decodes to the same 32 bytes as
		// goodImportKey, so only the strict decoder refuses it.
		{"non-canonical padding bits", "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh9="},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setRequired(t)
			t.Setenv(importKeyVar, tc.value)
			_, err := config.Load()
			if err == nil || !strings.Contains(err.Error(), importKeyVar) {
				t.Fatalf("err = %v, want a refusal that names %s", err, importKeyVar)
			}
			if strings.Contains(err.Error(), tc.value) {
				t.Fatalf("the refusal holds the value: %v", err)
			}
		})
	}
}

// AC117 positive control: a base64 key of 32 bytes loads and never reaches a log line (S03).
func TestAC117_LoadAcceptsAValidCredentialKeyAndHidesIt(t *testing.T) {
	setRequired(t)
	t.Setenv(importKeyVar, goodImportKey)
	cfg, err := config.Load()
	if err != nil || cfg.ImportCredentialKey != goodImportKey || !cfg.ImportCredentialKeyEnabled() {
		t.Fatalf("key = %q, err = %v", cfg.ImportCredentialKey, err)
	}
	if key, err := cfg.ImportCredentialKeyBytes(); err != nil || len(key) != 32 {
		t.Fatalf("decoded key: %d bytes, err = %v; want 32", len(key), err)
	}
	if strings.Contains(cfg.String(), goodImportKey) {
		t.Fatalf("the key reached the safe form: %s", cfg.String())
	}
}

// E-AC18: a value that passes the policy loads and reaches the config.
func TestE_AC18_LoadAPIAcceptsAValidDefaultPassword(t *testing.T) {
	setRequired(t)
	cfg, err := config.LoadAPI()
	if err != nil || cfg.NewAccountDefaultPassword != goodDefaultPassword {
		t.Fatalf("cfg = %q, err = %v", cfg.NewAccountDefaultPassword, err)
	}
}

// The worker and the migrator create no account, so they start without the variable. A value that is set
// must still pass the policy: a bad value never loads quietly.
func TestE_AC18_LoadNeedsNoDefaultPasswordButChecksOneThatIsSet(t *testing.T) {
	setRequired(t)
	t.Setenv(defaultPasswordVar, "")
	if _, err := config.Load(); err != nil {
		t.Fatalf("empty value: %v", err)
	}
	t.Setenv(defaultPasswordVar, "weak")
	if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), defaultPasswordVar) {
		t.Fatalf("weak value: err = %v, want a refusal that names %s", err, defaultPasswordVar)
	}
}

// BR11, S25: the value never appears in a log line or a refusal. The config prints only its safe form, and a
// refused value is not echoed (log capture).
func TestE_AC18_TheDefaultPasswordNeverReachesALog(t *testing.T) {
	setRequired(t)
	cfg, err := config.LoadAPI()
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	log.Info("config loaded", "config", cfg)
	log.Info("config as text", "text", cfg.String())
	log.Info("config as value", "value", cfg)
	if buf.Len() == 0 {
		t.Fatal("the log capture is empty")
	}
	if strings.Contains(buf.String(), goodDefaultPassword) || strings.Contains(cfg.String(), goodDefaultPassword) {
		t.Fatalf("the default password reached a log line: %s", buf.String())
	}

	const refused = "refused-Value-1!x"
	t.Setenv(defaultPasswordVar, strings.ToLower(refused)) // no upper case: refused
	_, err = config.LoadAPI()
	if err == nil {
		t.Fatal("a value without an upper case letter loaded")
	}
	buf.Reset()
	log.Error("config refused", "error", err)
	if strings.Contains(buf.String(), strings.ToLower(refused)) {
		t.Fatalf("the refusal logged the value: %s", buf.String())
	}
}

// BR3: the API refuses to start without the BFF secret, and a short secret is refused.
func TestLoadAPIRequiresALongBFFSecret(t *testing.T) {
	setRequired(t)
	t.Setenv("BFF_SECRET", "")
	if _, err := config.LoadAPI(); err == nil || !strings.Contains(err.Error(), "BFF_SECRET") {
		t.Fatalf("missing secret: err = %v", err)
	}
	t.Setenv("BFF_SECRET", strings.Repeat("x", 31))
	if _, err := config.LoadAPI(); err == nil || !strings.Contains(err.Error(), "BFF_SECRET") {
		t.Fatalf("31 characters: err = %v", err)
	}
	t.Setenv("BFF_SECRET", strings.Repeat("x", 32))
	cfg, err := config.LoadAPI()
	if err != nil || cfg.BFFSecret != strings.Repeat("x", 32) {
		t.Fatalf("32 characters: cfg=%v err=%v", cfg.BFFSecret, err)
	}
}

// The worker and the migrator do not take calls, so they start without the secret.
func TestLoadDoesNotNeedTheBFFSecret(t *testing.T) {
	setRequired(t)
	t.Setenv("BFF_SECRET", "")
	if _, err := config.Load(); err != nil {
		t.Fatal(err)
	}
}

// The default of each setting this test checks. An empty value makes caarlos0/env use the
// default (env.go getOr), so t.Setenv("", ...) hides the process environment and restores it.
func TestLoadAppliesDefaults(t *testing.T) {
	setRequired(t)
	for _, name := range []string{
		"NODE_ENV", "APP_NAME", "LISTEN_HOST", "PORT", "DATABASE_MAX_CONNS", "LOG_LEVEL",
		"REDIS_HOST", "REDIS_PORT", "REDIS_DB",
		"ACCESS_TOKEN_TTL_SEC", "REFRESH_TOKEN_TTL_SEC", "REFRESH_COOKIE_NAME", "REFRESH_TOKEN_RETENTION_DAYS",
		"S3_BUCKET", "S3_REGION", "S3_PRESIGNED_TTL_SEC",
	} {
		t.Setenv(name, "")
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != 3000 || cfg.Host != "127.0.0.1" {
		t.Fatalf("listen = %s:%d, want 127.0.0.1:3000", cfg.Host, cfg.Port)
	}
	if cfg.AccessTokenTTLSec != 900 || cfg.RefreshTokenTTLSec != 2592000 || cfg.RefreshTokenRetentionDays != 30 {
		t.Fatalf("ttl defaults wrong: %+v", cfg)
	}
	if cfg.RefreshCookieName != "REFRESH-TOKEN" || cfg.Env != "development" {
		t.Fatalf("defaults wrong: %+v", cfg)
	}
	if cfg.RedisHost != "127.0.0.1" || cfg.RedisPort != 6379 || cfg.RedisDB != 0 {
		t.Fatalf("redis defaults wrong: %s:%d/%d", cfg.RedisHost, cfg.RedisPort, cfg.RedisDB)
	}
}

// C-BR21, D01: the holiday source is process configuration. It is empty by default (not configured), the timeout is
// 10s, and the size cap is 1 MiB. A value out of range stops the load.
func TestLoadHolidaySource(t *testing.T) {
	setRequired(t)
	for _, name := range []string{"HOLIDAY_SOURCE_BASE_URL", "HOLIDAY_SOURCE_TIMEOUT", "HOLIDAY_SOURCE_MAX_BYTES"} {
		t.Setenv(name, "")
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HolidaySourceURL != "" || cfg.HolidaySourceTimeout != 10*time.Second || cfg.HolidaySourceMaxBytes != 1048576 {
		t.Fatalf("defaults = %q, %s, %d", cfg.HolidaySourceURL, cfg.HolidaySourceTimeout, cfg.HolidaySourceMaxBytes)
	}

	t.Setenv("HOLIDAY_SOURCE_BASE_URL", "https://calendar.example.test/public/basic.ics")
	t.Setenv("HOLIDAY_SOURCE_TIMEOUT", "30s")
	t.Setenv("HOLIDAY_SOURCE_MAX_BYTES", "2097152")
	cfg, err = config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HolidaySourceURL != "https://calendar.example.test/public/basic.ics" || cfg.HolidaySourceTimeout != 30*time.Second || cfg.HolidaySourceMaxBytes != 2097152 {
		t.Fatalf("values = %q, %s, %d", cfg.HolidaySourceURL, cfg.HolidaySourceTimeout, cfg.HolidaySourceMaxBytes)
	}

	for name, value := range map[string]string{
		"HOLIDAY_SOURCE_TIMEOUT": "0s", "HOLIDAY_SOURCE_MAX_BYTES": "10",
	} {
		t.Setenv(name, value)
		if _, err := config.Load(); err == nil {
			t.Errorf("%s=%s: Load succeeded, want an error", name, value)
		}
		t.Setenv("HOLIDAY_SOURCE_TIMEOUT", "10s")
		t.Setenv("HOLIDAY_SOURCE_MAX_BYTES", "1048576")
	}
}

// BR9 fallback: the business time zone defaults to Asia/Jakarta and an unknown zone stops the load.
func TestLoadBusinessTimeZone(t *testing.T) {
	setRequired(t)
	t.Setenv("BUSINESS_TIME_ZONE", "")
	cfg, err := config.Load()
	if err != nil || cfg.BusinessTimeZone != "Asia/Jakarta" {
		t.Fatalf("default: zone=%q err=%v", cfg.BusinessTimeZone, err)
	}
	t.Setenv("BUSINESS_TIME_ZONE", "America/New_York")
	if cfg, err = config.Load(); err != nil || cfg.BusinessTimeZone != "America/New_York" {
		t.Fatalf("set: zone=%q err=%v", cfg.BusinessTimeZone, err)
	}
	for _, bad := range []string{"Mars/Base", "Local", "../etc/passwd"} {
		t.Setenv("BUSINESS_TIME_ZONE", bad)
		if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), "BUSINESS_TIME_ZONE") {
			t.Fatalf("zone %q: err = %v, want a BUSINESS_TIME_ZONE error", bad, err)
		}
	}
}

// AB9: the approval limiter has defaults, and a value below 1 stops the load.
func TestLoadSettingsApproveLimiter(t *testing.T) {
	setRequired(t)
	cfg, err := config.Load()
	if err != nil || cfg.SettingsApproveRateMax != 10 || cfg.SettingsApproveRateWindowSec != 300 {
		t.Fatalf("defaults: %d per %d s, err=%v", cfg.SettingsApproveRateMax, cfg.SettingsApproveRateWindowSec, err)
	}
	t.Setenv("SETTINGS_APPROVE_RATE_MAX", "0")
	if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), "SETTINGS_APPROVE_RATE_MAX") {
		t.Fatalf("err = %v, want a SETTINGS_APPROVE_RATE_MAX error", err)
	}
}

func TestLoadFailsOnMissingRequiredValue(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("PASETO_LOCAL_KEY", goodKey)
	if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("err = %v, want a DATABASE_URL error", err)
	}
}

func TestLoadRejectsBadPasetoKey(t *testing.T) {
	setRequired(t)
	t.Setenv("PASETO_LOCAL_KEY", "short")
	if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), "PASETO_LOCAL_KEY") {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadRejectsNonPositiveTTLAndRetention(t *testing.T) {
	for _, name := range []string{"ACCESS_TOKEN_TTL_SEC", "REFRESH_TOKEN_TTL_SEC", "REFRESH_TOKEN_RETENTION_DAYS"} {
		t.Run(name, func(t *testing.T) {
			setRequired(t)
			t.Setenv(name, "0")
			if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestLoadRejectsUnknownEnv(t *testing.T) {
	setRequired(t)
	t.Setenv("NODE_ENV", "staging")
	if _, err := config.Load(); err == nil {
		t.Fatal("want an error for an unknown NODE_ENV")
	}
}

// The S3 names and defaults match the TypeScript API (src/config/env.ts).
func TestLoadReadsTheS3SettingsWithTheTypeScriptDefaults(t *testing.T) {
	setRequired(t)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.S3Bucket != "hris" || cfg.S3Region != "auto" || cfg.S3Endpoint != "" || cfg.S3PresignedTTLSec != 3600 {
		t.Fatalf("S3 defaults wrong: bucket=%q region=%q endpoint=%q ttl=%d", cfg.S3Bucket, cfg.S3Region, cfg.S3Endpoint, cfg.S3PresignedTTLSec)
	}

	t.Setenv("S3_BUCKET", "files")
	t.Setenv("S3_ENDPOINT", "http://127.0.0.1:9000")
	t.Setenv("S3_ACCESS_KEY_ID", "key-id")
	t.Setenv("S3_SECRET_ACCESS_KEY", "key-secret")
	t.Setenv("S3_PRESIGNED_TTL_SEC", "120")
	cfg, err = config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.S3Bucket != "files" || cfg.S3Endpoint != "http://127.0.0.1:9000" || cfg.S3AccessKeyID != "key-id" || cfg.S3SecretAccessKey != "key-secret" || cfg.S3PresignedTTLSec != 120 {
		t.Fatalf("S3 settings not read: %+v", cfg)
	}
}

func TestLoadRefusesANonPositiveS3PresignedTTL(t *testing.T) {
	setRequired(t)
	t.Setenv("S3_PRESIGNED_TTL_SEC", "0")
	if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), "S3_PRESIGNED_TTL_SEC") {
		t.Fatalf("err = %v, want a refusal that names S3_PRESIGNED_TTL_SEC", err)
	}
}

func TestStringDoesNotLeakSecrets(t *testing.T) {
	setRequired(t)
	t.Setenv("REDIS_PASSWORD", "redis-secret")
	t.Setenv("S3_SECRET_ACCESS_KEY", "s3-secret-value")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{cfg.String(), cfg.LogValue().String()} {
		if strings.Contains(out, goodKey) || strings.Contains(out, goodBFFSecret) || strings.Contains(out, "redis-secret") || strings.Contains(out, "s3-secret-value") || strings.Contains(out, "u@localhost") {
			t.Fatalf("secret leaked: %s", out)
		}
	}
}

// ADR 0031 §9: CORS_ORIGINS and COOKIE_DOMAIN are read with the rest of the environment.
func TestLoadReadsCORSOriginsAndCookieDomain(t *testing.T) {
	setRequired(t)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(cfg.AllowedOrigins(), "|"); got != "http://localhost:3001|http://localhost:3002" {
		t.Fatalf("default origins = %q", got)
	}
	if cfg.CookieDomain != "" {
		t.Fatalf("default cookie domain = %q, want empty", cfg.CookieDomain)
	}

	t.Setenv("CORS_ORIGINS", " https://a.example , ,https://b.example ")
	t.Setenv("COOKIE_DOMAIN", ".example.com")
	cfg, err = config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(cfg.AllowedOrigins(), "|"); got != "https://a.example|https://b.example" {
		t.Fatalf("origins = %q, want the trimmed non-empty entries", got)
	}
	if cfg.CookieDomain != ".example.com" {
		t.Fatalf("cookie domain = %q", cfg.CookieDomain)
	}
}

// An empty CORS_ORIGINS keeps the default, as the TypeScript API did.
func TestAllowedOriginsFallsBackWhenEmpty(t *testing.T) {
	setRequired(t)
	t.Setenv("CORS_ORIGINS", "")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.AllowedOrigins()) != 2 {
		t.Fatalf("origins = %v, want the two defaults", cfg.AllowedOrigins())
	}
}

// vapidPair returns a base64url P-256 key pair, public key first, as the VAPID variables hold it.
func vapidPair(t *testing.T) (publicKey, privateKey string) {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()), base64.RawURLEncoding.EncodeToString(key.Bytes())
}

func setVAPID(t *testing.T, publicKey, privateKey, subject string) {
	t.Helper()
	t.Setenv("VAPID_PUBLIC_KEY", publicKey)
	t.Setenv("VAPID_PRIVATE_KEY", privateKey)
	t.Setenv("VAPID_SUBJECT", subject)
}

// BR42, AC47: all three VAPID variables empty is valid; push is off.
func TestLoadAcceptsEmptyVAPIDVariables(t *testing.T) {
	setRequired(t)
	setVAPID(t, "", "", "")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.VAPIDPublicKey != "" || cfg.VAPIDPrivateKey != "" || cfg.VAPIDSubject != "" {
		t.Fatalf("VAPID = %q %q %q, want all empty", cfg.VAPIDPublicKey, cfg.VAPIDPrivateKey, cfg.VAPIDSubject)
	}
}

// BR42: a complete pair and a subject load, with both subject forms of RFC 8292 §2.1.
func TestLoadAcceptsAValidVAPIDSetting(t *testing.T) {
	pub, priv := vapidPair(t)
	for _, subject := range []string{"mailto:ops@example.com", "https://hris.example.com/contact"} {
		setRequired(t)
		setVAPID(t, pub, priv, subject)
		cfg, err := config.Load()
		if err != nil {
			t.Fatalf("subject %q: %v", subject, err)
		}
		if cfg.VAPIDPublicKey != pub || cfg.VAPIDPrivateKey != priv || cfg.VAPIDSubject != subject {
			t.Fatalf("subject %q: VAPID settings not kept", subject)
		}
	}
}

// BR42, AC47: some variables set and some empty stops the process.
func TestLoadRefusesAPartialVAPIDSetting(t *testing.T) {
	pub, priv := vapidPair(t)
	cases := map[string][3]string{
		"only public key":     {pub, "", ""},
		"only private key":    {"", priv, ""},
		"only subject":        {"", "", "mailto:ops@example.com"},
		"keys, no subject":    {pub, priv, ""},
		"subject, no private": {pub, "", "mailto:ops@example.com"},
	}
	for name, v := range cases {
		setRequired(t)
		setVAPID(t, v[0], v[1], v[2])
		if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), "VAPID") {
			t.Fatalf("%s: err = %v, want a refusal that names VAPID", name, err)
		}
	}
}

// BR42: a value that is not a P-256 key pair stops the process, and the message holds no key.
func TestLoadRefusesAVAPIDKeyThatIsNotAP256Pair(t *testing.T) {
	pub, priv := vapidPair(t)
	otherPub, _ := vapidPair(t)
	p384, err := ecdh.P384().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string][2]string{
		"not base64url":         {"not base64 !!", priv},
		"public key too short":  {pub[:20], priv},
		"private key too short": {pub, priv[:20]},
		"public key is P-384": {
			base64.RawURLEncoding.EncodeToString(p384.PublicKey().Bytes()), priv,
		},
		"public key of another pair": {otherPub, priv},
		"keys swapped":               {priv, pub},
	}
	for name, v := range cases {
		setRequired(t)
		setVAPID(t, v[0], v[1], "mailto:ops@example.com")
		_, err := config.Load()
		if err == nil || !strings.Contains(err.Error(), "VAPID") {
			t.Fatalf("%s: err = %v, want a refusal that names VAPID", name, err)
		}
		if strings.Contains(err.Error(), v[0]) || strings.Contains(err.Error(), v[1]) {
			t.Fatalf("%s: the error leaks a key: %v", name, err)
		}
	}
}

// BR42: the subject is a mailto: or https: URI. Anything else stops the process.
func TestLoadRefusesABadVAPIDSubject(t *testing.T) {
	pub, priv := vapidPair(t)
	for _, subject := range []string{"ops@example.com", "http://hris.example.com", "ftp://x.example.com", "mailto:", "https://", "https:///path", "tel:+62123"} {
		setRequired(t)
		setVAPID(t, pub, priv, subject)
		if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), "VAPID_SUBJECT") {
			t.Fatalf("subject %q: err = %v, want a refusal that names VAPID_SUBJECT", subject, err)
		}
	}
}

// S03: the printed form of the config holds no VAPID value.
func TestStringDoesNotLeakVAPIDKeys(t *testing.T) {
	pub, priv := vapidPair(t)
	setRequired(t)
	setVAPID(t, pub, priv, "mailto:ops@example.com")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{cfg.String(), cfg.LogValue().String()} {
		if strings.Contains(out, priv) || strings.Contains(out, pub) {
			t.Fatalf("VAPID key leaked: %s", out)
		}
	}
}
