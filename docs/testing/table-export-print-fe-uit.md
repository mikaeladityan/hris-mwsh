# Table export/print acceptance evidence

Scope: sidebar dan 12 dataset existing export/print.

Automated: sidebar role visibility, full filtered scope, selected cross-page/reset/clear, typed POST, canonical CSV BOM/CRLF, authorization and stale selection, print escaping and popup helpers covered by scoped tests. See verification ledger for exact runs.

Browser lifecycle: use an existing authenticated local account, inspect sidebar and each retained list, select across pages, compare ALL and SELECTED CSV/print, then inspect responsive layout and print page breaks. No production fixture writes.

Observed browser verification: BLOCKED — Computer Use permissions are not granted. Native Excel/Numbers opening was not observed; CSV parser checks are automated evidence only. No browser E2E claim.

## Forecast RM print host (2026-10-28)

Plan: `docs/plans/2026-10-28-print-popup-low-spec-render.md`. Lesson: L057.

| Case | Steps | Expected | Result |
| --- | --- | --- | --- |
| RM-PH-01 | `/forecast/rm`, group FP Local, click "Print PDF" | A new tab `/print-host.html` (no `#` id) shows the report "Rekomendasi FP Local", then the print dialog | Pass, dev app, 2026-10-28 (106 rows) |
| RM-PH-02 | With the print dialog open, go back to the ERP tab and reload it | The ERP tab responds; the reload finishes; the RM list shows again | Pass, dev app, 2026-10-28 (reload 203 ms) |
| RM-PH-03 | Cancel the dialog, click "Tutup" in the host tab | The host tab closes | Pass, dev app, 2026-10-28 |
| RM-PH-04 | Production, after the deploy: run RM-PH-01 | The host page loads and prints (production header policy) | Not run: needs the deploy |
| RM-PH-05 | Block popups for the site, click "Print PDF" | Within about 2 s: "Pop-up diblokir browser. Izinkan pop-up untuk situs ini, lalu klik Print PDF lagi."; no print tab; the button works again | Pass, dev app, 2026-10-28 (1.6 s; Chrome blocked a click without user gesture; after the CODE r3 F2 fix also without focus emulation, ERP tab visible) |
| RM-PH-06 | The print tab opens but `/print-host.html` does not answer (404 or very slow) | After 15 s: "Tab cetak tidak merespons. Tutup tab cetak, lalu klik Print PDF lagi. Jika berulang, hubungi admin." | Unit test only (`print-host.test.ts`); browser not run |
| RM-PH-07 | Click "Print PDF", the print tab loads slowly, go back to the ERP tab within 1.5 s | No "Pop-up diblokir" text; the print dialog comes when the print tab is ready (up to 15 s) | Pass, dev app, 2026-10-28 (print tab held about 11 s by CDP; ERP hidden, then visible again; no toast) |
| RM-PH-08 | Shift+click "Print PDF" (Chrome opens a print window), the window loads slowly | No "Pop-up diblokir" text; the print dialog comes when the window is ready | Pass, dev app, 2026-10-28 (real Shift+click by CDP mouse events; window held 3 s; ERP stayed visible, lost the focus; dialog at 3.2 s; no toast) |

Wording change 2026-11-14 (UIT-F1, `feature/wo-bulk-approve-selection`): the RM-PH-05, RM-PH-06, and host-tab expiry texts now end "lalu klik tombol cetak lagi". Before, they said "klik Print PDF lagi", but Purchase prints use "Cetak PDF". The rows above keep the text of their run.

Dev app setup: worktree API on port 3010 with the restored production dump and dummy S3 values
(L058), web on port 3002 (L053), headed Chrome driven by CDP, login by the user.

## Forecast RM print typography (2026-11-10)

| Case | Steps | Expected | Result |
| --- | --- | --- | --- |
| RM-PRINT-01 | Render a 26-column FFO report with 45 sample rows. Save it as an A4 landscape PDF in Chrome. | Keep quantities on one line (L097). Repeat column headings and fit Work Order inside the margins. | Pass. All 45 rows fit on four pages. Sample quantities increased from 6.35 to 7.50 pt. |
| RM-PRINT-02 | Open the same FFO preview at 1905 px and 1280 px wide in Chrome. | Keep period headings and quantities on one line. Let stock and horizon headings wrap at spaces. | Pass. All columns fit at 1905 px. Horizontal scrolling reveals Work Order at 1280 px. |

These cases use the report renderer with sample data.
