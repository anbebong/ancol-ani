import { ref, watchEffect } from 'vue';

// User-adjustable zoom for the whole settings window (Ctrl +/-/0, like a
// browser). Persisted so it survives reopening the app. Applied via a CSS
// var (--ui-scale, read by style.css's #app transform) rather than the
// browser's own `zoom` property, which WebView2 doesn't apply reliably to
// our 100%-height .app-shell layout here.
const STORAGE_KEY = 'ancol-ani-ui-scale';
const MIN = 0.5;
const MAX = 1.5;
const STEP = 0.05;
const DEFAULT = 0.68;

function loadInitial() {
    const raw = Number(localStorage.getItem(STORAGE_KEY));
    return raw >= MIN && raw <= MAX ? raw : DEFAULT;
}

export const uiScale = ref(loadInitial());

watchEffect(() => {
    document.documentElement.style.setProperty('--ui-scale', uiScale.value);
    localStorage.setItem(STORAGE_KEY, String(uiScale.value));
});

function clamp(v) { return Math.min(MAX, Math.max(MIN, v)); }

export function zoomIn() { uiScale.value = clamp(Math.round((uiScale.value + STEP) * 100) / 100); }
export function zoomOut() { uiScale.value = clamp(Math.round((uiScale.value - STEP) * 100) / 100); }
export function zoomReset() { uiScale.value = DEFAULT; }

export function installZoomShortcuts() {
    window.addEventListener('keydown', (e) => {
        if (!(e.ctrlKey || e.metaKey)) return;
        if (e.key === '=' || e.key === '+') { e.preventDefault(); zoomIn(); }
        else if (e.key === '-') { e.preventDefault(); zoomOut(); }
        else if (e.key === '0') { e.preventDefault(); zoomReset(); }
    });
}
