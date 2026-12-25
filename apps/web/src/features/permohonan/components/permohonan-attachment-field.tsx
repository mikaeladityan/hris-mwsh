import { useRef } from "react";
import { X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { PERMOHONAN_FILE_ACCEPT, PERMOHONAN_FILE_MAX_COUNT } from "../permohonan-form.values";

interface Props {
    files: readonly File[];
    onChange: (files: File[]) => void;
    /** The preview says `attachment_required` (BR13). Otherwise the field is optional and says so (to3-s2-F10). */
    required: boolean;
    error?: string | undefined;
    disabled?: boolean;
}

const sizeText = (bytes: number): string => (bytes >= 1024 * 1024 ? `${(bytes / (1024 * 1024)).toFixed(1).replace(".", ",")} MB` : `${Math.max(1, Math.round(bytes / 1024))} KB`);

/** The file field of the create form: JPG, PNG, PDF, up to 3 files of 5 MB. A hidden input and a button, like the other upload fields. */
export function PermohonanAttachmentField({ files, onChange, required, error, disabled = false }: Props) {
    const inputRef = useRef<HTMLInputElement>(null);
    const full = files.length >= PERMOHONAN_FILE_MAX_COUNT;

    return (
        <div className="flex flex-col gap-1.5">
            <span className="block text-[10px] font-extrabold uppercase text-muted-foreground">
                {required ? (
                    <>
                        Lampiran<span className="ml-1 text-destructive">*</span>
                    </>
                ) : (
                    "Lampiran (opsional)"
                )}
            </span>
            <input
                ref={inputRef}
                type="file"
                multiple
                className="hidden"
                accept={PERMOHONAN_FILE_ACCEPT}
                aria-label="Pilih lampiran"
                onChange={(event) => {
                    const picked = Array.from(event.target.files ?? []);
                    if (picked.length > 0) onChange([...files, ...picked]);
                    // Clear the value so that the same file can be chosen again after a fix.
                    event.target.value = "";
                }}
            />
            <p className="text-xs text-muted-foreground">JPG, PNG, atau PDF. Maksimal 3 file, masing-masing 5 MB.</p>
            {files.length > 0 && (
                <ul className="flex flex-col gap-1">
                    {files.map((file, index) => (
                        <li key={`${file.name}-${index}`} className="flex items-center justify-between gap-2 rounded-md border border-border px-3 py-2 text-sm">
                            <span className="min-w-0 truncate">
                                {file.name} <span className="text-xs text-muted-foreground">({sizeText(file.size)})</span>
                            </span>
                            <Button
                                type="button"
                                variant="ghost"
                                size="icon"
                                disabled={disabled}
                                aria-label={`Hapus ${file.name}`}
                                onClick={() => onChange(files.filter((_, at) => at !== index))}
                            >
                                <X aria-hidden className="size-4" />
                            </Button>
                        </li>
                    ))}
                </ul>
            )}
            <div>
                <Button type="button" variant="outline" disabled={disabled || full} onClick={() => inputRef.current?.click()}>
                    Pilih Lampiran
                </Button>
            </div>
            {error ? (
                <p role="alert" className="text-xs text-destructive">
                    {error}
                </p>
            ) : null}
        </div>
    );
}
