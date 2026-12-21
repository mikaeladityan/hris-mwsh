import * as React from "react";

export interface InfoFieldProps extends React.HTMLAttributes<HTMLDivElement> {
  label: string;
}

export function InfoField({ label, children, className, ...props }: InfoFieldProps) {
  return (
    <div className={className} {...props}>
      <div className="text-[10px] text-muted-foreground font-black uppercase tracking-widest mb-0.5">
        {label}
      </div>
      <div className="font-bold text-foreground text-sm">
        {children}
      </div>
    </div>
  );
}
