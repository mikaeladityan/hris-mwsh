// Existing hooks that call `useMutation` (directly or through a local `use*Mutation` wrapper) and are not named
// `useForm*` or `useAction*` (F002, FD10).
// Entry format: "<path under apps/web>#<hook name>". A stale entry fails the check: delete it when the
// hook is renamed or removed. Never add a new entry; name a new hook `useForm*` or `useAction*`.
// The baseline is empty: the HRIS fork removed every ERP hook that was listed here.
export const F002_BASELINE: ReadonlySet<string> = new Set<string>([]);
