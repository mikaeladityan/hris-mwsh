# Frontend forms — server errors, dialogs, unsaved changes

Rules: FF06, FD03, FT03, FU04.

## 5. Server errors (FF06)

A service throws `ApiClientError(status, message, body)` for every non-2xx (`unwrapBff`, FD03). A Go API
validation error has status 400 (or 422) and `body.details: [{ path, message }]`.

`handleApiFormError` (`@/lib/utils/error`, real code) maps the details onto react-hook-form:

```ts
export function handleApiFormError<T extends FieldValues>(
    error: unknown,
    setError: UseFormSetError<T>,
    options?: {
        onUnmappedIssue?: (message: string) => void;
        mapPath?: (path: string | Array<string | number>) => Path<T> | null;
    },
): boolean
```

- It returns `false` (and does nothing) unless the error is an `ApiClientError` with status
  400 or 422 and an array `details`. It narrows the body with type guards (FT03).
- Each issue: the path (`"lines.0.qty"` or `["lines", 0, "qty"]`) becomes a dotted field name.
  `mapPath` renames it. A `null` from `mapPath` does not skip the issue: the helper falls back to
  the issue path. The field gets `setError(path, { type: "server", message })`.
- Without `mapPath`, or when it returns `null`, the helper uses the issue path. That path goes to
  `setError` when every dotted segment is non-empty. This also holds when the form shows no field
  for it. The user then sees no message.
- An issue goes to `onUnmappedIssue` only when `mapPath` and the issue path give no field name.
  Examples: an empty path, or a path with an empty segment (`"items..qty"`). Without that option,
  the helper drops the issue.
- A detail can name a field that the form does not show. `mapPath` cannot send it to the form
  message: a non-null result goes to `setError`, and `null` falls back to the issue path. Read the
  details before the call (example below). Send that message to the form message.
- It returns `true` when it handled at least one issue.

Use the return value for the rest. For an S11 write, classify the result first with
`frontend-api-client/references/client.md` → Mutation outcome states. When the outcome stays uncertain,
follow DS-M07. When it is a confirmed failure, apply the operation's own handling first (for example
the `STALE_VERSION` message of the form). Use the example and the FF06 table below for the rest.

The FF06 fallback:

```ts
} catch (err) {                                    // setErrorToast = useSetAtom(errorAtom)
    // Collect every form-level message (FF06).
    const hidden = hiddenFieldMessages(err, ["employee_id"]);  // details for fields the form does not show
    const formMessages: string[] = [...hidden];
    const handled = handleApiFormError(err, form.setError, {
        onUnmappedIssue: (message) => formMessages.push(message),
    });
    // Show them together in one form message.
    if (formMessages.length > 0) setServerError(formMessages.join(" "));
    if (!handled && hidden.length === 0 && err instanceof Error) setErrorToast({ message: err.message });  // errorAtom toast (FF06)
}
```

The helper uses the same checks as `handleApiFormError`: status 400 or 422, an array `details`,
and a typed path (FT03). It joins the path only after that check:

```ts
const hiddenFieldMessages = (err: unknown, hiddenFields: readonly string[]): string[] => {
    if (!(err instanceof ApiClientError) || (err.status !== 400 && err.status !== 422)) return [];
    if (typeof err.body !== "object" || err.body === null || !("details" in err.body)) return [];
    const details: unknown = err.body.details;
    if (!Array.isArray(details)) return [];
    const messages: string[] = [];
    for (const issue of details) {
        if (typeof issue !== "object" || issue === null || !("path" in issue) || !("message" in issue)) continue;
        const { path, message } = issue;
        if (typeof message !== "string") continue;
        const isTypedPath = typeof path === "string"
            || (Array.isArray(path) && path.every((segment: unknown) => typeof segment === "string" || typeof segment === "number"));
        if (!isTypedPath) continue;
        if (hiddenFields.includes(Array.isArray(path) ? path.join(".") : path)) messages.push(message);
    }
    return messages;
};
```

A hidden-field issue also reaches `setError` inside `handleApiFormError`, with no visible field. The
form message above shows every such message.

| Case | Where it shows |
|---|---|
| 400 / 422 detail with a field path | Under the field |
| Detail path that is not a form field | `mapPath` to the right field. With no field for it, the form message: read the details first (above). An empty path: `onUnmappedIssue` → form message (FF06) |
| 409, 403, 4xx without details | `errorAtom` toast (FF06). An S11 write classifies a 4xx without a body through the outcome layer first (FS12) |
| 429 | `errorAtom` toast; the legacy `FetchError` uses the text "Anda terlalu sering melakukan permintaan, coba lagi setelah 5 menit" |
| 5xx, network | `errorAtom` toast; fields untouched. For an S11 write, the outcome layer classifies it first (FS12; `frontend-api-client/references/client.md` → Mutation outcome states) |

- `errorAtom` and `notificationAtom` live in `@/shared/store`. `ErrorToastProvider` and
  `NotificationToastProvider` (`@/components/providers`) render them with `sonner`. Features
  set the atom with `useSetAtom(errorAtom)`; they do not call `toast()` from a hook.
- `FetchError` (`@/lib/utils/error`) is a legacy helper for old callers (`use.user.ts` still calls it); new code uses
  `handleApiFormError` plus `errorAtom`.
- API messages are shown as they come; the API writes them for users. Never render a
  stack trace (FS06).
- A 401 for a dead session never reaches the form: the BFF refreshes the token, and on failure it ends the session and
  the global handler redirects (`frontend-auth`). One 401 does reach the form: a refused business action, such as a
  wrong current password. The BFF keeps the session for it (`sessionKept`), and the form shows the message.

## 6. Forms in dialogs

- The parent owns `open` and the edited `id` (`id === null` = create). The dialog component
  owns the form.
- The form stays mounted; a `useEffect` on `open` calls `form.reset(...)` with the loaded
  record or the empty values (accepted effect, FT05). Seed a form from an attempt once at mount; keep the send attempt out of these dependencies (L512). While the record loads, the submit
  button shows "Memuat..." and stays disabled. A confirming submit sends the values and row versions shown at open, not the live query. Ask for a review of each row that changed since then (L461, L496).
- Close automatically only after `mutateAsync` resolves. A rejected mutation keeps the dialog open with the
  errors on the fields. A manual close follows DS-M07 while an outcome is uncertain.
- On close, the parent clears the edited id: `onOpenChange={(open) => { setFormOpen(open); if (!open) setEditId(null); }}`.
- A dialog with an idempotency key resets the key on open, except while an outcome is uncertain (FS12, `form-component.md`).
- A confirmation without fields uses `ConfirmDialog`. A notice with one action uses
  `DialogAlert` (`@/components/ui/dialog/dialog.alert`).

## 7. Unsaved changes

No HRIS page form has a page guard yet. For a long page form with changed data (DS-O05), use `useBlocker` from `@tanstack/react-router`.
Show its question in a shadcn `Dialog`. Never use `window.confirm`. The recipe below is the page
recipe; a side panel uses the panel guard at the end of this section.

```tsx
const isDirty = form.formState.isDirty && !form.formState.isSubmitSuccessful;
const blocker = useBlocker({
    shouldBlockFn: () => true,
    enableBeforeUnload: isDirty,
    disabled: !isDirty,
    withResolver: true,
});

<Dialog open={blocker.status === "blocked"}>
    <DialogContent>
        <DialogTitle>Perubahan belum disimpan</DialogTitle>
        <DialogDescription>Tinggalkan halaman tanpa menyimpan?</DialogDescription>
        <DialogFooter>
            <Button variant="outline" onClick={() => blocker.reset?.()}>Batal</Button>
            <Button variant="destructive" onClick={() => blocker.proceed?.()}>Tinggalkan</Button>
        </DialogFooter>
    </DialogContent>
</Dialog>
```

- Checked in react-router 1.170 `useBlocker.d.ts`: `shouldBlockFn`, `enableBeforeUnload`,
  `disabled`, `withResolver`, and the resolver `status` / `proceed` / `reset`.
- The browser shows its own dialog only for a tab close (`enableBeforeUnload`); it cannot be
  styled.
- Add the guard to long page forms and to side-panel forms (DS-F04, DS-O05), not to a confirmation `Dialog`.
- A side panel with changed data asks "Buang perubahan?" with `[Batal] [Buang]` (DS-O05).
  It asks on a close ("Batal", Esc, outside click) and on in-app navigation.
- Send `onOpenChange(false)` of the `Sheet` and the "Batal" button to one close handler.
- Ignore a close request while the save runs. Disable "Batal" during that time.
- After the save ends, apply DS-M07 first: when the outcome is uncertain, ask the DS-M07 close question.
- Otherwise call `guard.requestClose()`. It closes a clean panel at once and asks "Buang perubahan?" for a changed one.
  Example: `closePanel` and the `busy` checks in `features/item/issuance/catat/catat-panel.tsx`.
- Use `usePanelGuard` (`@/hooks/use-panel-guard.ts`). It covers the close, in-app navigation, and a tab close. Mount it in a child that unmounts with the panel; call `allowLeave()` before a close that navigates (L511).
  Example of the two questions: `ItemPanelGuardDialogs` (`features/item/components/item-panel-guard-dialogs.tsx`).
