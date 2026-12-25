# L612 — A card moved to a new page brought a second primary button

Date: 2026-12-25 · Area: frontend · Source: review · Status: active
Keywords: DS-B01, primary, button, move, card, install

## Symptom

Beranda could show two filled buttons: "Absen Masuk" and "Pasang Aplikasi".

## Cause

The install card was the only action on `/me/schedule`. It moved to `/me/home`, which has the punch link. The browser check used the state without the install button, so no screenshot showed it.

## Rule

When a card moves to another page, count the primary buttons of that page in every card state.

## Guard

The test `the punch link stays the only primary action beside the install button (DS-B01)` in `apps/web/src/test/home/home-page.test.tsx`.

## Evidence

`docs/reviews/2026-12-25-employee-home-code-branch-r1.md`, S1-F1. Commit `57150079`.
