// Shared Tailwind + daisyUI setup for the server portal
// (cmd/syncserver/portal) and the client's local settings page (web/).
//
// Each project's tailwind.config.js calls this with its own `daisyui`
// module (require('daisyui') must resolve from the project's
// node_modules - there is none next to this file) and its own content
// globs; the shared ui/ components are always scanned too.
const path = require('path');

// Functional colors (success/warning/error) and sizing are the only things
// every preset below shares - everything else (primary/secondary, and the
// background/neutral/text shades) is tinted to that preset's own hue, so
// picking a color actually recolors the page instead of just its buttons.
// Keep this list of ids/primary colors in sync with theme/themePresets.js
// (the runtime switcher UI reads its own copy there, since that file is
// ESM loaded by the browser and this one is CJS loaded by Tailwind at
// build time).
const pixelCommon = {
    'color-scheme': 'dark',
    success: '#2fbf71',
    warning: '#e8a53d',
    error: '#ef4458',

    '--rounded-box': '0.5rem',
    '--rounded-btn': '0.5rem',
    '--tab-radius': '0.5rem',
};

function pixelVariant({ primary, primaryContent = '#ffffff', secondary, secondaryContent, base100, base200, base300, neutral, baseContent }) {
    return {
        ...pixelCommon,
        primary,
        'primary-content': primaryContent,
        accent: primary,
        'accent-content': primaryContent,
        info: primary,
        secondary,
        'secondary-content': secondaryContent,
        neutral,
        'base-100': base100,
        'base-200': base200,
        'base-300': base300,
        'base-content': baseContent,
    };
}

const pixelThemes = {
    // mặc định: tím - nền tím đậm, điểm nhấn hồng
    pixel: pixelVariant({
        primary: '#5c3eeb', secondary: '#ff6bd6', secondaryContent: '#1a0a14',
        base100: '#14142b', base200: '#0e0e22', base300: '#0a0a14',
        neutral: '#35335a', baseContent: '#e8e8f0',
    }),
    // xanh dương - nền xanh navy đậm, điểm nhấn cyan
    'pixel-blue': pixelVariant({
        primary: '#2563eb', secondary: '#22d3ee', secondaryContent: '#042a30',
        base100: '#0e1a2e', base200: '#0a1422', base300: '#070f1a',
        neutral: '#27395a', baseContent: '#e4edf7',
    }),
    // xanh lá - nền xanh rừng đậm, điểm nhấn vàng chanh
    'pixel-green': pixelVariant({
        primary: '#16a34a', secondary: '#a3e635', secondaryContent: '#1a2b06',
        base100: '#10241a', base200: '#0b1c14', base300: '#08140e',
        neutral: '#2a4234', baseContent: '#e6f3ea',
    }),
    // cam - nền nâu cam đậm, điểm nhấn vàng hổ phách
    'pixel-orange': pixelVariant({
        primary: '#ea580c', secondary: '#f59e0b', secondaryContent: '#2b1600',
        base100: '#271208', base200: '#1d0d06', base300: '#140904',
        neutral: '#4a3220', baseContent: '#f5e9dd',
    }),
    // đỏ - nền nâu đỏ đậm, điểm nhấn hồng cam
    'pixel-red': pixelVariant({
        primary: '#dc2626', secondary: '#fb923c', secondaryContent: '#2b1404',
        base100: '#2a0e0e', base200: '#1f0a0a', base300: '#160707',
        neutral: '#5a2f2f', baseContent: '#f5e4e4',
    }),
    // hồng - nền hồng tím đậm, điểm nhấn tím nhạt
    'pixel-pink': pixelVariant({
        primary: '#db2777', secondary: '#c084fc', secondaryContent: '#1f0a2b',
        base100: '#2b0e1f', base200: '#200a17', base300: '#17070f',
        neutral: '#5a2f48', baseContent: '#f5e4ee',
    }),
    // vàng - nền nâu vàng đậm, điểm nhấn nâu hổ phách
    'pixel-yellow': pixelVariant({
        primary: '#ca8a04', secondary: '#92400e', secondaryContent: '#fdf2d8',
        base100: '#2b2208', base200: '#201a06', base300: '#171204',
        neutral: '#5a4a2f', baseContent: '#f5efdd',
    }),
    // xám - nền xám trung tính, không sắc màu
    'pixel-gray': pixelVariant({
        primary: '#52525b', secondary: '#a1a1aa', secondaryContent: '#18181b',
        base100: '#18181b', base200: '#121214', base300: '#0a0a0b',
        neutral: '#3f3f46', baseContent: '#e4e4e7',
    }),
};

module.exports = function sharedTailwindConfig(daisyui, projectContent) {
    return {
        content: [...projectContent, path.join(__dirname, '**/*.{js,vue}').replace(/\\/g, '/')],
        theme: { extend: {} },
        plugins: [daisyui],
        daisyui: { themes: Object.entries(pixelThemes).map(([name, vars]) => ({ [name]: vars })) },
    };
};
