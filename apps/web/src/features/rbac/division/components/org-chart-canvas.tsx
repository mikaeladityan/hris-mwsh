import { useLayoutEffect, useRef, useState, type PointerEvent } from "react";
import { Maximize, Minus, Plus } from "lucide-react";
import { Button } from "@/components/ui/button";
import { fitZoom, stepZoom, ZOOM_MAX, ZOOM_MIN, zoomLabel } from "../chart-zoom";
import type { ChartNode } from "../division-tree";
import { OrgChartBranch, type OrgChartNodeHandlers } from "./org-chart-node";

type DragStart = { x: number; y: number; left: number; top: number; pointerId: number };

export function OrgChartCanvas({ nodes, ...handlers }: OrgChartNodeHandlers & { nodes: ChartNode[] }) {
    const viewportRef = useRef<HTMLDivElement>(null);
    const contentRef = useRef<HTMLDivElement>(null);
    const drag = useRef<DragStart | null>(null);
    const [zoom, setZoom] = useState(1);
    const [size, setSize] = useState({ width: 0, height: 0 });

    // offsetWidth/offsetHeight ignore the transform, so this is the size at 100%.
    useLayoutEffect(() => {
        const content = contentRef.current;
        if (!content) return;
        const measure = () => setSize({ width: content.offsetWidth, height: content.offsetHeight });
        measure();
        const observer = new ResizeObserver(measure);
        observer.observe(content);
        return () => observer.disconnect();
    }, []);

    const fit = () => {
        const viewport = viewportRef.current;
        if (!viewport) return;
        setZoom(fitZoom({
            viewportWidth: viewport.clientWidth,
            viewportHeight: viewport.clientHeight,
            contentWidth: size.width,
            contentHeight: size.height,
        }));
        viewport.scrollTo({ left: 0, top: 0 });
    };

    const onPointerDown = (event: PointerEvent<HTMLDivElement>) => {
        if (event.pointerType !== "mouse" || event.button !== 0) return;
        if (event.target instanceof Element && event.target.closest("button, a, input, [role='button']")) return;
        const viewport = viewportRef.current;
        if (!viewport) return;
        drag.current = { x: event.clientX, y: event.clientY, left: viewport.scrollLeft, top: viewport.scrollTop, pointerId: event.pointerId };
        viewport.setPointerCapture(event.pointerId);
    };
    const onPointerMove = (event: PointerEvent<HTMLDivElement>) => {
        const start = drag.current;
        const viewport = viewportRef.current;
        if (!start || !viewport) return;
        viewport.scrollLeft = start.left - (event.clientX - start.x);
        viewport.scrollTop = start.top - (event.clientY - start.y);
    };
    const endDrag = () => {
        const start = drag.current;
        if (!start) return;
        drag.current = null;
        const viewport = viewportRef.current;
        if (viewport?.hasPointerCapture(start.pointerId)) viewport.releasePointerCapture(start.pointerId);
    };

    return (
        <div className="flex flex-col gap-2">
            <div role="toolbar" aria-label="Kontrol zoom bagan" className="flex items-center justify-end gap-1">
                <Button type="button" variant="outline" size="icon" aria-label="Perkecil bagan" disabled={zoom <= ZOOM_MIN} onClick={() => setZoom((current) => stepZoom(current, -1))}>
                    <Minus className="size-4" aria-hidden />
                </Button>
                <span className="w-14 text-center text-xs font-bold tabular-nums text-foreground" aria-live="polite">{zoomLabel(zoom)}</span>
                <Button type="button" variant="outline" size="icon" aria-label="Perbesar bagan" disabled={zoom >= ZOOM_MAX} onClick={() => setZoom((current) => stepZoom(current, 1))}>
                    <Plus className="size-4" aria-hidden />
                </Button>
                <Button type="button" variant="outline" size="sm" className="h-8 text-xs" onClick={fit}>
                    <Maximize className="size-4" aria-hidden />
                    Pas layar
                </Button>
                <Button type="button" variant="ghost" size="sm" className="h-8 text-xs" disabled={zoom === 1} onClick={() => setZoom(1)} aria-label="Atur ulang zoom ke 100%">
                    Reset
                </Button>
            </div>
            <div
                ref={viewportRef}
                tabIndex={0}
                role="region"
                aria-label="Bagan struktur organisasi. Geser latar dengan mouse, atau fokus di sini lalu pakai tombol panah untuk menggulir."
                className="h-[calc(100dvh-20rem)] min-h-[420px] cursor-grab overflow-auto rounded-md border border-border bg-muted/30 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring active:cursor-grabbing"
                onPointerDown={onPointerDown}
                onPointerMove={onPointerMove}
                onPointerUp={endDrag}
                onPointerCancel={endDrag}
            >
                <div className="relative mx-auto" style={{ width: size.width * zoom, height: size.height * zoom }}>
                    <div ref={contentRef} className="absolute left-0 top-0 w-max origin-top-left p-8" style={{ transform: `scale(${zoom})` }}>
                        <ul className="flex w-max items-start gap-6">
                            {nodes.map((node) => <OrgChartBranch key={node.id} node={node} isRoot {...handlers} />)}
                        </ul>
                    </div>
                </div>
            </div>
        </div>
    );
}
