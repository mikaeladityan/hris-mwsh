import * as React from "react";
import { cn } from "@/lib/utils";

export interface StatusPillProps extends React.HTMLAttributes<HTMLSpanElement> {
  variant?: string; // We can use this if we want to pass a full class string or a variant name
}

export function StatusPill({ className, children, ...props }: StatusPillProps) {
  return (
    <span
      className={cn(
        "inline-flex items-center rounded-full px-2.5 py-0.5 text-[9px] font-black uppercase tracking-widest border",
        className
      )}
      {...props}
    >
      {children}
    </span>
  );
}
