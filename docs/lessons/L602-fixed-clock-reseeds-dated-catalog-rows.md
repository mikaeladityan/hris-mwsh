# L602 — A fixed test clock must re-seed the dated catalog rows

Date: 2026-12-24 · Area: backend · Source: verify · Status: active
Keywords: SyncCatalog, template_versions, effective_from, fixed-clock, migrate, time-bomb, fixture

## Symptom

The `backend-integration` job on `staging` failed from 2026-12-23 17:00Z. `TestNotifyWritesOneNotificationForEachRecipientInChunks` logged "the template announcement.published_notice has no version".

## Cause

`cmd/migrate` seeds each template version with the migrate day in WIB. The fixture `newSEnv` re-seeded only the parameter versions at 2026-12-01. The template versions kept the migrate day, which was after the fixed clock 2026-12-23.

## Rule

In a fixture with a fixed clock, delete and re-seed every catalog row dated by the migrate day.

## Guard

`TestNewSEnvSeedsTheTemplateVersionsBeforeTheClock` in `apps/api/internal/modules/announcement/service_draft_test.go`. No skill line yet; the fold moves the rule into `backend-testing`.

## Evidence

Push runs 51393106976, 51395695513, and 51402305884; fix `5199a7d4`; plan `docs/plans/2026-12-24-announcement-test-template-date.md`.
