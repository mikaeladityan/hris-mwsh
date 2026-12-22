import { MapPin, Settings, User } from "lucide-react";
import { SYSTEM_ADMIN_PERMS, type SidebarItemConfig } from "./sidebar.config";

export const ACCOUNT_MENU_ITEMS: SidebarItemConfig[] = [
    { title: "Profil Saya", url: "/me", icon: User },
    { title: "Daftar Alamat", url: "/me/address", icon: MapPin },
    { title: "Struktur Organisasi", url: "/settings", icon: Settings, perm: SYSTEM_ADMIN_PERMS },
];
