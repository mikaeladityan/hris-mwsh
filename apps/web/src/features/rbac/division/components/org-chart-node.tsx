import { ChevronDown, ChevronUp, Lock, Users } from "lucide-react";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import type { ChartNode, DivisionRole } from "../division-tree";

export type OrgChartNodeHandlers = {
    matchedDivisionIds: ReadonlySet<string>;
    matchedRoleIds: ReadonlySet<string>;
    /** Division or Role id whose sheet is open. */
    selectedId: string | null;
    onToggle: (divisionId: string) => void;
    onSelectDivision: (divisionId: string) => void;
    onSelectRole: (roleId: string) => void;
};

// Horizontal line to the siblings (before = left half, after = right half) and the
// vertical line down to the box (after border-left). First and last children drop the outer half.
const CONNECTOR = [
    "before:absolute before:top-0 before:right-1/2 before:h-6 before:w-1/2 before:border-t before:border-border",
    "after:absolute after:top-0 after:left-1/2 after:h-6 after:w-1/2 after:border-l after:border-t after:border-border",
    "first:before:border-t-0 last:after:border-t-0",
].join(" ");

export function RoleList({ roles, selectedId, matchedRoleIds, onSelectRole }: {
    roles: readonly DivisionRole[];
    selectedId: string | null;
    matchedRoleIds: ReadonlySet<string>;
    onSelectRole: (roleId: string) => void;
}) {
    if (roles.length === 0) return <p className="px-2 py-1.5 text-[11px] text-muted-foreground">Belum ada jabatan</p>;
    return (
        <ul className="flex flex-col gap-0.5">
            {roles.map((role) => {
                const selected = selectedId === role.id;
                const matched = matchedRoleIds.has(role.id);
                return (
                    <li key={role.id}>
                        <Button
                            type="button"
                            variant="ghost"
                            className={cn(
                                "h-auto w-full justify-between gap-2 px-2 py-1 text-xs font-medium",
                                selected && "bg-primary/10 text-primary",
                                matched && !selected && "bg-warning/10",
                            )}
                            aria-label={`Buka jabatan ${role.name}, ${role.account_count} akun${matched ? ", cocok dengan pencarian" : ""}`}
                            onClick={() => onSelectRole(role.id)}
                        >
                            <span className="flex min-w-0 items-center gap-1.5">
                                {role.position.is_system && <Lock className="size-3 shrink-0 text-warning" aria-hidden />}
                                <span className="truncate">{role.position.name}</span>
                            </span>
                            <span className="flex shrink-0 items-center gap-1 tabular-nums text-muted-foreground">
                                <Users className="size-3" aria-hidden />
                                {role.account_count}
                            </span>
                        </Button>
                    </li>
                );
            })}
        </ul>
    );
}

export function DivisionBox({ node, matchedDivisionIds, matchedRoleIds, selectedId, onToggle, onSelectDivision, onSelectRole }: OrgChartNodeHandlers & {
    node: ChartNode;
}) {
    const matched = matchedDivisionIds.has(node.id);
    const selected = selectedId === node.id;
    return (
        <div className={cn(
            "w-60 rounded-md border bg-card text-left",
            selected ? "border-primary ring-2 ring-primary/30" : matched ? "border-warning ring-2 ring-warning/25" : "border-border",
        )}>
            <div className="flex items-start gap-1 border-b border-border p-1">
                <Button
                    type="button"
                    variant="ghost"
                    className="h-auto min-w-0 flex-1 flex-col items-start gap-0.5 whitespace-normal px-2 py-1.5 text-left"
                    aria-label={`Buka divisi ${node.name}${matched ? ", cocok dengan pencarian" : ""}`}
                    onClick={() => onSelectDivision(node.id)}
                >
                    <span className="w-full truncate text-sm font-bold text-foreground">{node.name}</span>
                    <span className="text-[10px] font-medium tabular-nums text-muted-foreground">
                        {node.roles.length} jabatan · {node.accountCount} akun
                    </span>
                </Button>
                {node.childCount > 0 && (
                    <Button
                        type="button"
                        variant="ghost"
                        size="icon"
                        className="shrink-0"
                        aria-expanded={!node.collapsed}
                        aria-label={node.collapsed ? `Buka sub-divisi ${node.name}` : `Lipat sub-divisi ${node.name}`}
                        onClick={() => onToggle(node.id)}
                    >
                        {node.collapsed ? <ChevronDown className="size-4" aria-hidden /> : <ChevronUp className="size-4" aria-hidden />}
                    </Button>
                )}
            </div>
            <div className="p-1">
                <RoleList roles={node.roles} selectedId={selectedId} matchedRoleIds={matchedRoleIds} onSelectRole={onSelectRole} />
            </div>
            {node.collapsed && (
                <p className="border-t border-border px-3 py-1.5 text-[10px] tabular-nums text-muted-foreground">
                    {node.descendantCount} sub-divisi dilipat
                </p>
            )}
        </div>
    );
}

export function OrgChartBranch({ node, isRoot = false, ...handlers }: OrgChartNodeHandlers & { node: ChartNode; isRoot?: boolean }) {
    return (
        <li className={cn("relative flex flex-col items-center px-3", !isRoot && "pt-6", !isRoot && CONNECTOR)}>
            <DivisionBox node={node} {...handlers} />
            {node.children.length > 0 && (
                <>
                    <div className="h-6 w-px bg-border" aria-hidden />
                    <ul className="flex items-start">
                        {node.children.map((child) => <OrgChartBranch key={child.id} node={child} {...handlers} />)}
                    </ul>
                </>
            )}
        </li>
    );
}
