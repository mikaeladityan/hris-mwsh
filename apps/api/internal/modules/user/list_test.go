package user_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const base = "/api/app/users"

func itemsOf(t *testing.T, d map[string]any) []map[string]any {
	t.Helper()
	raw, ok := d["items"].([]any)
	if !ok {
		t.Fatalf("items is not a list: %v", d["items"])
	}
	out := make([]map[string]any, len(raw))
	for i, r := range raw {
		out[i] = r.(map[string]any)
	}
	return out
}

func itemByID(items []map[string]any, id string) map[string]any {
	for _, it := range items {
		if it["id"] == id {
			return it
		}
	}
	return nil
}

// AC1: an account without user:read gets 403 with the same error code as today.
func TestListUsersRequiresAuthAndPermission(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()

	wantError(t, e.do(http.MethodGet, base, "", nil), 401, "UnauthorizedError", "UNAUTHORIZED", "")
	rec := e.do(http.MethodGet, base, e.noPermToken(), nil)
	wantError(t, rec, 403, "ForbiddenError", "FORBIDDEN", "Permission required: user:read")
}

// AC2: the superadmin gets 200 with the sendSuccess envelope.
func TestListUsersEnvelopeShape(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	acc := e.account(1, "ACTIVE", roleRegular, "Test")

	rec := e.do(http.MethodGet, base+"?role_id="+roleRegular, e.superToken(), nil)
	d := data(t, rec, 200)

	for _, key := range []string{"items", "total", "page", "take", "query"} {
		if _, ok := d[key]; !ok {
			t.Fatalf("data has no %q: %v", key, d)
		}
	}
	if d["total"].(float64) < 1 || d["page"].(float64) != 1 || d["take"].(float64) != 25 {
		t.Fatalf("paging = total %v page %v take %v", d["total"], d["page"], d["take"])
	}
	if q := d["query"].(map[string]any); q["role_id"] != roleRegular {
		t.Fatalf("query echo = %v, want role_id %s", q, roleRegular)
	}
	item := itemByID(itemsOf(t, d), acc)
	if item == nil {
		t.Fatalf("account %s not in the list", acc)
	}
	for _, key := range []string{"id", "email", "status", "is_restricted", "role", "profile", "created_at", "updated_at", "can_act_as", "has_act_as_grant"} {
		if _, ok := item[key]; !ok {
			t.Fatalf("item has no %q: %v", key, item)
		}
	}
}

func TestListUsersMarksProtectedAndNamesTheRole(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	prot := e.account(1, "ACTIVE", roleProtected, "Prot")
	reg := e.account(2, "ACTIVE", roleRegular, "Reg")

	items := itemsOf(t, data(t, e.do(http.MethodGet, base+"?take=100", e.superToken(), nil), 200))

	if itemByID(items, prot)["is_restricted"] != true {
		t.Fatalf("protected account not restricted: %v", itemByID(items, prot))
	}
	regItem := itemByID(items, reg)
	if regItem["is_restricted"] != false {
		t.Fatalf("plain account restricted: %v", regItem)
	}
	role := regItem["role"].(map[string]any)
	if role["id"] != roleRegular || role["slug"] != roleRegular || role["name"] != nameRegular || role["is_system"] != false {
		t.Fatalf("role = %v", role)
	}
	profile := regItem["profile"].(map[string]any)
	if profile["first_name"] != "Reg" || profile["last_name"] != "User" || profile["photo"] != nil {
		t.Fatalf("profile = %v", profile)
	}
}

func TestListUsersFilters(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	suspended := e.account(1, "SUSPENDED", roleRegular, "Sus")
	budi := e.account(2, "ACTIVE", roleOther, "Budi")
	dev := e.account(3, "ACTIVE", roleDeveloper, "Dev")

	t.Run("status", func(t *testing.T) {
		items := itemsOf(t, data(t, e.do(http.MethodGet, base+"?status=SUSPENDED&take=50", e.superToken(), nil), 200))
		if itemByID(items, suspended) == nil {
			t.Fatal("suspended account missing")
		}
		for _, it := range items {
			if it["status"] != "SUSPENDED" {
				t.Fatalf("status filter leaked %v", it["status"])
			}
		}
	})
	t.Run("role_id", func(t *testing.T) {
		items := itemsOf(t, data(t, e.do(http.MethodGet, base+"?role_id="+roleOther, e.superToken(), nil), 200))
		if len(items) == 0 {
			t.Fatal("no items")
		}
		for _, it := range items {
			if it["role"].(map[string]any)["id"] != roleOther {
				t.Fatalf("role filter leaked %v", it["role"])
			}
		}
	})
	t.Run("search by first name, case-insensitive", func(t *testing.T) {
		items := itemsOf(t, data(t, e.do(http.MethodGet, base+"?search=bUDi", e.superToken(), nil), 200))
		if itemByID(items, budi) == nil || len(items) != 1 {
			t.Fatalf("items = %v", items)
		}
	})
	t.Run("search by email, and % is a plain character", func(t *testing.T) {
		items := itemsOf(t, data(t, e.do(http.MethodGet, base+"?search="+budi[:20], e.superToken(), nil), 200))
		if itemByID(items, budi) == nil {
			t.Fatalf("email search misses %s", budi)
		}
		items = itemsOf(t, data(t, e.do(http.MethodGet, base+"?search=%25", e.superToken(), nil), 200))
		if len(items) != 0 {
			t.Fatalf("a %%25 search matched %d rows", len(items))
		}
	})
	t.Run("pagination shape", func(t *testing.T) {
		d := data(t, e.do(http.MethodGet, base+"?page=1&take=2", e.superToken(), nil), 200)
		if d["page"].(float64) != 1 || d["take"].(float64) != 2 || len(itemsOf(t, d)) > 2 {
			t.Fatalf("paging = %v", d)
		}
		if d["total"].(float64) < 3 {
			t.Fatalf("total = %v, want the full count", d["total"])
		}
	})
	t.Run("leaves out the actor and the developer Role", func(t *testing.T) {
		items := itemsOf(t, data(t, e.do(http.MethodGet, base+"?take=100", e.superToken(), nil), 200))
		if itemByID(items, accSuper) != nil {
			t.Fatal("the actor is in its own list")
		}
		if itemByID(items, dev) != nil {
			t.Fatal("a developer account is in the list")
		}
	})
}

// ADR 0013: page × take above 10000 is a 422 on the page (a window error), also at the edge.
func TestListUsersListWindow(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()

	rec := e.do(http.MethodGet, base+"?page=101&take=100", e.superToken(), nil)
	wantStatus(t, rec, 422)
	body := decodeMap(t, rec)
	issue := body["details"].([]any)[0].(map[string]any)
	path := issue["path"].([]any)
	if body["code"] != "VALIDATION_ERROR" || len(path) != 1 || path[0] != "page" || issue["message"] != "Halaman melebihi batas data" {
		t.Fatalf("window error = %v", body)
	}
	wantStatus(t, e.do(http.MethodGet, base+"?page=100&take=100", e.superToken(), nil), 200)
	wantStatus(t, e.do(http.MethodGet, base+"?take=999", e.superToken(), nil), 422)
	// The window check runs after the permission check: no key, no window answer.
	wantError(t, e.do(http.MethodGet, base+"?page=101&take=100", e.noPermToken(), nil), 403, "ForbiddenError", "FORBIDDEN", "")
}

func TestListRoleOptions(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	path := base + "/role-options"

	wantError(t, e.do(http.MethodGet, path, "", nil), 401, "UnauthorizedError", "UNAUTHORIZED", "")
	wantError(t, e.do(http.MethodGet, path, e.noPermToken(), nil), 403, "ForbiddenError", "FORBIDDEN", "")

	rec := e.do(http.MethodGet, path, e.superToken(), nil)
	wantStatus(t, rec, 200)
	body := decodeMap(t, rec)
	if body["status"] != "success" {
		t.Fatalf("envelope = %v", body)
	}
	options := body["data"].([]any)
	var found, hidden bool
	for _, o := range options {
		m := o.(map[string]any)
		if m["id"] == roleRegular {
			found = true
			if m["slug"] != roleRegular || m["name"] != nameRegular || m["is_system"] != false {
				t.Fatalf("option = %v", m)
			}
		}
		if m["id"] == roleHidden {
			hidden = true
		}
	}
	if !found || hidden {
		t.Fatalf("regular found = %v, hidden-Division Role listed = %v", found, hidden)
	}
}

// BR13, BR14, AC26, AC28 of act-as: the flags of each row.
func TestListActAsFlags(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	ids := e.seedActAsWorld()
	flags := func(caller string, system bool) map[string]map[string]any {
		rec := e.do(http.MethodGet, base+"?take=100&search=aaf", e.token(ids["acc:"+caller], system, rbac.UserRead), nil)
		out := map[string]map[string]any{}
		for _, it := range itemsOf(t, data(t, rec, 200)) {
			out[it["id"].(string)] = it
		}
		return out
	}
	canAct := func(rows map[string]map[string]any, key string) any { return rows[ids["acc:"+key]]["can_act_as"] }
	granted := func(rows map[string]map[string]any, key string) any { return rows[ids["acc:"+key]]["has_act_as_grant"] }

	t.Run("a grantee: true on its eligible targets only (AC26)", func(t *testing.T) {
		rows := flags("budi", false)
		for key, want := range map[string]bool{"andi": true, "sari": true, "rina": false, "tono": false, "off": false, "dev": false} {
			if canAct(rows, key) != want {
				t.Errorf("can_act_as of %s = %v, want %v", key, canAct(rows, key), want)
			}
		}
	})
	t.Run("a system caller: true on active non-system accounts (BR5)", func(t *testing.T) {
		rows := flags("dev", true)
		for key, want := range map[string]bool{"tono": true, "budi": true, "off": false} {
			if canAct(rows, key) != want {
				t.Errorf("can_act_as of %s = %v, want %v", key, canAct(rows, key), want)
			}
		}
	})
	t.Run("an admin without a grant: false on every row", func(t *testing.T) {
		for _, row := range flags("viewer", false) {
			if row["can_act_as"] != false {
				t.Fatalf("row = %v", row)
			}
		}
	})
	t.Run("has_act_as_grant is null for a caller that is not a system account", func(t *testing.T) {
		for _, caller := range []string{"budi", "viewer"} {
			for _, row := range flags(caller, false) {
				if row["has_act_as_grant"] != nil {
					t.Fatalf("caller %s row = %v", caller, row)
				}
			}
		}
	})
	t.Run("a system caller sees which accounts hold a grant (BR14, AC28)", func(t *testing.T) {
		rows := flags("dev", true)
		if granted(rows, "budi") != true || granted(rows, "andi") != false || granted(rows, "sari") != false {
			t.Fatalf("grant flags: budi %v andi %v sari %v", granted(rows, "budi"), granted(rows, "andi"), granted(rows, "sari"))
		}
	})
}

// seedActAsWorld adds the act-as accounts of the TS flag test. Every email holds "aaf" for the search.
func (e *env) seedActAsWorld() map[string]string {
	e.t.Helper()
	ids := map[string]string{}
	next := 200
	newID := func() string { next++; return fmt.Sprintf("aaf%05d-0000-4000-8000-%012d", next, next) }
	division := func(key, parent string) {
		id := newID()
		ids["div:"+key] = id
		var p *string
		if parent != "" {
			p = &[]string{ids["div:"+parent]}[0]
		}
		e.exec(`INSERT INTO divisions (id, name, slug, parent_id, updated_at) VALUES ($1::text, $1::text, $1::text, $2::text, now())`, id, p)
	}
	position := func(key string, rank *int, system bool) {
		id := newID()
		ids["pos:"+key] = id
		dbtest.SeedPosition(e.t, e.pool, id, rank, system)
	}
	account := func(key, divKey, posKey, status string) {
		roleID := ids["role:"+divKey+posKey]
		if roleID == "" {
			roleID = newID()
			ids["role:"+divKey+posKey] = roleID
			dbtest.SeedRole(e.t, e.pool, roleID, ids["div:"+divKey], ids["pos:"+posKey], []string{rbac.UserRead, rbac.CompanyAccessAll})
		}
		id := newID()
		ids["acc:"+key] = id
		dbtest.SeedAccount(e.t, e.pool, id, status, roleID)
		e.profile(id, key, "Flag")
	}
	division("ops", "")
	division("keuangan", "ops")
	division("purch", "")
	r := func(n int) *int { return &n }
	position("manager", r(1_000_002), false)
	position("head", r(1_000_003), false)
	position("staff", r(1_000_004), false)
	position("sys", nil, true)
	account("budi", "ops", "manager", "ACTIVE")
	account("andi", "ops", "head", "ACTIVE")
	account("sari", "keuangan", "staff", "ACTIVE")
	account("rina", "keuangan", "manager", "ACTIVE")
	account("tono", "purch", "staff", "ACTIVE")
	account("off", "keuangan", "staff", "SUSPENDED")
	account("dev", "ops", "sys", "ACTIVE")
	account("viewer", "purch", "head", "ACTIVE")
	dbtest.SeedActAsGrant(e.t, e.pool, ids["acc:budi"], ids["div:ops"])
	return ids
}

// D09: the number of statements of a list does not grow with the page size.
func TestListStatementsDoNotGrowWithThePage(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	ids := e.seedActAsWorld()
	counter := &statementCounter{}
	pool := countingPool(t, counter)
	counted := newEnvOn(t, pool)
	budi := counted.token(ids["acc:budi"], false, rbac.UserRead)

	counted.do(http.MethodGet, base+"?search=aaf&take=1", budi, nil)
	counter.reset()
	wantStatus(t, counted.do(http.MethodGet, base+"?search=aaf&take=1", budi, nil), 200)
	one := counter.get()
	counter.reset()
	wantStatus(t, counted.do(http.MethodGet, base+"?search=aaf&take=50", budi, nil), 200)
	if many := counter.get(); many != one {
		t.Fatalf("statements: take=1 ran %d, take=50 ran %d", one, many)
	}
}

type statementCounter struct{ n atomic.Int64 }

func (c *statementCounter) reset()     { c.n.Store(0) }
func (c *statementCounter) get() int64 { return c.n.Load() }
func (c *statementCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.n.Add(1)
	return ctx
}
func (c *statementCounter) TraceQueryEnd(_ context.Context, _ *pgx.Conn, _ pgx.TraceQueryEndData) {}

// countingPool opens a second pool on the package clone that counts every statement.
func countingPool(t *testing.T, counter *statementCounter) *pgxpool.Pool {
	t.Helper()
	cfg, err := pgxpool.ParseConfig(db.NormalizeURL(dbtest.URL(t)))
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Tracer = counter
	ctx, cancel := contextTimeout()
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// S2-F5 (T23): the contract bounds the search at 100 characters; a longer one answers 422.
func TestUserListRefusesSearchOver100Characters(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()

	data(t, e.do(http.MethodGet, base+"?search="+strings.Repeat("a", 100), e.superToken(), nil), 200)
	rec := e.do(http.MethodGet, base+"?search="+strings.Repeat("a", 101), e.superToken(), nil)
	wantError(t, rec, 422, "ValidationError", "VALIDATION_ERROR", "")
	details, _ := decodeMap(t, rec)["details"].([]any)
	if len(details) != 1 || details[0].(map[string]any)["code"] != "too_big" {
		t.Fatalf("details = %v", details)
	}
}
