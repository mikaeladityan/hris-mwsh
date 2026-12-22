import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { useNavigate, useRouterState } from "@tanstack/react-router";
import { Button } from "@/components/ui/button";
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from "@/components/ui/command";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { Kbd } from "@/components/ui/kbd";
import { isEditableTarget } from "@/lib/keyboard";
import { buildNavigationCatalog, searchNavigation } from "./navigation-search";
import { navigationTarget } from "./navigation-target";
import { useNavigation } from "./use.navigation";

interface MenuSearchProps {
    children: (onOpen: (trigger: HTMLButtonElement) => void) => ReactNode;
    onNavigate?: () => void;
}

export function MenuSearch({ children, onNavigate }: MenuSearchProps) {
    // Observe existing settings while closed too; opening never enables a query.
    const { sidebarGroups, accountItems } = useNavigation();
    const location = useRouterState({ select: state => state.location });
    const navigate = useNavigate();
    const [open, setOpen] = useState(false);
    const [query, setQuery] = useState("");
    const [selected, setSelected] = useState("");
    const inputRef = useRef<HTMLInputElement>(null);
    const openerRef = useRef<HTMLElement | null>(null);
    const results = searchNavigation(buildNavigationCatalog(sidebarGroups, accountItems), query);
    const selectedValue = results.some(entry => entry.id === selected) ? selected : results[0]?.id ?? "";
    const groups = [...new Set(results.map(entry => entry.group))];

    const changeOpen = useCallback((nextOpen: boolean) => {
        if (nextOpen) {
            openerRef.current = document.activeElement instanceof HTMLElement && document.activeElement !== document.body
                ? document.activeElement : null;
            setQuery("");
            setSelected("");
        }
        setOpen(nextOpen);
    }, []);

    function openFromTrigger(trigger: HTMLButtonElement) {
        changeOpen(true);
        openerRef.current = trigger;
    }

    useEffect(() => {
        const onKeyDown = (event: KeyboardEvent) => {
            if (!(event.ctrlKey || event.metaKey) || event.key.toLowerCase() !== "k" || event.altKey || event.defaultPrevented) return;
            const ownDialog = inputRef.current?.closest('[role="dialog"]');
            if (open && event.target instanceof Node && ownDialog?.contains(event.target)) {
                event.preventDefault();
                inputRef.current?.focus();
                return;
            }
            if (open || event.isComposing || event.repeat || isEditableTarget(event.target)) return;
            if (document.querySelector('[role="dialog"][data-state="open"], [role="alertdialog"][data-state="open"], [aria-modal="true"]')) return;
            event.preventDefault();
            changeOpen(true);
        };
        window.addEventListener("keydown", onKeyDown);
        return () => window.removeEventListener("keydown", onKeyDown);
    }, [open, changeOpen]);

    function selectDestination(id: string) {
        // Closing content remains mounted during its exit animation (L076).
        if (!open) return;
        const entry = results.find(result => result.id === id);
        if (!entry) return;
        const target = navigationTarget(entry.item, location.pathname, location.search);
        if (!target) return;
        changeOpen(false);
        onNavigate?.();
        void navigate(target);
    }

    return (
        <>
            {children(openFromTrigger)}
            <Dialog open={open} onOpenChange={changeOpen}>
                <DialogContent showCloseButton={false} className="gap-0 overflow-hidden p-0 sm:max-w-xl"
                    onOpenAutoFocus={event => { event.preventDefault(); inputRef.current?.focus(); }}
                    onCloseAutoFocus={event => {
                        event.preventDefault();
                        if (openerRef.current?.isConnected) openerRef.current.focus();
                    }}>
                    <div className="flex items-center justify-between gap-3 px-4 pt-3 pb-2">
                        <DialogTitle className="text-base">Cari menu</DialogTitle>
                        <DialogClose asChild><Button variant="ghost" size="sm">Tutup</Button></DialogClose>
                    </div>
                    <DialogDescription className="px-4 pb-3 text-xs">
                        Ketik nama menu, misalnya pengguna atau jabatan.
                    </DialogDescription>
                    <Command label="Cari menu" shouldFilter={false} value={selectedValue} onValueChange={setSelected}>
                        <CommandInput ref={inputRef} aria-label="Cari menu" placeholder="Cari nama menu…" value={query}
                            onValueChange={value => { setQuery(value); setSelected(""); }} />
                        <CommandList className="max-h-[min(55dvh,24rem)]" label="Hasil pencarian menu">
                            <CommandEmpty>Menu tidak ditemukan</CommandEmpty>
                            {groups.map(group => (
                                <CommandGroup key={group} heading={group}>
                                    {results.filter(entry => entry.group === group).map(entry => {
                                        const Icon = entry.item.icon;
                                        return (
                                            <CommandItem key={entry.id} value={entry.id} aria-label={`${entry.title} ${entry.context}`}
                                                onSelect={selectDestination} className="items-start gap-3 px-3 py-2">
                                                {Icon && <Icon className="mt-0.5 size-4" aria-hidden="true" />}
                                                <span className="min-w-0 flex-1">
                                                    <span className="block break-words font-medium">{entry.title}</span>
                                                    <span className="block break-words text-xs text-muted-foreground">{entry.context}</span>
                                                </span>
                                            </CommandItem>
                                        );
                                    })}
                                </CommandGroup>
                            ))}
                        </CommandList>
                    </Command>
                    <div className="flex flex-wrap items-center gap-x-3 gap-y-1 border-t px-4 py-2 text-xs text-muted-foreground" aria-hidden="true">
                        <span><Kbd>↑ ↓</Kbd> Pilih</span>
                        <span><Kbd>Enter</Kbd> Buka</span>
                        <span><Kbd>Esc</Kbd> Tutup</span>
                    </div>
                </DialogContent>
            </Dialog>
        </>
    );
}
