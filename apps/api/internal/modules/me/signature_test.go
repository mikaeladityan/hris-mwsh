package me

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// Ported from src/test/me/signature/signature.route.test.ts and signature.service.test.ts.
// Limits: body 3 MiB (413 PAYLOAD_TOO_LARGE), image 2 MiB (413 IMAGE_TOO_LARGE), JPEG, PNG, WebP (422).
// The database keeps one active row per user (partial unique index); the S3 object of a replaced
// signature stays.

const signaturePath = "/api/app/me/signature"

func uploadSignature(e *env, tok string, parts ...part) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.upload(tok, signaturePath, parts...)
}

func pngPart(t testing.TB) part { return filePart("ttd.png", "image/png", pngBytes(t)) }

func signatureRows(e *env, accountID string) int {
	e.t.Helper()
	return scanOne[int](e.t, e.pool, `SELECT count(*)::int FROM user_signatures WHERE user_id = 'u-'||$1::text`, accountID)
}

func activeSignatureRows(e *env, accountID string) int {
	e.t.Helper()
	return scanOne[int](e.t, e.pool, `SELECT count(*)::int FROM user_signatures WHERE user_id = 'u-'||$1::text AND deactivated_at IS NULL`, accountID)
}

func TestSignatureRoutesNeedAToken(t *testing.T) {
	e := newEnv(t)
	e.account("a1")

	wantError(t, e.do(http.MethodGet, signaturePath, nil), 401, "UnauthorizedError", "")
	wantError(t, e.upload("", signaturePath, pngPart(t)), 401, "UnauthorizedError", "")
	wantError(t, e.do(http.MethodDelete, signaturePath, nil), 401, "UnauthorizedError", "")
}

func TestGetSignatureIsNullWhenThereIsNoActiveSignature(t *testing.T) {
	e := newEnv(t)
	e.account("a1")

	rec := e.as(e.token("a1"), http.MethodGet, signaturePath, nil)

	wantStatus(t, rec, 200)
	if data := dataOf(t, rec); data != nil {
		t.Fatalf("data = %v, want null", data)
	}
}

func TestUploadSignatureStoresTheObjectAndCreatesOneActiveRow(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	tok := e.token("a1")
	png := pngBytes(t)

	rec := uploadSignature(e, tok, filePart("ttd.png", "image/png", png))

	wantStatus(t, rec, 201)
	data := objectOf(t, rec)
	key, body, contentType := e.store.lastPut()
	if !strings.HasPrefix(key, "signatures/a1/") || !strings.HasSuffix(key, ".webp") || contentType != "image/webp" || !bytes.HasPrefix(body, []byte("RIFF")) || !bytes.Equal(body[8:12], []byte("WEBP")) {
		t.Fatalf("stored object: key=%q type=%q, want a .webp key, image/webp, and WebP bytes", key, contentType)
	}
	if data["url"] != "https://cdn.example.com/"+key+"?ttl=3600" || data["id"] == "" || data["created_at"] == "" {
		t.Fatalf("data = %v", data)
	}
	if signatureRows(e, "a1") != 1 || activeSignatureRows(e, "a1") != 1 {
		t.Fatal("want one row, active")
	}
	got := objectOf(t, e.as(tok, http.MethodGet, signaturePath, nil))
	if got["id"] != data["id"] || got["url"] != data["url"] {
		t.Fatalf("GET = %v, want the uploaded signature %v", got, data)
	}
	e.wantActivity("a1@example.test", "UPDATE", "Uploaded signature")
}

func TestSecondUploadDeactivatesTheOldRowKeepsItAndNeverDeletesItsObject(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	tok := e.token("a1")
	first := objectOf(t, uploadSignature(e, tok, pngPart(t)))
	second := objectOf(t, uploadSignature(e, tok, pngPart(t)))

	if signatureRows(e, "a1") != 2 || activeSignatureRows(e, "a1") != 1 {
		t.Fatal("want two rows, one active")
	}
	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM user_signatures WHERE id = $1 AND deactivated_at IS NOT NULL`, first["id"]); n != 1 {
		t.Fatal("the first row is not deactivated")
	}
	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM user_signatures WHERE id = $1 AND deactivated_at IS NULL`, second["id"]); n != 1 {
		t.Fatal("the second row is not active")
	}
	if got := e.store.deleted(); len(got) != 0 {
		t.Fatalf("deleted = %v, want no object deleted", got)
	}
}

func TestUploadSignatureRefusesABadFileWith422AndStoresNothing(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	tok := e.token("a1")
	cases := map[string][]part{
		"no file field":                 {{field: "other", data: []byte("v")}},
		"the field is text, not a file": {{field: "file", data: []byte("not-a-file")}},
		"non-image content named .png":  {filePart("ttd.png", "image/png", []byte("not an image at all"))},
		"unsupported type (gif)":        {filePart("ttd.gif", "image/gif", sized([]byte("GIF89a"), 16))},
		"GIF content renamed .png":      {filePart("ttd.png", "image/png", []byte("GIF89a\x01\x00\x01\x00"))},
		"PNG content declared as jpeg":  {filePart("ttd.jpg", "image/jpeg", pngBytes(t))},
	}
	for name, parts := range cases {
		if rec := uploadSignature(e, tok, parts...); rec.Code != 422 {
			t.Errorf("%s: status = %d, want 422: %s", name, rec.Code, rec.Body.String())
		}
	}
	if e.store.putCount() != 0 || signatureRows(e, "a1") != 0 {
		t.Fatal("a refused upload stored something")
	}
}

func TestUploadSignatureRefusesACorruptImageWith500AndStoresNothing(t *testing.T) {
	e := newEnv(t)
	e.account("a1")

	rec := uploadSignature(e, e.token("a1"), filePart("ttd.png", "image/png", []byte("\x89PNG\r\n\x1a\ngarbage")))

	wantError(t, rec, 500, "ImageProcessError", "IMAGE_PROCESS_ERROR")
	if e.store.putCount() != 0 || signatureRows(e, "a1") != 0 {
		t.Fatal("a corrupt image stored something")
	}
}

func TestUploadSignatureRefusesAFileOver2MiBWith413(t *testing.T) {
	e := newEnv(t)
	e.account("a1")

	rec := uploadSignature(e, e.token("a1"), filePart("ttd.png", "image/png", sized(pngBytes(t), 2*mib+1)))

	wantError(t, rec, 413, "AppError", "IMAGE_TOO_LARGE")
	if e.store.putCount() != 0 {
		t.Fatal("an oversized file reached the storage")
	}
}

func TestUploadSignatureAcceptsAFileOfExactly2MiB(t *testing.T) {
	e := newEnv(t)
	e.account("a1")

	wantStatus(t, uploadSignature(e, e.token("a1"), filePart("ttd.png", "image/png", sized(pngBytes(t), 2*mib))), 201)
}

func TestUploadSignatureRefusesABodyOver3MiBWith413(t *testing.T) {
	e := newEnv(t)
	e.account("a1")

	rec := uploadSignature(e, e.token("a1"), filePart("ttd.png", "image/png", sized(pngBytes(t), 3*mib+1)))

	wantError(t, rec, 413, "PayloadTooLargeError", "PAYLOAD_TOO_LARGE")
}

func TestRefusedUploadsKeepTheExistingActiveSignature(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	tok := e.token("a1")
	existing := objectOf(t, uploadSignature(e, tok, pngPart(t)))
	puts := e.store.putCount()

	for name, rec := range map[string]*httptest.ResponseRecorder{
		"unsupported type": uploadSignature(e, tok, filePart("t.gif", "image/gif", []byte("GIF89a"))),
		"over 2 MiB":       uploadSignature(e, tok, filePart("t.png", "image/png", sized(pngBytes(t), 2*mib+1))),
		"fake image":       uploadSignature(e, tok, filePart("t.png", "image/png", []byte("not an image at all"))),
	} {
		if rec.Code < 400 {
			t.Errorf("%s: status = %d", name, rec.Code)
		}
	}

	if e.store.putCount() != puts {
		t.Fatal("a refused upload reached the storage")
	}
	if signatureRows(e, "a1") != 1 || objectOf(t, e.as(tok, http.MethodGet, signaturePath, nil))["id"] != existing["id"] {
		t.Fatal("the existing signature changed")
	}
}

func TestStorageFailureKeepsTheExistingSignatureAndAnswers502(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	tok := e.token("a1")
	existing := objectOf(t, uploadSignature(e, tok, pngPart(t)))
	e.store.putErr = errBoom

	rec := uploadSignature(e, tok, pngPart(t))

	wantError(t, rec, 502, "StorageError", "S3_UPLOAD_ERROR")
	if signatureRows(e, "a1") != 1 || objectOf(t, e.as(tok, http.MethodGet, signaturePath, nil))["id"] != existing["id"] {
		t.Fatal("the existing signature changed")
	}
}

// A real database error inside the transaction: file_key is VARCHAR(255), so a 300-character key fails the
// INSERT after the deactivation. The rollback restores the old row, and only the new object is removed.
func TestTransactionFailureRollsBackAndRemovesOnlyTheNewObject(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	tok := e.token("a1")
	existing := objectOf(t, uploadSignature(e, tok, pngPart(t)))
	tooLong := "signatures/a1/" + strings.Repeat("x", 300) + ".png"
	restore := newKey
	newKey = func(_, _, _ string) string { return tooLong }
	t.Cleanup(func() { newKey = restore })

	rec := uploadSignature(e, tok, pngPart(t))

	if rec.Code < 500 {
		t.Fatalf("status = %d, want a server error: %s", rec.Code, rec.Body.String())
	}
	if got := e.store.deleted(); len(got) != 1 || got[0] != tooLong {
		t.Fatalf("deleted = %v, want only the new object", got)
	}
	if signatureRows(e, "a1") != 1 || activeSignatureRows(e, "a1") != 1 || objectOf(t, e.as(tok, http.MethodGet, signaturePath, nil))["id"] != existing["id"] {
		t.Fatal("the rollback did not restore the old signature")
	}
}

func TestConcurrentUploadsLeaveOneActiveRowAndTheLosersGet409(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	tok := e.token("a1")

	var wg sync.WaitGroup
	recs := make([]*httptest.ResponseRecorder, 3)
	for i := range recs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			recs[i] = uploadSignature(e, tok, pngPart(t))
		}()
	}
	wg.Wait()

	created := 0
	for _, rec := range recs {
		switch rec.Code {
		case 201:
			created++
		case 409:
			wantError(t, rec, 409, "ConflictError", "SIGNATURE_UPLOAD_CONFLICT")
		default:
			t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
		}
	}
	if created == 0 || activeSignatureRows(e, "a1") != 1 {
		t.Fatalf("created = %d, active rows = %d, want at least one 201 and exactly one active row", created, activeSignatureRows(e, "a1"))
	}
}

func TestPresignFailureAfterCommitKeepsTheRowAndItsObject(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	e.store.presignErr = errBoom

	rec := uploadSignature(e, e.token("a1"), pngPart(t))

	wantError(t, rec, 502, "StorageError", "S3_PRESIGN_ERROR")
	if activeSignatureRows(e, "a1") != 1 {
		t.Fatal("the committed row is gone")
	}
	if got := e.store.deleted(); len(got) != 0 {
		t.Fatalf("deleted = %v, want the committed object kept", got)
	}
}

func TestDeleteSignatureDeactivatesAndKeepsRowAndObject(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	tok := e.token("a1")
	uploadSignature(e, tok, pngPart(t))

	rec := e.as(tok, http.MethodDelete, signaturePath, nil)

	wantStatus(t, rec, 200)
	if objectOf(t, rec)["ok"] != true {
		t.Fatalf("data = %v", objectOf(t, rec))
	}
	if data := dataOf(t, e.as(tok, http.MethodGet, signaturePath, nil)); data != nil {
		t.Fatalf("GET = %v, want null", data)
	}
	if signatureRows(e, "a1") != 1 || len(e.store.deleted()) != 0 {
		t.Fatal("the row or its object was removed")
	}
	e.activitiesEnd(t, "DELETE", "Deleted signature")
}

func TestDeleteSignatureIs404WhenThereIsNoActiveSignature(t *testing.T) {
	e := newEnv(t)
	e.account("a1")

	wantError(t, e.as(e.token("a1"), http.MethodDelete, signaturePath, nil), 404, "NotFoundError", "")
	if len(e.activities()) != 0 {
		t.Fatal("a 404 wrote an activity entry")
	}
}

// S05: another account never sees or deletes the signature.
func TestSignatureIsScopedToItsOwner(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	e.account("b1")
	uploadSignature(e, e.token("a1"), pngPart(t))

	if data := dataOf(t, e.as(e.token("b1"), http.MethodGet, signaturePath, nil)); data != nil {
		t.Fatalf("b1 reads %v, want null", data)
	}
	wantError(t, e.as(e.token("b1"), http.MethodDelete, signaturePath, nil), 404, "NotFoundError", "")
	if activeSignatureRows(e, "a1") != 1 {
		t.Fatal("the signature of a1 was deactivated by b1")
	}
}
