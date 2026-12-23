import { CircleAlert, CircleCheck } from "lucide-react";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { failureText, type WorkHoursGroupResult, type WorkHoursResult } from "../work-hours.result";

interface Props {
    result: WorkHoursResult;
    groupNames: readonly string[];
}

const targetLabel = (targetId: string | null, index: number, total: number) => (targetId === null ? "Seluruh perusahaan" : total > 1 ? `Target ${index + 1}` : "Target");

function GroupResult({ group, name }: { group: WorkHoursGroupResult; name: string }) {
    const failed = group.targets.filter((target) => !target.ok);
    return (
        <li data-testid={`work-hours-result-${group.group_index}`} className="space-y-1 rounded-md border border-border p-3">
            <p className="text-sm font-bold text-foreground">{name}</p>
            {!group.pattern.ok ? (
                <p className="flex items-start gap-2 text-sm text-destructive">
                    <CircleAlert aria-hidden className="mt-0.5 size-4 shrink-0" />
                    <span>{`Pola kerja belum dibuat. ${failureText(group.pattern, name)}`}</span>
                </p>
            ) : (
                <>
                    {failed.length > 0 && failed.length === group.targets.length && (
                        <p className="text-sm text-muted-foreground">Pola kerja dibuat, tetapi belum dipakai karyawan.</p>
                    )}
                    <ul className="space-y-1">
                        {group.targets.map((target, index) => (
                            <li key={target.target_id ?? "company"} className="flex items-start gap-2 text-sm">
                                {target.ok ? (
                                    <>
                                        <CircleCheck aria-hidden className="mt-0.5 size-4 shrink-0 text-success" />
                                        <span>{`${targetLabel(target.target_id, index, group.targets.length)}: Dibuat`}</span>
                                    </>
                                ) : (
                                    <>
                                        <CircleAlert aria-hidden className="mt-0.5 size-4 shrink-0 text-destructive" />
                                        <span className="text-destructive">{`${targetLabel(target.target_id, index, group.targets.length)}: ${failureText(target, name)}`}</span>
                                    </>
                                )}
                            </li>
                        ))}
                    </ul>
                </>
            )}
        </li>
    );
}

/** The result of the save: per group and target "Dibuat" or the cause (BR57, AC124). */
export function WorkHoursResultView({ result, groupNames }: Props) {
    const hasFailure = result.groups.some((group) => !group.pattern.ok || group.targets.some((target) => !target.ok));
    return (
        <Alert variant={hasFailure ? "destructive" : "default"} role="status">
            <AlertTitle>{hasFailure ? "Sebagian belum tersimpan" : "Jam kerja disimpan"}</AlertTitle>
            <AlertDescription>
                <ul className="mt-2 space-y-2">
                    {result.groups.map((group) => (
                        <GroupResult key={group.group_index} group={group} name={groupNames[group.group_index] ?? `Kelompok ${group.group_index + 1}`} />
                    ))}
                </ul>
            </AlertDescription>
        </Alert>
    );
}
