<script setup>
import { ref, onMounted, onBeforeUnmount } from 'vue';
import Icon from './Icon.vue';
import { THEME_PRESETS, getSavedTheme, applyTheme } from '../themePresets.js';

// A small swatch popover in the header, shared by settings-ui and the
// server portal - picking a color applies it immediately (data-theme) and
// persists it (localStorage), same as the language toggle next to it.
defineProps({
    title: { type: String, default: 'Đổi màu giao diện' },
});

const open = ref(false);
const active = ref(getSavedTheme());

function pick(id) {
    applyTheme(id);
    active.value = id;
    open.value = false;
}

// Click-outside-to-close, since this isn't a native <dialog> / daisyUI
// CSS-only dropdown (those rely on :focus-within, which is finicky once a
// swatch button inside steals focus on click).
function onDocClick(e) {
    if (!e.target.closest('.theme-switcher')) open.value = false;
}
onMounted(() => document.addEventListener('click', onDocClick));
onBeforeUnmount(() => document.removeEventListener('click', onDocClick));
</script>

<template>
  <div class="theme-switcher relative">
    <button type="button" class="btn btn-sm btn-square btn-gradient" :title="title" @click.stop="open = !open">
      <Icon name="palette"/>
    </button>
    <div v-if="open" class="theme-switcher-menu absolute right-0 mt-2 z-50 flex gap-2 p-2 rounded-md border-2 border-neutral bg-base-100 shadow-lg">
      <button v-for="p in THEME_PRESETS" :key="p.id" type="button"
        class="theme-swatch"
        :class="{ 'is-active': active === p.id }"
        :style="{ background: p.color }"
        :title="p.label"
        :aria-label="p.label"
        @click="pick(p.id)">
      </button>
    </div>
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
