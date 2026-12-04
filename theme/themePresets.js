// Color presets for the shared "pixel" daisyUI theme family - the id here
// must match a theme name registered in tailwind.shared.cjs (CJS, build
// time), since this file only sets the `data-theme` attribute daisyUI
// reads, it doesn't define the colors itself.
export const THEME_STORAGE_KEY = 'ancol-ani-theme';

export const THEME_PRESETS = [
    { id: 'pixel', label: 'Tím', color: '#5c3eeb' },
    { id: 'pixel-blue', label: 'Xanh dương', color: '#2563eb' },
    { id: 'pixel-green', label: 'Xanh lá', color: '#16a34a' },
    { id: 'pixel-orange', label: 'Cam', color: '#ea580c' },
    { id: 'pixel-red', label: 'Đỏ', color: '#dc2626' },
    { id: 'pixel-pink', label: 'Hồng', color: '#db2777' },
    { id: 'pixel-yellow', label: 'Vàng', color: '#ca8a04' },
    { id: 'pixel-gray', label: 'Xám', color: '#52525b' },
];

const THEME_IDS = THEME_PRESETS.map((p) => p.id);
const DEFAULT_THEME = THEME_IDS[0];

// Whatever is currently applied, read back from the <html> tag rather than
// kept in its own JS variable - so a page that didn't call applyTheme (there
// is none today, but this keeps it correct if one is ever added) still
// reports the right value.
export function getActiveTheme() {
    return document.documentElement.getAttribute('data-theme') || DEFAULT_THEME;
}

export function getSavedTheme() {
    const saved = localStorage.getItem(THEME_STORAGE_KEY);
    return THEME_IDS.includes(saved) ? saved : DEFAULT_THEME;
}

// Sets data-theme (what daisyUI/CSS actually reads) and persists the choice.
// Call once on startup with getSavedTheme() to restore it, and again
// whenever the user picks a different preset.
export function applyTheme(id) {
    const theme = THEME_IDS.includes(id) ? id : DEFAULT_THEME;
    document.documentElement.setAttribute('data-theme', theme);
    localStorage.setItem(THEME_STORAGE_KEY, theme);
}
