import { useState } from "react";
import { useAtomValue } from "jotai";
import { Can } from "@/components/auth/can";
import { AccountStateLine } from "@/components/account-link";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { currentUserAtom } from "@/features/auth/auth.store";
import { UserUsernameDialog } from "@/features/user/components/dialogs/user-username-dialog";
import type { ResponseEmployeeDTO } from "@/lib/contract-types";
import { formatCalendarDate } from "@/lib/utils";
import { PERMISSIONS } from "@/shared/permissions";
import {
    EMPLOYEE_ACCOUNT_STATUS_LABELS,
    EMPLOYEE_BLOOD_TYPE_LABELS,
    EMPLOYEE_GENDER_LABELS,
    EMPLOYEE_MARITAL_STATUS_LABELS,
    EMPLOYEE_RELIGION_LABELS,
} from "../employee.labels";
import { useActionEmployeeSensitive } from "../use.employee-sensitive";
import { AccountEmailDialog } from "./account-email-dialog";
import { AccountLinkActions } from "./account-link-actions";
import { AccountReactivateButton } from "./account-reactivate-button";
import { Fact, FactGroup } from "./employee-fact";
import { RevealSensitiveButton, SensitiveFacts } from "./employee-sensitive-panel";

const EMPTY = "—";
const calendarDate = (value: string | null | undefined) => (value ? formatCalendarDate(new Date(value)) : EMPTY);

/** True when the login email is the hidden placeholder: the API sends no email for it (BR43, BR56). */
export const isPlaceholderAccount = (account: { email?: string | null }): boolean => account.email == null;

/** Group "Data Pribadi" of the detail page: the personal fields, the masked NIK, and the reveal (employee/ui.md; BR44, BR49). */
export function PersonalDataGroup({ employee }: { employee: ResponseEmployeeDTO }) {
    const { values, reveal } = useActionEmployeeSensitive(employee.id);
    return (
        <FactGroup title="Data Pribadi" actions={!values && <RevealSensitiveButton pending={reveal.isPending} onReveal={() => reveal.mutate()} />}>
            <Fact label="Nama" value={employee.full_name} />
            <Fact label="Panggilan" value={employee.preferred_name ?? EMPTY} />
            <Fact label="Tempat Lahir" value={employee.birth_place ?? EMPTY} />
            <Fact label="Lahir" value={calendarDate(employee.birth_date)} />
            <Fact label="Jenis Kelamin" value={employee.gender ? EMPLOYEE_GENDER_LABELS[employee.gender] : EMPTY} />
            <Fact label="Agama" value={employee.religion ? EMPLOYEE_RELIGION_LABELS[employee.religion] : EMPTY} />
            <Fact label="Status Pernikahan" value={employee.marital_status ? EMPLOYEE_MARITAL_STATUS_LABELS[employee.marital_status] : EMPTY} />
            <Fact label="Golongan Darah" value={employee.blood_type ? EMPLOYEE_BLOOD_TYPE_LABELS[employee.blood_type] : EMPTY} />
            <Fact label="Grade" value={employee.grade ?? EMPTY} />
            <Fact label="Kelas" value={employee.employee_class ?? EMPTY} />
            <Fact label="Level Jabatan" value={employee.job_level ?? EMPTY} />
            {employee.resign_date && <Fact label="Tanggal Keluar" value={calendarDate(employee.resign_date)} />}
            <Fact label="Telepon" value={employee.phone ?? EMPTY} />
            <Fact label="Email Pribadi" value={employee.personal_email ?? EMPTY} />
            <SensitiveFacts employee={employee} values={values} />
        </FactGroup>
    );
}

/**
 * Group "Akun" of the detail page: the email (a dash for a placeholder), the username (BR58), the state, and the due
 * date. "Isi Email" shows for a placeholder account, never for the own employee (employee/ui.md; BR56, AC119).
 */
export function AccountGroup({ employee, justCreated = false }: { employee: ResponseEmployeeDTO; justCreated?: boolean }) {
    const me = useAtomValue(currentUserAtom);
    const [emailOpen, setEmailOpen] = useState(false);
    const [usernameOpen, setUsernameOpen] = useState(false);
    const account = employee.account;
    const placeholder = account !== null && isPlaceholderAccount(account);
    const isOwnEmployee = account !== null && account.id === me?.id;

    return (
        <>
            {/* Only on the page that follows a create (EA-AC1). Later visits read the state line "Belum diaktivasi". */}
            {justCreated && account?.activated_at === null && (
                <Alert>
                    <AlertDescription>Akun belum bisa dipakai masuk. Buat tautan aktivasi dan kirim ke karyawan.</AlertDescription>
                </Alert>
            )}
            <FactGroup
                title="Akun"
                actions={
                    <div className="flex flex-wrap gap-2">
                        <AccountLinkActions employee={employee} />
                        <AccountReactivateButton employee={employee} />
                        {placeholder && !isOwnEmployee && (
                            <Can perm={PERMISSIONS.employee.manage}>
                                <Button type="button" variant="outline" onClick={() => setEmailOpen(true)}>
                                    Isi Email
                                </Button>
                            </Can>
                        )}
                        {/* The username of the account: HR with `user:update`, never the own employee (BR59, AC130). */}
                        {account && !isOwnEmployee && (
                            <Can perm={PERMISSIONS.user.update}>
                                <Button type="button" variant="outline" onClick={() => setUsernameOpen(true)}>
                                    Ubah Username
                                </Button>
                            </Can>
                        )}
                    </div>
                }
            >
                <Fact label="Email" value={account?.email ?? EMPTY} helper={placeholder ? "Masuk dengan nomor karyawan." : undefined} />
                <Fact label="Username" value={account?.username ?? EMPTY} helper="Dibuat otomatis dari nama." />
                {/* "Status Akun" is the link state (AA-BR18); the old account status is "Akses Akun" (one name, one meaning, DS-W07). */}
                <Fact label="Status Akun" value={account ? <AccountStateLine activated_at={account.activated_at} link_state={account.link_state} link_expires_at={account.link_expires_at} /> : EMPTY} />
                <Fact label="Akses Akun" value={account ? EMPLOYEE_ACCOUNT_STATUS_LABELS[account.status] : EMPTY} />
                {/* Empty when no period runs or the account is not ACTIVE (BR37). */}
                <Fact label="Batas Ganti Kata Sandi" value={account?.status === "ACTIVE" ? calendarDate(account.password_change_due_at) : EMPTY} />
            </FactGroup>
            <AccountEmailDialog employee={employee} open={emailOpen} onClose={() => setEmailOpen(false)} />
            {account && <UserUsernameDialog user={{ id: account.id, email: account.email, username: account.username }} open={usernameOpen} onClose={() => setUsernameOpen(false)} />}
        </>
    );
}
