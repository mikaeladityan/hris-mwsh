package attendance

import "time"

// The code invariants of the module (README → Code invariants, AC41). Each has a reason that is not a Settings value.
// A change is a code change with a review. This is the only file of the package that declares a number const: the
// archtest (internal/archtest/attendance_test.go) fails on a number const anywhere else.
const (
	// maxOccurrencesPerDate is the cap of the schedule reader (schedule BR62). The CHECK of `occurrence_no` equals it.
	maxOccurrencesPerDate = 3
	// nextWorkLookAheadDays is the horizon of the schedule reader for the next planned start (schedule BR22). A
	// second horizon would give two answers.
	nextWorkLookAheadDays = 14

	// challengeLife is the life of a punch challenge. HR has no reason to lengthen it, and a long life weakens replay
	// protection (BR36).
	challengeLife = 120 * time.Second
	// positionSkew is how far the position time may differ from the server time (BR36).
	positionSkew = 60 * time.Second

	// maxSpeedKmh is the speed above which IMPLAUSIBLE_TRAVEL is set. A fraud heuristic, not a business rule (BR32).
	maxSpeedKmh = 120

	// noteMinLength and noteMaxLength bound the mandatory note of a flagged punch. A form rule (BR48).
	noteMinLength = 10
	noteMaxLength = 500
	// reasonMinLength and reasonMaxLength bound the reason of a correction, an absence, and an exception (legacy §8.3).
	reasonMinLength = 10
	reasonMaxLength = 1000

	// attemptRetention is how long a refused-punch row stays. It holds no selfie and no GPS (BR41).
	attemptRetention = 90 * 24 * time.Hour
	// correctionAlertPerActorPerDay is the count of corrections of one actor in one local day that raises the alert.
	// A user-editable threshold would let an insider raise it (BR44).
	correctionAlertPerActorPerDay = 20
	// evidenceURLLife is the life of a presigned URL of a selfie. Security timing of evidence access (BR47).
	evidenceURLLife = 60 * time.Second

	// photoMaxBytes caps a selfie upload. Above it the answer is 413 (BR45).
	photoMaxBytes = 2 << 20
	// selfieMaxPixels caps the size of a decoded selfie. A small file can declare a huge image; the header is read
	// first and the decode never allocates more than this (about 100 MB of pixels) (T12b).
	selfieMaxPixels = 25_000_000
	// selfieJPEGQuality is the quality of the re-encoded selfie (T12b).
	selfieJPEGQuality = 90
	// punchRatePerMinute is the rate limit of the punch routes, one shared bucket per account (BR45).
	punchRatePerMinute = 20

	// radiusMinMeters and radiusMaxMeters bound the radius of a zone (BR11, legacy §6.1).
	radiusMinMeters = 1
	radiusMaxMeters = 10000
	// maxZonesPerVersion bounds a geofence version (BR11, legacy §6.1).
	maxZonesPerVersion = 100

	// statusJobEvery is the interval of the status rebuild job. An operational interval (BR19, legacy §7.6).
	statusJobEvery = 15 * time.Minute

	// dailyJobEvery is the interval of the daily jobs (retention of evidence, cleanup of attempts) (BR25, BR41).
	dailyJobEvery = 24 * time.Hour
	// notClockedInGrace is how long after the planned start a missing Clock In becomes NOT_CLOCKED_IN: AC23 gives 10:01 for
	// a 09:00 start and none at 10:00.
	notClockedInGrace = 60 * time.Minute
	// openPastEndAfter is how long after the planned end an open record shows OPEN_PAST_END (A10, a soft anomaly).
	openPastEndAfter = 2 * time.Hour
	// rebuildLookbackDays is how many local days, today included, the status job rebuilds (flow.md → Daily status).
	rebuildLookbackDays = 3
	// jobBatchSize bounds the employees and the punches of one step of a job. The rest waits for the next step (S22).
	jobBatchSize = 200
	// statusJobMaxAttempts and retentionJobMaxAttempts are the retry limits of the jobs (flow.md → Daily status and the job).
	statusJobMaxAttempts    = 3
	retentionJobMaxAttempts = 5
	// jobActorEmail names a job in the activity log when no account is behind the line.
	jobActorEmail = "system@system.local"

	// historyCapRows is the most rows that one filtered history may match, or the answer is 422 (BR28).
	historyCapRows = 2000
	// exportMaxDays is the longest range of a data pull (BR29).
	exportMaxDays = 366
	// exportMaxRows is the most rows of one data pull. The count runs first, and above it the answer is 422 FILTER_TOO_BROAD (S18).
	exportMaxRows = 50_000
	// exportRatePerMinute is the rate limit of the two export routes, one shared bucket per account (S15).
	exportRatePerMinute = 10
	// maxPageSize is the largest `take` of a list (api.md → List query).
	maxPageSize = 100
	// defaultPageSize is the `take` of a list that names none.
	defaultPageSize = 25
	// lookupDefaultTake is the `take` of the employee picker that names none (the spec default).
	lookupDefaultTake = 20
	// lookupMaxTake is the largest `take` of the employee picker (api.md).
	lookupMaxTake = 50

	// earthRadiusMeters is the mean Earth radius (IUGG) of the haversine distance. The distance is computed in Go, with no
	// PostGIS (BR11).
	earthRadiusMeters = 6371008.8
	// distanceStepsPerMeter makes the zone test compare at millimeter precision, so a float error of 1e-9 m on a point that
	// lies exactly on the radius does not flip the result (AC8).
	distanceStepsPerMeter = 1000

	// punchRateWindow is the window of the punch rate limit (BR45): punchRatePerMinute requests in this window.
	punchRateWindow = time.Minute
	// challengeRandomBytes is the entropy of a challenge: 256 bits, so a guess is not a risk (BR36).
	challengeRandomBytes = 32
	// selfieKeyRandomBytes is the entropy of a selfie object key. The key holds no employee id (BR47).
	selfieKeyRandomBytes = 16
	// writeBodyLimit caps a JSON body of a write. The biggest one is a version with 100 zones (about 20 KiB).
	writeBodyLimit = 64 * 1024
	// punchBodyLimit caps a multipart punch: the photo plus the small fields (BR45).
	punchBodyLimit = photoMaxBytes + 64*1024
)
