/** @vitest-environment jsdom */
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { MarkdownLite } from "@/lib/markdown-lite";

describe("MarkdownLite (BR28, AC53)", () => {
  it("renders V1 to V3 as one paragraph with bold, a list of two items, and one safe anchor", () => {
    const { container } = render(
      <MarkdownLite text={"Halo **tim**\n\n- satu\n- dua\n\n[situs](https://x.id/p?q=1)"} />,
    );

    const paragraphs = container.querySelectorAll("p");
    expect(paragraphs).toHaveLength(2);
    expect(paragraphs[0]?.textContent).toBe("Halo tim");
    expect(container.querySelectorAll("strong")).toHaveLength(1);
    expect(container.querySelector("strong")?.textContent).toBe("tim");

    const items = container.querySelectorAll("ul > li");
    expect([...items].map((li) => li.textContent)).toEqual(["satu", "dua"]);

    const anchors = container.querySelectorAll("a");
    expect(anchors).toHaveLength(1);
    expect(anchors[0]?.getAttribute("href")).toBe("https://x.id/p?q=1");
    expect(anchors[0]?.getAttribute("rel")).toBe("noopener noreferrer nofollow");
    expect(anchors[0]?.getAttribute("target")).toBe("_blank");
    expect(anchors[0]?.textContent).toBe("situs");
  });

  it("renders an img tag as a text node with no img and no script element (AC53)", () => {
    const { container } = render(<MarkdownLite text={"<img src=x onerror=alert(1)>"} />);
    expect(container.querySelector("img")).toBeNull();
    expect(container.querySelector("script")).toBeNull();
    expect(screen.getByText("<img src=x onerror=alert(1)>")).toBeTruthy();
  });

  it("renders a script tag as text (AC45)", () => {
    const { container } = render(<MarkdownLite text={"<script>alert(1)</script>"} />);
    expect(container.querySelector("script")).toBeNull();
    expect(container.textContent).toBe("<script>alert(1)</script>");
  });

  it.each([
    ["V4", "[a](http://x.id)"],
    ["V5", "[a](javascript:alert(1))"],
    ["V6", "[a](data:text/html,x)"],
    ["V7", "![i](https://x.id/i.png)"],
    ["V11", "[a](https://x.id/a b)"],
  ])("%s gives literal text and no anchor, no image", (_name, input) => {
    const { container } = render(<MarkdownLite text={input} />);
    expect(container.querySelector("a")).toBeNull();
    expect(container.querySelector("img")).toBeNull();
    expect(container.textContent).toBe(input);
  });

  it("renders a line break between lines of one paragraph", () => {
    const { container } = render(<MarkdownLite text={"satu\ndua"} />);
    expect(container.querySelectorAll("p")).toHaveLength(1);
    expect(container.querySelectorAll("br")).toHaveLength(1);
  });

  it("renders nothing for an empty text", () => {
    const { container } = render(<MarkdownLite text="" />);
    expect(container.querySelectorAll("p, ul")).toHaveLength(0);
  });

  it("passes className to the root element only", () => {
    const { container } = render(<MarkdownLite text="a" className="custom-root" />);
    expect(container.firstElementChild?.className).toContain("custom-root");
  });
});
