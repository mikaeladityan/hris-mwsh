import { Fragment, type ReactNode } from "react";
import { cn } from "@/lib/utils";
import { parseMarkdownLite, type BlockNode, type InlineNode } from "./parse";

// The only place that turns Markdown text into elements. It builds React elements from the typed tree of `parse.ts`
// and never sets inner HTML, so a body can never add a tag, an attribute, or a script (FS03, N15).

function renderInline(node: InlineNode, key: string): ReactNode {
  switch (node.kind) {
    case "text":
      return <Fragment key={key}>{node.value}</Fragment>;
    case "break":
      return <br key={key} />;
    case "bold":
      return <strong key={key}>{node.value}</strong>;
    case "anchor":
      return (
        <a
          key={key}
          href={node.href}
          target="_blank"
          rel="noopener noreferrer nofollow"
          className="text-primary underline underline-offset-2"
        >
          {node.text}
        </a>
      );
  }
}

function renderBlock(block: BlockNode, key: string): ReactNode {
  if (block.kind === "list") {
    return (
      <ul key={key} className="list-disc space-y-1 pl-5">
        {block.items.map((item, i) => (
          <li key={`${key}-${i}`}>{item.map((node, j) => renderInline(node, `${key}-${i}-${j}`))}</li>
        ))}
      </ul>
    );
  }
  return <p key={key}>{block.children.map((node, i) => renderInline(node, `${key}-${i}`))}</p>;
}

interface MarkdownLiteProps {
  /** The raw Markdown text of a version body. */
  text: string;
  className?: string;
}

/** Render the closed Markdown subset of BR28: paragraphs, line breaks, bullet lists, bold, and https links. */
export function MarkdownLite({ text, className }: MarkdownLiteProps) {
  return (
    <div className={cn("flex flex-col gap-3 break-words text-sm", className)}>
      {parseMarkdownLite(text).map((block, i) => renderBlock(block, `b${i}`))}
    </div>
  );
}
