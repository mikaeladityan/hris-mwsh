# 0015 Mutation outcome states

Status: Accepted (2026-11-25, branch `feature/mutation-outcome-states`; built per plan
`docs/plans/2026-11-25-mutation-outcome-states.md`). Pilot: `docs/modules/purchase/tracking/ui.md` → Shipment sheet.

## Context

A write can commit on the server while the web app gets no readable answer. A refresh can fail after a committed
write. The web app shows both cases as a failure or hides them, and the user saves again (plan → Discovery, F1–F15).

- `apiFetch` lets a rejected `fetch` escape as a raw `TypeError` and returns `null` for a 2xx with an unreadable body
  (`apps/web/src/lib/api.ts:199,285,292-295` at the base commit d3109b3f4).
- Four key lifecycles exist, copied per feature. Each renews the key when a dialog opens again (FS10), so a close and
  a reopen after a lost answer send a new key.
- The backend replays the first result for the same key and payload, before its state and version guards. A rejection
  stores nothing. Keys are scoped per actor and never expire. No endpoint looks up a result by key.
- TanStack Query 5.104 turns a mutation into `error` when its `onSuccess` promise rejects, also after a commit
  (`@tanstack/query-core/src/mutation.ts:346-435`).

Sources: Stripe, "Advanced error handling" (<https://docs.stripe.com/error-low-level>): an unknown outcome is resolved
by a retry with the same key and parameters, never with a new key. Stripe, "Idempotent requests"
(<https://docs.stripe.com/api/idempotent_requests>). IETF `draft-ietf-httpapi-idempotency-key-header-09`.

## Decision

1. **Outcome model.** A write ends in one outcome: confirmed success, confirmed failure, or uncertain. A confirmed
   success then has a refresh result: fresh or failed. The states of a write screen are `idle`, `saving`,
   `succeeded`, `failed`, `uncertain`, and, on the screen that stays, `refresh failed after success`.
2. **Classification** (`apps/web/src/lib/mutation-outcome.ts`, a pure function). Uncertain: a rejected or aborted
   `fetch`, a 2xx with an unreadable body, a 5xx without the backend envelope or with `INTERNAL_SERVER_ERROR`, and a
   session change after the request was sent. Confirmed failure: a 4xx with a body, and a 5xx with another domain code.
3. **`apiFetch` opt-in.** A new `RequestOptions` flag makes `apiFetch` throw one typed error, `ApiOutcomeUnknownError`
   (`lib/api.ts`), for a rejected or aborted `fetch`, an unreadable 2xx body (not 204), and a session check that fails
   after the send. The error keeps the cause. A call without the flag behaves as today.
4. **Key layer.** The tracking `useCommandKey` moves to `apps/web/src/hooks/use-command-key.ts` with the same rules:
   the key is created at the first send, the same payload reuses it, another payload gets a new key, and a success or
   a 409 `IDEMPOTENCY_CONFLICT` releases it. The three tracking write hooks use it with no behavior change.
5. **Outcome layer.** `apps/web/src/hooks/use-command-outcome.ts` sits on the key layer and `useMutation`
   (`retry: 0`, no refresh in the mutation callbacks). It exposes "resend" with the payload and key of the uncertain
   attempt, "discard", and the reasons that stop a resend: an identity change, or a 401, 403, or 404 answer to a
   resend. While an attempt is uncertain, a submit with another payload is refused. The caller passes an identity
   reader; the hook never imports a feature.
6. **Identity at the send.** The hook reads the identity inside `mutationFn`, immediately before `apiFetch`, and
   passes `isCurrent` to `apiFetch`. A send that waited offline (`networkMode` `online`) therefore never goes out
   under another identity: the key is scoped per actor, so that send would run as a new command.
7. **A resend rejection.** A rejection of a resend resolves the outcome only when its code is raised after the
   replay check and by nothing before it. The caller lists these exclusive codes (tracking: the codes that only
   `command.run` raises; the replay check and `command.run` are at `tracking.service.ts:439-441`). A rejection before the replay (429 from the global limiter,
   401, 403, 404), the generic 422 `VALIDATION_ERROR` (the route validator raises it too, `lib/validator.ts:15`), and a
   409 `IDEMPOTENCY_CONFLICT` keep the outcome uncertain.
8. **Owner of the attempt slot.** One attempt slot per owner, held by the component that stays mounted while the data
   hides (for the pilot, `TrackingDetail` above its terminal-read switch, keyed per PO). The slot is a small state
   machine: the hook claims it with the key and payload before the mutation is queued (phase `sending`); a lost
   answer moves it to `uncertain`; a resend rejection or a block reason is stored in it; a confirmed outcome, an
   identity change, or a confirmed close releases it. Every transition names the attempt key and applies only when
   the slot still holds that key, so a stale continuation cannot change another attempt (CODE review r2 H3, r3 H1,
   H2). While the slot is taken, the other shipment sheets of the PO are read-only and "Tambah Pengiriman" is hidden.
   A terminal read hides the data and the sheet. While the slot is taken, the page shows a warning `Alert` with
   "Buka Form", and the denial screen shows it without PO data, with "Periksa Akses" (a detail refetch that keeps the
   page mounted). "Buka Form" opens the sheet in the state of the slot: `Menyimpan...` while `sending`, the uncertain
   state with "Kirim Ulang" (unless blocked) while `uncertain`, independent of "Tambah Pengiriman".
   The attempt lives in React state only and ends with a confirmed close, a resolved outcome, a navigation away, a
   page reload, or an identity change.
9. **Refresh after commit.** The refresh starts after the commit resolves, outside the mutation. Its result goes to
   the screen that stays open, not to the dialog that closes. A failed refresh never changes the outcome of the write.
   A refresh is fresh only when every target query ends in `success` with new data; a paused query counts as failed
   (`refetchQueries` resolves for it, `query-core/src/queryClient.ts:523-525`).
10. **UI blocks.** `Alert` gets a `warning` variant. `apps/web/src/components/ui/mutation-outcome-notice.tsx` holds
   one text-free primitive, `MutationOutcomeNotice` (title, description, one action). The caller supplies the
   approved DS-M07 text: the uncertain notice (title, body, "Periksa Data") and the saved-but-stale notice
   ("<Objek> tersimpan. Data terbaru gagal dimuat." with "Muat Ulang"); the pilot keeps them in its feature
   components. The resend is the primary action in the footer: "Kirim Ulang".
11. **Rules.** FS10 keeps the key while an outcome is uncertain. FS12 defines the outcome states. FQ08 requires these
   tests per write hook on the outcome layer: a server rejection; a commit whose answer is lost, then a resend with
   the same key and payload that gets the replayed answer and one confirmed success; a rejected resend that stays uncertain; an identity change before a resend, also after
   an offline wait (zero requests); and a commit whose refresh fails or stays paused. A UI test proves the hand-off
   from the closed dialog to the page that stays. The gate is `frontend-code-review`. `docs/DESIGN.md` adds the message rule and the "Kirim Ulang" label.

### Dependencies

```mermaid
flowchart TB
  subgraph pilot["features/purchase/tracking"]
    D["TrackingDetail<br/>owns pending attempt + saved-refresh state"]
    S["TrackingShipmentSheet"]
    H["useFormTrackingShipment"]
    SV["tracking.service.ts<br/>createShipment / updateShipment"]
  end
  subgraph shared["shared web layers"]
    O["hooks/use-command-outcome.ts"]
    K["hooks/use-command-key.ts"]
    C["lib/mutation-outcome.ts<br/>classifier"]
    A["lib/api.ts<br/>apiFetch + opt-in flag<br/>ApiOutcomeUnknownError"]
    N["components/ui/mutation-outcome-notice.tsx<br/>+ Alert warning"]
  end
  D --> S --> H --> O --> K
  O --> C --> A
  H --> SV --> A
  S --> N
  D --> N
```

`hooks/` and `lib/` never import `features/`. The tracking identity reader and the post-replay codes enter as
arguments.

### Request flow: lost answer, resend, refresh

```mermaid
sequenceDiagram
  participant U as User
  participant Sh as Shipment sheet
  participant O as Outcome layer
  participant A as apiFetch (flag on)
  participant B as Backend
  participant Dt as TrackingDetail
  U->>Sh: Simpan (payload P)
  Sh->>O: submit(P)
  O->>Dt: claim slot (K, P, I1), phase sending
  O->>O: read identity I1 again in mutationFn
  O->>A: POST with K, isCurrent(I1)
  A->>B: request
  B-->>B: commit, store response for (actor, K)
  B--xA: answer lost
  A-->>O: ApiOutcomeUnknownError
  O-->>Dt: slot K: phase uncertain
  Sh-->>U: Alert "Status penyimpanan belum pasti", fields read-only
  U->>Sh: Kirim Ulang
  O->>O: identity now == I1? else stop (no send)
  O->>A: POST with K, same P
  A->>B: request
  B-->>A: 200 stored response (replay)
  A-->>O: success
  O-->>Dt: release slot K (compare-and-set on K)
  Sh-->>U: toast, sheet closes
  Dt->>Dt: refresh tracking reads (outside the mutation)
  alt every read fresh
    Dt-->>U: updated section
  else a read failed or paused
    Dt-->>U: Alert "Pengiriman tersimpan. Data terbaru gagal dimuat." + Muat Ulang
  end
```

## Consequences

- The tracking shipment sheet is the only screen with the full outcome states. About 19 write screens keep their
  key lifecycles. They are Known deviations with backlog rows. Tandai Tiba keeps the unreadable-2xx defect until it
  opts in.
- `apiFetch` has two behaviors for a lost answer until every write opts in.
- The pending attempt lives in memory only. A page reload loses it; the user checks the data. No Web Storage.
- Accepted risks (CODE review r4, user): a navigation away from the PO detail and an identity round trip (act-as start
  and end) end the attempt, as BR15 states; the returning user can save the same shipment with a new key (AB5, AB6).
  Backlog B8 moves the slot to an app-level in-memory store per actor and PO.
- No backend change. No `@hris/shared` change.

## Revisit when

- Every write screen uses the outcome layer: make the `apiFetch` flag the default for non-GET requests.
- The backend adds a lookup by idempotency key: "Periksa Data" can then prove the outcome.
- The backend prunes keys: a resend after the pruning runs the command again (Stripe), so the uncertain state needs
  a time limit.
