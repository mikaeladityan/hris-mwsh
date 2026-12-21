# Master list Trash FE UIT

Status: Manual cases pending. The label run passed 66 targeted tests. The follow-up passed 48 component tests and four hook tests.
FE source: `bugfix/master-trash-actions` at `60d37cb2`.

## Scope and environment

- Routes: `/inventory/fg`, `/inventory/rm`, `/suppliers`, `/suppliers/fragrance`, `/outlet`, and `/warehouse`.
- Open the local web app and use a disposable test database for cases that change records.
- Use one deleted fixture per list. Use a separate fixture for each permanent deletion.

## Actors

- A1 has the list read permission and the existing cleanup, restore, and permanent delete permissions where applicable.
- A2 has the list read permission only.
- Use non-system accounts for permission checks.

## Case matrix

| ID | Actor | Steps | Expected result | Result |
| --- | --- | --- | --- | --- |
| U-01 | A1 | Open each active list. Switch to Trash. | Active tools are available in the active list. Trash hides create, import, sync, export, print, column settings, and routine reload. | Automated pass |
| U-02 | A1 | In RM Trash, open **Pilih Aksi** on a deleted row. | **Pulihkan** and **Hapus Permanen** are available with permission. Permanent delete requests confirmation. | Automated pass |
| U-03 | A1 | Open **Kosongkan Sampah**. Cancel the dialog. | The dialog includes records outside the filter. Where applicable, it describes which records stay or stop cleanup. Cancel preserves the rows. | Automated pass for FG, Supplier, Fragrance, Outlet, and Warehouse |
| U-04 | A2 | Open Trash on each route. | Cleanup is hidden. View navigation remains available. | Automated pass |
| U-05 | A1 | Hide **Aksi** in the active list. Switch to Trash and back. | Trash keeps its row actions accessible. The active list restores its saved visibility. | Automated pass |
| U-06 | A1 | Simulate a list load failure in Trash. Retry the request. | A reload control appears for recovery. | Automated pass for Supplier, Fragrance, Outlet, and Warehouse |
| U-07 | A1 | Open each Trash view at 390 px and 1440 px. | Controls fit the page. Row actions and cleanup remain reachable. | Not run on this branch |

## Evidence and cleanup

The automated cases use fixture data and mock action hooks.
Use test fixtures for a manual write case. Reset them after the check.
