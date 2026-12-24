import { useRef } from "react";
import type { ChangeEvent } from "react";
import { useSetAtom } from "jotai";
import { Loader2, PenLine, RefreshCw, Trash2, Upload } from "lucide-react";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { errorAtom } from "@/shared/store";
import { useFormSignature, useSignature, useSignatureImageRetry } from "../use.signature";

const ACCEPTED_TYPES = ["image/png", "image/jpeg", "image/webp"];
const MAX_BYTES = 2 * 1024 * 1024;

export function SignatureCard() {
    const { data: signature, isLoading, isError, refetch, isFetching } = useSignature();
    const { uploadSignature, deleteSignature } = useFormSignature();
    const { imageFailed, onImageError, resetImageRetry } = useSignatureImageRetry(signature?.id, refetch);
    const setErr = useSetAtom(errorAtom);
    const inputRef = useRef<HTMLInputElement>(null);

    const busy = uploadSignature.isPending || deleteSignature.isPending;

    const handleFile = (event: ChangeEvent<HTMLInputElement>) => {
        const file = event.target.files?.[0];
        event.target.value = "";
        if (!file) return;
        if (!ACCEPTED_TYPES.includes(file.type)) {
            setErr({ message: "Format tanda tangan harus PNG, JPEG, atau WebP" });
            return;
        }
        if (file.size > MAX_BYTES) {
            setErr({ message: "Ukuran tanda tangan maksimal 2 MB" });
            return;
        }
        uploadSignature.mutate(file);
    };

    const reload = () => {
        resetImageRetry();
        void refetch();
    };

    const pickFile = () => inputRef.current?.click();

    return (
        // The anchor of the Beranda shortcut "Tanda Tangan" (schedule BR64).
        <Card id="tanda-tangan" className="scroll-mt-4 border-border rounded-md shadow-none">
            <CardHeader className="flex flex-row items-center gap-3">
                <div className="p-2.5 bg-primary/10 rounded-md">
                    <PenLine className="w-5 h-5 text-primary" />
                </div>
                <CardTitle className="text-base font-bold text-foreground">Tanda Tangan</CardTitle>
            </CardHeader>
            <CardContent className="flex flex-col gap-4">
                <input
                    ref={inputRef}
                    type="file"
                    className="hidden"
                    accept={ACCEPTED_TYPES.join(",")}
                    onChange={handleFile}
                    aria-label="Pilih file tanda tangan"
                />

                {isLoading ? (
                    <Skeleton className="h-32 w-full rounded-md" />
                ) : isError || imageFailed ? (
                    <div className="flex h-32 flex-col items-center justify-center gap-2 rounded-md border border-dashed border-border text-center">
                        <p className="text-sm text-muted-foreground">Tanda tangan gagal dimuat</p>
                        <Button variant="outline" size="sm" type="button" onClick={reload} disabled={isFetching}>
                            <RefreshCw className={`mr-2 h-4 w-4 ${isFetching ? "animate-spin" : ""}`} />
                            Muat ulang
                        </Button>
                    </div>
                ) : signature ? (
                    // White "paper" background on purpose: dark ink must stay visible in dark mode.
                    <div className="flex h-32 items-center justify-center rounded-md border border-dashed border-border bg-card p-3">
                        <img
                            src={signature.url}
                            alt="Tanda tangan"
                            onError={onImageError}
                            className="max-h-full max-w-full object-contain"
                        />
                    </div>
                ) : (
                    <div className="flex h-32 flex-col items-center justify-center gap-1 rounded-md border border-dashed border-border text-center">
                        <p className="text-sm text-muted-foreground">Belum ada tanda tangan</p>
                        <p className="text-[10px] text-muted-foreground">PNG transparan disarankan, maks 2 MB</p>
                    </div>
                )}

                {!isLoading && !isError && (
                    <div className="flex flex-wrap justify-center gap-2">
                        <Button variant="outline" size="sm" type="button" onClick={pickFile} disabled={busy}>
                            {uploadSignature.isPending ? (
                                <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                            ) : (
                                <Upload className="mr-2 h-4 w-4" />
                            )}
                            {signature ? "Ganti" : "Upload"}
                        </Button>
                        {signature && (
                            <ConfirmDialog
                                trigger={
                                    <Button
                                        variant="ghost"
                                        size="sm"
                                        type="button"
                                        disabled={busy}
                                        className="text-destructive hover:bg-destructive/10 hover:text-destructive font-bold"
                                    >
                                        <Trash2 className="mr-2 h-4 w-4" />
                                        Hapus
                                    </Button>
                                }
                                title="Hapus tanda tangan?"
                                description="Tanda tangan aktif akan dinonaktifkan. Anda dapat mengunggah tanda tangan baru kapan saja."
                                confirmLabel="Hapus"
                                variant="destructive"
                                isPending={deleteSignature.isPending}
                                onConfirm={() => deleteSignature.mutateAsync()}
                            />
                        )}
                    </div>
                )}
            </CardContent>
        </Card>
    );
}
