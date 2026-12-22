package me

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// vapidPublic is the configured VAPID public key of these tests: the base64url of a real P-256 point.
var vapidPublic = func() string {
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes())
}()

func endpointHash(endpoint string) string {
	sum := sha256.Sum256([]byte(endpoint))
	return hex.EncodeToString(sum[:])
}

func pushEndpoint(n int) string { return fmt.Sprintf("https://push.example.test/send/%d", n) }

// pushRequest is a valid register request for the endpoint, with fresh browser keys.
func pushRequest(t testing.TB, endpoint string) contract.RequestPushSubscription {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	if _, err := rand.Read(auth); err != nil {
		t.Fatal(err)
	}
	return contract.RequestPushSubscription{
		Endpoint:             endpoint,
		ApplicationServerKey: vapidPublic,
		Keys: contract.RequestPushSubscriptionKeys{
			P256dh: base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()),
			Auth:   base64.RawURLEncoding.EncodeToString(auth),
		},
	}
}

// asAccount is the context that authenticate builds for the account (the activity log reads it).
func asAccount(id string) context.Context {
	return platformauth.WithUser(context.Background(), platformauth.User{ID: id, Email: id + "@example.test"})
}

func pushRows(t testing.TB, e *env, accountID string) int {
	t.Helper()
	return scanOne[int](t, e.pool, `SELECT count(*)::int FROM push_subscriptions WHERE account_id = $1`, accountID)
}

func pushActivities(t testing.TB, e *env, email string) []string {
	t.Helper()
	rows, err := e.pool.Query(context.Background(),
		`SELECT description FROM logging_activities WHERE email = $1 AND description LIKE '%notifikasi perangkat%' ORDER BY description`, email)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			t.Fatal(err)
		}
		out = append(out, d)
	}
	return out
}

func wantPushError(t testing.TB, err error, status int, code string) {
	t.Helper()
	var app *httpx.AppError
	if !errors.As(err, &app) {
		t.Fatalf("err = %v, want an *httpx.AppError", err)
	}
	if app.Status != status || app.Code != code {
		t.Fatalf("error = %d %s (%s), want %d %s", app.Status, app.Code, app.Message, status, code)
	}
}

// AC53, BR36, BR48: a register stores one row for the token account and writes one activity row
// that holds no endpoint and no key.
func TestRegisterPushSubscriptionStoresOneRowAndOneActivityRow(t *testing.T) { // AC53
	e := newEnv(t)
	e.account("p1")
	svc := newService(e.d)
	req := pushRequest(t, pushEndpoint(1))

	got, err := svc.registerPush(asAccount("p1"), "p1", req, vapidPublic)
	if err != nil {
		t.Fatal(err)
	}

	if got.EndpointHash != endpointHash(req.Endpoint) || time.Time(got.CreatedAt).IsZero() {
		t.Fatalf("response = %+v, want the SHA-256 hex of the endpoint and a created_at", got)
	}
	var account, endpoint, hash, p256dh, auth, keyID string
	err = e.pool.QueryRow(context.Background(),
		`SELECT account_id, endpoint, endpoint_hash, p256dh, auth, vapid_key_id FROM push_subscriptions`).Scan(&account, &endpoint, &hash, &p256dh, &auth, &keyID)
	if err != nil {
		t.Fatal(err)
	}
	pub, _ := base64.RawURLEncoding.DecodeString(vapidPublic)
	sum := sha256.Sum256(pub)
	if account != "p1" || endpoint != req.Endpoint || hash != got.EndpointHash || p256dh != req.Keys.P256dh || auth != req.Keys.Auth || keyID != hex.EncodeToString(sum[:]) {
		t.Fatalf("row = %q %q %q, want the token account, the request values, and the SHA-256 hex of the VAPID public key as vapid_key_id", account, endpoint, keyID)
	}
	logs := pushActivities(t, e, "p1@example.test")
	if len(logs) != 1 || logs[0] != "Mengaktifkan notifikasi perangkat" {
		t.Fatalf("activity rows = %q, want exactly the one text of api.md", logs)
	}
	if strings.Contains(logs[0], "push.example.test") || strings.Contains(logs[0], req.Keys.P256dh) {
		t.Fatal("the activity text carries the endpoint or a key (BR48)")
	}
}

// api.md: a repeat of an own endpoint changes only the keys and updated_at. It writes no new activity row.
func TestRegisterPushSubscriptionRepeatChangesOnlyTheKeys(t *testing.T) {
	e := newEnv(t)
	e.account("p1")
	svc := newService(e.d)
	first := pushRequest(t, pushEndpoint(1))
	if _, err := svc.registerPush(asAccount("p1"), "p1", first, vapidPublic); err != nil {
		t.Fatal(err)
	}
	var created time.Time
	if err := e.pool.QueryRow(context.Background(), `SELECT created_at FROM push_subscriptions`).Scan(&created); err != nil {
		t.Fatal(err)
	}
	again := pushRequest(t, pushEndpoint(1))

	got, err := svc.registerPush(asAccount("p1"), "p1", again, vapidPublic)
	if err != nil {
		t.Fatal(err)
	}

	if pushRows(t, e, "p1") != 1 {
		t.Fatalf("rows = %d, want 1", pushRows(t, e, "p1"))
	}
	var p256dh, auth string
	var createdNow time.Time
	if err := e.pool.QueryRow(context.Background(), `SELECT p256dh, auth, created_at FROM push_subscriptions`).Scan(&p256dh, &auth, &createdNow); err != nil {
		t.Fatal(err)
	}
	if p256dh != again.Keys.P256dh || auth != again.Keys.Auth || !createdNow.Equal(created) || !time.Time(got.CreatedAt).Equal(created.UTC().Truncate(time.Millisecond)) {
		t.Fatal("a repeat must replace the keys and keep created_at")
	}
	if logs := pushActivities(t, e, "p1@example.test"); len(logs) != 1 {
		t.Fatalf("activity rows = %q, want the one of the first register only", logs)
	}
}

// AC56, BR37: a bad endpoint or key answers 422 and stores nothing. A literal non-public IP is refused.
func TestRegisterPushSubscriptionRefusesABadRequest(t *testing.T) { // AC56
	e := newEnv(t)
	e.account("p1")
	svc := newService(e.d)
	notPoint := base64.RawURLEncoding.EncodeToString(append([]byte{4}, make([]byte, 64)...))
	badPrefix := func() string {
		key, _ := ecdh.P256().GenerateKey(rand.Reader)
		b := key.PublicKey().Bytes()
		b[0] = 3
		return base64.RawURLEncoding.EncodeToString(b)
	}()
	longPath := "https://push.example.test/" + strings.Repeat("a", 2048)
	cases := map[string]func(r *contract.RequestPushSubscription){
		"http scheme":             func(r *contract.RequestPushSubscription) { r.Endpoint = "http://push.example.test/x" },
		"no scheme":               func(r *contract.RequestPushSubscription) { r.Endpoint = "push.example.test/x" },
		"endpoint of 2049 chars":  func(r *contract.RequestPushSubscription) { r.Endpoint = longPath },
		"empty endpoint":          func(r *contract.RequestPushSubscription) { r.Endpoint = "" },
		"IPv4 loopback":           func(r *contract.RequestPushSubscription) { r.Endpoint = "https://127.0.0.1/x" },
		"IPv4 private 10/8":       func(r *contract.RequestPushSubscription) { r.Endpoint = "https://10.1.2.3:8443/x" },
		"IPv4 private 192.168":    func(r *contract.RequestPushSubscription) { r.Endpoint = "https://192.168.0.10/x" },
		"IPv4 metadata address":   func(r *contract.RequestPushSubscription) { r.Endpoint = "https://169.254.169.254/latest" },
		"IPv6 loopback":           func(r *contract.RequestPushSubscription) { r.Endpoint = "https://[::1]/x" },
		"IPv6 unique-local":       func(r *contract.RequestPushSubscription) { r.Endpoint = "https://[fd00::1]/x" },
		"IPv4-mapped loopback":    func(r *contract.RequestPushSubscription) { r.Endpoint = "https://[::ffff:127.0.0.1]/x" },
		"NAT64 with loopback":     func(r *contract.RequestPushSubscription) { r.Endpoint = "https://[64:ff9b::7f00:1]/x" }, // S21
		"6to4 with metadata":      func(r *contract.RequestPushSubscription) { r.Endpoint = "https://[2002:a9fe:a9fe::1]/x" },
		"benchmark 198.18/15":     func(r *contract.RequestPushSubscription) { r.Endpoint = "https://198.18.0.1/x" },
		"localhost":               func(r *contract.RequestPushSubscription) { r.Endpoint = "https://localhost/x" },
		"a name under localhost":  func(r *contract.RequestPushSubscription) { r.Endpoint = "https://api.localhost/x" },
		"user info in the URL":    func(r *contract.RequestPushSubscription) { r.Endpoint = "https://user:pw@push.example.test/x" },
		"no host":                 func(r *contract.RequestPushSubscription) { r.Endpoint = "https:///x" },
		"p256dh 86 chars":         func(r *contract.RequestPushSubscription) { r.Keys.P256dh = r.Keys.P256dh[:86] },
		"p256dh 88 chars":         func(r *contract.RequestPushSubscription) { r.Keys.P256dh += "A" },
		"p256dh not base64url":    func(r *contract.RequestPushSubscription) { r.Keys.P256dh = strings.Repeat("*", 87) },
		"p256dh not on the curve": func(r *contract.RequestPushSubscription) { r.Keys.P256dh = notPoint },
		"p256dh not uncompressed": func(r *contract.RequestPushSubscription) { r.Keys.P256dh = badPrefix },
		"auth 21 chars":           func(r *contract.RequestPushSubscription) { r.Keys.Auth = r.Keys.Auth[:21] },
		"auth 23 chars":           func(r *contract.RequestPushSubscription) { r.Keys.Auth += "A" },
		"auth not base64url":      func(r *contract.RequestPushSubscription) { r.Keys.Auth = strings.Repeat("*", 22) },
		"empty keys":              func(r *contract.RequestPushSubscription) { r.Keys.P256dh, r.Keys.Auth = "", "" },
	}
	for name, mutate := range cases {
		req := pushRequest(t, pushEndpoint(1))
		mutate(&req)

		_, err := svc.registerPush(asAccount("p1"), "p1", req, vapidPublic)

		var app *httpx.AppError
		if !errors.As(err, &app) || app.Status != 422 || app.Code != "VALIDATION_ERROR" {
			t.Errorf("%s: err = %v, want 422 VALIDATION_ERROR", name, err)
		}
	}
	// The 2,048-character limit: exactly 2,048 is valid, 2,049 is not.
	exact := pushRequest(t, "https://push.example.test/"+strings.Repeat("a", 2048-len("https://push.example.test/")))
	if _, err := svc.registerPush(asAccount("p1"), "p1", exact, vapidPublic); err != nil {
		t.Errorf("an endpoint of exactly 2048 characters must pass: %v", err)
	}
	mustExec(t, e.pool, `DELETE FROM push_subscriptions`)
	over := pushRequest(t, "https://push.example.test/"+strings.Repeat("a", 2049-len("https://push.example.test/")))
	_, err := svc.registerPush(asAccount("p1"), "p1", over, vapidPublic)
	wantPushError(t, err, 422, "VALIDATION_ERROR")

	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM push_subscriptions`); n != 0 {
		t.Fatalf("rows = %d, want none: a refused request stores nothing", n)
	}
	if logs := pushActivities(t, e, "p1@example.test"); len(logs) != 1 {
		t.Fatalf("activity rows = %q, want only the one of the valid 2048-character register", logs)
	}
}

// BR42: a key that differs from the configured public key answers 422 PUSH_KEY_MISMATCH. An unset
// configured key never matches.
func TestRegisterPushSubscriptionRefusesAnotherApplicationServerKey(t *testing.T) {
	e := newEnv(t)
	e.account("p1")
	svc := newService(e.d)
	other, _ := ecdh.P256().GenerateKey(rand.Reader)
	req := pushRequest(t, pushEndpoint(1))
	req.ApplicationServerKey = base64.RawURLEncoding.EncodeToString(other.PublicKey().Bytes())

	_, err := svc.registerPush(asAccount("p1"), "p1", req, vapidPublic)
	wantPushError(t, err, 422, "PUSH_KEY_MISMATCH")
	_, err = svc.registerPush(asAccount("p1"), "p1", pushRequest(t, pushEndpoint(2)), "")
	wantPushError(t, err, 422, "PUSH_KEY_MISMATCH")

	if pushRows(t, e, "p1") != 0 {
		t.Fatal("a mismatch must store nothing")
	}
}

// The browser sends base64url without padding; a padded copy of the same key is the same key.
func TestRegisterPushSubscriptionAcceptsAPaddedCopyOfTheSameKey(t *testing.T) {
	e := newEnv(t)
	e.account("p1")
	svc := newService(e.d)
	req := pushRequest(t, pushEndpoint(1))
	req.ApplicationServerKey += "="

	if _, err := svc.registerPush(asAccount("p1"), "p1", req, vapidPublic); err != nil {
		t.Fatalf("a padded copy of the configured key must match: %v", err)
	}
}

// AC58, BR38: one endpoint has one owner. A second account that registers it takes it.
func TestRegisterPushSubscriptionMovesAnEndpointToTheNewOwner(t *testing.T) { // AC58
	e := newEnv(t)
	e.account("p1")
	e.account("p2")
	svc := newService(e.d)
	if _, err := svc.registerPush(asAccount("p1"), "p1", pushRequest(t, pushEndpoint(1)), vapidPublic); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.registerPush(asAccount("p2"), "p2", pushRequest(t, pushEndpoint(1)), vapidPublic); err != nil {
		t.Fatal(err)
	}

	if pushRows(t, e, "p1") != 0 || pushRows(t, e, "p2") != 1 {
		t.Fatalf("rows p1=%d p2=%d, want the endpoint to belong to p2 only", pushRows(t, e, "p1"), pushRows(t, e, "p2"))
	}
	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM push_subscriptions`); n != 1 {
		t.Fatalf("rows = %d, want one row for the endpoint", n)
	}
	if logs := pushActivities(t, e, "p2@example.test"); len(logs) != 1 || logs[0] != "Mengaktifkan notifikasi perangkat" {
		t.Fatalf("new owner activity = %q, want the register text", logs)
	}
	if logs := pushActivities(t, e, "p1@example.test"); len(logs) != 1 {
		t.Fatalf("old owner activity = %q, want only its own first register: the move adds no row for it", logs)
	}
}

// AC59, BR39: the first new endpoint above the cap answers PUSH_DEVICE_LIMIT. An own repeat still succeeds at the cap.
func TestRegisterPushSubscriptionRefusesADeviceAboveTheCap(t *testing.T) { // AC59
	e := newEnv(t)
	e.account("p1")
	e.account("p2")
	svc := newService(e.d)
	for i := 1; i <= maxPushDevices; i++ {
		if _, err := svc.registerPush(asAccount("p1"), "p1", pushRequest(t, pushEndpoint(i)), vapidPublic); err != nil {
			t.Fatalf("device %d: %v", i, err)
		}
	}

	_, err := svc.registerPush(asAccount("p1"), "p1", pushRequest(t, pushEndpoint(maxPushDevices+1)), vapidPublic)

	wantPushError(t, err, 422, "PUSH_DEVICE_LIMIT")
	if got := pushRows(t, e, "p1"); got != maxPushDevices {
		t.Fatalf("rows = %d, want %d: the refused device stores nothing", got, maxPushDevices)
	}
	if _, err := svc.registerPush(asAccount("p1"), "p1", pushRequest(t, pushEndpoint(1)), vapidPublic); err != nil {
		t.Fatalf("an own repeat at the cap must succeed: %v", err)
	}
	// An endpoint that another account owns counts as new for the caller: taking it at the cap is refused too.
	if _, err := svc.registerPush(asAccount("p2"), "p2", pushRequest(t, pushEndpoint(50)), vapidPublic); err != nil {
		t.Fatal(err)
	}
	_, err = svc.registerPush(asAccount("p1"), "p1", pushRequest(t, pushEndpoint(50)), vapidPublic)
	wantPushError(t, err, 422, "PUSH_DEVICE_LIMIT")
	if pushRows(t, e, "p2") != 1 {
		t.Fatal("a refused takeover must leave the endpoint with its owner")
	}
}

// AC59, T07, D14: 20 parallel registrations of one endpoint more than the cap leave exactly the cap in rows. The
// count and the insert run under the advisory lock of the account, so no pair of requests both see room for the last slot.
func TestRegisterPushSubscriptionParallelRegistrationsKeepTheCap(t *testing.T) { // AC59, T07
	e := newEnv(t)
	e.account("p1")
	svc := newService(e.d)
	requests := make([]contract.RequestPushSubscription, 20)
	for i := range requests {
		requests[i] = pushRequest(t, pushEndpoint(i%(maxPushDevices+1)))
	}
	errs := make([]error, len(requests))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range requests {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, errs[i] = svc.registerPush(asAccount("p1"), "p1", requests[i], vapidPublic)
		}()
	}

	close(start)
	wg.Wait()

	if n := pushRows(t, e, "p1"); n != maxPushDevices {
		t.Fatalf("rows = %d, want exactly %d", n, maxPushDevices)
	}
	for i, err := range errs {
		if err != nil {
			wantPushError(t, err, 422, "PUSH_DEVICE_LIMIT")
			_ = i
		}
	}
}

// T07: a held-lock race. The register waits on the advisory lock of the account while another
// transaction holds it, and runs after that transaction ends. This proves the lock, not luck.
func TestRegisterPushSubscriptionWaitsOnTheAccountLock(t *testing.T) { // AC59, T07
	e := newEnv(t)
	e.account("p1")
	svc := newService(e.d)
	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7302002, hashtext($1::text))`, "p1"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := svc.registerPush(asAccount("p1"), "p1", pushRequest(t, pushEndpoint(1)), vapidPublic)
		done <- err
	}()

	deadline := time.Now().Add(5 * time.Second)
	for {
		waiting := scanOne[int](t, e.pool, `SELECT count(*)::int FROM pg_locks WHERE locktype = 'advisory' AND NOT granted`)
		if waiting > 0 {
			break
		}
		if time.Now().After(deadline) {
			_ = tx.Rollback(ctx)
			t.Fatal("the register never waited on the advisory lock of the account")
		}
		time.Sleep(20 * time.Millisecond)
	}
	select {
	case err := <-done:
		_ = tx.Rollback(ctx)
		t.Fatalf("the register finished (%v) while the account lock was held", err)
	case <-time.After(200 * time.Millisecond):
	}
	if n := pushRows(t, e, "p1"); n != 0 {
		t.Fatalf("rows = %d while the lock is held, want 0", n)
	}

	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if n := pushRows(t, e, "p1"); n != 1 {
		t.Fatalf("rows = %d after the lock is released, want 1", n)
	}
}

// S05, BR48: the status reads an own row only and its answer holds no endpoint and no key.
func TestPushSubscriptionStatusIsOwnRowOnly(t *testing.T) {
	e := newEnv(t)
	e.account("p1")
	e.account("p2")
	svc := newService(e.d)
	req := pushRequest(t, pushEndpoint(1))
	if _, err := svc.registerPush(asAccount("p1"), "p1", req, vapidPublic); err != nil {
		t.Fatal(err)
	}
	hash := endpointHash(req.Endpoint)

	got, err := svc.pushStatus(asAccount("p1"), "p1", hash)
	if err != nil {
		t.Fatal(err)
	}

	if got.EndpointHash != hash || time.Time(got.CreatedAt).IsZero() {
		t.Fatalf("status = %+v, want the hash and created_at", got)
	}
	raw, _ := json.Marshal(got)
	if strings.Contains(string(raw), "push.example.test") || strings.Contains(string(raw), req.Keys.P256dh) || strings.Contains(string(raw), req.Keys.Auth) {
		t.Fatalf("status %s carries the endpoint or a key (BR48)", raw)
	}
	_, err = svc.pushStatus(asAccount("p2"), "p2", hash)
	wantPushError(t, err, 404, "NOT_FOUND")
	_, err = svc.pushStatus(asAccount("p1"), "p1", endpointHash("https://push.example.test/none"))
	wantPushError(t, err, 404, "NOT_FOUND")
}

// AC68, BR45: a delete removes the own row and writes one activity row. Another account's hash is a
// 404 and the row stays. A second delete is a 404.
func TestDeletePushSubscriptionIsOwnRowOnly(t *testing.T) { // AC68
	e := newEnv(t)
	e.account("p1")
	e.account("p2")
	svc := newService(e.d)
	req := pushRequest(t, pushEndpoint(1))
	if _, err := svc.registerPush(asAccount("p1"), "p1", req, vapidPublic); err != nil {
		t.Fatal(err)
	}
	hash := endpointHash(req.Endpoint)

	_, err := svc.deletePush(asAccount("p2"), "p2", hash)
	wantPushError(t, err, 404, "NOT_FOUND")
	if pushRows(t, e, "p1") != 1 {
		t.Fatal("another account's delete must leave the row")
	}
	if logs := pushActivities(t, e, "p2@example.test"); len(logs) != 0 {
		t.Fatalf("a refused delete wrote activity %q", logs)
	}

	got, err := svc.deletePush(asAccount("p1"), "p1", hash)
	if err != nil {
		t.Fatal(err)
	}
	if got.EndpointHash != hash || pushRows(t, e, "p1") != 0 {
		t.Fatalf("delete = %+v, rows = %d, want the hash back and no row", got, pushRows(t, e, "p1"))
	}
	logs := pushActivities(t, e, "p1@example.test")
	if len(logs) != 2 || logs[0] != "Mematikan notifikasi perangkat" || logs[1] != "Mengaktifkan notifikasi perangkat" {
		t.Fatalf("activity rows = %q, want the turn-off text and the first register text", logs)
	}
	_, err = svc.deletePush(asAccount("p1"), "p1", hash)
	wantPushError(t, err, 404, "NOT_FOUND")
}

// AC72, D11: deleting an account removes its subscriptions by the cascade and leaves the others.
func TestDeletingAnAccountRemovesItsPushSubscriptions(t *testing.T) { // AC72
	e := newEnv(t)
	e.account("p1")
	e.account("p2")
	svc := newService(e.d)
	for base, id := range map[int]string{100: "p1", 200: "p2"} {
		for i := 0; i < 2; i++ {
			if _, err := svc.registerPush(asAccount(id), id, pushRequest(t, pushEndpoint(base+i)), vapidPublic); err != nil {
				t.Fatal(err)
			}
		}
	}

	mustExec(t, e.pool, `DELETE FROM accounts WHERE id = 'p1'`)

	if pushRows(t, e, "p1") != 0 || pushRows(t, e, "p2") != 2 {
		t.Fatalf("rows p1=%d p2=%d, want 0 and 2", pushRows(t, e, "p1"), pushRows(t, e, "p2"))
	}
}
