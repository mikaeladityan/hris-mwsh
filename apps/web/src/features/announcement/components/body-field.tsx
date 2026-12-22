import { useLayoutEffect, useRef, useState } from "react";
import { Controller, type Control, type FieldPath, type FieldValues } from "react-hook-form";
import { Bold, Link2, List } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Textarea } from "@/components/ui/textarea";
import { MarkdownLite } from "@/lib/markdown-lite";
import { cn } from "@/lib/utils";
import { ANNOUNCEMENT_BODY_MAX } from "@hris/shared/announcement/announcement.schema";
import { applyMarkdownFormat, type MarkdownFormat } from "../markdown-toolbar";

interface Props<T extends FieldValues> {
  control: Control<T>;
  name: FieldPath<T>;
  error?: { message?: string };
  disabled?: boolean;
}

const ACTIONS: ReadonlyArray<{ kind: MarkdownFormat; label: string; icon: typeof Bold }> = [
  { kind: "bold", label: "Tebal", icon: Bold },
  { kind: "list", label: "Daftar", icon: List },
  { kind: "link", label: "Tautan", icon: Link2 },
];

const FORMAT_HELP = "Format yang diizinkan: **tebal**, daftar dengan “- ”, dan tautan [teks](https://…). Teks lain tampil apa adanya.";

/**
 * The body field of the announcement form (announcement/ui.md, BR28): the tabs "Tulis" and "Pratinjau", a toolbar that
 * inserts Markdown around the selection, and a counter. The preview uses the shared renderer on the client only.
 */
export function BodyField<T extends FieldValues>({ control, name, error, disabled }: Props<T>) {
  const textareaRef = useRef<HTMLTextAreaElement | null>(null);
  const pendingSelection = useRef<{ start: number; end: number } | null>(null);

  return (
    <Controller
      control={control}
      name={name}
      render={({ field }) => (
        <BodyEditor
          value={typeof field.value === "string" ? field.value : ""}
          onChange={field.onChange}
          onBlur={field.onBlur}
          fieldRef={field.ref}
          textareaRef={textareaRef}
          pendingSelection={pendingSelection}
          error={error}
          disabled={disabled}
        />
      )}
    />
  );
}

interface EditorProps {
  value: string;
  onChange: (value: string) => void;
  onBlur: () => void;
  fieldRef: (element: HTMLTextAreaElement | null) => void;
  textareaRef: { current: HTMLTextAreaElement | null };
  pendingSelection: { current: { start: number; end: number } | null };
  error?: { message?: string };
  disabled?: boolean;
}

function BodyEditor({ value, onChange, onBlur, fieldRef, textareaRef, pendingSelection, error, disabled }: EditorProps) {
  // The toolbar edits the textarea, so it works on the tab "Tulis" only.
  const [tab, setTab] = useState("write");

  // The selection is set after React has written the new text into the textarea.
  useLayoutEffect(() => {
    const pending = pendingSelection.current;
    const element = textareaRef.current;
    if (!pending || !element) return;
    pendingSelection.current = null;
    element.focus();
    element.setSelectionRange(pending.start, pending.end);
  }, [value, pendingSelection, textareaRef]);

  const apply = (kind: MarkdownFormat) => {
    const element = textareaRef.current;
    const current = { value, selectionStart: element?.selectionStart ?? value.length, selectionEnd: element?.selectionEnd ?? value.length };
    const next = applyMarkdownFormat(kind, current, ANNOUNCEMENT_BODY_MAX);
    if (next.value === value) return;
    pendingSelection.current = { start: next.selectionStart, end: next.selectionEnd };
    onChange(next.value);
  };

  return (
    <div className="w-full space-y-1.5">
      <label htmlFor="announcement-body" className="block text-[10px] font-extrabold uppercase text-muted-foreground">
        Isi Pengumuman<span className="ml-1 text-destructive">*</span>
      </label>
      <Tabs value={tab} onValueChange={setTab}>
        <div className="flex flex-wrap items-center justify-between gap-2">
          <TabsList>
            <TabsTrigger value="write">Tulis</TabsTrigger>
            <TabsTrigger value="preview">Pratinjau</TabsTrigger>
          </TabsList>
          <div className="flex gap-1" role="toolbar" aria-label="Format teks">
            {ACTIONS.map(({ kind, label, icon: Icon }) => (
              <Button key={kind} type="button" variant="outline" size="sm" disabled={disabled || tab !== "write"} onClick={() => apply(kind)}>
                <Icon aria-hidden className="size-4" /> {label}
              </Button>
            ))}
          </div>
        </div>
        <TabsContent value="write" className="space-y-1.5">
          <Textarea
            id="announcement-body"
            ref={(element) => {
              textareaRef.current = element;
              fieldRef(element);
            }}
            value={value}
            onChange={(event) => onChange(event.target.value)}
            onBlur={onBlur}
            disabled={disabled}
            maxLength={ANNOUNCEMENT_BODY_MAX}
            aria-invalid={Boolean(error)}
            aria-describedby={error?.message ? "announcement-body-help announcement-body-error" : "announcement-body-help"}
            className={cn("min-h-48 font-mono text-sm", error && "border-destructive/25")}
          />
        </TabsContent>
        <TabsContent value="preview" className="min-h-48 rounded-md border border-border bg-card p-3">
          {value.trim() === "" ? <p className="text-sm text-muted-foreground">Belum ada isi.</p> : <MarkdownLite text={value} />}
        </TabsContent>
      </Tabs>
      <div className="flex items-start justify-between gap-2">
        <p id="announcement-body-help" className="text-xs text-muted-foreground">
          {FORMAT_HELP}
        </p>
        <span className="shrink-0 text-xs tabular-nums text-muted-foreground">{`${value.length.toLocaleString("id-ID")} / ${ANNOUNCEMENT_BODY_MAX.toLocaleString("id-ID")}`}</span>
      </div>
      {error?.message && (
        <p id="announcement-body-error" role="alert" className="mt-1 text-xs text-destructive">
          {error.message}
        </p>
      )}
    </div>
  );
}
