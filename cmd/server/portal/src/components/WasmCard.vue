<script setup>
import { ref } from 'vue';
import { tagList, downloadFile } from '../api.js';
import Icon from '@theme/components/Icon.vue';
import StarButton from '@theme/components/StarButton.vue';

// Presentation-only: no api() calls here. Shared by LibraryView (mine=true,
// owner actions) and GalleryView (mine=false, star-only), mirroring the
// inline GIF card markup in those same views but as a reusable component.
const props = defineProps({
    item: { type: Object, required: true },
    mine: { type: Boolean, default: false },
    busy: { type: Boolean, default: false },
});
const emit = defineEmits(['share', 'unshare', 'remove', 'star']);

// Tags are the only thing settable at share time (name/description/author/
// version come from the module's own info()), same as GIFs let you set
// name+tags on share.
const tagsInput = ref('');

function download() {
    const path = props.mine ? `/me/wasm-adapters/${props.item.id}/file` : `/public/wasm/${props.item.slug}`;
    downloadFile(path, (props.item.name || 'adapter') + '.wasm');
}
</script>

<template>
  <div class="card bg-base-100 gif-card">
    <div class="card-body p-2.5 gap-2">
      <div class="relative flex items-start justify-between gap-2">
        <span v-if="mine" class="badge badge-xs" :class="item.isPublic ? 'badge-success' : 'badge-neutral'">
          {{ item.isPublic ? 'công khai' : 'riêng tư' }}
        </span>
        <span v-else></span>
        <StarButton :readonly="mine" :starred="!!item.starred" :count="item.stars || 0" :busy="busy"
          :title="mine ? 'Số người đã star adapter này' : (item.starred ? 'Bỏ star' : 'Star adapter này')"
          @toggle="emit('star')"/>
      </div>

      <div class="min-w-0">
        <p class="font-bold text-sm truncate">{{ item.name }}</p>
        <p v-if="item.description" class="text-xs text-base-content/60 truncate">{{ item.description }}</p>
        <p class="text-xs text-base-content/60 truncate">{{ item.author }} · v{{ item.version }}</p>
        <p v-if="item.tags" class="text-xs text-secondary truncate">{{ tagList(item.tags) }}</p>
        <p v-if="!mine" class="text-xs text-base-content/60 truncate">bởi {{ item.username }}</p>
      </div>

      <input v-if="mine && !item.isPublic" v-model="tagsInput" type="text" placeholder="Tag, phân tách dấu phẩy" class="input input-bordered input-xs w-full"/>

      <button type="button" class="btn btn-ghost border-2 border-neutral btn-xs gap-1" title="Tải xuống" @click="download">
        <Icon name="download" :size="12"/> Tải xuống
      </button>

      <div v-if="mine" class="flex gap-1.5">
        <button v-if="item.isPublic" class="btn btn-warning btn-xs flex-1" @click="emit('unshare')">Gỡ chia sẻ</button>
        <button v-else class="btn btn-success btn-xs flex-1 gap-1" @click="emit('share', tagsInput)"><Icon name="globe" :size="12"/> Chia sẻ</button>
        <button class="btn btn-error btn-xs btn-square" title="Xóa" @click="emit('remove')"><Icon name="trash-2" :size="12"/></button>
      </div>
    </div>
  </div>
</template>
