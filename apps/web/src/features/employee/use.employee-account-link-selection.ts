import { useCallback, useState } from "react";
import type { RowSelectionState, Updater } from "@tanstack/react-table";
import { useSetAtom } from "jotai";
import { errorAtom } from "@/shared/store";
import { ACCOUNT_LINK_RUN_LIMIT } from "./account-link-run";

type Held = { key: string; ids: string[]; cappedTotal: number | null };
const EMPTY: Held = { key: "", ids: [], cappedTotal: null };

/**
 * The selection of `/employee` for a link run (AA-AC38). It holds ids only, in one list across pages, and at most 200.
 * `fingerprint` names the view (filters, search, sort). When it changes, the held ids belong to an old view and count as
 * empty at once, with no effect: the state is compared during render and replaced at the next write.
 */
export function useAccountLinkSelection(fingerprint: string) {
  const setErr = useSetAtom(errorAtom);
  const [held, setHeld] = useState<Held>(EMPTY);
  // The view changed: drop the old ids at once, so a return to an old view does not bring them back.
  // React allows a state write during render for the same component; it re-renders before the commit.
  if (held.key !== fingerprint) setHeld({ ...EMPTY, key: fingerprint });
  const current: Held = held.key === fingerprint ? held : { ...EMPTY, key: fingerprint };

  const refuse = useCallback(() => setErr({ message: `Maksimal ${ACCOUNT_LINK_RUN_LIMIT} karyawan per proses.` }), [setErr]);

  const rowSelection: RowSelectionState = Object.fromEntries(current.ids.map((id) => [id, true]));

  /** The `onRowSelectionChange` of `DataTable`: it applies the updater to the whole selection, so a page change keeps the ids. */
  const onRowSelectionChange = (updater: Updater<RowSelectionState>) => {
    const next = typeof updater === "function" ? updater(rowSelection) : updater;
    const nextIds = Object.keys(next).filter((id) => next[id]);
    if (nextIds.length > ACCOUNT_LINK_RUN_LIMIT) return refuse();
    setHeld({ key: fingerprint, ids: nextIds, cappedTotal: null });
  };

  /** "Pilih semua hasil filter": replaces the selection. `cappedTotal` is the number of matches when the API capped the ids. */
  const selectMany = (nextIds: string[], cappedTotal?: number) => {
    if (nextIds.length > ACCOUNT_LINK_RUN_LIMIT) return refuse();
    setHeld({ key: fingerprint, ids: nextIds, cappedTotal: cappedTotal ?? null });
  };

  const clear = () => setHeld({ key: fingerprint, ids: [], cappedTotal: null });

  return { ids: current.ids, count: current.ids.length, cappedTotal: current.cappedTotal, rowSelection, onRowSelectionChange, selectMany, clear };
}
