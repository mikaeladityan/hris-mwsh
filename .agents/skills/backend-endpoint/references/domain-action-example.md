# Example — Domain Action with a State Transition

`POST /inventory/fg/stock/reject/:slug/reverse` reverses a posted FG reject document. It shows
every integrity rule a document action needs: replay first (S11), a row lock (D14), a version and
status check (D12), a reversal row instead of an edit (S13), the stock posting through the ledger
(D08), and an activity log only for the first success (S02).
Source: `apps/api/src/modules/application/inventory/fg/stock/reject/`.

## Contract (`@hris/shared` base schema, derived inline in the route)

The shared file exports only the base `RequestRejectFGSchema` (it holds `expected_version`,
`idempotency_key`, `reason`, and the create fields). The route derives the action body inline,
so no derived schema is exported (H01, Iron Law). Inline is enough here because `.required()`
makes the lock field required again. An action body can need a field that the base schema does
not hold. Then export a `Request<F><Action>Schema` + DTO (`backend-dev-flow/references/rules/api.md` → H01):

```ts
// reject.route.ts — routes pick and require fields from the shared base schema
const ReverseRejectSchema = RequestRejectFGSchema
    .pick({ expected_version: true, idempotency_key: true, reason: true })
    .required({ expected_version: true });
```

Errors: 404 `STOCK_DOCUMENT_NOT_FOUND`, 400 `STOCK_DOCUMENT_STATE_INVALID` (a reversal cannot be
reversed), 409 `STALE_VERSION`, 409 `STOCK_DOCUMENT_REVERSED`, 409 `IDEMPOTENCY_CONFLICT`,
400 `STOCK_INSUFFICIENT` (the reject balance is gone).

## Service

```ts
/** Reverses a posted reject document once. Replays an identical retry. */
export const reverse = async (slug: string, data: ReverseRejectFGInput, actor: RejectActor): Promise<RejectFGResult> => {
    const scope = `${REVERSE_SCOPE}:${actor.id}`;                         // key scoped per actor
    const reason = data.reason.trim();
    const requestHash = stockRequestHash({ slug, expected_version: data.expected_version, reason });
    // Replay first: a retry after the version changed still returns the first reversal.
    const replay = await findReplay(prisma, scope, data.idempotency_key, requestHash);
    if (replay) return { document: replay, replayed: true };

    try {
        const outcome = await prisma.$transaction(async (tx) => {
            // Document lock first, then the stock locks inside the ledger (lock order, D14).
            const [locked] = await tx.$queryRaw<Array<{ id: string }>>`
                SELECT id FROM stock_condition_documents WHERE slug = ${slug} AND entity_type = 'FG' FOR UPDATE`;
            if (!locked) throw documentNotFound();
            // A concurrent identical reverse committed while this one waited.
            const concurrent = await findReplay(tx, scope, data.idempotency_key, requestHash);
            if (concurrent) return { replay: concurrent };

            const original = await tx.stockConditionDocument.findUniqueOrThrow({ where: { id: locked.id }, include: { reversed_by: { select: { id: true } } } });
            if (original.operation !== "RECLASSIFY") throw new BadRequestError("Dokumen pembalik tidak dapat dibalik lagi", "STOCK_DOCUMENT_STATE_INVALID");
            if (original.version !== data.expected_version) throw staleVersion();
            if (original.status === "REVERSED" || original.reversed_by) throw new ConflictError("Dokumen reject sudah dibalik", "STOCK_DOCUMENT_REVERSED");

            // S13: a new reversal document; the original is never edited except its status and version.
            const reversal = await tx.stockConditionDocument.create({ data: { /* REVERSAL, reversal_of_id: original.id, idempotency fields, created_by: actor.email */ }, select: { id: true } });
            await postStockEntries(tx, [ /* REJECT −qty, GOOD +qty */ ], { posting_group_id, actor: actor.email, reason, condition_document_id: reversal.id });
            const updated = await tx.stockConditionDocument.updateMany({
                where: { id: original.id, version: data.expected_version },
                data: { status: "REVERSED", version: { increment: 1 } },
            });
            if (updated.count !== 1) throw staleVersion();
            return { documentId: reversal.id };
        });
        if ("replay" in outcome) return { document: outcome.replay, replayed: true };
        return { document: await loadDocument(prisma, { id: outcome.documentId }), replayed: false };
    } catch (err) {
        // A parallel identical request won the unique (scope, key): return its document.
        return resolveConcurrent(err, scope, data.idempotency_key, requestHash);
    }
};
```

## Controller

```ts
export const reverseHandler = async (c: RejectContext) => {
    const { slug } = getValidated<ParamRejectFGDTO>(c, "param");
    const body = getValidated<rejectService.ReverseRejectFGInput>(c, "json");
    const { document, replayed } = await rejectService.reverse(slug, body, actorOf(c));
    if (replayed) return sendSuccess(c, document, 200);                    // no second activity log
    await logActivity(c, "CREATE", `Pembalik reject FG ${document.document_number} (${document.slug}) untuk ${slug}: ${document.reason}`);
    return sendSuccess(c, document, 201);
};
```

## Route

```ts
rejectRoute.post(
    "/:slug/reverse",
    requirePerm(PERMISSIONS.inventory.fgStockReverseReject),               // dedicated key (S14)
    validate("param", ParamRejectFGSchema),
    validate("json", ReverseRejectSchema),
    reverseHandler,
);
```

## Tests

- Success: one reversal row, the original `REVERSED` with `version + 1`, the balances back.
- Replay with the same key and body → 200, `replayed: true`, no new rows (T08).
- Same key, other reason → 409 `IDEMPOTENCY_CONFLICT`.
- Stale `expected_version` → 409 `STALE_VERSION`; a second reversal with a new key → 409 `STOCK_DOCUMENT_REVERSED`.
- Parallel reversals with different keys → one success (T07, held-lock race).
- 401 without a token, 403 with `inventory:fg-stock:read` only (T02).

A simpler state change without stock or idempotency (soft delete, status toggle) only needs the
conditional `updateMany` with a `count` check (D12) — `../backend-module/templates/04-service.md`.
