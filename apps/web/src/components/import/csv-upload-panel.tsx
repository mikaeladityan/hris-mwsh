import { useRef, useState, type DragEvent, type ReactNode } from "react";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { formatNumber } from "@/lib/utils";
import { CsvRulesAlert } from "./csv-rules-alert";
import { csvFileProblem, formatImportLimit } from "./import-messages";
import { TemplateDownloadButton } from "./template-download-button";

/** `maxRows` is optional: a module page that does not know the row limit of its Settings value shows no number. */
export type CsvUploadRules = { maxBytes: number; maxRows?: number; requiredHeaders: readonly string[] };

interface Props {
  rules: CsvUploadRules;
  templateHref: string;
  templateFilename: string;
  /** The module hook uploads the berkas (`uploadCsv`) and owns the preview mutation. */
  onFile: (file: File) => void;
  pending: boolean;
  /** The message that the module maps from the upload error. */
  error?: string | null;
  /** The slot above the file chooser, for example a company or location choice. */
  uploadExtra?: ReactNode;
  /**
   * Called when the chosen file changes, after the client check: the file when it passes, null when the check refuses it
   * or a refused second file replaces it (employee README → BR65).
   */
  onSelect?: (file: File | null) => void;
  /** A reason that keeps "Unggah Berkas" disabled. The panel shows it under the button. The module sets it. */
  blockReason?: string | null;
}

/** The Unggah step: rules, template link, file chooser with a drop zone, and the upload button (ui.md → CsvUploadPanel). */
export function CsvUploadPanel({ rules, templateHref, templateFilename, onFile, pending, error, uploadExtra, onSelect, blockReason }: Props) {
  const inputRef = useRef<HTMLInputElement>(null);
  const [file, setFile] = useState<File | null>(null);
  const [problem, setProblem] = useState<string | null>(null);

  const take = (files: FileList | File[] | null | undefined) => {
    const list = files ? Array.from(files) : [];
    if (list.length === 0) return;
    const first = list[0];
    if (list.length > 1 || !first) {
      setFile(null);
      setProblem("Pilih satu berkas CSV saja.");
      onSelect?.(null);
      return;
    }
    const issue = csvFileProblem(first, rules.maxBytes);
    setProblem(issue);
    setFile(issue ? null : first);
    onSelect?.(issue ? null : first);
  };

  const handleDrop = (event: DragEvent<HTMLDivElement>) => {
    event.preventDefault();
    if (!pending) take(event.dataTransfer.files);
  };

  const message = problem ?? error ?? null;

  return (
    <div className="flex flex-col gap-4">
      <h2 className="text-base font-bold text-foreground">Unggah berkas CSV</h2>
      <CsvRulesAlert />
      <div className="flex flex-col gap-1 text-sm text-muted-foreground">
        <p>Kolom wajib: {rules.requiredHeaders.join(", ")}</p>
        <p>
          {rules.maxRows === undefined
            ? `Maksimal ${formatImportLimit(rules.maxBytes)}. Batas jumlah baris mengikuti pengaturan impor.`
            : `Maksimal ${formatImportLimit(rules.maxBytes)} dan ${formatNumber(rules.maxRows)} baris.`}
        </p>
      </div>
      {uploadExtra}
      <input
        ref={inputRef}
        type="file"
        className="hidden"
        accept=".csv,text/csv"
        aria-label="Pilih berkas CSV"
        onChange={(event) => {
          take(event.target.files);
          // Clear the value so that the same berkas can be chosen again after a fix.
          event.target.value = "";
        }}
      />
      <div
        data-testid="csv-drop-zone"
        onDragOver={(event) => event.preventDefault()}
        onDrop={handleDrop}
        className="flex flex-col items-center justify-between gap-3 rounded-md border border-dashed border-border p-4 text-center sm:flex-row sm:text-left"
      >
        <p className="text-sm text-muted-foreground">
          {file ? <span className="font-medium text-foreground">{file.name}</span> : "Seret berkas CSV ke sini, atau pilih dari perangkat."}
        </p>
        <Button type="button" variant="outline" disabled={pending} onClick={() => inputRef.current?.click()}>
          Pilih Berkas
        </Button>
      </div>
      {message ? (
        <Alert variant="destructive">
          <AlertDescription>{message}</AlertDescription>
        </Alert>
      ) : null}
      <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
        <TemplateDownloadButton href={templateHref} filename={templateFilename} />
        <Button type="button" disabled={!file || pending || Boolean(blockReason)} onClick={() => file && onFile(file)}>
          {pending ? "Memproses…" : "Unggah Berkas"}
        </Button>
      </div>
      {blockReason ? <p className="text-sm text-muted-foreground sm:text-right">{blockReason}</p> : null}
    </div>
  );
}
