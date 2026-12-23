import { describe, expect, it } from "vitest";
import { isValidLinkTarget, parseMarkdownLite, type BlockNode, type InlineNode } from "@/lib/markdown-lite/parse";

// The vectors V1 to V11 of `docs/modules/announcement/data.md` → Text format (renderer column).
// The server test (`markdown_test.go`) copies the same list.

const text = (value: string): InlineNode => ({ kind: "text", value });
const para = (...children: InlineNode[]): BlockNode => ({ kind: "paragraph", children });

/** Collect every node kind of a tree, to prove that no other kind exists. */
function kindsOf(blocks: readonly BlockNode[]): Set<string> {
  const kinds = new Set<string>();
  const inline = (nodes: readonly InlineNode[]) => nodes.forEach((n) => kinds.add(n.kind));
  for (const block of blocks) {
    kinds.add(block.kind);
    if (block.kind === "paragraph") inline(block.children);
    else block.items.forEach(inline);
  }
  return kinds;
}

const hasAnchor = (blocks: readonly BlockNode[]): boolean => kindsOf(blocks).has("anchor");

describe("parseMarkdownLite vectors that build elements (AC53)", () => {
  it("V1: bold inside one paragraph", () => {
    expect(parseMarkdownLite("Halo **tim**")).toEqual([para(text("Halo "), { kind: "bold", value: "tim" })]);
  });

  it("V2: two bullet lines make one list with two items", () => {
    expect(parseMarkdownLite("- satu\n- dua")).toEqual([{ kind: "list", items: [[text("satu")], [text("dua")]] }]);
  });

  it("V3: an https link makes one anchor", () => {
    expect(parseMarkdownLite("[situs](https://x.id/p?q=1)")).toEqual([
      para({ kind: "anchor", text: "situs", href: "https://x.id/p?q=1" }),
    ]);
  });
});

describe("parseMarkdownLite vectors that stay literal (BR28, N15)", () => {
  it.each([
    ["V4 http link", "[a](http://x.id)"],
    ["V5 javascript link", "[a](javascript:alert(1))"],
    ["V6 data link", "[a](data:text/html,x)"],
    ["V7 image syntax", "![i](https://x.id/i.png)"],
    ["V11 target with a space", "[a](https://x.id/a b)"],
  ])("%s gives literal text and no anchor", (_name, input) => {
    const tree = parseMarkdownLite(input);
    expect(hasAnchor(tree)).toBe(false);
    expect(kindsOf(tree)).toEqual(new Set(["paragraph", "text"]));
  });

  it("V5 keeps the raw text of the link syntax up to the first closing parenthesis", () => {
    const tree = parseMarkdownLite("[a](javascript:alert(1))");
    const flat = (tree[0] as Extract<BlockNode, { kind: "paragraph" }>).children.map((n) => (n.kind === "text" ? n.value : "")).join("");
    expect(flat).toBe("[a](javascript:alert(1))");
  });

  it("V7 shows the whole image syntax as text, not a link inside it", () => {
    expect(parseMarkdownLite("![i](https://x.id/i.png)")).toEqual([para(text("![i](https://x.id/i.png)"))]);
  });

  it("V8: HTML stays literal text", () => {
    expect(parseMarkdownLite("<b>x</b>")).toEqual([para(text("<b>x</b>"))]);
    expect(parseMarkdownLite("<img src=x onerror=alert(1)>")).toEqual([para(text("<img src=x onerror=alert(1)>"))]);
  });

  it("V9: a heading mark and single asterisks stay literal text", () => {
    expect(parseMarkdownLite("# judul")).toEqual([para(text("# judul"))]);
    expect(parseMarkdownLite("*miring*")).toEqual([para(text("*miring*"))]);
  });

  it("V10: a link target of 2,049 characters is literal, 2,048 is an anchor", () => {
    const prefix = "https://x.id/";
    const ok = prefix + "a".repeat(2048 - prefix.length);
    const long = ok + "a";
    expect(ok).toHaveLength(2048);
    expect(long).toHaveLength(2049);
    expect(hasAnchor(parseMarkdownLite(`[a](${long})`))).toBe(false);
    expect(hasAnchor(parseMarkdownLite(`[a](${ok})`))).toBe(true);
  });
});

describe("parseMarkdownLite blocks", () => {
  it("a blank line splits paragraphs and a single newline is a line break", () => {
    expect(parseMarkdownLite("satu\ndua\n\ntiga")).toEqual([
      para(text("satu"), { kind: "break" }, text("dua")),
      para(text("tiga")),
    ]);
  });

  it("accepts CRLF input", () => {
    expect(parseMarkdownLite("satu\r\ndua")).toEqual([para(text("satu"), { kind: "break" }, text("dua"))]);
  });

  it("a paragraph, a list, and a paragraph keep their order", () => {
    const tree = parseMarkdownLite("Daftar:\n- a\n- b\nSelesai");
    expect(tree.map((b) => b.kind)).toEqual(["paragraph", "list", "paragraph"]);
  });

  it("a dash without a space is not a bullet", () => {
    expect(parseMarkdownLite("-satu")).toEqual([para(text("-satu"))]);
  });

  it("empty input gives an empty tree", () => {
    expect(parseMarkdownLite("")).toEqual([]);
    expect(parseMarkdownLite("\n\n")).toEqual([]);
  });

  it("returns only the five node kinds and text", () => {
    const tree = parseMarkdownLite("Halo **tim**\nbaris\n\n- [situs](https://x.id)\n- dua");
    expect([...kindsOf(tree)].sort()).toEqual(["anchor", "bold", "break", "list", "paragraph", "text"]);
  });
});

describe("parseMarkdownLite inline rules", () => {
  it("bold is not nested and an unclosed or empty marker stays literal", () => {
    expect(parseMarkdownLite("**a")).toEqual([para(text("**a"))]);
    expect(parseMarkdownLite("****")).toEqual([para(text("****"))]);
    expect(parseMarkdownLite("**a** dan **b**")).toEqual([
      para({ kind: "bold", value: "a" }, text(" dan "), { kind: "bold", value: "b" }),
    ]);
  });

  it("link text takes no bold and no bracket", () => {
    const tree = parseMarkdownLite("[a[b](https://x.id)");
    expect(tree).toEqual([para(text("[a"), { kind: "anchor", text: "b", href: "https://x.id" })]);
  });

  it("a bullet item holds inline forms", () => {
    expect(parseMarkdownLite("- **a** [b](https://x.id)")).toEqual([
      {
        kind: "list",
        items: [[{ kind: "bold", value: "a" }, text(" "), { kind: "anchor", text: "b", href: "https://x.id" }]],
      },
    ]);
  });
});

describe("isValidLinkTarget (BR28)", () => {
  it.each([
    ["https://x.id", true],
    ["https://x.id/p?q=1#a", true],
    ["http://x.id", false],
    ["HTTPS://x.id", false],
    ["https://", false],
    ["https:///path", false],
    ["https://x.id/a b", false],
    ["https://x.id/a\tb", false],
    ["https://x.id/a\u0000b", false],
    ["javascript:alert(1)", false],
    ["", false],
  ])("%j → %s", (target, expected) => {
    expect(isValidLinkTarget(target)).toBe(expected);
  });
});
