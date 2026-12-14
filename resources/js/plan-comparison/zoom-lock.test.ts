import { describe, expect, it } from 'vitest';
import { ZOOM_LOCK_STYLE_ID, zoomLockCss } from './zoom-lock';

describe('zoomLockCss', () => {
    it('disables browser text autosizing on form fields', () => {
        const css = zoomLockCss();
        expect(css).toContain('-webkit-text-size-adjust: 100%');
        expect(css).toContain('text-size-adjust: 100%');
    });

    it('does not override control font sizes or date picker appearance', () => {
        const css = zoomLockCss();
        expect(css).not.toContain('font-size');
        expect(css).not.toContain('appearance');
    });

    it('uses a stable id so the style is injected only once', () => {
        expect(ZOOM_LOCK_STYLE_ID).toBe('pc-zoom-lock');
    });
});
