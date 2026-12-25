import { Link } from "@tanstack/react-router";
import { History, MapPinHouse, ShieldCheck, Signature } from "lucide-react";

const linkClass =
  "group flex min-h-11 flex-col items-center gap-2 rounded-md text-center text-xs font-medium text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring";
const iconClass = "flex size-13 items-center justify-center rounded-md bg-primary/10 text-primary transition-transform duration-120 group-active:scale-94 [&>svg]:size-6";

/** The four shortcuts of Beranda (BR64). The columns are in rem, so large text gets two columns and no overlap. */
export function HomeShortcuts() {
  return (
    <nav aria-label="Pintasan" className="grid grid-cols-[repeat(auto-fit,minmax(4.5rem,1fr))] gap-2">
      <Link to="/me/attendance/history" search={{ month: undefined }} className={linkClass}>
        <span className={iconClass}>
          <History aria-hidden="true" />
        </span>
        Riwayat Absensi
      </Link>
      <Link to="/me/address" className={linkClass}>
        <span className={iconClass}>
          <MapPinHouse aria-hidden="true" />
        </span>
        Alamat
      </Link>
      <Link to="/me/signature" className={linkClass}>
        <span className={iconClass}>
          <Signature aria-hidden="true" />
        </span>
        Tanda Tangan
      </Link>
      <Link to="/me/privacy-notice" className={linkClass}>
        <span className={iconClass}>
          <ShieldCheck aria-hidden="true" />
        </span>
        Privasi
      </Link>
    </nav>
  );
}
