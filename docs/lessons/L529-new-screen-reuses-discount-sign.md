# L529 — A screen added after the discount rule showed the discount without its sign

Retired: HRIS has no PO module; the wizard, po-discount BR8, and `formatDeduction` are gone (2026-12-22, ADR 0031).

Date: 2026-12-10 · Area: frontend · Source: user · Status: retired
Keywords: discount, charge, treatment, formatdeduction, summary, wizard, po

## Symptom

The user reported that a PO discount was not shown as a deduction on create and edit. The wizard step 4 summary showed "Diskon: Rp100.000 · Diskon" while step 3 and the total subtracted it.

## Cause

The four-step wizard (2026-11-19) added a new charge list after po-discount (2026-11-11). It formatted every charge with `formatCurrencyAmount` and read the raw form treatment, not the BR8 pair. The po-discount screen list did not include later screens.

## Rule

A new screen that lists PO charges reads the treatment and shows a DISCOUNT row with formatDeduction.

## Guard

Test "shows a discount row with a minus sign" in `po-wizard-summary.test.tsx` covers this screen. No check covers a future screen: none yet.

## Evidence

Commit 802e377a3; `docs/plans/2026-12-10-po-discount-summary-sign.md`; `docs/reviews/2026-12-10-po-discount-summary-sign-code-branch-r1.md`.
