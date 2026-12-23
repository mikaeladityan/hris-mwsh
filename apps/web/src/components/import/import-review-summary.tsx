import { formatNumber } from "@/lib/utils";

export type ImportActionCounts = { create: number; update?: number; skip: number };

interface Props {
  warningRows: number;
  actions: ImportActionCounts;
  /** Mode `skip` leaves a row of an existing key as it is, so those rows count as skipped (BR45). */
  mode: "skip" | "update";
}

/** The module part of the review: the warning count and what execute would do with the valid rows (`previewSummary` slot). */
export function ImportReviewSummary({ warningRows, actions, mode }: Props) {
  const updated = actions.update ?? 0;
  const parts =
    mode === "update"
      ? [`${formatNumber(actions.create)} dibuat`, ...(actions.update === undefined ? [] : [`${formatNumber(updated)} diperbarui`]), `${formatNumber(actions.skip)} dilewati`]
      : [`${formatNumber(actions.create)} dibuat`, `${formatNumber(actions.skip + updated)} dilewati`];
  return (
    <div className="flex flex-col gap-1 text-sm">
      {warningRows > 0 ? <p className="text-foreground">Peringatan: {formatNumber(warningRows)}</p> : null}
      <p className="text-muted-foreground">Baris valid: {parts.join(", ")}</p>
    </div>
  );
}
