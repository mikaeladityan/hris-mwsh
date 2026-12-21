# Shared table column pinning — UI verification matrix

Scope: every shared DataTable that exposes Kolom. Actor: an existing signed-in
user who already has permission to read the target module. Pinning only changes
local UI preferences; no database records, settings or forecasts are written.

Browser verification: skipped — user previously declined browser verification.
No dev server or browser was started. Cases below are prepared for user/browser
inspection; automated checks do not establish pixel correctness during scrolling.

## Read-only cases

| ID | Precondition and action | Observable expectation | Status |
| --- | --- | --- | --- |
| PIN-01 | Forecast FG with existing two-group fixture; open the pin icon in Kode and Nama FG headers and pin left; scroll fully right | Header/body identifiers stay visible; measured widths prevent overlap; opaque grouping surfaces hide scrolled text | State/offset/interaction tests pass; visual skipped |
| PIN-02 | Pin an action/data column right; scroll both directions | Right pin remains visible, left pins stay aligned; no dragging pinned headers | State/interaction tests pass; visual skipped |
| PIN-03 | Hide a pinned column, then show it | Hidden column contributes no offset; showing restores its pin and width | Integration test passes |
| PIN-04 | Reorder pins from Kolom, resize desktop/mobile viewport, paginate | Left/right groups follow current order; offsets follow actual rendered widths | Logic/resize tests pass; visual skipped |
| PIN-05 | Reload/remount same table, then open another table or switch tableId | Preferences restored only for their table; other table remains independent | Hook/integration tests pass |
| PIN-06 | Enable row selection and pin two left columns | Selection remains first and sticky; its width is included in subsequent offsets | Integration test passes |
| PIN-07 | Choose Lepas pin in the header, then Reset ke Default in Kolom | Lepas pin releases chosen pin; reset clears user pins/order/visibility and keeps selection sticky | Integration test passes |
| PIN-08 | Open an existing expandable row containing another table | Inner table measurements/preferences never affect the outer table | Nested-table regression passes |
| PIN-09 | Focus a header pin icon with keyboard; open it, tab through pin buttons; activate and Escape | Labeled buttons expose pressed state; header Popover allows normal Tab focus and Escape | Automated pin/unpin focus restoration regression passes; actual keyboard/browser skipped |
| PIN-10 | MODEL, active Percentages, inactive FG, RM/Others and other module tables | Existing content, permissions, sorting, borders, pagination and expansion remain | Scoped/full FE suites required; browser skipped |
| PIN-11 | Loading/empty list; malformed stored preference; persistence disabled | No crash; bad preference resets safely; disabled persistence stays in memory | Hook/grid tests pass |

## Runtime browser flow when authorized

Reuse a healthy frontend/API and existing login. Capture viewport, initial
table/column order and each table's local pin preference. Execute PIN-01–11 in
one browser lifecycle, collect console/page errors and failed requests, and
capture both scroll extremes. Inspect narrow and wide viewports, focus rings,
header/body alignment, opaque pinned backgrounds and the grouping tint.
Clean up only the browser session's pin/order/visibility preferences to their
original values. Do not create accounts, alter permissions, seed/reset a
database, change Forecast Settings or run forecasts to obtain fixtures.
