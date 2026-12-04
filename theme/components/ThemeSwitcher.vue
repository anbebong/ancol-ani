<script setup>
import { ref, onMounted, onBeforeUnmount, nextTick } from 'vue';
import Icon from './Icon.vue';
import { THEME_PRESETS, getSavedTheme, applyTheme } from '../themePresets.js';

// A small swatch popover in the header, shared by settings-ui and the
// server portal - picking a color applies it immediately (data-theme) and
// persists it (localStorage), same as the language toggle next to it.
// Teleported to <body> (position: fixed, placed from the trigger button's
// rect) so it can't get covered by page content that creates its own
// stacking context (position + z-index, transform, etc.) - a plain
// absolute+z-50 child only wins within its own parent's stacking context.
defineProps({
    title: { type: String, default: 'Đổi màu giao diện' },
});

const open = ref(false);
const active = ref(getSavedTheme());
const triggerRef = ref(null);
const menuStyle = ref({});

function pick(id) {
    applyTheme(id);
    active.value = id;
    open.value = false;
}

async function toggle() {
    open.value = !open.value;
    if (open.value) {
        await nextTick();
        const r = triggerRef.value.getBoundingClientRect();
        menuStyle.value = { top: `${r.bottom + 8}px`, left: `${r.right}px`, transform: 'translateX(-100%)' };
    }
}

// Click-outside-to-close, since this isn't a native <dialog> / daisyUI
// CSS-only dropdown (those rely on :focus-within, which is finicky once a
// swatch button inside steals focus on click).
function onDocClick(e) {
    if (!e.target.closest('.theme-switcher') && !e.target.closest('.theme-switcher-menu')) open.value = false;
}
onMounted(() => document.addEventListener('click', onDocClick));
onBeforeUnmount(() => document.removeEventListener('click', onDocClick));
</script>

<template>
  <div class="theme-switcher relative">
    <button ref="triggerRef" type="button" class="btn btn-sm btn-square btn-gradient" :title="title" @click.stop="toggle">
      <Icon name="palette"/>
    </button>
    <Teleport to="body">
      <div v-if="open" class="theme-switcher-menu fixed z-[9999] flex gap-2 p-2 rounded-md border-2 border-neutral bg-base-100 shadow-lg" :style="menuStyle">
        <button v-for="p in THEME_PRESETS" :key="p.id" type="button"
          class="theme-swatch"
          :class="{ 'is-active': active === p.id }"
          :style="{ background: p.color }"
          :title="p.label"
          :aria-label="p.label"
          @click="pick(p.id)">
        </button>
      </div>
    </Teleport>
  </div>
</template>

<style scoped>
.theme-swatch {
  width: 1.75rem;
  height: 1.75rem;
  border-radius: 999px;
  border: 2px solid oklch(var(--n));
  transition: transform .1s ease, border-color .15s ease;
}
.theme-swatch:hover { transform: scale(1.1); }
.theme-swatch.is-active { border-color: oklch(var(--bc)); box-shadow: 0 0 0 2px oklch(var(--b1)), 0 0 0 4px oklch(var(--bc)); }
</style>
