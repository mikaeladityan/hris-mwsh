import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import type { OvertimeListTabDTO } from "@/lib/contract-types";

interface Props {
    tabs: ReadonlyArray<{ value: OvertimeListTabDTO; label: string }>;
    value: OvertimeListTabDTO;
    onChange: (tab: OvertimeListTabDTO) => void;
}

/** The tabs of the HR lists (overtime ui.md → Verification, Holiday work). A tab change goes to the URL and resets the page. */
export function OvertimeListTabs({ tabs, value, onChange }: Props) {
    return (
        <Tabs value={value} onValueChange={(next) => onChange(next === "done" ? "done" : "pending")}>
            <TabsList>
                {tabs.map((tab) => (
                    <TabsTrigger key={tab.value} value={tab.value}>
                        {tab.label}
                    </TabsTrigger>
                ))}
            </TabsList>
        </Tabs>
    );
}
