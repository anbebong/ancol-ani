// Shared Tailwind + daisyUI setup for the server portal
// (cmd/syncserver/portal) and the client's local settings page (web/).
//
// Each project's tailwind.config.js calls this with its own `daisyui`
// module (require('daisyui') must resolve from the project's
// node_modules - there is none next to this file) and its own content
// globs; the shared ui/ components are always scanned too.
const path = require('path');

// Base dark pixel-art palette shared by every color preset below - only
// primary/accent (and their content colors) vary per preset. Keep this list
// of ids/primary colors in sync with theme/themePresets.js (the runtime
// switcher UI reads its own copy there, since that file is ESM loaded by
// the browser and this one is CJS loaded by Tailwind at build time).
const pixelBase = {
    'color-scheme': 'dark',
    secondary: '#ff6bd6',
    'secondary-content': '#1a0a14',
    neutral: '#35335a',
    'base-100': '#14142b',
    'base-200': '#0e0e22',
    'base-300': '#0a0a14',
    'base-content': '#e8e8f0',
    success: '#2fbf71',
    warning: '#e8a53d',
    error: '#ef4458',

    '--rounded-box': '0.5rem',
    '--rounded-btn': '0.5rem',
    '--tab-radius': '0.5rem',
};

function pixelVariant(accentColor) {
    return {
        ...pixelBase,
        primary: accentColor,
        'primary-content': '#ffffff',
        accent: accentColor,
        'accent-content': '#ffffff',
        info: accentColor,
    };
}

const pixelThemes = {
    pixel: pixelVariant('#5c3eeb'), // mặc định: tím
    'pixel-blue': pixelVariant('#2563eb'),
    'pixel-green': pixelVariant('#16a34a'),
    'pixel-orange': pixelVariant('#ea580c'),
};

module.exports = function sharedTailwindConfig(daisyui, projectContent) {
    return {
        content: [...projectContent, path.join(__dirname, '**/*.{js,vue}').replace(/\\/g, '/')],
        theme: { extend: {} },
        plugins: [daisyui],
        daisyui: { themes: Object.entries(pixelThemes).map(([name, vars]) => ({ [name]: vars })) },
    };
};
