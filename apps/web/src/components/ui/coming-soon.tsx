import { Construction } from "lucide-react";
import { usePageTitle } from "@/components/providers/page-title";

export function ComingSoon({ title }: { title: string }) {
    usePageTitle(title);
    return (
        <div className="flex flex-col items-center justify-center min-h-[60vh] gap-5 text-center">
            <div className="p-5 bg-primary/10 rounded-full">
                <Construction className="w-10 h-10 text-primary" />
            </div>
            <div>
                <h1 className="text-2xl font-bold text-foreground tracking-tight">{title}</h1>
                <p className="text-sm text-muted-foreground mt-1">Modul ini sedang dalam pengembangan.</p>
            </div>
            <span className="text-[10px] font-black uppercase tracking-[0.2em] text-muted-foreground/50 border border-border px-3 py-1 rounded-full">
                Coming Soon
            </span>
        </div>
    );
}
