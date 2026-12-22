package me

import (
	"bytes"
	"net/http"
	"strings"
	"testing"
)

// Ported from src/test/me/me.route.test.ts and me.service.test.ts (uploadPhoto, deletePhoto).
// Limits: body 6 MiB (413 PAYLOAD_TOO_LARGE), image 5 MiB (413 IMAGE_TOO_LARGE), JPEG, PNG, WebP (422).
// The Go API also reads the real type from the first bytes: a mismatch is 422.

const photoPath = "/api/app/me/photo"

func photoOf(e *env, id string) (key string, ok bool) {
	var photo *string
	e.t.Helper()
	photo = scanOne[*string](e.t, e.pool, `SELECT photo FROM users WHERE account_id = $1`, id)
	if photo == nil {
		return "", false
	}
	return *photo, true
}

func TestUploadPhotoStoresTheImageAndAnswersASignedURL(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	png := pngBytes(t)

	rec := e.upload(e.token("a1"), photoPath, filePart("avatar.png", "image/png", png))

	wantStatus(t, rec, 200)
	url := get[string](t, objectOf(t, rec), "photo")
	key, ok := photoOf(e, "a1")
	if !ok || !strings.HasPrefix(key, "accounts/a1/") || !strings.HasSuffix(key, ".webp") {
		t.Fatalf("stored key = %q, want accounts/a1/<uuid>.webp", key)
	}
	if url != "https://cdn.example.com/"+key+"?ttl=3600" {
		t.Fatalf("photo url = %q, want the signed URL of %q", url, key)
	}
	putKey, body, contentType := e.store.lastPut()
	if putKey != key || contentType != "image/webp" || !bytes.HasPrefix(body, []byte("RIFF")) || !bytes.Equal(body[8:12], []byte("WEBP")) {
		t.Fatalf("stored object: key=%q type=%q, want %q image/webp with WebP bytes", putKey, contentType, key)
	}
	e.wantActivity("a1@example.test", "UPDATE", "Updated profile photo")
}

func TestUploadPhotoAcceptsJPEGAndWebP(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	tok := e.token("a1")

	wantStatus(t, e.upload(tok, photoPath, filePart("a.jpg", "image/jpeg", jpegBytes(t))), 200)
	wantStatus(t, e.upload(tok, photoPath, filePart("a.webp", "image/webp", realWebP(t))), 200)
}

func TestUploadPhotoDeletesTheOldObjectWhenReplacing(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	mustExec(t, e.pool, `UPDATE users SET photo = 'accounts/a1/old.webp' WHERE account_id = 'a1'`)

	wantStatus(t, e.upload(e.token("a1"), photoPath, filePart("a.png", "image/png", pngBytes(t))), 200)

	if got := e.store.deleted(); len(got) != 1 || got[0] != "accounts/a1/old.webp" {
		t.Fatalf("deleted = %v, want the old key", got)
	}
}

// AC6: the old object of a photo stored as JPEG is deleted after the new WebP object is stored.
func TestUploadPhotoAC6ReplacesAnOldJPEGObjectWithAWebPObject(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	mustExec(t, e.pool, `UPDATE users SET photo = 'accounts/a1/old.jpg' WHERE account_id = 'a1'`)

	wantStatus(t, e.upload(e.token("a1"), photoPath, filePart("a.png", "image/png", pngBytes(t))), 200)

	key, _ := photoOf(e, "a1")
	if !strings.HasSuffix(key, ".webp") {
		t.Fatalf("new key = %q, want a .webp key", key)
	}
	if got := e.store.deleted(); len(got) != 1 || got[0] != "accounts/a1/old.jpg" {
		t.Fatalf("deleted = %v, want only the old .jpg key", got)
	}
}

// AC5, AC13: an account whose photo key ends in `.jpg` and whose active signature key ends in `.png`
// still reads both as presigned URLs. The read stores nothing and deletes nothing: the old objects stay.
func TestProfileAndSignatureAC5AC13OldJPEGAndPNGObjectsStillPresign(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	tok := e.token("a1")
	mustExec(t, e.pool, `UPDATE users SET photo = 'accounts/a1/old.jpg' WHERE account_id = 'a1'`)
	mustExec(t, e.pool, `INSERT INTO user_signatures (id, user_id, file_key) VALUES ('0b6f6f0e-6d3c-4a52-9c0e-5d1f2a7c9b11', 'u-a1', 'signatures/a1/old.png')`)

	profile := objectOf(t, e.as(tok, http.MethodGet, "/api/app/me", nil))
	signature := objectOf(t, e.as(tok, http.MethodGet, signaturePath, nil))

	if got := get[string](t, get[map[string]any](t, profile, "profile"), "photo"); got != "https://cdn.example.com/accounts/a1/old.jpg?ttl=3600" {
		t.Fatalf("photo url = %q, want the signed URL of the .jpg key", got)
	}
	if got := get[string](t, signature, "url"); got != "https://cdn.example.com/signatures/a1/old.png?ttl=3600" {
		t.Fatalf("signature url = %q, want the signed URL of the .png key", got)
	}
	if e.store.putCount() != 0 || len(e.store.deleted()) != 0 {
		t.Fatalf("a read changed the storage: puts=%d deletes=%v", e.store.putCount(), e.store.deleted())
	}
}

func TestUploadPhotoStillAnswers200WhenTheOldObjectCannotBeDeleted(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	mustExec(t, e.pool, `UPDATE users SET photo = 'accounts/a1/old.webp' WHERE account_id = 'a1'`)
	e.store.deleteErr = errBoom

	wantStatus(t, e.upload(e.token("a1"), photoPath, filePart("a.png", "image/png", pngBytes(t))), 200)
}

func TestUploadPhotoStorageFailureAnswers502AndKeepsTheOldPhoto(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	mustExec(t, e.pool, `UPDATE users SET photo = 'accounts/a1/old.webp' WHERE account_id = 'a1'`)
	e.store.putErr = errBoom

	rec := e.upload(e.token("a1"), photoPath, filePart("a.png", "image/png", pngBytes(t)))

	wantError(t, rec, 502, "StorageError", "S3_UPLOAD_ERROR")
	if key, _ := photoOf(e, "a1"); key != "accounts/a1/old.webp" {
		t.Fatalf("photo = %q, want the old key", key)
	}
	if len(e.activities()) != 0 {
		t.Fatalf("a failed upload wrote an activity entry")
	}
}

func TestUploadPhotoRefusesABadFileWith422AndStoresNothing(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	tok := e.token("a1")
	cases := map[string][]part{
		"no file field":                 {{field: "other", data: []byte("value")}},
		"the field is text, not a file": {{field: "file", data: []byte("not-a-file")}},
		"unsupported type (pdf)":        {filePart("doc.pdf", "application/pdf", []byte("%PDF-1.4"))},
		"unsupported type (gif)":        {filePart("a.gif", "image/gif", []byte("GIF89a\x01\x00\x01\x00"))},
		"text declared as jpeg":         {filePart("avatar.jpg", "image/jpeg", []byte("fake-img"))},
		"GIF content declared as png":   {filePart("a.png", "image/png", []byte("GIF89a\x01\x00\x01\x00"))},
		"PNG content declared as jpeg":  {filePart("a.jpg", "image/jpeg", pngBytes(t))},
		"empty file":                    {filePart("a.png", "image/png", nil)},
		"no declared type":              {filePart("a.png", "", pngBytes(t))},
		"octet-stream declared":         {filePart("a.png", "application/octet-stream", pngBytes(t))},
	}
	for name, parts := range cases {
		rec := e.upload(tok, photoPath, parts...)
		if rec.Code != 422 {
			t.Errorf("%s: status = %d, want 422: %s", name, rec.Code, rec.Body.String())
		}
	}
	if e.store.putCount() != 0 {
		t.Fatalf("a refused upload reached the storage")
	}
}

func TestUploadPhotoRefusesAnImageOver5MiBWith413(t *testing.T) {
	e := newEnv(t)
	e.account("a1")

	rec := e.upload(e.token("a1"), photoPath, filePart("big.png", "image/png", sized(pngBytes(t), 5*mib+1)))

	wantError(t, rec, 413, "AppError", "IMAGE_TOO_LARGE")
	if e.store.putCount() != 0 {
		t.Fatalf("an oversized image reached the storage")
	}
}

func TestUploadPhotoAcceptsAnImageOfExactly5MiB(t *testing.T) {
	e := newEnv(t)
	e.account("a1")

	wantStatus(t, e.upload(e.token("a1"), photoPath, filePart("big.png", "image/png", sized(pngBytes(t), 5*mib))), 200)
}

func TestUploadPhotoRefusesABodyOver6MiBBeforeParsingIt(t *testing.T) {
	e := newEnv(t)
	e.account("a1")

	rec := e.upload(e.token("a1"), photoPath, filePart("oversized.jpg", "image/jpeg", sized(jpegBytes(t), 6*mib)))

	wantError(t, rec, 413, "PayloadTooLargeError", "PAYLOAD_TOO_LARGE")
}

func TestUploadPhotoNeedsAToken(t *testing.T) {
	e := newEnv(t)
	e.account("a1")

	wantError(t, e.upload("", photoPath, filePart("a.png", "image/png", pngBytes(t))), 401, "UnauthorizedError", "")
}

func TestDeletePhotoClearsTheKeyAndDeletesTheObject(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	mustExec(t, e.pool, `UPDATE users SET photo = 'accounts/a1/del.webp' WHERE account_id = 'a1'`)

	rec := e.as(e.token("a1"), http.MethodDelete, photoPath, nil)

	wantStatus(t, rec, 200)
	if got := objectOf(t, rec); got["ok"] != true {
		t.Fatalf("data = %v, want ok true", got)
	}
	if _, ok := photoOf(e, "a1"); ok {
		t.Fatal("the photo key is still set")
	}
	if got := e.store.deleted(); len(got) != 1 || got[0] != "accounts/a1/del.webp" {
		t.Fatalf("deleted = %v", got)
	}
	e.wantActivity("a1@example.test", "DELETE", "Deleted profile photo")
}

func TestDeletePhotoAnswers200WhenThereIsNoPhoto(t *testing.T) {
	e := newEnv(t)
	e.account("a1")

	wantStatus(t, e.as(e.token("a1"), http.MethodDelete, photoPath, nil), 200)

	if got := e.store.deleted(); len(got) != 0 {
		t.Fatalf("deleted = %v, want no call", got)
	}
}

func TestDeletePhotoTouchesOnlyTheTokenAccount(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	e.account("b1")
	mustExec(t, e.pool, `UPDATE users SET photo = 'accounts/b1/keep.webp' WHERE account_id = 'b1'`)

	wantStatus(t, e.as(e.token("a1"), http.MethodDelete, photoPath, nil), 200)

	if key, _ := photoOf(e, "b1"); key != "accounts/b1/keep.webp" {
		t.Fatalf("the photo of another account changed: %q", key)
	}
}
