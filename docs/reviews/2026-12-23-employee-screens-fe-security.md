# Security review: employee screens, fe track (announcement T35 to T38 and T45, privacy-notice T40), self-review T39

Branch: `feature/employee-screens`. Reviewed diff: the commits of T35 (`82819459`), T36 (`1a9c6e0b`), T37 (`0a254d55`), T38 (`fb66f084`), T45 (`9aba1f45`), and T40 (`feb5165d`).
Reviewer: claude:sonnet (the fe worker that built the track; self-review, flow §7).

Scope: apps/web/src/features/me/announcement, apps/web/src/features/privacy-notice/components/employee-notice-*.tsx, apps/web/src/app/(employee)/me/announcements, apps/web/src/app/(employee)/me/privacy-notice.tsx, apps/web/src/app/(employee)/route.tsx, apps/web/src/components/employee-shell, apps/web/src/features/me/components/account-hub.tsx, apps/web/src/features/schedule/components/my-schedule-page.tsx (one mount), apps/web/src/test/me/announcement, apps/web/src/test/privacy-notice, apps/api/internal/platform/privacynotice/status.go, apps/api/internal/modules/me/privacy_notice.go

Skill: frontend-security-review, backend-security-review (for the one backend change below)

Findings: 0 blocking findings. 3 nits: 2 accepted, 1 resolved (list below). The small additive BE change (`grace_ends_on`, one nullable date in the response of an existing self-service route; no new route, no new input) is in the commit `2797e983`. Backend review of it: the route keeps its chain (Authenticate, RequireActive, self-service with no key, S01 and S05); the reader computes the date from stored rows and the Settings value only; the date belongs to the own employee and holds no other person's data; no SQL, no input, and no log line changed.

Remediation: none needed. A review pass over the web slices (`84700d6b`, `f4e1fcbe`) fixed the feed reset after an acknowledgement and tied the grace alert to its date.

Re-review: the web gate, the whole `test:ui`, the whole API suite, and the API gate are green on the final commit.

Status: PASS

## Entry points reviewed: 8

1. List: `OwnAnnouncementList` → `useOwnAnnouncementFeed` → `ownAnnouncementListFn` (GET, `requireSessionMiddleware`, validator `apiInput`) → `GET /api/app/me/announcements` (self-service, no key; the API scopes the rows to the token).
2. Detail: `OwnAnnouncementDetail` → `ownAnnouncementDetailFn` (GET) → `GET /api/app/me/announcements/{id}`. The id comes from the URL path and goes into `params`; the API wrapper encodes it. A foreign or unknown id is a 404 that the page shows as "Pengumuman tidak ditemukan." with no hint (AC32).
3. Acknowledge: `AcknowledgeButton` → `useActionAcknowledgeAnnouncement` → `ownAnnouncementAcknowledgeFn` (POST, `requireSessionMiddleware`, so CSRF in `start.ts` runs) → `POST /api/app/me/announcements/{id}/acknowledgements`.
4. Home card: `RequiredCard` → `useRequiredAnnouncements` → the same list function with `filter=pending` and `take=5`.
5. Privacy notice status: `EmployeeNoticePage` and `EmployeeNoticeBanner` → `useMePrivacyNotice` → `GET /api/app/me/privacy-notice` (existing function of the backoffice feature; no new server function).
6. Privacy notice acknowledge: `useActionPrivacyNoticeAcknowledge` → `POST /api/app/me/privacy-notice/acknowledgements` (existing hook).
7. Navigation: the bottom navigation item `Pengumuman` and the `Akun` row `Pemberitahuan Privasi` are typed `Link` targets.
8. Row navigation of the list: `router.history.push(ownAnnouncementPath(id))`.

## Checks

| Check | Result |
|---|---|
| No employee id or account id in any request (BR17, P-AC18) | The acknowledge body holds `version_id` and `content_hash` only. The service test and the hook test assert the exact call arguments. `rg -n -e "employee_id" -e "account_id" apps/web/src/features/me/announcement apps/web/src/features/privacy-notice/components/employee-notice-page.tsx apps/web/src/features/privacy-notice/components/employee-notice-banner.tsx` has no hit |
| No personal data and no cursor in a URL (FS11) | `/me/announcements` has no search param. The cursor stays in the query state. The card links hold the announcement id only. `required-card.test.tsx` asserts that no link holds the cursor |
| Escaped output (FS03, AC45, AC53) | The announcement body renders through `markdown-lite` (no `dangerouslySetInnerHTML`; `rg -n -e dangerouslySetInnerHTML -e innerHTML` over the scope has no hit). `own-announcement-detail.test.tsx` renders `<script>` and `<img onerror>` as text. The privacy notice body is a text node with `whitespace-pre-wrap` |
| Act-as shows no button (BR17, AC31) | The announcement detail hides the button when `isActAsAtom` is true. The privacy notice button follows the API (403 `ACT_AS_BLOCKED` has the global toast; the hook does not add a second one) |
| The card shows no body text | `RequiredCard` reads `title`, `due_date`, and `overdue` only. A test asserts the rows and the badge |
| Link safety | The row path is built with `encodeURIComponent` (`ownAnnouncementPath`). `navigation.test.ts` asserts that `isSafePushLink` accepts `/me/announcements/<id>` and refuses `//host` and `https://host` |
| Guards are UX only (FS01) | The routes have no `requirePermission`: self-service, any signed-in account (S01). The shell guard `resolveShell` runs for the route group. Every server function lists `requireSessionMiddleware` |
| Double submit | The acknowledge buttons are `disabled` while the mutation is pending. The API is idempotent per version and hash (a repeat is a 200) |
| No new env, no new dependency, no storage | No `VITE_` variable, no `localStorage` use, `git diff c5337ded --stat -- apps/web/package.json bun.lock` is empty |

## Findings

| # | Severity | Disposition | Note |
|---|---|---|---|
| 1 | nit | accepted | The banner hides on `/me/privacy-notice` itself, because the page holds the button. The design says "every employee page". The banner follows `compliant` on all other pages |
| 2 | nit | resolved | The grace `Alert` first had no date, because the API returned none. The API now returns `grace_ends_on` (commit `2797e983`, computed by the reader from stored rows only), and the `Alert` shows it. The employee reads no Settings value |
| 3 | nit | accepted | The home card sits in the card slot, which `MySchedulePage` renders only after the schedule loads. A failed schedule read hides the card too. The page stays usable, as the design requires |
