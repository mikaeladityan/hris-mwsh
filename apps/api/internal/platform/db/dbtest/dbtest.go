// Package dbtest is the test harness for the real Postgres and Redis (ADR 0031 §10, replacing the
// Bun worker clones of ADR 0011). It is for _test.go files only.
//
// Setup: apps/api/.env.test names the template database in DATABASE_URL (its name holds `_test`)
// and the base Redis index in REDIS_DB. Migrate the template once with goose. Each test package
// then calls Run from TestMain, which clones the template into `<template>_<pkg>` with
// CREATE DATABASE … TEMPLATE and drops the clone at exit. Packages run in parallel, so each one
// owns its database. A package that needs Redis takes its own slot: index = REDIS_DB + slot.
//
// Redis slots in use (keep this list current, one slot per package, 0 to 30):
//
//	0, 1, 2  platform/redis
//	3        platform/rbac
//	4        platform/httpx/middleware
//	5        modules/auth
//	6        modules/me
//	7        modules/rbac
//	8        modules/user
//	9        modules/activitylog
//	10       modules/master
//	11       app (wiring test of the handler that cmd/api serves)
//	12       parity (route table test)
//	13       modules/settings
//	14       modules/employee
//	16       modules/schedule (the import preview and execute limiter)
//	17       modules/announcement
//	15       modules/calendar
//	18       modules/privacynotice (16 schedule and 17 announcement belong to other tracks)
//	24       modules/attendance (15 calendar, 16 and 19 schedule, 17 announcement; reserved by the attendance plan)
//	25       platform/accountlink (the limiter test; account activation plan T10)
//	26       modules/permohonan (the act-as guard and the limiter of the route tests; time off plan T50)
//	27       modules/leave (reserved by time off plan T65; no test uses it yet: internal/parity covers act-as through the real handler)
//	28       modules/overtime (reserved by time off plan T67)
//
// A new package picks the next free slot and adds it here. TestRedisSlotsAreNotShared fails when
// two packages use one slot or a slot is missing from this list. The test Redis runs with
// `--databases 64` (the default is 16). REDIS_DB (the base in .env.test) plus the highest slot, 30,
// must stay below 64. Documented bases: 1, 2, 32. Base 1 uses indexes 1 to 31, base 2 uses 2 to 32,
// and base 32 uses 32 to 62. Bases 1 and 2 overlap with each other and with 32: two runners on one
// server need bases 31 or more apart (1 and 32). Index 0 and index 63 stay free for the
// development Redis and the BFF session.
//
// Seed helpers (seed.go) insert the rows that most tests need: ResetAccessData first, then
// SeedDivision, SeedPosition, SeedRole, SeedAccount, SeedActAsGrant, SeedRefreshToken.
package dbtest

import (
	"bufio"
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	platformredis "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/redis"
)

// maxDatabaseName is the Postgres identifier limit.
const maxDatabaseName = 63

// maxRedisSlot is the highest Redis slot (see the list above). The test Redis needs
// `--databases 64`; TestRedisSlotsAreNotShared keeps this value and the text above in step.
const maxRedisSlot = 30

var packagePattern = regexp.MustCompile(`^[a-z][a-z0-9]*$`)

// ParseEnvFile reads KEY=VALUE lines. It skips comments and blank lines, accepts `export`, and
// strips one pair of quotes. It does not expand variables.
func ParseEnvFile(path string) (map[string]string, error) {
	f, err := os.Open(path) //nolint:gosec // the path is the repo's own .env.test
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	out := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
			value = value[1 : len(value)-1]
		}
		out[strings.TrimSpace(key)] = value
	}
	return out, sc.Err()
}

// CloneName returns the clone database name for a template URL and a package name.
// It refuses a template whose name lacks `_test`, so a dev database is never cloned or dropped.
func CloneName(templateURL, pkg string) (string, error) {
	if !packagePattern.MatchString(pkg) {
		return "", fmt.Errorf("dbtest: package name %q must match %s", pkg, packagePattern)
	}
	u, err := url.Parse(templateURL)
	if err != nil {
		return "", fmt.Errorf("dbtest: parse template URL: %w", err)
	}
	template := strings.TrimPrefix(u.Path, "/")
	if !strings.Contains(template, "_test") {
		return "", fmt.Errorf("dbtest: template database %q must have _test in its name", template)
	}
	name := template + "_" + pkg
	if len(name) > maxDatabaseName {
		return "", fmt.Errorf("dbtest: clone name %q is longer than %d bytes", name, maxDatabaseName)
	}
	return name, nil
}

type settings struct {
	templateURL string
	redis       platformredis.Options
}

var (
	cfg       settings
	clonePool *pgxpool.Pool
	cloneURL  string
)

func findEnvFile() (string, bool) {
	dir, err := os.Getwd()
	if err != nil {
		return "", false
	}
	for {
		candidate := filepath.Join(dir, ".env.test")
		if _, err := os.Stat(candidate); err == nil {
			return candidate, true
		}
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return "", false // reached the module root without a file
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

func loadSettings() (settings, error) {
	values := map[string]string{}
	if path, ok := findEnvFile(); ok {
		parsed, err := ParseEnvFile(path)
		if err != nil {
			return settings{}, err
		}
		values = parsed
	} else {
		for _, k := range []string{"DATABASE_URL", "REDIS_HOST", "REDIS_PORT", "REDIS_PASSWORD", "REDIS_DB"} {
			values[k] = os.Getenv(k)
		}
	}
	if values["DATABASE_URL"] == "" {
		return settings{}, fmt.Errorf("dbtest: DATABASE_URL is empty: create apps/api/.env.test (see AGENTS.md → Local setup)")
	}
	s := settings{templateURL: values["DATABASE_URL"]}
	s.redis.Host = orDefault(values["REDIS_HOST"], "127.0.0.1")
	s.redis.Password = values["REDIS_PASSWORD"]
	var err error
	if s.redis.Port, err = atoiDefault(values["REDIS_PORT"], 6379); err != nil {
		return settings{}, fmt.Errorf("dbtest: REDIS_PORT: %w", err)
	}
	if s.redis.DB, err = atoiDefault(values["REDIS_DB"], 0); err != nil {
		return settings{}, fmt.Errorf("dbtest: REDIS_DB: %w", err)
	}
	return s, nil
}

func orDefault(v, d string) string {
	if v == "" {
		return d
	}
	return v
}

func atoiDefault(v string, d int) (int, error) {
	if v == "" {
		return d, nil
	}
	return strconv.Atoi(v)
}

func quoteIdent(name string) string { return `"` + strings.ReplaceAll(name, `"`, `""`) + `"` }

func adminURL(templateURL string) (string, error) {
	u, err := url.Parse(db.NormalizeURL(templateURL))
	if err != nil {
		return "", err
	}
	u.Path = "/postgres"
	return u.String(), nil
}

// Run is for TestMain: `os.Exit(dbtest.Run(m, "auth"))`. It clones the template database for
// this package, runs the tests, and drops the clone.
func Run(m *testing.M, pkg string) int {
	var err error
	if cfg, err = loadSettings(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	name, err := CloneName(cfg.templateURL, pkg)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	admin, err := adminURL(cfg.templateURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "dbtest:", err)
		return 1
	}
	conn, err := pgx.Connect(ctx, admin)
	if err != nil {
		fmt.Fprintln(os.Stderr, "dbtest: connect to the server:", err)
		return 1
	}
	template := strings.TrimPrefix(mustPath(cfg.templateURL), "/")
	drop := "DROP DATABASE IF EXISTS " + quoteIdent(name) + " WITH (FORCE)"
	if _, err := conn.Exec(ctx, drop); err != nil {
		fmt.Fprintln(os.Stderr, "dbtest: drop old clone:", err)
		_ = conn.Close(ctx)
		return 1
	}
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+quoteIdent(name)+" TEMPLATE "+quoteIdent(template)); err != nil {
		fmt.Fprintln(os.Stderr, "dbtest: clone the template (is it migrated, with no open connection?):", err)
		_ = conn.Close(ctx)
		return 1
	}

	u, _ := url.Parse(db.NormalizeURL(cfg.templateURL))
	u.Path = "/" + name
	u.RawQuery = ""
	cloneURL = u.String()
	if clonePool, err = db.NewPool(ctx, cloneURL, 8); err != nil {
		fmt.Fprintln(os.Stderr, "dbtest:", err)
		_, _ = conn.Exec(ctx, drop)
		_ = conn.Close(ctx)
		return 1
	}

	code := m.Run()

	clonePool.Close()
	dropCtx, dropCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer dropCancel()
	if _, err := conn.Exec(dropCtx, drop); err != nil {
		fmt.Fprintln(os.Stderr, "dbtest: drop clone:", err)
	}
	_ = conn.Close(dropCtx)
	return code
}

func mustPath(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Path
}

// Pool returns the pool of this package's clone. Call Run from TestMain first.
func Pool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	if clonePool == nil {
		t.Fatal("dbtest: call dbtest.Run from TestMain before dbtest.Pool")
	}
	return clonePool
}

// URL returns the connection URL of this package's clone.
func URL(t testing.TB) string {
	t.Helper()
	if cloneURL == "" {
		t.Fatal("dbtest: call dbtest.Run from TestMain before dbtest.URL")
	}
	return cloneURL
}

// Redis returns a client on index REDIS_DB + slot (slot 0 to 30). It flushes that index at start
// and at the end of the test. It does not need Run. The Redis server must run with
// `--databases 64`; the default of 16 indexes rejects a high index.
func Redis(t testing.TB, slot int) *goredis.Client {
	t.Helper()
	if slot < 0 || slot > maxRedisSlot {
		t.Fatalf("dbtest: Redis slot %d is outside 0..%d", slot, maxRedisSlot)
	}
	s := cfg
	if s.templateURL == "" {
		var err error
		if s, err = loadSettings(); err != nil {
			t.Fatal(err)
		}
	}
	opts := s.redis
	if opts.DB < 1 {
		t.Fatalf("dbtest: REDIS_DB must be 1 or more in .env.test (index 0 is the dev default), got %d", opts.DB)
	}
	opts.DB += slot
	client, err := platformredis.New(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	flush := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = client.FlushDB(ctx).Err()
	}
	flush()
	t.Cleanup(func() {
		flush()
		_ = client.Close()
	})
	return client
}
