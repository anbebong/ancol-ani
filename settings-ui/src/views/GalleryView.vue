<script setup>
import { ref, onMounted, watch } from 'vue';
import Icon from '@theme/components/Icon.vue';
import Pager from '@theme/components/Pager.vue';
import PageHeader from '@theme/components/PageHeader.vue';
import StarButton from '@theme/components/StarButton.vue';
import { confirmDialog } from '@theme/modal.js';
import GifCanvas from '../components/GifCanvas.vue';
import { t } from '../i18n.js';
import { serverApi, cachedGif, pullToWidget, pullWasmToLocal, tagList, PAGE_SIZE } from '../account.js';
import { toast, toastError } from '../toast.js';

const q = ref('');
const user = ref('');
const sort = ref('new'); // 'new' | 'stars'
const items = ref([]);
const total = ref(0);
const page = ref(1);
const loading = ref(true);

let seq = 0;
async function load(p = page.value) {
    const mine = ++seq;
    const params = new URLSearchParams({ page: p, pageSize: PAGE_SIZE });
    if (q.value.trim()) params.set('q', q.value.trim());
    if (user.value.trim()) params.set('user', user.value.trim());
    if (sort.value === 'stars') params.set('sort', 'stars');
    try {
        const res = await serverApi('/public?' + params.toString());
        const data = await res.json();
        if (mine !== seq) return; // a newer search already started
        items.value = data.items;
        total.value = data.total;
        page.value = p;
    } catch (err) {
        if (mine === seq && err.message !== '401') toastError(err);
    } finally {
        if (mine === seq) loading.value = false;
    }
}

let debounce;
watch([q, user], () => {
    clearTimeout(debounce);
    debounce = setTimeout(() => load(1), 250);
});
watch(sort, () => load(1));
onMounted(() => load(1));

// GitHub-style star: one per user per GIF, toggled on the card.
const starBusy = ref({});
async function toggleStar(e) {
    if (starBusy.value[e.slug]) return;
    starBusy.value[e.slug] = true;
    try {
        const res = await serverApi(`/public/${e.slug}/star`, { method: e.starred ? 'DELETE' : 'POST' });
        const data = await res.json();
        e.stars = data.stars;
        e.starred = data.starred;
    } catch (err) {
        if (err.message !== '401') toastError(err);
    } finally {
        starBusy.value[e.slug] = false;
    }
}

async function use(e, target = 'normal') {
    const isHover = target === 'hover';
    if (!(await confirmDialog(t(isHover ? 'confirmPullHover' : 'confirmPull'), { confirmText: t(isHover ? 'useThisHover' : 'useThis'), cancelText: t('modalCancel') }))) return;
    try {
        await pullToWidget('/public/' + e.slug, target);
        toast(t(isHover ? 'toastPulledHover' : 'toastPulled'), 'success');
    } catch (err) {
        if (err.message !== '401') toastError(err);
    }
}

// ---------- public WASM gallery (independent state from the GIF section above) ----------
const wasmQ = ref('');
const wasmSort = ref('new'); // 'new' | 'stars'
const wasmItems = ref([]);
const wasmTotal = ref(0);
const wasmPage = ref(1);
const wasmLoading = ref(true);

let wasmSeq = 0;
async function loadWasmGallery(p = wasmPage.value) {
    const mine = ++wasmSeq;
    const params = new URLSearchParams({ page: p, pageSize: PAGE_SIZE });
    if (wasmQ.value.trim()) params.set('q', wasmQ.value.trim());
    if (wasmSort.value === 'stars') params.set('sort', 'stars');
    try {
        const res = await serverApi('/public/wasm?' + params.toString());
        const data = await res.json();
        if (mine !== wasmSeq) return;
        wasmItems.value = data.items;
        wasmTotal.value = data.total;
        wasmPage.value = p;
    } catch (err) {
        if (mine === wasmSeq && err.message !== '401') toastError(err);
    } finally {
        if (mine === wasmSeq) wasmLoading.value = false;
    }
}

let wasmDebounce;
watch(wasmQ, () => {
    clearTimeout(wasmDebounce);
    wasmDebounce = setTimeout(() => loadWasmGallery(1), 250);
});
watch(wasmSort, () => loadWasmGallery(1));
onMounted(() => loadWasmGallery(1));

const wasmStarBusy = ref({});
async function toggleWasmStar(e) {
    if (wasmStarBusy.value[e.slug]) return;
    wasmStarBusy.value[e.slug] = true;
    try {
        const res = await serverApi(`/public/wasm/${e.slug}/star`, { method: e.starred ? 'DELETE' : 'POST' });
        const data = await res.json();
        e.stars = data.stars;
        e.starred = data.starred;
    } catch (err) {
        if (err.message !== '401') toastError(err);
    } finally {
        wasmStarBusy.value[e.slug] = false;
    }
}

async function useWasm(e) {
    if (!(await confirmDialog(t('confirmWasmPull'), { confirmText: t('wasmUseBtn'), cancelText: t('modalCancel') }))) return;
    try {
        await pullWasmToLocal('/public/wasm/' + e.slug);
        toast(t('toastWasmImported'), 'success');
    } catch (err) {
        if (err.message !== '401') toastError(err);
    }
}
</script>

<template>
  <div class="flex flex-col gap-6">
    <div class="grid grid-cols-1 lg:grid-cols-2 gap-6">
      <!-- GIF -->
      <div class="flex flex-col gap-4">
        <PageHeader icon="compass" :title="t('galleryTitle')" compact/>

        <div class="flex gap-2">
          <label class="input input-bordered input-xs flex items-center gap-1 flex-1 min-w-0">
            <Icon name="search" :size="12" class="opacity-50 shrink-0"/>
            <input v-model="q" type="text" :placeholder="t('searchPlaceholder')" class="grow bg-transparent min-w-0"/>
          </label>
          <label class="input input-bordered input-xs flex items-center gap-1 flex-1 min-w-0">
            <Icon name="user" :size="12" class="opacity-50 shrink-0"/>
            <input v-model="user" type="text" :placeholder="t('userFilterPlaceholder')" class="grow bg-transparent min-w-0"/>
          </label>
          <select v-model="sort" class="select select-bordered select-xs shrink-0" :title="t('sortLabel')">
            <option value="new">{{ t('sortNew') }}</option>
            <option value="stars">{{ t('sortStars') }}</option>
          </select>
        </div>

        <div v-if="loading" class="flex justify-center py-12"><span class="loading loading-spinner loading-lg text-primary"></span></div>

        <div v-else-if="!items.length" class="empty-state">
          <Icon name="globe" :size="40" class="opacity-40"/>
          <p>{{ q || user ? t('galleryNoMatch') : t('galleryEmpty') }}</p>
        </div>

        <div v-else class="grid grid-cols-[repeat(auto-fill,minmax(150px,1fr))] gap-3">
          <div v-for="e in items" :key="e.slug" class="card bg-base-100 gif-card">
            <div class="card-body p-2.5 gap-2">
              <div class="relative flex justify-center">
                <GifCanvas :load="() => cachedGif('public:' + e.slug, '/public/' + e.slug)" :cache-key="'public:' + e.slug" size="w-full h-20"/>
                <span class="badge badge-xs absolute top-1 left-1 badge-success">{{ t('badgePublic') }}</span>
                <StarButton class="star-overlay" :starred="e.starred" :count="e.stars || 0" :busy="!!starBusy[e.slug]"
                  :title="e.starred ? t('unstarTitle') : t('starTitle')" @toggle="toggleStar(e)"/>
              </div>
              <div class="min-w-0">
                <p class="font-bold text-sm truncate">{{ e.name }}</p>
                <p v-if="e.tags" class="text-xs text-base-content/60 truncate">{{ tagList(e.tags) }}</p>
                <p class="text-xs text-base-content/60 truncate">{{ t('by') }} {{ e.username }}</p>
              </div>
              <div class="flex gap-1.5">
                <button class="btn btn-primary btn-xs flex-1" :title="t('useThis')" @click="use(e, 'normal')"><Icon name="download" :size="12"/></button>
                <button class="btn btn-primary btn-xs flex-1" :title="t('useThisHover')" @click="use(e, 'hover')"><Icon name="mouse-pointer-2" :size="12"/></button>
              </div>
            </div>
          </div>
        </div>

        <Pager :page="page" :total="total" :page-size="PAGE_SIZE" :prev-label="t('pagerPrev')" :next-label="t('pagerNext')"
          :format-label="(p, n) => t('pagerLabel', { page: p, total: n })" @change="load"/>
      </div>

      <!-- WASM -->
      <div class="flex flex-col gap-4">
        <PageHeader icon="box" :title="t('adapterLabel')" compact/>

        <div class="flex gap-2">
          <label class="input input-bordered input-xs flex items-center gap-1 flex-1 min-w-0">
            <Icon name="search" :size="12" class="opacity-50 shrink-0"/>
            <input v-model="wasmQ" type="text" :placeholder="t('searchPlaceholder')" class="grow bg-transparent min-w-0"/>
          </label>
          <select v-model="wasmSort" class="select select-bordered select-xs shrink-0" :title="t('sortLabel')">
            <option value="new">{{ t('sortNew') }}</option>
            <option value="stars">{{ t('sortStars') }}</option>
          </select>
        </div>

        <div v-if="wasmLoading" class="flex justify-center py-12"><span class="loading loading-spinner loading-lg text-primary"></span></div>

        <div v-else-if="!wasmItems.length" class="empty-state">
          <Icon name="box" :size="40" class="opacity-40"/>
          <p>{{ wasmQ ? t('galleryNoMatch') : t('wasmGalleryEmpty') }}</p>
        </div>

        <div v-else class="grid grid-cols-[repeat(auto-fill,minmax(150px,1fr))] gap-3">
          <div v-for="w in wasmItems" :key="w.slug" class="card bg-base-100 gif-card">
            <div class="card-body p-2.5 gap-2">
              <div class="relative flex items-start justify-between gap-2">
                <span></span>
                <StarButton :starred="w.starred" :count="w.stars || 0" :busy="!!wasmStarBusy[w.slug]"
                  :title="w.starred ? t('unstarTitle') : t('starTitle')" @toggle="toggleWasmStar(w)"/>
              </div>
              <div class="min-w-0">
                <p class="font-bold text-sm truncate">{{ w.name }}</p>
                <p class="text-xs text-base-content/60 truncate">{{ t('wasmAuthorVersion', { author: w.author, version: w.version }) }}</p>
                <p v-if="w.description" class="text-xs text-base-content/60 truncate">{{ w.description }}</p>
                <p v-if="w.tags" class="text-xs text-secondary truncate">{{ tagList(w.tags) }}</p>
                <p class="text-xs text-base-content/60 truncate">{{ t('by') }} {{ w.username }}</p>
              </div>
              <button class="btn btn-primary btn-xs gap-1" @click="useWasm(w)"><Icon name="download" :size="12"/> {{ t('wasmUseBtn') }}</button>
            </div>
          </div>
        </div>

        <Pager :page="wasmPage" :total="wasmTotal" :page-size="PAGE_SIZE" :prev-label="t('pagerPrev')" :next-label="t('pagerNext')"
          :format-label="(p, n) => t('pagerLabel', { page: p, total: n })" @change="loadWasmGallery"/>
      </div>
    </div>
  </div>
</template>
