import { useState } from "react";
import { Button } from "@/components/ui/button";
import { StatusPill } from "@/components/ui/status-pill";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import type { ImportIssueSeverityDTO, ImportRowIssueDTO } from "@/lib/contract-types";
import { formatNumber } from "@/lib/utils";
import { IMPORT_ISSUE_FALLBACK_MESSAGE } from "./import-messages";

/** Rows per page of the issue table (decision Q5, 2026-12-23). */
export const IMPORT_ISSUES_PAGE_SIZE = 20;

const SEVERITY_LABEL: Record<ImportIssueSeverityDTO, string> = { ERROR: "Kesalahan", WARNING: "Peringatan" };
const SEVERITY_STYLE: Record<ImportIssueSeverityDTO, string> = {
  ERROR: "border-destructive/25 bg-destructive/10 text-destructive",
  WARNING: "border-warning/25 bg-warning/10 text-warning",
};

interface Props {
  /** The issues that the API sent (at most 200). */
  issues: readonly ImportRowIssueDTO[];
  /** `issues_total`: the exact count, which can be more than the loaded issues. */
  total: number;
  /** Code to Indonesian text. A text may hold `{name}` placeholders that `params` fills (BR26). */
  messages: Readonly<Record<string, string>>;
  columnLabels?: Readonly<Record<string, string>>;
}

/** Fills `{name}` with `params[name]`. A placeholder without a value stays as written (AC28). */
const fillParams = (text: string, params?: Readonly<Record<string, string>>): string =>
  params ? text.replace(/\{(\w+)\}/g, (placeholder, name: string) => params[name] ?? placeholder) : text;

/** The issue table of the review and the result: a count line, a table of 20 rows per page, and a pager (BR8, AC16, AC30). */
export function ImportRowErrors({ issues, total, messages, columnLabels }: Props) {
  // The page belongs to one list: a new list (another preview or result) starts at page 1. Derived in render, no effect (FT05).
  const [paging, setPaging] = useState({ list: issues, page: 1 });
  const page = paging.list === issues ? paging.page : 1;
  const setPage = (next: number) => setPaging({ list: issues, page: next });
  if (issues.length === 0) return null;

  const pages = Math.ceil(issues.length / IMPORT_ISSUES_PAGE_SIZE);
  const current = Math.min(page, pages);
  const start = (current - 1) * IMPORT_ISSUES_PAGE_SIZE;
  const visible = issues.slice(start, start + IMPORT_ISSUES_PAGE_SIZE);
  const countLine =
    total > issues.length
      ? `Menampilkan ${formatNumber(issues.length)} dari ${formatNumber(total)} masalah`
      : `${formatNumber(total)} masalah`;

  return (
    <div className="flex flex-col gap-2">
      <p className="text-sm font-medium text-foreground">{countLine}</p>
      <div className="overflow-auto rounded-md border border-border">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Baris</TableHead>
              <TableHead>Kolom</TableHead>
              <TableHead>Pesan</TableHead>
              <TableHead>Tingkat</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {visible.map((issue, index) => (
              <TableRow key={`${issue.row_number}-${issue.column ?? ""}-${issue.code}-${start + index}`}>
                <TableCell className="tabular-nums">{issue.row_number}</TableCell>
                <TableCell>{issue.column ? (columnLabels?.[issue.column] ?? issue.column) : "—"}</TableCell>
                <TableCell>{fillParams(messages[issue.code] ?? IMPORT_ISSUE_FALLBACK_MESSAGE, issue.params)}</TableCell>
                <TableCell>
                  <StatusPill className={SEVERITY_STYLE[issue.severity]}>{SEVERITY_LABEL[issue.severity]}</StatusPill>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
      {pages > 1 ? (
        <div className="flex items-center justify-between gap-2">
          <Button type="button" variant="outline" size="sm" disabled={current <= 1} onClick={() => setPage(current - 1)}>
            Sebelumnya
          </Button>
          <span aria-live="polite" className="text-sm text-muted-foreground">
            Halaman {current} dari {pages}
          </span>
          <Button type="button" variant="outline" size="sm" disabled={current >= pages} onClick={() => setPage(current + 1)}>
            Berikutnya
          </Button>
        </div>
      ) : null}
    </div>
  );
}
