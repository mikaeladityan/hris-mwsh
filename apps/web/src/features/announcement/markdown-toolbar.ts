// Pure edits of the toolbar above the body field (announcement/ui.md, AC53). The toolbar only inserts text of the closed
// Markdown subset (BR28) around the selection; it builds no HTML and sends no request.

export type MarkdownFormat = "bold" | "list" | "link";

export interface TextSelection {
  value: string;
  selectionStart: number;
  selectionEnd: number;
}

const PLACEHOLDER = "teks";
const BULLET = "- ";
const LINK_TARGET_START = "https://";

function wrapBold({ value, selectionStart, selectionEnd }: TextSelection): TextSelection {
  const text = value.slice(selectionStart, selectionEnd) || PLACEHOLDER;
  const next = `${value.slice(0, selectionStart)}**${text}**${value.slice(selectionEnd)}`;
  return { value: next, selectionStart: selectionStart + 2, selectionEnd: selectionStart + 2 + text.length };
}

function prefixLines({ value, selectionStart, selectionEnd }: TextSelection): TextSelection {
  // `lastIndexOf` with a negative start would still test index 0, so the first position is handled apart.
  const lineStart = selectionStart === 0 ? 0 : value.lastIndexOf("\n", selectionStart - 1) + 1;
  // A selection of whole lines ends right after its last newline, at the start of the next line. That line is not selected.
  const touchedEnd = selectionEnd > selectionStart && value[selectionEnd - 1] === "\n" ? selectionEnd - 1 : selectionEnd;
  const newline = value.indexOf("\n", touchedEnd);
  const lineEnd = newline === -1 ? value.length : newline;
  const block = value
    .slice(lineStart, lineEnd)
    .split("\n")
    .map((line) => (line.startsWith(BULLET) ? line : `${BULLET}${line}`))
    .join("\n");
  return {
    value: `${value.slice(0, lineStart)}${block}${value.slice(lineEnd)}`,
    selectionStart: lineStart,
    selectionEnd: lineStart + block.length,
  };
}

function insertLink({ value, selectionStart, selectionEnd }: TextSelection): TextSelection {
  const text = value.slice(selectionStart, selectionEnd) || PLACEHOLDER;
  const head = `[${text}](${LINK_TARGET_START}`;
  const next = `${value.slice(0, selectionStart)}${head})${value.slice(selectionEnd)}`;
  const cursor = selectionStart + head.length;
  return { value: next, selectionStart: cursor, selectionEnd: cursor };
}

/** Apply one toolbar action. A result over `maxLength` leaves the text and the selection unchanged. */
export function applyMarkdownFormat(kind: MarkdownFormat, current: TextSelection, maxLength: number): TextSelection {
  const next = kind === "bold" ? wrapBold(current) : kind === "list" ? prefixLines(current) : insertLink(current);
  return next.value.length > maxLength ? current : next;
}
