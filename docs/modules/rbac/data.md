# rbac: data notes

This file holds data decisions of the rbac module that the table definitions in `apps/api/migrations/` do not show.

## Import write (master-data-import, T13)

Status: implemented on the `be` track ([plan](../../plans/2026-12-23-master-data-import.md)).

The division and position import writes one row per statement inside the chunk transaction (`InsertDivision`, `InsertPosition`). It does not write one multi-row statement per chunk, as the settings and organization imports do (D09). Reason:

- A division row depends on the rows before it. Its parent may be a division that an earlier row of the same chunk creates, so the parent id exists only after that insert.
- The slug of a row depends on the slugs of the rows before it (`nextAvailableSlug`: a name that makes a slug already taken gets the next suffix).
- The rank of a position is the next rank after the highest non-system rank, so it depends on the rows before it, in file order (BR11).

The chunk makes no read query per row. It reads the whole tree (`ImportAllDivisions`) or all positions (`ImportAllPositions`) and the highest rank once, under the lock of the manual create (`lockDivisionTree`, `lockPositionOrder`), and keeps the names, slugs, and rank in memory as it inserts. A chunk has at most 500 rows, so one chunk holds its lock for one transaction of at most 500 inserts. A manual create waits at most one chunk (settings flow rule 5).
