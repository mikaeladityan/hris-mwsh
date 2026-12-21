# Example — Domain Action with a State Transition

`POST /leave/requests/:slug/cancel` cancels an approved leave request and returns its days to the
balance. It shows every integrity rule a document action needs: replay first (S11), a row lock
(D14), a version and status check (D12), a cancellation row instead of an edit (S13), an atomic
balance change (D08), and an activity log only for the first success (S02).
This is a pattern for the target leave domain (`docs/product-context.md`), not existing code.
HRIS code with the same parts: `src/lib/idempotency.ts` (`hashRequest`, `assertSameRequest`) and
the RBAC services (row and advisory locks).

## Contract (`@hris/shared` base schema, derived inline in the route)

The shared file exports only the base `RequestLeaveRequestSchema` (it holds `expected_version`,
`idempotency_key`, `reason`, and the create fields). The route derives the action body inline,
so no derived schema is exported (H01, Iron Law). Inline is enough here because `.required()`
makes the lock field required again. An action body can need a field that the base schema does
not hold. Then export a `Request<F><Action>Schema` + DTO (`backend-dev-flow/references/rules/api.md` → H01):

```ts
// leave-request.route.ts — routes pick and require fields from the shared base schema
const CancelLeaveRequestSchema = RequestLeaveRequestSchema
    .pick({ expected_version: true, idempotency_key: true, reason: true })
    .required({ expected_version: true });
```

Errors: 404 `LEAVE_REQUEST_NOT_FOUND`, 400 `LEAVE_REQUEST_STATE_INVALID` (only an approved request
can be cancelled), 409 `STALE_VERSION`, 409 `LEAVE_REQUEST_CANCELLED`, 409 `IDEMPOTENCY_CONFLICT`.

## Service

```ts
/** Cancels an approved leave request once. Replays an identical retry. */
export const cancel = async (slug: string, data: CancelLeaveRequestInput, actor: LeaveActor): Promise<LeaveRequestResult> => {
    const scope = `${CANCEL_SCOPE}:${actor.id}`;                          // key scoped per actor
    const reason = data.reason.trim();
    const requestHash = hashRequest({ slug, expected_version: data.expected_version, reason });
    // Replay first: a retry after the version changed still returns the first cancellation.
    const replay = await findReplay(prisma, scope, data.idempotency_key, requestHash);
    if (replay) return { request: replay, replayed: true };

    try {
        const outcome = await prisma.$transaction(async (tx) => {
            // Request row lock first, then the balance row (lock order, D14).
            const [locked] = await tx.$queryRaw<Array<{ id: string }>>`
                SELECT id FROM leave_requests WHERE slug = ${slug} FOR UPDATE`;
            if (!locked) throw requestNotFound();
            // A concurrent identical cancel committed while this one waited.
            const concurrent = await findReplay(tx, scope, data.idempotency_key, requestHash);
            if (concurrent) return { replay: concurrent };

            const original = await tx.leaveRequest.findUniqueOrThrow({ where: { id: locked.id } });
            if (original.version !== data.expected_version) throw staleVersion();
            if (original.status === "CANCELLED") throw new ConflictError("Pengajuan cuti sudah dibatalkan", "LEAVE_REQUEST_CANCELLED");
            if (original.status !== "APPROVED") throw new BadRequestError("Hanya cuti yang disetujui dapat dibatalkan", "LEAVE_REQUEST_STATE_INVALID");

            // S13: a new cancellation row; the original is never edited except its status and version.
            const cancellation = await tx.leaveRequestChange.create({ data: { /* CANCELLED, leave_request_id: original.id, idempotency fields, created_by: actor.email */ }, select: { id: true } });
            // D08: one guarded atomic update returns the days.
            await tx.leaveBalance.update({ where: { id: original.balance_id }, data: { days: { increment: original.days } } });
            const updated = await tx.leaveRequest.updateMany({
                where: { id: original.id, version: data.expected_version },
                data: { status: "CANCELLED", version: { increment: 1 } },
            });
            if (updated.count !== 1) throw staleVersion();
            return { changeId: cancellation.id };
        });
        if ("replay" in outcome) return { request: outcome.replay, replayed: true };
        return { request: await loadRequest(prisma, { slug }), replayed: false };
    } catch (err) {
        // A parallel identical request won the unique (scope, key): return its result.
        return resolveConcurrent(err, scope, data.idempotency_key, requestHash);
    }
};
```

## Controller

```ts
export const cancelHandler = async (c: LeaveContext) => {
    const { slug } = getValidated<ParamLeaveRequestDTO>(c, "param");
    const body = getValidated<leaveRequestService.CancelLeaveRequestInput>(c, "json");
    const { request, replayed } = await leaveRequestService.cancel(slug, body, actorOf(c));
    if (replayed) return sendSuccess(c, request, 200);                     // no second activity log
    await logActivity(c, "UPDATE", `Pembatalan cuti ${request.slug}: ${body.reason}`);
    return sendSuccess(c, request, 201);
};
```

## Route

```ts
leaveRequestRoute.post(
    "/:slug/cancel",
    requirePerm(PERMISSIONS.leave.cancel),                                 // dedicated key (S14)
    validate("param", ParamLeaveRequestSchema),
    validate("json", CancelLeaveRequestSchema),
    cancelHandler,
);
```

## Tests

- Success: one cancellation row, the original `CANCELLED` with `version + 1`, the balance back.
- Replay with the same key and body → 200, `replayed: true`, no new rows (T08).
- Same key, other reason → 409 `IDEMPOTENCY_CONFLICT`.
- Stale `expected_version` → 409 `STALE_VERSION`; a second cancel with a new key → 409 `LEAVE_REQUEST_CANCELLED`.
- Parallel cancels with different keys → one success (T07, held-lock race).
- 401 without a token, 403 with `leave:read` only (T02).

A simpler state change without a balance or idempotency (soft delete, status toggle) only needs the
conditional `updateMany` with a `count` check (D12) — `../backend-module/templates/04-service.md`.
