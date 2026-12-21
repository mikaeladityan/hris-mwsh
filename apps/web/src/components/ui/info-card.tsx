import * as React from "react";
import { cn } from "@/lib/utils";

export interface InfoCardProps extends React.HTMLAttributes<HTMLDivElement> {
  icon?: React.ReactNode;
  label: string;
  accent?: string;
}

export function InfoCard({
  icon,
  label,
  accent,
  children,
  className,
  ...props
}: InfoCardProps) {
  return (
    <div
      className={cn(
        "bg-card p-4 rounded-xl border border-border shadow-sm space-y-3",
        className
      )}
      {...props}
    >
      <div
        className={cn(
          "flex items-center gap-2 font-bold mb-1 border-b border-border pb-2 text-sm",
          accent
        )}
      >
        {icon} {label}
      </div>
      <div className="space-y-2.5">{children}</div>
    </div>
  );
}
