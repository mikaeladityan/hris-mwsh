/** One label and value of a read-only group on the detail page (`dl` children). */
export const Fact = ({ label, value, helper }: { label: string; value: React.ReactNode; helper?: string }) => (
    <div className="flex flex-col gap-0.5">
        <dt className="text-[10px] font-extrabold uppercase text-muted-foreground">{label}</dt>
        <dd className="text-sm text-foreground">{value}</dd>
        {helper && <p className="text-xs text-muted-foreground">{helper}</p>}
    </div>
);

/** A titled group of facts, with an optional action row under it (DS-F03). */
export const FactGroup = ({ title, children, actions }: { title: string; children: React.ReactNode; actions?: React.ReactNode }) => (
    <section aria-label={title} className="space-y-3">
        <h2 className="text-sm font-bold text-foreground">{title}</h2>
        <dl className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">{children}</dl>
        {actions}
    </section>
);
