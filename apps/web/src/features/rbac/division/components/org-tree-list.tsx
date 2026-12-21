import { ChevronDown, ChevronRight } from "lucide-react";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import type { ChartNode } from "../division-tree";
import { RoleList, type OrgChartNodeHandlers } from "./org-chart-node";

export function OrgTreeList({ nodes, ...handlers }: OrgChartNodeHandlers & { nodes: ChartNode[] }) {
    return (
        <ul aria-label="Daftar struktur organisasi" className="flex flex-col gap-2">
            {nodes.map((node) => <TreeItem key={node.id} node={node} {...handlers} />)}
        </ul>
    );
}

function TreeItem({ node, ...handlers }: OrgChartNodeHandlers & { node: ChartNode }) {
    const { matchedDivisionIds, matchedRoleIds, selectedId, onToggle, onSelectDivision, onSelectRole } = handlers;
    const matched = matchedDivisionIds.has(node.id);
    const selected = selectedId === node.id;
    return (
        <li className="flex flex-col gap-2">
            <div className={cn(
                "rounded-md border bg-card",
                selected ? "border-primary ring-2 ring-primary/30" : matched ? "border-warning ring-2 ring-warning/25" : "border-border",
            )}>
                <div className="flex items-center gap-1 border-b border-border p-1">
                    {node.childCount > 0 ? (
                        <Button
                            type="button"
                            variant="ghost"
                            size="icon"
                            className="shrink-0"
                            aria-expanded={!node.collapsed}
                            aria-label={node.collapsed ? `Buka sub-divisi ${node.name}` : `Lipat sub-divisi ${node.name}`}
                            onClick={() => onToggle(node.id)}
                        >
                            {node.collapsed ? <ChevronRight className="size-4" aria-hidden /> : <ChevronDown className="size-4" aria-hidden />}
                        </Button>
                    ) : (
                        <span className="size-8 shrink-0" aria-hidden />
                    )}
                    <Button
                        type="button"
                        variant="ghost"
                        className="h-auto min-w-0 flex-1 flex-col items-start gap-0.5 whitespace-normal px-2 py-1.5 text-left"
                        aria-label={`Buka divisi ${node.name}${matched ? ", cocok dengan pencarian" : ""}`}
                        onClick={() => onSelectDivision(node.id)}
                    >
                        <span className="w-full truncate text-sm font-bold text-foreground">{node.name}</span>
                        <span className="text-[10px] tabular-nums text-muted-foreground">
                            {node.roles.length} jabatan · {node.accountCount} akun
                            {node.collapsed ? ` · ${node.descendantCount} sub-divisi dilipat` : ""}
                        </span>
                    </Button>
                </div>
                <div className="p-1">
                    <RoleList roles={node.roles} selectedId={selectedId} matchedRoleIds={matchedRoleIds} onSelectRole={onSelectRole} />
                </div>
            </div>
            {node.children.length > 0 && (
                <ul className="ml-4 flex flex-col gap-2 border-l border-border pl-3">
                    {node.children.map((child) => <TreeItem key={child.id} node={child} {...handlers} />)}
                </ul>
            )}
        </li>
    );
}
