// Package attendance is the attendance module: Clock In, Clock Out, and breaks with server time, GPS, and a live selfie,
// the daily status and the anomaly queue, corrections, versioned zones per work location, the retention of evidence,
// and the data pull (docs/modules/attendance/).
//
// The planned work comes from platform/plannedwork, the privacy gate from platform/privacynotice, and the ports to
// Permohonan and overtime from platform/attendanceports. No module imports another module (A02, A08).
//
// Self-service routes under /api/app/attendance/me/ read the employee from the token and have no RequirePerm. This
// is the second exception of S01 (ASSUMPTION A13, BSEC001). Every other route chains Authenticate, RequireActive,
// RequirePerm, and Validate.
//
// Every number that is not a Settings value lives in constants.go (AC41).
package attendance
