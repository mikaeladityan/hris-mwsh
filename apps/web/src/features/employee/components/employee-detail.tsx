import { useState } from "react";
import { Link, notFound } from "@tanstack/react-router";
import { useAtomValue } from "jotai";
import { ChevronLeft } from "lucide-react";
import { Can } from "@/components/auth/can";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { currentUserAtom } from "@/features/auth/auth.store";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/ui/status-pill";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { ApiClientError } from "@/lib/api-error";
import { formatCalendarDate } from "@/lib/utils";
import { PERMISSIONS } from "@/shared/permissions";
import type { EmployeeDetailTabs } from "@hris/shared/employee/employee-detail-query.schema";
import { EMPLOYEE_ACCOUNT_STATUS_LABELS, EMPLOYEE_GENDER_LABELS, EMPLOYEE_STATUS_LABELS, EMPLOYEE_STATUS_STYLES } from "../employee.labels";
import { AssignmentTab } from "@/features/organization/components/assignment-tab";
import { ContractTab } from "@/features/organization/components/contract-tab";
import { useEmployeeDetail } from "../use.employee";
import { AccountReactivateButton } from "./account-reactivate-button";
import { EmployeeEditPanel } from "./employee-edit-panel";
import { StatusDialog } from "./status-dialog";
import { StatusHistory } from "./status-history";

type Tab = (typeof EmployeeDetailTabs)[number];
type Props = {
    id: string;
    tab?: Tab;
    onTabChange: (tab: Tab) => void;
    /** The `Per tanggal` filter of the Penempatan tab (URL `as_of`). */
    asOf?: string;
    onAsOfChange?: (asOf: string | undefined) => void;
};

const EMPTY = "—";
// INACTIVE and CANCELLED are final: the record is read-only (BR7, E-AC10).
const FINAL_STATUSES = ["INACTIVE", "CANCELLED"];
const calendarDate = (value: string | null) => (value ? formatCalendarDate(new Date(value)) : EMPTY);

const Fact = ({ label, value }: { label: string; value: string }) => (
    <div className="flex flex-col gap-0.5">
        <dt className="text-[10px] font-extrabold uppercase text-muted-foreground">{label}</dt>
        <dd className="text-sm text-foreground">{value}</dd>
    </div>
);

const Group = ({ title, children, actions }: { title: string; children: React.ReactNode; actions?: React.ReactNode }) => (
    <section aria-label={title} className="space-y-3">
        <h2 className="text-sm font-bold text-foreground">{title}</h2>
        <dl className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">{children}</dl>
        {actions}
    </section>
);

/**
 * `/employee/$id`: object page, display mode (employee/ui.md; DS-F03). Tabs Ringkasan, Penempatan, Kontrak, and Riwayat Status.
 * The tab Kontrak mounts here when its component exists (organization T43); until then its URL value falls back.
 */
export function EmployeeDetail({ id, tab, onTabChange, asOf, onAsOfChange }: Props) {
    const detail = useEmployeeDetail(id);
    const [editOpen, setEditOpen] = useState(false);
    const [statusOpen, setStatusOpen] = useState(false);
    const me = useAtomValue(currentUserAtom);
    const employee = detail.data;
    usePageTitle(employee ? `${employee.employee_number} · ${employee.full_name}` : "Detail Karyawan");

    if (detail.isError) {
        // A missing or out-of-scope record is the standard not-found page (BR14, ADR 0035).
        if (detail.error instanceof ApiClientError && detail.error.status === 404) throw notFound();
        return <TableLoadError object="karyawan" onRetry={() => void detail.refetch()} />;
    }
    if (!employee) {
        return (
            <div className="flex flex-col gap-4" aria-busy="true">
                <Skeleton className="h-8 w-72" />
                <Skeleton className="h-40 w-full" />
            </div>
        );
    }

    const active: Tab = tab === "riwayat" || tab === "penempatan" || tab === "kontrak" ? tab : "ringkasan";
    const isFinal = FINAL_STATUSES.includes(employee.status);
    const isOwnEmployee = employee.account !== null && employee.account.id === me?.id;
    const title = `${employee.employee_number} · ${employee.full_name}`;

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex flex-col gap-2">
                <Link to="/employee" className="inline-flex w-fit items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground">
                    <ChevronLeft aria-hidden className="size-4" /> Daftar Karyawan
                </Link>
                <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex flex-wrap items-center gap-3">
                        <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">{title}</h1>
                        <StatusPill className={EMPLOYEE_STATUS_STYLES[employee.status]}>{EMPLOYEE_STATUS_LABELS[employee.status]}</StatusPill>
                    </div>
                    {!isFinal && (
                        <div className="flex items-center gap-2">
                            <Can perm={PERMISSIONS.employee.manage}>
                                <Button type="button" variant="outline" onClick={() => setEditOpen(true)}>
                                    Ubah Data
                                </Button>
                            </Can>
                            {/* The own employee never changes its own state (BR16, E-AC27). The API answers 403 too. */}
                            {!isOwnEmployee && (
                                <Can perm={PERMISSIONS.employee.statusChange}>
                                    {/* Secondary on every tab: the action of the tab is the one primary (DS-B01). */}
                                    <Button type="button" variant="outline" onClick={() => setStatusOpen(true)}>
                                        Ubah Status
                                    </Button>
                                </Can>
                            )}
                        </div>
                    )}
                </div>
                <dl className="grid gap-4 sm:grid-cols-3">
                    <Fact label="Perusahaan" value={employee.company.name} />
                    <Fact label="Bergabung" value={calendarDate(employee.join_date)} />
                    <Fact label="Status Akun" value={employee.account ? EMPLOYEE_ACCOUNT_STATUS_LABELS[employee.account.status] : EMPTY} />
                </dl>
            </div>

            {employee.account?.locked_for_default_password && (
                <Alert variant="warning">
                    <AlertTitle>Akun dinonaktifkan</AlertTitle>
                    <AlertDescription>
                        Akun login dinonaktifkan karena kata sandi default tidak diganti dalam batas waktu. Aktifkan kembali agar karyawan dapat masuk.
                    </AlertDescription>
                </Alert>
            )}

            <Tabs value={active} onValueChange={(next) => onTabChange(next as Tab)}>
                <TabsList>
                    <TabsTrigger value="ringkasan">Ringkasan</TabsTrigger>
                    <TabsTrigger value="penempatan">Penempatan</TabsTrigger>
                    <TabsTrigger value="kontrak">Kontrak</TabsTrigger>
                    <TabsTrigger value="riwayat">Riwayat Status</TabsTrigger>
                </TabsList>
                <Card className="mt-4 rounded-md border-border shadow-none">
                    <CardContent className="p-4 md:p-6">
                        <TabsContent value="ringkasan" className="space-y-8">
                            <Group title="Data Pribadi">
                                <Fact label="Nama" value={employee.full_name} />
                                <Fact label="Panggilan" value={employee.preferred_name ?? EMPTY} />
                                <Fact label="Lahir" value={calendarDate(employee.birth_date)} />
                                <Fact label="Jenis Kelamin" value={employee.gender ? EMPLOYEE_GENDER_LABELS[employee.gender] : EMPTY} />
                                <Fact label="Telepon" value={employee.phone ?? EMPTY} />
                                <Fact label="Email Pribadi" value={employee.personal_email ?? EMPTY} />
                            </Group>
                            <Group title="Akun" actions={<AccountReactivateButton employee={employee} />}>
                                <Fact label="Email" value={employee.account?.email ?? EMPTY} />
                                <Fact label="Status Akun" value={employee.account ? EMPLOYEE_ACCOUNT_STATUS_LABELS[employee.account.status] : EMPTY} />
                                {/* Empty when no period runs or the account is not ACTIVE (BR37). */}
                                <Fact
                                    label="Batas Ganti Kata Sandi"
                                    value={employee.account?.status === "ACTIVE" ? calendarDate(employee.account.password_change_due_at ?? null) : EMPTY}
                                />
                            </Group>
                        </TabsContent>
                        <TabsContent value="penempatan">
                            <AssignmentTab employeeId={employee.id} asOf={asOf} onAsOfChange={(next) => onAsOfChange?.(next)} />
                        </TabsContent>
                        <TabsContent value="kontrak">
                            <ContractTab employeeId={employee.id} />
                        </TabsContent>
                        <TabsContent value="riwayat">
                            <StatusHistory id={employee.id} />
                        </TabsContent>
                    </CardContent>
                </Card>
            </Tabs>

            <EmployeeEditPanel employee={employee} open={editOpen} onClose={() => setEditOpen(false)} />
            <StatusDialog employee={employee} open={statusOpen} onClose={() => setStatusOpen(false)} />
        </div>
    );
}
