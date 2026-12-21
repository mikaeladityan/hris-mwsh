# L576 — Before a parity plan note, read the whole main query: filters, exports, and sibling tabs

Date: 2026-12-19 · Area: process · Source: review · Status: active
Keywords: parity, main, plan, note, filter, export, channel, rekap

## Symptom

Plan note N5 of the S12e plan said the RM issuance list shows every live RM "also with a channel filter". It named only the list. At T10 the `main` code showed two more facts. A channel filter keeps only RM with rows in that channel. The rekap and the CSV and print of both tabs use the same LEFT JOIN.

## Cause

The note came from the first query block of `main` (`paginateListRmIds`). It missed the filter branch `channelWhereClause` and the other callers (`readList` with `paginate: false`, `paginateRekapRmIds`).

## Rule

Before a parity plan note, read the main query, each filter branch, and each caller (export, print, sibling tab).

## Guard

This lesson (read before a parity plan); `apps/api/src/test/item/issuance/issuance.rm-all-items.test.ts` holds the channel, rekap, and print cases.

## Evidence

Commit `9a3433a98` (T10) and its ledger row (plan deviation, N5 corrected).
