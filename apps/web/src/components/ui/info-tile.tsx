import * as React from "react";
import { cn } from "@/lib/utils";

export interface InfoTileProps extends React.HTMLAttributes<HTMLDivElement> {
  icon?: React.ReactNode;
  label: string;
}

export function InfoTile({ icon, label, children, className, ...props }: InfoTileProps) {
  return (
    <div
      className={cn("border border-border rounded-xl p-3.5 bg-card", className)}
      {...props}
    >
      <div className="flex items-center gap-1.5 mb-2">
        {icon}
        <span className="text-[9px] font-black uppercase tracking-widest text-muted-foreground">
          {label}
        </span>
      </div>
      <div className="font-bold text-foreground text-sm leading-snug">
        {children}
      </div>
    </div>
  );
}
