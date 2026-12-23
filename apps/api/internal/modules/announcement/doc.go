// Package announcement is the HR side of the announcement feature: drafts, versions, the audience, publish and
// schedule, the recipient snapshot, and the reminder and expiry jobs (docs/modules/announcement/).
//
// The employee side (own list, own page, acknowledge) lives in internal/platform/announcementread and is mounted by
// internal/modules/me, so no module imports another module (A02, A08). The audience resolver is
// internal/platform/placement.ResolveAudience.
//
// Every rule that must hold for all writers is a database rule: the guard trigger of announcement_versions, the
// partial unique indexes, the append-only triggers, and the composite foreign keys (migration 00027, D13).
package announcement
