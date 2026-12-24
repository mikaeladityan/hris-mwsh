# L610 — Fixed columns and rem-sized art broke a phone screen at 200 percent text

Date: 2026-12-25 · Area: frontend · Source: browser · Status: active
Keywords: text size, 200 percent, rem, overflow, phone, screenshot

## Symptom

At 200 percent text size, the month counts overlapped, `Lanjut` left the screen, and the location rings lost their round shape.
The screenshots at 390 px and 360 px with normal text showed none of it.

## Cause

Tailwind sizes are in rem, so gaps, icons, and buttons grow with the text while the screen width stays the same.
The grid had three fixed columns, and the action row could not wrap.

## Rule

Take a screenshot of each changed phone screen at 390 px with a root font size of 32 px before its commit.

## Guard

None yet. The checklist of `docs/modules/attendance/DESIGN.md` covers only the employee attendance screens.

## Evidence

Commit `3fa95a9e`: `auto-fit` columns, a wrapping action row, and px sizes for the rings and the month arrows.
