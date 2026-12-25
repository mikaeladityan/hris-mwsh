package attendance

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/devicesession"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
)

// UploadPaths are the routes with a multipart body above the default body limit of the process (internal/app).
func UploadPaths() []string {
	return []string{basePath + "/me/clock-in", basePath + "/me/clock-out"}
}

func (h handler) createChallenge(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	out, err := h.svc.issueChallenge(r.Context(), user)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusCreated, out)
	return nil
}

func (h handler) clockIn(w http.ResponseWriter, r *http.Request) error {
	return h.punch(w, r, contract.AttendancePunchKindCLOCKIN)
}

func (h handler) clockOut(w http.ResponseWriter, r *http.Request) error {
	return h.punch(w, r, contract.AttendancePunchKindCLOCKOUT)
}

// punch reads the multipart form of a Clock In or a Clock Out. The request validator already checked the field names,
// the types, and the bounds, and refused an unknown field (BR46). This code checks the photo and builds the input. It
// reads no time, no employee id, no zone result, and no flag from the client (BR2, BR5, BR35). The user agent is the
// browser's from X-Client-User-Agent, like a session (devicesession.DeviceFrom); the header User-Agent is the BFF's.
func (h handler) punch(w http.ResponseWriter, r *http.Request, kind contract.AttendancePunchKind) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	if err := r.ParseMultipartForm(punchBodyLimit); err != nil { //nolint:gosec // the BodyLimit middleware of the route caps the body first
		var appErr *httpx.AppError
		if errors.As(err, &appErr) {
			return appErr
		}
		return errValidation("form", "Form absen tidak dapat dibaca")
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()

	photo, err := readSelfie(r)
	if err != nil {
		return err
	}
	in := punchInput{kind: kind, user: user, photo: photo, userAgent: devicesession.DeviceFrom(r).UserAgent, ip: middleware.ClientIPFrom(r.Context())}
	form := r.MultipartForm.Value
	field := func(name string) string {
		if v := form[name]; len(v) > 0 {
			return v[0]
		}
		return ""
	}
	in.challenge, in.deviceID, in.key, in.note = field("challenge"), field("device_id"), strings.ToLower(field("idempotency_key")), field("note")
	if in.lat, err = parseFloatField(field("latitude"), "latitude"); err != nil {
		return err
	}
	if in.lng, err = parseFloatField(field("longitude"), "longitude"); err != nil {
		return err
	}
	if in.accuracy, err = parseFloatField(field("accuracy_m"), "accuracy_m"); err != nil {
		return err
	}
	if in.positionAt, err = time.Parse(time.RFC3339, field("position_at")); err != nil {
		return errValidation("position_at", "Waktu posisi tidak valid", "position_at")
	}

	view, replayed, err := h.svc.punch(r.Context(), in)
	if err != nil {
		return err
	}
	status := http.StatusCreated
	if replayed {
		status = http.StatusOK
	}
	httpx.WriteSuccess(w, status, view)
	return nil
}

func parseFloatField(raw, name string) (float64, error) {
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, errValidation("number", "Angka tidak valid", name)
	}
	return v, nil
}

// readSelfie reads the file "photo": at most photoMaxBytes (413 above), and a type by its first bytes (S07, AB6).
func readSelfie(r *http.Request) (selfie, error) {
	files := r.MultipartForm.File["photo"]
	if len(files) == 0 {
		return selfie{}, errValidation("photo_required", "Foto wajib diisi", "photo")
	}
	fh := files[0]
	if fh.Size > photoMaxBytes {
		return selfie{}, domainError(CodePayloadTooLarge, "Foto lebih dari 2 MiB")
	}
	f, err := fh.Open()
	if err != nil {
		return selfie{}, errValidation("photo_required", "Foto tidak dapat dibaca", "photo")
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, photoMaxBytes+1))
	if err != nil || len(data) > photoMaxBytes {
		return selfie{}, domainError(CodePayloadTooLarge, "Foto lebih dari 2 MiB")
	}
	return checkSelfie(data)
}
