import { CalendarDays, MapPin, Settings, Smartphone, User } from "lucide-react";
import { SYSTEM_ADMIN_PERMS, type SidebarItemConfig } from "./sidebar.config";

/** An account menu item. The kind of account (`employee_id`, BR28, BR30) changes the target and the visibility. */
type AccountMenuItemConfig = SidebarItemConfig & {
    /** The target of an account without an `employee_id`: the profile pages of the backoffice layout (BR30). */
    accountUrl?: string;
    /** Shown only for an account with an `employee_id` (BR28). */
    employeeOnly?: boolean;
};

export const ACCOUNT_MENU_ITEMS: AccountMenuItemConfig[] = [
    { title: "Profil Saya", url: "/me", accountUrl: "/account", icon: User },
    { title: "Daftar Alamat", url: "/me/address", accountUrl: "/account/address", icon: MapPin },
    { title: "Jadwal Saya", url: "/me/schedule", employeeOnly: true, icon: CalendarDays },
    { title: "Buka Aplikasi Karyawan", url: "/me/schedule", employeeOnly: true, icon: Smartphone },
    { title: "Struktur Organisasi", url: "/settings", icon: Settings, perm: SYSTEM_ADMIN_PERMS },
];

/**
 * The account menu of one kind of account (BR28, BR30): an account with an `employee_id` sees the shell pages and the two
 * employee items; an account without one sees the backoffice profile pages and no employee item. UX only.
 */
export function accountMenuFor(hasEmployee: boolean): SidebarItemConfig[] {
    return ACCOUNT_MENU_ITEMS.filter((item) => hasEmployee || item.employeeOnly !== true).map(
        ({ accountUrl, employeeOnly: _employeeOnly, ...item }): SidebarItemConfig => ({
            ...item,
            url: hasEmployee ? item.url : (accountUrl ?? item.url),
        }),
    );
}
