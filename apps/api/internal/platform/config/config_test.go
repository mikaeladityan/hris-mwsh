package config_test

import (
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
)

const goodKey = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func setRequired(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgresql://u@localhost:5432/db")
	t.Setenv("PASETO_LOCAL_KEY", goodKey)
}

func TestLoadAppliesDefaults(t *testing.T) {
	setRequired(t)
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

func TestStringDoesNotLeakSecrets(t *testing.T) {
	setRequired(t)
	t.Setenv("REDIS_PASSWORD", "redis-secret")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{cfg.String(), cfg.LogValue().String()} {
		if strings.Contains(out, goodKey) || strings.Contains(out, "redis-secret") || strings.Contains(out, "u@localhost") {
			t.Fatalf("secret leaked: %s", out)
		}
	}
}
