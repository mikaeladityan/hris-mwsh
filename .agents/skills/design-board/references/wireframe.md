# Wireframe mini-language

A `wireframe` fenced block in `ui.md`, or the `wireframe` field of a board card. The board
renders it as boxes. Other Markdown viewers show the text, which still reads as a layout.

## Syntax

- One line = one row of boxes. Rows stack vertically.
- Cells split on `|`. Each cell is a label with optional tags: `Label @tag @tag`.
- Tags: `primary` (filled button or title bar), `muted` (secondary action, pager),
  `table` (a striped block), `sidebar` (left column that spans the rows below it),
  `danger` (destructive action).
- Empty lines are ignored.

## Example

````markdown
### List `/leave-requests`

```wireframe
Sidebar @sidebar | Leave requests @primary
Search | Status | Division | + New @primary
Table @table
< 1 2 3 > @muted
```

### Approve dialog

```wireframe
Approve leave request #123
Date | Type | Days
Cancel @muted | Confirm approve @primary
```
````

## Rules

- One wireframe per screen or dialog. Put it under the screen heading in `ui.md`.
- Layout and labels only. The frontend skills decide components, spacing, and colors from
  `docs/DESIGN.md`.
- Keep it under 8 rows. A longer wireframe is a sign the screen needs splitting.
