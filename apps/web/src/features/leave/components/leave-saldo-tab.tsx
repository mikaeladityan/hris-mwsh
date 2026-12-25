import { PermohonanTabs } from "@/components/employee-shell/permohonan-tabs";
import { usePageTitle } from "@/components/providers/page-title";
import { LeaveEmployeeBalance } from "./leave-employee-balance";
import { LeaveHistoryInfiniteScroll } from "./leave-history-infinite-scroll";

/**
 * `/me/permohonan/saldo`: the tab `Saldo Cuti` of the employee shell (leave ui.md → Own balance tab). An object page in
 * display mode with no primary action; `Buat Permohonan` of the shell page stays the one primary action (DS-B01).
 */
export function LeaveSaldoTab() {
    usePageTitle("Saldo Cuti");
    return (
        <div className="flex w-full flex-col gap-5">
            <PermohonanTabs />
            <LeaveEmployeeBalance />
            <LeaveHistoryInfiniteScroll />
        </div>
    );
}
