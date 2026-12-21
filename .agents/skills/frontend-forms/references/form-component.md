# Frontend forms — the form component and the idempotency key

Rules: FF01–FF08, FS10, FT05, FU04.

## 4. The form component — `LeaveTypeFormDialog`

The example is the target module `master/leave-type`; it is not existing code. HRIS code with the
same shape (create only): `src/features/rbac/division/components/division-create-dialog.tsx`.
The dialog owns `open`. The form owns validation, field errors, and the pending state.

```tsx
interface Props {
    id: number | null;                    // null = create
    open: boolean;
    onOpenChange: (open: boolean) => void;
}

const EMPTY: LeaveTypeFormValues = {
    name: "", pay: "PAID", default_days: "", requires_attachment: false, is_active: true,
};

export function LeaveTypeFormDialog({ id, open, onOpenChange }: Props) {
    const isEdit = id !== null;
    const { leaveType } = useLeaveType(undefined, id ?? undefined);   // detail via skipToken
    const { create, update } = useFormLeaveType();
    const form = useForm<LeaveTypeFormValues>({ resolver: zodResolver(LeaveTypeFormSchema), defaultValues: EMPTY });

    useEffect(() => {
        if (!open) return;
        // While the edited row loads, show an empty form, not the previous row (allowed effect, FT05).
        form.reset(isEdit && leaveType ? toFormValues(leaveType) : EMPTY);
    }, [open, isEdit, leaveType, form]);

    const onSubmit = async (values: LeaveTypeFormValues) => {
        const body = toLeaveTypeRequest(values);
        try {
            if (isEdit && id !== null) await update.mutateAsync({ id, body });
            else await create.mutateAsync(body);
            onOpenChange(false);                                   // close on success only
        } catch (error) {
            handleApiFormError(error, form.setError);              // FF06
        }
    };
    const pending = create.isPending || update.isPending;
    const detailLoading = isEdit && leaveType === undefined;

    return (
        <Dialog open={open} onOpenChange={onOpenChange}>
            <DialogContent>
                <DialogHeader className="flex flex-row items-center gap-3">
                    <div className="rounded-md bg-primary/10 p-2.5"><CalendarDays className="size-5 text-primary" /></div>
                    <div>
                        <DialogTitle className="text-base font-bold text-foreground">{isEdit ? "Ubah Jenis Cuti" : "Tambah Jenis Cuti"}</DialogTitle>
                        <DialogDescription className="text-[11px] text-muted-foreground">Status bayar menentukan potongan gaji.</DialogDescription>
                    </div>
                </DialogHeader>
                <Form methods={form} onSubmit={form.handleSubmit(onSubmit)} className="flex flex-col gap-4">
                    {/* *Form fields (form-hook.md) */}
                    <DialogFooter>
                        <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>Batal</Button>
                        <Button type="submit" variant="success" disabled={pending || detailLoading}>
                            {detailLoading ? "Memuat..." : pending ? "Menyimpan..." : isEdit ? "Simpan" : "Tambah"}
                        </Button>
                    </DialogFooter>
                </Form>
            </DialogContent>
        </Dialog>
    );
}
```

- The dialog header follows `docs/DESIGN.md` → Header dialog: icon tile, `DialogTitle`,
  `DialogDescription`. A dialog always has a title (FU05).
- Submit uses `variant="success"`; cancel uses `variant="outline"` (DESIGN.md → Form).
- The hook shows the success toast (`notificationAtom`) and invalidates the root key. The form
  does not toast success itself.
- `handleSubmit` runs the resolver first; an invalid form never calls `onSubmit`.
- The disabled button is UX only. The backend is the guard against a replayed request (FS10).
- `<Form>` does not set `noValidate` yet (known deviation in `docs/DESIGN.md`). Pass
  `noValidate` when a wrapper forwards `required`, `min`, or `max` to the `<input>`.

### Idempotency key (FS10)

A shared request schema can carry `idempotency_key` (for example a leave request or a balance
adjustment). The backend replays the first result for a reused key. No HRIS form uses one yet.

The key lifecycle (open, retry, changed payload, success) and the uncertain-outcome rules have one
owner: `frontend-api-client/references/client.md` → Idempotency key (FS10) and Mutation outcome
states (FS12). The form side adds:

- While the outcome is uncertain, the form is read-only and the payload is frozen.
- A close while uncertain asks `Tutup tanpa memastikan status?`. "Tutup" drops the key. An unmount
  by a terminal read keeps the pending attempt in the page that stays mounted.
- A resend rejected with 401, 403, or 404 also removes "Kirim Ulang" (BR6).

New write forms take the key from `@/hooks/use-command-key` and the states from `@/hooks/use-command-outcome`.
The uncertain state shows an `Alert` at the top of the body with "Periksa Data", and the footer
`[Batal] [Kirim Ulang]` (`frontend-api-client/references/client.md` → Mutation outcome states, `docs/DESIGN.md` DS-M07).

A hook that holds the key in its own state (example of a target module) shows the form side only.
New code still adopts FS12:

```tsx
const { mutateAsync, isPending, idempotencyKey } = useFormLeaveRequest(open);
const form = useForm<RequestLeaveRequestDTO>({
    resolver: zodResolver(RequestLeaveRequestSchema),
    defaultValues: { /* ... */ idempotency_key: idempotencyKey },
});

useEffect(() => {
    if (!open) form.reset();
    else if (idempotencyKey) form.setValue("idempotency_key", idempotencyKey);
}, [open, idempotencyKey, form]);
```

A key made per click or once per page is an anti-pattern. See `frontend-dev-flow/references/anti-patterns.md`:
"Idempotency key created per click or per `mutate` call" and "Idempotency key made once per page".

- The key lives in the request body as `idempotency_key`, as the shared schema defines it.
- Never render the key and never put it in the URL.
- `crypto.randomUUID()` exists only in a secure context (HTTPS or `localhost`). A dev machine
  reached over `http://<LAN-IP>` throws. Use `localhost` or HTTPS.
- The form sends ids, quantities, and user text. It never sends a computed total as the value
  to save (FD09, FS09).
