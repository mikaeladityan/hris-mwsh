package attendance_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	stdjpeg "image/jpeg"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strconv"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

var wib = time.FixedZone("WIB", 7*60*60)

const (
	insideLat    = -6.2
	insideLng    = 106.816666
	mobileAgent  = "Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 Chrome/126.0 Mobile Safari/537.36"
	desktopAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/126.0 Safari/537.36"
	workDay      = "2027-01-05"
)

// local parses "2027-01-05 09:00:00" as Jakarta time.
func local(t testing.TB, s string) time.Time {
	t.Helper()
	v, err := time.ParseInLocation("2006-01-02 15:04:05", s, wib)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// worker is an employee with an account and a token.
type worker struct {
	emp, acc, token string
}

func (e *env) worker() worker {
	e.t.Helper()
	emp, acc := e.employee(e.company)
	return worker{emp: emp, acc: acc, token: e.tokenOf(acc)}
}

// plan sets the planned work of a local date. Each period is {start, end} as local date and time. The first period gives
// the top-level fields, as the real reader does (types.go). It also adds the starts to the next-start list.
func (e *env) plan(date, mode string, periods ...[2]string) {
	e.t.Helper()
	day, err := time.Parse(time.DateOnly, date)
	if err != nil {
		e.t.Fatal(err)
	}
	var occ []plannedwork.Answer
	for i, p := range periods {
		start, end := local(e.t, p[0]), local(e.t, p[1])
		occ = append(occ, plannedwork.Answer{
			WorkDate: day, Status: plannedwork.StatusPlanned, Kind: plannedwork.KindFixed, TimeZone: "Asia/Jakarta",
			StartsAt: start.UTC(), EndsAt: end.UTC(), OccurrenceNo: i + 1, WorkMode: plannedwork.WorkMode(mode),
			AssignmentID: "asg-1", PatternVersionID: "pv-1", BreakMinutes: intPtr(45),
		})
		e.planned.starts = append(e.planned.starts, start)
	}
	first := occ[0]
	first.Occurrences = occ
	e.planned.answers[date] = first
}

func intPtr(n int) *int { return &n }

// geofence stores a live version of the location with one zone, from 2026-01-01 and open.
func (e *env) geofence(lat, lng float64, radius int) string {
	e.t.Helper()
	id := queryString(e.t, e.pool, `INSERT INTO attendance_geofence_versions (location_id, valid_from, created_by_account_id, updated_at)
		VALUES ($1, '2026-01-01', 'acc', now()) RETURNING id`, e.location)
	mustExec(e.t, e.pool, `INSERT INTO attendance_geofence_zones (version_id, name, latitude, longitude, radius_m) VALUES ($1, 'Gerbang', $2, $3, $4)`,
		id, lat, lng, radius)
	return id
}

// office is the common case: a WFO day 09:00 to 17:30 on 2027-01-05, a zone of 100 m, and the clock at 09:00:00.
func (e *env) office() worker {
	e.t.Helper()
	e.plan(workDay, "WFO", [2]string{"2027-01-05 09:00:00", "2027-01-05 17:30:00"})
	e.geofence(insideLat, insideLng, 100)
	e.setNow(local(e.t, "2027-01-05 09:00:00"))
	return e.worker()
}

// punchOpts is one multipart punch. A zero field takes the default of newPunch.
type punchOpts struct {
	token     string
	challenge string
	lat, lng  float64
	accuracy  float64
	position  time.Time
	device    string
	key       string
	note      string
	photo     []byte
	agent     string
	tz        *time.Location    // the zone of the position time in the form (the device zone)
	extra     map[string]string // extra form fields, for the refusal tests
}

// challengeKeys lists the stored challenges.
func (e *env) challengeKeys() []string {
	return e.redis.Keys(context.Background(), "attendance:challenge:*").Val()
}

func (e *env) newPunch(w worker) *punchOpts {
	e.seq++
	return &punchOpts{
		token: w.token, lat: insideLat, lng: insideLng, accuracy: 10, device: "device-" + w.acc + "-0123456789",
		key: newKey(1000 + e.seq), photo: jpeg(fmt.Sprintf("photo-%d", e.seq)), agent: mobileAgent,
	}
}

// jpeg is a real JPEG whose pixels come from the tail (four blocks, one color per four hash bytes), followed by the tail
// as trailing bytes. The decoder ignores the trailing bytes, so a long tail makes a big file (the 2 MiB test) and
// different tails give different pixels (the checksum tests). The stored object holds the pixels only (T12b).
func jpeg(tail string) []byte {
	sum := sha256.Sum256([]byte(tail))
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for i := 0; i < 4; i++ {
		c := color.RGBA{R: sum[i*3], G: sum[i*3+1], B: sum[i*3+2], A: 255}
		for y := (i / 2) * 8; y < (i/2)*8+8; y++ {
			for x := (i % 2) * 8; x < (i%2)*8+8; x++ {
				img.Set(x, y, c)
			}
		}
	}
	var buf bytes.Buffer
	if err := stdjpeg.Encode(&buf, img, &stdjpeg.Options{Quality: 100}); err != nil {
		panic(err)
	}
	return append(buf.Bytes(), []byte(tail)...)
}

func (e *env) challenge(token string) string {
	e.t.Helper()
	rec := e.do(http.MethodPost, apiBase+"/me/challenges", token, nil)
	wantStatus(e.t, rec, http.StatusCreated, "")
	var out struct {
		Challenge string `json:"challenge"`
	}
	data(e.t, rec, &out)
	return out.Challenge
}

// send posts the punch. With no challenge in the options it asks a fresh one first.
func (e *env) send(path string, o *punchOpts) *httptest.ResponseRecorder {
	e.t.Helper()
	if o.challenge == "" {
		o.challenge = e.challenge(o.token)
	}
	position := o.position
	if position.IsZero() {
		position = e.clock()
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fields := map[string]string{
		"challenge": o.challenge, "latitude": strconv.FormatFloat(o.lat, 'f', 6, 64), "longitude": strconv.FormatFloat(o.lng, 'f', 6, 64),
		"accuracy_m": strconv.FormatFloat(o.accuracy, 'f', 1, 64), "position_at": position.In(zoneOr(o.tz)).Format(time.RFC3339),
		"device_id": o.device, "idempotency_key": o.key,
	}
	if o.note != "" {
		fields["note"] = o.note
	}
	for k, v := range o.extra {
		fields[k] = v
	}
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			e.t.Fatal(err)
		}
	}
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="photo"; filename="selfie.jpg"`)
	h.Set("Content-Type", "image/jpeg")
	part, err := mw.CreatePart(h)
	if err != nil {
		e.t.Fatal(err)
	}
	_, _ = part.Write(o.photo)
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, path, &buf)
	req.Header.Set("Authorization", "Bearer "+o.token)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	// The BFF is the HTTP client: User-Agent is its own, and the browser agent travels in X-Client-User-Agent (OI3).
	req.Header.Set("User-Agent", "node")
	req.Header.Set(middleware.HeaderClientUserAgent, o.agent)
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func zoneOr(z *time.Location) *time.Location {
	if z == nil {
		return time.UTC
	}
	return z
}

func (e *env) clockIn(o *punchOpts) *httptest.ResponseRecorder {
	return e.send(apiBase+"/me/clock-in", o)
}
func (e *env) clockOut(o *punchOpts) *httptest.ResponseRecorder {
	return e.send(apiBase+"/me/clock-out", o)
}

// punchResult is the stored punch of the answer.
type punchResult struct {
	PunchID           string  `json:"punch_id"`
	RecordID          string  `json:"record_id"`
	Kind              string  `json:"kind"`
	OccurrenceNo      int     `json:"occurrence_no"`
	ServerAt          string  `json:"server_at"`
	LocalTime         *string `json:"local_time"`
	WorkMode          string  `json:"work_mode"`
	ZoneResult        string  `json:"zone_result"`
	DailyStatus       string  `json:"daily_status"`
	LateMinutes       int     `json:"late_minutes"`
	EarlyLeaveMinutes int     `json:"early_leave_minutes"`
	Replayed          bool    `json:"replayed"`
}

func (e *env) mustIn(o *punchOpts) punchResult {
	e.t.Helper()
	rec := e.clockIn(o)
	wantStatus(e.t, rec, http.StatusCreated, "")
	var out punchResult
	data(e.t, rec, &out)
	return out
}

func (e *env) mustOut(o *punchOpts) punchResult {
	e.t.Helper()
	rec := e.clockOut(o)
	wantStatus(e.t, rec, http.StatusCreated, "")
	var out punchResult
	data(e.t, rec, &out)
	return out
}

// flagsOf is the stored flags of the punch.
func (e *env) flagsOf(punchID string) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `SELECT array_to_string(flags, ',') FROM attendance_punches WHERE id = $1`, punchID)
}

func (e *env) punchCount() int {
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM attendance_punches`)
}

func (e *env) attemptCount(reason string) int {
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM attendance_attempts WHERE ($1 = '' OR reason::text = $1)`, reason)
}

// errBody is the error answer: the code and the message, for the tests that check the words.
func errBody(rec *httptest.ResponseRecorder) (code, message string, raw string) {
	var b struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &b)
	return b.Code, b.Message, rec.Body.String()
}

// noteRequiredZone reads details.zone_result of an error answer. present is false when the key is missing.
func noteRequiredZone(rec *httptest.ResponseRecorder) (zone string, present bool) {
	var b struct {
		Details map[string]any `json:"details"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &b)
	v, ok := b.Details["zone_result"]
	s, _ := v.(string)
	return s, ok
}
