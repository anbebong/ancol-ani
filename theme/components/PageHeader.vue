<script setup>
import Icon from './Icon.vue';

defineProps({
    icon: { type: String, required: true },
    title: { type: String, required: true },
    subtitle: { type: String, default: '' },
    compact: { type: Boolean, default: false },
});
</script>

<template>
  <div class="flex items-start justify-between gap-3" :class="compact ? '' : 'flex-wrap'">
    <div class="flex items-center gap-3 min-w-0">
      <div class="page-icon" :class="{ 'page-icon-sm': compact }"><Icon :name="icon" :size="compact ? 16 : 20"/></div>
      <div class="min-w-0">
        <h1 class="font-extrabold leading-tight truncate" :class="compact ? 'text-base' : 'text-xl'">{{ title }}</h1>
        <p v-if="subtitle && !compact" class="text-sm text-base-content/60">{{ subtitle }}</p>
      </div>
    </div>
    <slot/>
  </div>
</template>
