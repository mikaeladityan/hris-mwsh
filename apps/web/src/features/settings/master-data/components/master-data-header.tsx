import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { usePageTitle } from "@/components/providers/page-title";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { masterDataGroupOf, type MasterDataTabKey } from "../master-data.groups";

interface Props {
    /** The open tab. Its group gives the title and the tabs. */
    active: MasterDataTabKey;
    /** The primary action, beside the title (DS-F02). */
    action?: ReactNode;
}

/** Header of a Data Master page (`ui.md` → List `/master-data/$list`): group title, primary action, tabs of the group. */
export function MasterDataHeader({ active, action }: Props) {
    const group = masterDataGroupOf(active);
    usePageTitle(group.title);
    return (
        <div className="flex flex-col gap-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
                <h1 className="text-2xl font-bold tracking-tight text-foreground">{group.title}</h1>
                {action}
            </div>
            {/* The tab row scrolls in its own container on a narrow screen (DS-L05). */}
            <Tabs value={active} className="overflow-x-auto">
                <TabsList>
                    {group.tabs.map((tab) => (
                        <TabsTrigger key={tab.key} value={tab.key} asChild>
                            {/* No search: the filters of one list mean nothing in another list (AC61). */}
                            <Link to={tab.to}>{tab.label}</Link>
                        </TabsTrigger>
                    ))}
                </TabsList>
            </Tabs>
        </div>
    );
}
