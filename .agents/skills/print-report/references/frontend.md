# Print and Report — Frontend

**Pattern (no HRIS implementation yet).** No HRIS feature prints. The helpers below exist and have
tests, but no feature calls them. Build on them:
- Table report popup: `apps/web/src/lib/utils/table-report.ts` (`printTableReport`, `renderTableReport`).
- Host flow: `apps/web/src/lib/utils/print-host.ts` (`printTableReportInHost`, `printHtmlInHost`) and `apps/web/public/print-host.html`.
- Layout: `apps/web/src/lib/utils/print-report.ts` (`renderCanonicalPrintHtml`, `renderDocumentPrintHtml`).
- Action hook: `apps/web/src/hooks/use-table-report-actions.ts`.

The print data comes from the Go API through a BFF server function. The browser never calls the Go
API (ADR 0033). The service of a feature calls the server function and returns the generated type
(`apps/web/src/lib/contract-types.ts`). Server function pattern:
`apps/web/src/features/me/signature/signature.functions.ts`.

Shared building blocks, service, request builder, action hook, selection, and buttons:
`../../export-csv/references/table-report-core.md` → Frontend. Do not copy them.

## Popup flow (`printTableReport`)

1. `window.open("", "_blank")` runs synchronously in the click. Late opens are blocked.
2. No window → throw `ApiClientError(0, "Izinkan pop-up untuk mencetak laporan")`.
3. Set `popup.opener = null`.
4. Await the report. `total === 0` → throw "Tidak ada data untuk dicetak".
5. Write the HTML, close the document, focus. The HTML calls `window.print()` on load.
6. Any error → close the popup and rethrow. `useActionTableReport` shows the `errorAtom` toast.

A document print uses the same order. The page loaded the data before the click. The click handler
opens the window first, never after an `await`, then writes `renderDocumentPrintHtml(...)`.

This flow keeps the popup in the browsing context group of the app tab. Its scripted `print()`
pauses the app tab until the dialog closes (L057). New and changed prints use the host flow.

## Host flow (`printTableReportInHost`, L057)

Pass `print: printTableReportInHost` to `useActionTableReport`. The helper is in
`apps/web/src/lib/utils/print-host.ts` (test: `apps/web/src/test/lib/print-host.test.ts`). The steps below are the protocol.

1. In the click: one job id (`crypto.randomUUID()`), one `BroadcastChannel` named
   `erp-print:<job id>`, then `window.open("/print-host.html#<job id>", "_blank", "noopener")`.
   The channel prefix is a code name; keep it in step with `print-host.html`.
2. The static host (`apps/web/public/print-host.html`) shows "Menyiapkan laporan…" and sends
   `ready`. The app tab answers `ack`.
3. The app tab sends `report` (the rendered HTML) or `fail`, only after `ready`. The host answers a
   report with `received` before it writes it. Only `received` resolves the print (L059).
   An `expired` message, or no `received` within 10 s, rejects with "Waktu menyiapkan laporan habis. Persempit filter atau coba lagi."
4. `noopener` makes `window.open` return `null`, so the open result says nothing. A print tab hides
   the app tab, even a slow one; a print window (Shift+click) takes the focus. Focused at the click,
   never hidden and never blurred for 1.5 s, with no `ready` → "Pop-up diblokir browser. Izinkan
   pop-up untuk situs ini, lalu klik Print PDF lagi." Track the history (`visibilitychange`, `blur`);
   a snapshot at 1.5 s cancels a working print when the user is back on the app tab.
   No `ready` within 15 s otherwise → "Tab cetak tidak merespons. Tutup tab cetak, lalu klik Print
   PDF lagi. Jika berulang, hubungi admin."
5. The host gives up without `ack` after 15 s, or without a report 90 s after `ack`. At both
   deadlines it sends `expired`. Every end state closes the channel.
6. Without `BroadcastChannel` or `crypto.randomUUID`, the helper falls back to `printTableReport`.
7. A template that the host writes calls `print()` after `document.fonts.ready` and two animation
   frames, so a slow PC paints the report before the dialog.

## Renderer

```ts
export function renderXReport(report: ResponseTableReportDTO, preparedBy?: PrintReportIdentity): string {
    return renderCanonicalPrintHtml({ title: report.title, subtitle: "Laporan …", columns: report.columns, rows: report.rows, preparedBy });
}
```

- Put a renderer that a hook imports at `features/<module>/<x>-print.ts` (FA04, L191).
- If only components use a renderer, you may put it at `components/<x>-print.ts`.
- Name the file with the leaf name (FA09).
- Format values before you pass them (example: a date or a salary amount). The renderer
  escapes them (FS03).
- One business document → `renderDocumentPrintHtml` with `fields`, `columns`, `rows`,
  `signatures`, and an optional `watermark` (example: an employment contract).
- `preparedBy` comes from the current user (`fullName`, `position`, `division`). Approver names
  in a document come from the server DTO (FS09).

## Print layout rules (DS-P01)

- A4 landscape, grayscale, strong borders, a header that repeats on each page, zebra rows.
- Signature block with three columns ("Dibuat Oleh", "Diketahui Oleh", "Disetujui Oleh").
- Print CSS builders live in `apps/web/src/lib/utils/print-report.ts`. Use the shared builders for new prints.
- Literal black, white, and slate values are allowed only in `apps/web/src/lib/utils/print-report.ts`,
  `apps/web/src/components/ui/print-report.tsx`, and `@media print` rules. The palette gate
  (`apps/web/src/test/arch/palette.arch.test.ts`) checks Tailwind class names only, not CSS in strings.
- Toolbar buttons inside the popup are HTML in the print string. FU01 applies to React screens,
  not to the popup HTML.

## Tests

Service, request builder, hook, and shared helper tests: `../../export-csv/references/tests.md`.

| Test | File pattern | Checks |
|---|---|---|
| Renderer | `apps/web/src/test/<module>/<x>-print.test.ts` | `<script>` in a value is escaped; null → `—`; number cells right-aligned |
| Server function call | `apps/web/src/test/<module>/` | The service calls the print server function with the parsed request (FQ07); a failure keeps its status |
