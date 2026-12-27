/**
 * Mobile Safari and Chrome zoom the page when a focused form field renders below
 * 16px, and the zoom then survives navigation. These helpers keep the page still
 * while still allowing the visitor to pinch-zoom deliberately.
 */
export const ZOOM_LOCK_STYLE_ID = 'pc-zoom-lock';

export function zoomLockCss(): string {
    // Stop iOS autosizing; control font sizes are set per component (text-base).
    return 'html, body { -webkit-text-size-adjust: 100%; text-size-adjust: 100%; }';
}

/** Injects the zoom lock once; safe to call from an effect that may run twice. */
export function ensureZoomLock(doc?: Document | null): void {
    const target = doc ?? (typeof document !== 'undefined' ? document : null);
    if (!target || target.getElementById(ZOOM_LOCK_STYLE_ID)) return;

    const style = target.createElement('style');
    style.id = ZOOM_LOCK_STYLE_ID;
    style.textContent = zoomLockCss();
    target.head.appendChild(style);
}
