import { useState } from "react";
import { Download } from "lucide-react";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { usePermissions } from "@/features/auth/use.permissions";
import type { ResponseEmployeeImportBatchDTO } from "@/lib/contract-types";
import { downloadBlob } from "@/lib/utils";
import { PERMISSIONS } from "@/shared/permissions";
import { useActionImportDownload } from "../use.import-form";

const GONE_TEXT = "Daftar kata sandi awal sudah diunduh atau kedaluwarsa. Minta HR membuat tautan aktivasi untuk karyawan yang belum masuk.";

/**
 * The group "Kata Sandi Awal" (`employee/ui.md` → Credential download, BR55). Only the uploader of a PUBLISHED batch sees it.
 * The page never shows a username or a password: the file goes straight to the browser download (AB32).
 */
export function ImportCredentials({ batch }: { batch: ResponseEmployeeImportBatchDTO }) {
    const { has } = usePermissions();
    const { credentials } = useActionImportDownload();
    const [confirmOpen, setConfirmOpen] = useState(false);
    const [downloaded, setDownloaded] = useState(false);
    // A 404 or a 500: the list is gone or the call failed. The same Alert with the reset advice shows (AC115, AC117).
    const [gone, setGone] = useState(false);

    if (!has(PERMISSIONS.employee.import) || !batch.uploaded_by_me || batch.status !== "PUBLISHED") return null;
    // A batch published after the release holds no file: the group stays hidden (EA-AC3). The group of a file that was
    // just downloaded or that failed to download stays until the page closes.
    if (!batch.credentials_available && !downloaded && !gone) return null;

    const download = () =>
        credentials.mutate(batch.id, {
            onSuccess: (file) => {
                downloadBlob(file.blob, file.filename);
                setDownloaded(true);
            },
            onError: () => setGone(true),
        });

    return (
        <section data-testid="import-credentials" aria-label="Kata Sandi Awal" className="space-y-3">
            <h2 className="text-sm font-bold text-foreground">Kata Sandi Awal</h2>
            {downloaded ? (
                <p className="text-sm text-foreground">Daftar sudah diunduh.</p>
            ) : gone ? (
                <Alert>
                    <AlertDescription>{GONE_TEXT}</AlertDescription>
                </Alert>
            ) : (
                <>
                    <Alert variant="warning">
                        <AlertTitle>Kata sandi awal</AlertTitle>
                        <AlertDescription>
                            <p>
                                Daftar ini hanya dapat diunduh satu kali dan kedaluwarsa setelah batch selesai. Setelah itu kata sandi tidak dapat ditampilkan
                                lagi; minta HR membuat tautan aktivasi untuk karyawan yang belum masuk.
                            </p>
                            <p>Berkas berisi kolom Nomor Karyawan, Nama Lengkap, Username, Kata Sandi Awal, dan Aktif Mulai.</p>
                        </AlertDescription>
                    </Alert>
                    <Button type="button" variant="outline" disabled={credentials.isPending} onClick={() => setConfirmOpen(true)}>
                        <Download />
                        Unduh Daftar (sekali)
                    </Button>
                    <ConfirmDialog
                        open={confirmOpen}
                        onOpenChange={setConfirmOpen}
                        title="Unduh daftar kata sandi awal?"
                        description="Daftar hanya bisa diunduh satu kali."
                        confirmLabel="Unduh"
                        onConfirm={download}
                    />
                </>
            )}
        </section>
    );
}
