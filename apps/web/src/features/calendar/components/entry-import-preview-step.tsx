import { Card, CardContent } from "@/components/ui/card";
import type { EntryImportPreviewDTO } from "@/lib/contract-types";
import { formatNumber } from "@/lib/utils";
import { ApprovalFlow } from "./approval-flow";

/**
 * The part of step 2 that is specific to the entry import (calendar/ui.md → Step 2, C-AC69, C-AC77, C-AC78): one card for each
 * target calendar with its valid-row count and its approval flow. The counts, the sample, and the issue table come from the platform.
 */
export function EntryImportGroups({ preview }: { preview: EntryImportPreviewDTO }) {
    if (preview.groups.length === 0) return null;
    return (
        <section aria-label="Kalender tujuan" className="flex flex-col gap-3">
            <h3 className="text-sm font-bold text-foreground">Kalender tujuan ({formatNumber(preview.groups.length)})</h3>
            <div className="grid gap-3 md:grid-cols-2">
                {preview.groups.map((group) => (
                    <Card key={group.calendar.id}>
                        <CardContent className="flex flex-col gap-3">
                            <div className="flex flex-col gap-0.5">
                                <p className="text-sm font-bold text-foreground">{group.calendar.name}</p>
                                <p className="text-xs text-muted-foreground">
                                    {group.company.code} · {formatNumber(group.item_count)} hari
                                </p>
                            </div>
                            <ApprovalFlow flow={group.flow} />
                        </CardContent>
                    </Card>
                ))}
            </div>
        </section>
    );
}
