import type { ColumnDef } from "@tanstack/react-table";
import {
    ArchiveRestore,
    AtSign,
    Link2,
    Link2Off,
    Lock,
    MoreHorizontal,
    Pencil,
    ShieldCheck,
    Trash2,
    UserCheck,
    UserCog,
    UserRoundCog,
    UserX,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuLabel,
    DropdownMenuSeparator,
    DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { ParseDate } from "@/lib/utils";
import type { ResponseUserListItemDTO } from "@/lib/contract-types";
import type { PermissionKey } from "@/shared/permissions";
import { canSetUserUsername } from "../dialogs/user-username-dialog";

/** Row actions surfaced from the kebab menu, dispatched up to the list page. */
export type UserRowAction =
    | "edit"
    | "role"
    | "status"
    | "link"
    | "link-void"
    | "username"
    | "hard-delete"
    | "suspend"
    | "unsuspend"
    | "act-as"
    | "act-as-grant";

const statusVariant = (s: ResponseUserListItemDTO["status"]) =>
    s === "ACTIVE" ? "default" : s === "SUSPENDED" ? "destructive" : ("secondary" as const);

type ColumnsOptions = {
    onAction: (user: ResponseUserListItemDTO, action: UserRowAction) => void;
    can: (permission: PermissionKey) => boolean;
    /** The caller is a system account: it sees the act-as badge and sets grants (BR1, UX only). */
    isSystem: boolean;
    /** The id of the signed-in account: its own row never offers "Ubah Username" (BR59, UX only). */
    currentUserId?: string;
    /** An act-as session never offers the link actions (AA-BR10, UX only). */
    isActAs?: boolean;
};

/**
 * Text of the column Perusahaan (`ui.md`, AC21). `company_all` wins over the count; a missing count reads as an empty
 * list. A non-all caller never receives an account with an empty list (`user/api.md`).
 */
export const companyLabel = ({
    company_all,
    company_count,
}: Pick<ResponseUserListItemDTO, "company_all" | "company_count">): string => {
    if (company_all) return "Semua perusahaan";
    if (company_count !== undefined && company_count > 0) return `${company_count} perusahaan`;
    return "Belum ada perusahaan";
};

/**
 * True when the row menu offers "Buat Tautan Akun" and "Batalkan Tautan" (UA-BR3, UA-BR5, AA-BR10; UX only, the API
 * decides): the caller holds `user:update`, the account is not the own account, it has no employee, it is not a
 * protected target, and the session is not an act-as session. Without a known `currentUserId` the own account cannot be
 * told apart, so no action shows (UA-BR5).
 */
export const canMakeAccessLink = (
    user: Pick<ResponseUserListItemDTO, "id" | "employee_id" | "is_restricted">,
    { currentUserId, canUpdate, isActAs }: { currentUserId?: string; canUpdate: boolean; isActAs?: boolean },
): boolean =>
    canUpdate && !isActAs && currentUserId !== undefined && user.id !== currentUserId && !user.employee_id && !user.is_restricted;

export const UserColumns = ({ onAction, can, isSystem, currentUserId, isActAs }: ColumnsOptions): ColumnDef<ResponseUserListItemDTO>[] => [
    {
        id: "email",
        accessorKey: "email",
        header: "EMAIL",
        cell: ({ row }) => {
            const { email, username, profile, is_restricted, employee_id, employee_number } = row.original;
            const name = `${profile.first_name}${profile.last_name ? ` ${profile.last_name}` : ""}`;
            return (
                <div className="flex flex-col">
                    <span className="flex items-center gap-1.5 font-medium text-foreground">
                        {email}
                        {is_restricted ? (
                            <Lock className="size-3 text-muted-foreground" aria-label="Akun terproteksi" />
                        ) : null}
                        {/* An account that an employee owns: its role and status follow the employee (BR13, E-AC23). */}
                        {employee_id ? (
                            <Badge variant="secondary" className="gap-1 text-[10px]">
                                Karyawan
                                {employee_number ? <span className="font-mono font-normal">{employee_number}</span> : null}
                            </Badge>
                        ) : null}
                    </span>
                    <span className="text-[11px] text-muted-foreground">{username ? `${name} · ${username}` : name}</span>
                </div>
            );
        },
    },
    {
        id: "role",
        accessorKey: "role.name",
        header: "JABATAN",
        cell: ({ row }) => (
            <Badge variant="outline" className="text-[10px]">
                {row.original.role.name}
            </Badge>
        ),
    },
    {
        id: "status",
        accessorKey: "status",
        header: "STATUS",
        cell: ({ row }) => (
            <Badge variant={statusVariant(row.original.status)}>{row.original.status}</Badge>
        ),
    },
    {
        id: "company",
        header: "PERUSAHAAN",
        cell: ({ row }) => <span className="text-xs text-muted-foreground">{companyLabel(row.original)}</span>,
    },
    ...(isSystem
        ? [
              {
                  id: "act_as",
                  accessorKey: "has_act_as_grant",
                  header: "ACT-AS",
                  cell: ({ row }) =>
                      row.original.has_act_as_grant ? <Badge variant="secondary">Act-as</Badge> : null,
              } satisfies ColumnDef<ResponseUserListItemDTO>,
          ]
        : []),
    {
        id: "created_at",
        accessorKey: "created_at",
        header: "DIBUAT",
        cell: ({ row }) => (
            <span className="font-mono text-xs text-muted-foreground">
                {ParseDate(row.original.created_at)}
            </span>
        ),
    },
    {
        id: "actions",
        meta: { label: "Aksi" },
        header: "",
        cell: ({ row }) => {
            const user = row.original;
            const canUpdate = can("user:update");
            // The role, the status (also suspend), and the delete of an employee account answer 409 (BR13, E-AC23):
            // the menu does not offer them. Edit profile stays.
            const ownedByEmployee = Boolean(user.employee_id);
            const canChangeAccess = canUpdate && !ownedByEmployee;
            const canDelete = can("user:delete") && !ownedByEmployee;
            const canDeleteAny = can("user:delete");
            const linkAllowed = canMakeAccessLink(user, { currentUserId, canUpdate, isActAs });
            const canStartActAs = user.can_act_as;
            const canSetGrant = isSystem && canUpdate && !user.role.is_system;
            if (!canUpdate && !canDeleteAny && !canStartActAs) return null;
            // is_restricted (Developer/is_system) → BE 403s every mutation, so the
            // whole action menu is locked out.
            if (user.is_restricted) {
                return (
                    <div className="flex justify-end pr-2">
                        <Lock className="size-4 text-muted-foreground/50" aria-label="Aksi terkunci" />
                    </div>
                );
            }
            return (
                <div className="flex justify-end">
                    <DropdownMenu>
                        <DropdownMenuTrigger asChild>
                            <Button size="icon" variant="ghost" aria-label="Aksi">
                                <MoreHorizontal className="size-4" />
                            </Button>
                        </DropdownMenuTrigger>
                        <DropdownMenuContent align="end" className="w-48">
                            <DropdownMenuLabel className="text-[10px] uppercase tracking-wider text-muted-foreground">
                                Aksi
                            </DropdownMenuLabel>
                            {user.status === "SUSPENDED" ? (
                                <>
                                    {canSetGrant && <DropdownMenuItem onClick={() => onAction(user, "act-as-grant")}>
                                        <UserRoundCog className="size-4" /> Atur act-as
                                    </DropdownMenuItem>}
                                    {canSetGrant && canChangeAccess && <DropdownMenuSeparator />}
                                    {canChangeAccess && <DropdownMenuItem onClick={() => onAction(user, "unsuspend")}>
                                        <ArchiveRestore className="size-4" /> Aktifkan Kembali
                                    </DropdownMenuItem>}
                                    {canChangeAccess && canDelete && <DropdownMenuSeparator />}
                                    {canDelete && <DropdownMenuItem
                                        onClick={() => onAction(user, "hard-delete")}
                                        className="text-destructive focus:text-destructive"
                                    >
                                        <Trash2 className="size-4" /> Hapus Permanen
                                    </DropdownMenuItem>}
                                </>
                            ) : (
                                <>
                                    {canStartActAs && <DropdownMenuItem onClick={() => onAction(user, "act-as")}>
                                        <UserCheck className="size-4" /> Act-as
                                    </DropdownMenuItem>}
                                    {canSetGrant && <DropdownMenuItem onClick={() => onAction(user, "act-as-grant")}>
                                        <UserRoundCog className="size-4" /> Atur act-as
                                    </DropdownMenuItem>}
                                    {(canStartActAs || canSetGrant) && canUpdate && <DropdownMenuSeparator />}
                                    {canUpdate && <DropdownMenuItem onClick={() => onAction(user, "edit")}>
                                        <Pencil className="size-4" /> Edit Profil
                                    </DropdownMenuItem>}
                                    {canChangeAccess && <DropdownMenuItem onClick={() => onAction(user, "role")}>
                                        <UserCog className="size-4" /> Ganti Jabatan
                                    </DropdownMenuItem>}
                                    {canChangeAccess && <DropdownMenuItem onClick={() => onAction(user, "status")}>
                                        <ShieldCheck className="size-4" /> Ubah Status
                                    </DropdownMenuItem>}
                                    {linkAllowed && <DropdownMenuItem onClick={() => onAction(user, "link")}>
                                        <Link2 className="size-4" /> Buat Tautan Akun
                                    </DropdownMenuItem>}
                                    {linkAllowed && user.link_state === "LIVE" && <DropdownMenuItem onClick={() => onAction(user, "link-void")}>
                                        <Link2Off className="size-4" /> Batalkan Tautan
                                    </DropdownMenuItem>}
                                    {canSetUserUsername(user, currentUserId, canUpdate) && <DropdownMenuItem onClick={() => onAction(user, "username")}>
                                        <AtSign className="size-4" /> Ubah Username
                                    </DropdownMenuItem>}
                                    {canChangeAccess && <DropdownMenuSeparator />}
                                    {canChangeAccess && <DropdownMenuItem
                                        onClick={() => onAction(user, "suspend")}
                                        className="text-warning focus:text-warning"
                                    >
                                        <UserX className="size-4" /> Suspend
                                    </DropdownMenuItem>}
                                </>
                            )}
                        </DropdownMenuContent>
                    </DropdownMenu>
                </div>
            );
        },
    },
];
