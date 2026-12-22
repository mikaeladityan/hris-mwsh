package rbac_test

import (
	"context"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "rbac"))
}

// yamlEntry is one entry of packages/contract/permissions.yaml.
type yamlEntry struct {
	key, group, description, level string
	dependsOn                      []string
}

// parseCatalog reads the flat layout of permissions.yaml without a YAML library.
func parseCatalog(t *testing.T) []yamlEntry {
	t.Helper()
	raw, err := os.ReadFile("../../../../../packages/contract/permissions.yaml")
	if err != nil {
		t.Fatal(err)
	}
	unquote := func(s string) string { return strings.Trim(strings.TrimSpace(s), `"`) }
	var out []yamlEntry
	inDepends := false
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "- key:"):
			out = append(out, yamlEntry{key: unquote(strings.TrimPrefix(trimmed, "- key:"))})
			inDepends = false
		case len(out) == 0:
		case strings.HasPrefix(trimmed, "group:"):
			out[len(out)-1].group = unquote(strings.TrimPrefix(trimmed, "group:"))
		case strings.HasPrefix(trimmed, "description:"):
			out[len(out)-1].description = unquote(strings.TrimPrefix(trimmed, "description:"))
		case strings.HasPrefix(trimmed, "level:"):
			out[len(out)-1].level = unquote(strings.TrimPrefix(trimmed, "level:"))
		case strings.HasPrefix(trimmed, "depends_on:"):
			inDepends = !strings.HasSuffix(trimmed, "[]")
		case inDepends && strings.HasPrefix(trimmed, "- "):
			last := &out[len(out)-1]
			last.dependsOn = append(last.dependsOn, unquote(strings.TrimPrefix(trimmed, "- ")))
		}
	}
	return out
}

// BR15: the Go constants match the catalog. Until the generator writes this file, this test is the drift check.
func TestCatalogMatchesPermissionsYAML(t *testing.T) {
	want := parseCatalog(t)
	if len(want) == 0 {
		t.Fatal("no entries read from permissions.yaml")
	}
	if len(rbac.Catalog) != len(want) {
		t.Fatalf("catalog has %d entries, permissions.yaml has %d", len(rbac.Catalog), len(want))
	}
	for i, w := range want {
		got := rbac.Catalog[i]
		if got.Key != w.key || got.Group != w.group || got.Description != w.description || got.Level != w.level {
			t.Errorf("entry %d: got %+v, want %+v", i, got, w)
		}
		if !slices.Equal(got.DependsOn, w.dependsOn) {
			t.Errorf("entry %s: dependsOn = %v, want %v", w.key, got.DependsOn, w.dependsOn)
		}
		if rbac.Keys[i] != w.key {
			t.Errorf("Keys[%d] = %q, want %q", i, rbac.Keys[i], w.key)
		}
	}
}

func TestEveryKeyHasAConstant(t *testing.T) {
	src, err := os.ReadFile("permissions_gen.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range rbac.Keys {
		if !regexp.MustCompile(`= "` + regexp.QuoteMeta(key) + `"`).Match(src) {
			t.Errorf("no constant for %q", key)
		}
	}
	if rbac.UserRead != "user:read" || rbac.ActivityLogClean != "activity_log:clean" || rbac.SystemAccountAssign != "system:account:assign" {
		t.Error("a constant holds the wrong key")
	}
}

func TestHasPerm(t *testing.T) {
	plain := auth.User{Perms: []string{rbac.UserRead}}
	system := auth.User{IsSystem: true}
	if !rbac.HasPerm(plain, rbac.UserRead) || rbac.HasPerm(plain, rbac.UserCreate) {
		t.Error("HasPerm checks the key list")
	}
	if !rbac.HasPerm(system, rbac.UserCreate) {
		t.Error("a system account passes every key")
	}
	if !rbac.HasAnyPerm(plain, rbac.UserCreate, rbac.UserRead) || rbac.HasAnyPerm(plain, rbac.UserCreate, rbac.UserDelete) {
		t.Error("HasAnyPerm needs one key")
	}
	if !rbac.HasAnyPerm(system, rbac.UserDelete) {
		t.Error("a system account passes HasAnyPerm")
	}
	if rbac.HasAnyPerm(plain) {
		t.Error("no keys means no access")
	}
}

func TestDescendantIDs(t *testing.T) {
	rows := []rbac.DivisionParent{
		{ID: "a"}, {ID: "b", ParentID: "a"}, {ID: "c", ParentID: "b"}, {ID: "d", ParentID: "a"}, {ID: "x"},
	}
	got := rbac.DescendantIDs(rows, "a")
	slices.Sort(got)
	if !slices.Equal(got, []string{"b", "c", "d"}) {
		t.Fatalf("descendants of a = %v", got)
	}
	// Safe on cyclic data: a -> b -> a.
	cyc := []rbac.DivisionParent{{ID: "a", ParentID: "b"}, {ID: "b", ParentID: "a"}}
	if got := rbac.DescendantIDs(cyc, "a"); !slices.Equal(got, []string{"b"}) {
		t.Fatalf("cyclic descendants = %v", got)
	}
}

func TestActAsStoreLifecycle(t *testing.T) {
	ctx := context.Background()
	store := rbac.NewActAsStore(dbtest.Redis(t, 3))
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)

	if s, err := store.Read(ctx, "actor"); err != nil || s != nil {
		t.Fatalf("read of a missing session = %v, %v", s, err)
	}
	first, replaced, err := store.Start(ctx, "actor", "t1", now)
	if err != nil || replaced != nil {
		t.Fatalf("start: replaced=%v err=%v", replaced, err)
	}
	if len(first.SID) != 32 || first.TargetAccountID != "t1" || first.StartedAt != "2026-12-21T10:00:00.000Z" || first.ExpiresAt != "2026-12-21T11:00:00.000Z" {
		t.Fatalf("session = %+v", first)
	}
	got, err := store.Read(ctx, "actor")
	if err != nil || got == nil || *got != *first {
		t.Fatalf("read = %+v, %v", got, err)
	}

	second, replaced, err := store.Start(ctx, "actor", "t2", now)
	if err != nil || replaced == nil || replaced.SID != first.SID {
		t.Fatalf("second start: replaced=%+v err=%v", replaced, err)
	}

	// An old sid does not end the new session.
	if ended, err := store.End(ctx, "actor", first.SID); err != nil || ended {
		t.Fatalf("end with old sid: %v, %v", ended, err)
	}
	if ended, err := store.End(ctx, "actor", second.SID); err != nil || !ended {
		t.Fatalf("end with current sid: %v, %v", ended, err)
	}
	if ended, err := store.End(ctx, "actor", second.SID); err != nil || ended {
		t.Fatalf("second end: %v, %v", ended, err)
	}
}

func TestActAsStoreIgnoresCorruptValue(t *testing.T) {
	ctx := context.Background()
	rdb := dbtest.Redis(t, 3)
	if err := rdb.Set(ctx, "act-as:session:actor", "{not json", 0).Err(); err != nil {
		t.Fatal(err)
	}
	if s, err := rbac.NewActAsStore(rdb).Read(ctx, "actor"); err != nil || s != nil {
		t.Fatalf("corrupt value = %v, %v", s, err)
	}
	if err := rdb.Set(ctx, "act-as:session:actor", `{"sid":"s"}`, 0).Err(); err != nil {
		t.Fatal(err)
	}
	if s, err := rbac.NewActAsStore(rdb).Read(ctx, "actor"); err != nil || s != nil {
		t.Fatalf("partial value = %v, %v", s, err)
	}
}

func TestSessionExpired(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		expires string
		want    bool
	}{
		"future":  {"2026-12-21T10:00:01.000Z", false},
		"equal":   {"2026-12-21T10:00:00.000Z", true},
		"past":    {"2026-12-21T09:00:00.000Z", true},
		"garbage": {"soon", true},
	} {
		if got := (rbac.ActAsSession{ExpiresAt: tc.expires}).Expired(now); got != tc.want {
			t.Errorf("%s: Expired = %v, want %v", name, got, tc.want)
		}
	}
}

// seedOrg builds: div-root > div-child; div-other. Positions: sys (system), boss (rank 1), mid (rank 5), low (rank 9).
func seedOrg(t *testing.T) {
	t.Helper()
	pool := dbtest.Pool(t)
	dbtest.ResetAccessData(t, pool)
	one, five, nine := 1, 5, 9
	dbtest.SeedDivision(t, pool, "div-root", "")
	dbtest.SeedDivision(t, pool, "div-child", "div-root")
	dbtest.SeedDivision(t, pool, "div-other", "")
	dbtest.SeedPosition(t, pool, "sys", nil, true)
	dbtest.SeedPosition(t, pool, "boss", &one, false)
	dbtest.SeedPosition(t, pool, "mid", &five, false)
	dbtest.SeedPosition(t, pool, "low", &nine, false)

	dbtest.SeedRole(t, pool, "r-sys", "div-root", "sys", nil)
	// boss holds the all-companies scope: the company predicate of act-as lets every target pass (T11).
	dbtest.SeedRole(t, pool, "r-boss", "div-root", "boss", []string{"user:read", rbac.CompanyAccessAll})
	dbtest.SeedRole(t, pool, "r-mid-child", "div-child", "mid", []string{"user:read", "user:update"})
	dbtest.SeedRole(t, pool, "r-low-child", "div-child", "low", []string{"user:read"})
	dbtest.SeedRole(t, pool, "r-low-root", "div-root", "low", nil)
	dbtest.SeedRole(t, pool, "r-low-other", "div-other", "low", nil)

	dbtest.SeedAccount(t, pool, "sysacc", "ACTIVE", "r-sys")
	dbtest.SeedAccount(t, pool, "bossacc", "ACTIVE", "r-boss")
	dbtest.SeedAccount(t, pool, "midacc", "ACTIVE", "r-mid-child")
	dbtest.SeedAccount(t, pool, "lowchild", "ACTIVE", "r-low-child")
	dbtest.SeedAccount(t, pool, "lowroot", "ACTIVE", "r-low-root")
	dbtest.SeedAccount(t, pool, "lowother", "ACTIVE", "r-low-other")
	dbtest.SeedAccount(t, pool, "lowsuspended", "SUSPENDED", "r-low-child")
	dbtest.SeedActAsGrant(t, pool, "bossacc", "div-root")
}

func TestReadActAsActor(t *testing.T) {
	seedOrg(t)
	ctx := context.Background()
	q := store.New(dbtest.Pool(t))

	sys, err := rbac.ReadActAsActor(ctx, q, "sysacc")
	if err != nil || sys == nil || !sys.IsSystem || !sys.CanStart() {
		t.Fatalf("system actor = %+v, %v", sys, err)
	}
	boss, err := rbac.ReadActAsActor(ctx, q, "bossacc")
	if err != nil || boss == nil || boss.IsSystem || !boss.CanStart() {
		t.Fatalf("boss actor = %+v, %v", boss, err)
	}
	got := slices.Clone(boss.CoveredDivisionIDs)
	slices.Sort(got)
	if !slices.Equal(got, []string{"div-child", "div-root"}) {
		t.Fatalf("covered = %v, want the granted Division and its sub-Division", got)
	}
	mid, err := rbac.ReadActAsActor(ctx, q, "midacc")
	if err != nil || mid == nil || mid.CanStart() {
		t.Fatalf("an account with no grant may not start: %+v, %v", mid, err)
	}
	if a, err := rbac.ReadActAsActor(ctx, q, "lowsuspended"); err != nil || a != nil {
		t.Fatalf("a suspended account is no actor: %+v, %v", a, err)
	}
	if a, err := rbac.ReadActAsActor(ctx, q, "nobody"); err != nil || a != nil {
		t.Fatalf("a missing account is no actor: %+v, %v", a, err)
	}
}

func TestFindActAsTarget(t *testing.T) {
	seedOrg(t)
	ctx := context.Background()
	q := store.New(dbtest.Pool(t))

	cases := []struct {
		name          string
		actor, target string
		eligible      bool
	}{
		{"system acts as a plain account", "sysacc", "midacc", true},
		{"system acts as any Division", "sysacc", "lowother", true},
		{"system may not act as itself", "sysacc", "sysacc", false},
		{"system may not act as a suspended account", "sysacc", "lowsuspended", false},
		{"boss acts as a lower rank in a covered Division", "bossacc", "midacc", true},
		{"boss acts as a lower rank in the granted Division", "bossacc", "lowroot", true},
		{"boss may not act as a Division outside the grant", "bossacc", "lowother", false},
		{"boss may not act as itself", "bossacc", "bossacc", false},
		{"boss may not act as a system account", "bossacc", "sysacc", false},
		{"no grant, no target", "midacc", "lowchild", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			actor, err := rbac.ReadActAsActor(ctx, q, tc.actor)
			if err != nil || actor == nil {
				t.Fatalf("actor: %+v, %v", actor, err)
			}
			target, err := rbac.FindActAsTarget(ctx, q, *actor, tc.target)
			if err != nil {
				t.Fatal(err)
			}
			if (target != nil) != tc.eligible {
				t.Fatalf("eligible = %v, want %v", target != nil, tc.eligible)
			}
		})
	}

	// The permission keys come from the database, not from the caller (S05).
	actor, _ := rbac.ReadActAsActor(ctx, q, "bossacc")
	target, err := rbac.FindActAsTarget(ctx, q, *actor, "midacc")
	if err != nil || target == nil {
		t.Fatalf("target = %+v, %v", target, err)
	}
	if target.Email != "midacc@example.test" || target.RoleSlug != "r-mid-child" || !slices.Equal(target.Perms, []string{"user:read", "user:update"}) {
		t.Fatalf("target = %+v", target)
	}
}

// A non-system actor with the same rank as the target may not act as it: the rank must be lower in authority.
func TestFindActAsTargetNeedsALowerRank(t *testing.T) {
	seedOrg(t)
	ctx := context.Background()
	pool := dbtest.Pool(t)
	dbtest.SeedAccount(t, pool, "boss2", "ACTIVE", "r-boss")
	dbtest.SeedActAsGrant(t, pool, "boss2", "div-root")
	q := store.New(pool)
	actor, err := rbac.ReadActAsActor(ctx, q, "boss2")
	if err != nil || actor == nil {
		t.Fatal(err)
	}
	if target, err := rbac.FindActAsTarget(ctx, q, *actor, "bossacc"); err != nil || target != nil {
		t.Fatalf("same rank: %+v, %v", target, err)
	}
}
