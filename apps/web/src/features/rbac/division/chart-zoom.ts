export const ZOOM_MIN = 0.4;
export const ZOOM_MAX = 1.5;
export const ZOOM_STEP = 0.1;

const round = (value: number) => Math.round(value * 100) / 100;

export function clampZoom(value: number): number {
    return round(Math.min(ZOOM_MAX, Math.max(ZOOM_MIN, value)));
}

export function stepZoom(current: number, direction: 1 | -1): number {
    return clampZoom(current + direction * ZOOM_STEP);
}

/** Largest zoom (≤ 100%, floored to whole percent) that shows the whole chart in the viewport. */
export function fitZoom(size: { viewportWidth: number; viewportHeight: number; contentWidth: number; contentHeight: number }): number {
    if (size.contentWidth <= 0 || size.contentHeight <= 0) return 1;
    const ratio = Math.min(1, size.viewportWidth / size.contentWidth, size.viewportHeight / size.contentHeight);
    return clampZoom(Math.floor(ratio * 100) / 100);
}

export function zoomLabel(zoom: number): string {
    return `${Math.round(zoom * 100)}%`;
}
