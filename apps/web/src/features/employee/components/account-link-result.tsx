import { useEffect, useRef, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useAtomValue, useSetAtom } from "jotai";
import { AccountLinkWhatsAppButton, formatLinkDateTime } from "@/components/account-link";
import { usePageTitle } from "@/components/providers/page-title";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { AccountLinkBulkItem } from "@/lib/account-link";
import { downloadCsv } from "@/lib/csv-file";
import { accountLinkRunAtom, buildLinkListCsv, linkListFilename, runSummary } from "../account-link-run";
import { ACCOUNT_LINK_SKIP_REASON_LABELS } from "../employee.labels";

const EMPTY = "—";

function resultText(item: AccountLinkBulkItem): string {
    if (item.result === "CREATED") return "Tautan dibuat";
    if (item.result === "FAILED") return "Gagal: coba buat lagi";
    return `Dilewati: ${item.skip_reason ? ACCOUNT_LINK_SKIP_REASON_LABELS[item.skip_reason] : EMPTY}`;
}

/**
 * `/employee/account-links/result` (AA-AC20, AA-AC22). The result holds live links. It is taken into component state at the
 * first render, shown once, and cleared from the atom when the page unmounts. A result of another account is ignored.
 * The holder has the identity of the session as its `key`: when the account changes (sign-out, sign-in, act-as) the old holder
 * unmounts, its cleanup clears the result, and the new holder reads nothing that belongs to the account before.
 */
export function AccountLinkResult() {
    const user = useAtomValue(currentUserAtom);
    return <AccountLinkResultHolder key={user?.id ?? "no-session"} />;
}

function AccountLinkResultHolder() {
    usePageTitle("Hasil Pembuatan Tautan");
    const user = useAtomValue(currentUserAtom);
    const run = useAtomValue(accountLinkRunAtom);
    const clearRun = useSetAtom(accountLinkRunAtom);
    // StrictMode runs the cleanup once between two renders: read the atom once, into state.
    const [result] = useState(() => (run && user && run.accountId === user.id ? run.result : null));
    const [downloaded, setDownloaded] = useState(false);
    const downloading = useRef(false);

    useEffect(() => () => clearRun(null), [clearRun]);

    if (!result) {
        return (
            <div className="flex w-full flex-col items-center gap-3 py-16 text-center">
                <h1 className="text-2xl font-bold tracking-tight">Hasil tidak tersedia</h1>
                <p className="text-sm text-muted-foreground">Daftar tautan tidak dapat dibuka lagi. Buat tautan baru dari Daftar Karyawan.</p>
                <Button asChild>
                    <Link to="/employee">Ke Daftar Karyawan</Link>
                </Button>
            </div>
        );
    }

    const download = () => {
        if (downloading.current) return;
        downloading.current = true;
        downloadCsv(linkListFilename(new Date()), buildLinkListCsv(result.items));
        setDownloaded(true);
    };

    return (
        <div className="flex w-full flex-col gap-5">
            <Link to="/employee" className="text-sm text-muted-foreground hover:underline">
                ‹ Daftar Karyawan
            </Link>
            <div className="flex flex-wrap items-center justify-between gap-2">
                <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Hasil Pembuatan Tautan</h1>
                <Button onClick={download} disabled={downloaded || result.counts.created === 0}>
                    {downloaded ? "Daftar sudah diunduh" : "Unduh Daftar Tautan (CSV)"}
                </Button>
            </div>
            <Alert>
                <AlertTitle>Ringkasan</AlertTitle>
                <AlertDescription>{runSummary(result.counts)}</AlertDescription>
            </Alert>
            <div className="overflow-auto rounded-md border border-border">
                <Table>
                    <TableHeader>
                        <TableRow>
                            <TableHead>Nomor</TableHead>
                            <TableHead>Nama</TableHead>
                            <TableHead>Hasil</TableHead>
                            <TableHead>Berlaku Sampai</TableHead>
                            <TableHead>WhatsApp</TableHead>
                        </TableRow>
                    </TableHeader>
                    <TableBody>
                        {result.items.map((item) => (
                            <TableRow key={item.employee_id}>
                                <TableCell className="font-bold">{item.employee_number ?? EMPTY}</TableCell>
                                <TableCell>{item.full_name ?? EMPTY}</TableCell>
                                <TableCell>{resultText(item)}</TableCell>
                                <TableCell>{item.expires_at ? formatLinkDateTime(item.expires_at) : EMPTY}</TableCell>
                                <TableCell>
                                    {item.result === "CREATED" && item.link && item.purpose && item.expires_at ? (
                                        <AccountLinkWhatsAppButton
                                            issued={{
                                                link: item.link,
                                                purpose: item.purpose,
                                                expires_at: item.expires_at,
                                                whatsapp_number: item.whatsapp_number ?? null,
                                            }}
                                            name={(item.full_name ?? "").split(" ")[0] ?? ""}
                                        />
                                    ) : null}
                                </TableCell>
                            </TableRow>
                        ))}
                    </TableBody>
                </Table>
            </div>
        </div>
    );
}
