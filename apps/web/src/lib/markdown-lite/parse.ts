// Pure parser of the closed Markdown subset of BR28 (`docs/modules/announcement/data.md` → Text format).
// It returns a typed tree. The renderer turns the tree into React elements and nothing else does (FS03, N15).
// The Go check (`markdown.go`) validates the same grammar; a difference between the two sides can only turn a link
// into literal text, never into an unsafe anchor.

export type InlineNode =
  | { kind: "text"; value: string }
  | { kind: "break" }
  | { kind: "bold"; value: string }
  | { kind: "anchor"; text: string; href: string };

export type BlockNode = { kind: "paragraph"; children: InlineNode[] } | { kind: "list"; items: InlineNode[][] };

/** The longest link target that an anchor accepts. */
export const LINK_TARGET_MAX = 2048;

const HTTPS_PREFIX = "https://";
const BULLET_PREFIX = "- ";
const BOLD_MARK = "**";

// A space or a control character in the target (C0, DEL, C1) makes the syntax a literal text.
// eslint-disable-next-line no-control-regex -- the rule is the point of this check
const WHITESPACE_OR_CONTROL = /[\s\u0000-\u001f\u007f-\u009f]/u;

/** A valid anchor target: `https://`, a non-empty host, at most 2,048 characters, no space, no control character. */
export function isValidLinkTarget(target: string): boolean {
  if (target.length === 0 || target.length > LINK_TARGET_MAX) return false;
  if (!target.startsWith(HTTPS_PREFIX)) return false;
  if (WHITESPACE_OR_CONTROL.test(target)) return false;
  const host = target.slice(HTTPS_PREFIX.length).split(/[/?#]/, 1)[0] ?? "";
  return host.length > 0;
}

type LinkSyntax = { text: string; target: string; end: number };

/** Match `[text](target)` at `start` (the index of `[`). `end` is the index after the closing parenthesis. */
function matchLinkSyntax(input: string, start: number): LinkSyntax | null {
  const close = input.indexOf("]", start + 1);
  if (close === -1 || input[close + 1] !== "(") return null;
  const text = input.slice(start + 1, close);
  if (text.length === 0 || text.includes("[")) return null;
  const targetEnd = input.indexOf(")", close + 2);
  if (targetEnd === -1) return null;
  return { text, target: input.slice(close + 2, targetEnd), end: targetEnd + 1 };
}

/** Parse one line of inline text. Everything that is not bold or a valid link stays literal. */
function parseInline(line: string): InlineNode[] {
  const nodes: InlineNode[] = [];
  let buffer = "";
  const flush = () => {
    if (buffer.length > 0) nodes.push({ kind: "text", value: buffer });
    buffer = "";
  };

  let i = 0;
  while (i < line.length) {
    if (line.startsWith(BOLD_MARK, i)) {
      const close = line.indexOf(BOLD_MARK, i + BOLD_MARK.length);
      if (close > i + BOLD_MARK.length) {
        flush();
        nodes.push({ kind: "bold", value: line.slice(i + BOLD_MARK.length, close) });
        i = close + BOLD_MARK.length;
        continue;
      }
    }

    // Image syntax `![text](target)` is never an element: its whole text stays literal.
    const linkStart = line[i] === "!" && line[i + 1] === "[" ? i + 1 : line[i] === "[" ? i : -1;
    if (linkStart !== -1) {
      const link = matchLinkSyntax(line, linkStart);
      if (link !== null) {
        if (linkStart === i && isValidLinkTarget(link.target)) {
          flush();
          nodes.push({ kind: "anchor", text: link.text, href: link.target });
        } else {
          buffer += line.slice(i, link.end);
        }
        i = link.end;
        continue;
      }
    }

    buffer += line[i];
    i += 1;
  }
  flush();
  return nodes;
}

const isBlank = (line: string): boolean => line.trim().length === 0;

/** Parse the body of an announcement into blocks. A blank line separates blocks; a newline is a line break. */
export function parseMarkdownLite(input: string): BlockNode[] {
  const blocks: BlockNode[] = [];
  let paragraph: string[] = [];
  let items: string[] = [];

  const flushParagraph = () => {
    if (paragraph.length === 0) return;
    const children: InlineNode[] = [];
    paragraph.forEach((line, index) => {
      if (index > 0) children.push({ kind: "break" });
      children.push(...parseInline(line));
    });
    blocks.push({ kind: "paragraph", children });
    paragraph = [];
  };
  const flushList = () => {
    if (items.length === 0) return;
    blocks.push({ kind: "list", items: items.map(parseInline) });
    items = [];
  };

  for (const line of input.replace(/\r\n?/g, "\n").split("\n")) {
    if (isBlank(line)) {
      flushParagraph();
      flushList();
    } else if (line.startsWith(BULLET_PREFIX)) {
      flushParagraph();
      items.push(line.slice(BULLET_PREFIX.length));
    } else {
      flushList();
      paragraph.push(line);
    }
  }
  flushParagraph();
  flushList();
  return blocks;
}
