<script setup>
import { ref, onMounted, watch } from 'vue';
import { api, errMsg, tagList, downloadFile, PAGE_SIZE } from '../api.js';
import Icon from '@theme/components/Icon.vue';
import Pager from '@theme/components/Pager.vue';
import GifImage from '../components/GifImage.vue';
import PageHeader from '@theme/components/PageHeader.vue';
import StarButton from '@theme/components/StarButton.vue';
import WasmCard from '../components/WasmCard.vue';

const q = ref('');
const user = ref('');
const sort = ref('new'); // 'new' | 'stars'
const items = ref([]);
const total = ref(0);
const page = ref(1);
const loading = ref(true);
const error = ref('');

let seq = 0;
async function load(p = page.value) {
    const mySeq = ++seq;
    error.value = '';
    const params = new URLSearchParams({ page: p, pageSize: PAGE_SIZE });
    if (q.value.trim()) params.set('q', q.value.trim());
    if (user.value.trim()) params.set('user', user.value.trim());
    if (sort.value === 'stars') params.set('sort', 'stars');
    try {
        const res = await api('/public?' + params.toString());
        const data = await res.json();
        if (mySeq !== seq) return; // a newer search already started
        items.value = data.items;
        total.value = data.total;
        page.value = p;
    } catch (err) {
        if (mySeq === seq) error.value = errMsg(err);
    } finally {
        if (mySeq === seq) loading.value = false;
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
    error.value = '';
    try {
        const res = await api(`/public/${e.slug}/star`, { method: e.starred ? 'DELETE' : 'POST' });
        const data = await res.json();
        e.stars = data.stars;
        e.starred = data.starred;
    } catch (err) {
        error.value = errMsg(err);
    } finally {
        starBusy.value[e.slug] = false;
    }
}

// ---------- public WASM adapters ----------
const wasmQ = ref('');
const wasmSort = ref('new'); // 'new' | 'stars'
const wasmItems = ref([]);
const wasmTotal = ref(0);
const wasmPage = ref(1);
const wasmLoading = ref(true);
const wasmError = ref('');

let wasmSeq = 0;
async function loadWasm(p = wasmPage.value) {
    const mySeq = ++wasmSeq;
    wasmError.value = '';
    const params = new URLSearchParams({ page: p, pageSize: PAGE_SIZE });
    if (wasmQ.value.trim()) params.set('q', wasmQ.value.trim());
    if (wasmSort.value === 'stars') params.set('sort', 'stars');
    try {
        const res = await api('/public/wasm?' + params.toString());
        const data = await res.json();
        if (mySeq !== wasmSeq) return;
        wasmItems.value = data.items;
        wasmTotal.value = data.total;
        wasmPage.value = p;
    } catch (err) {
        if (mySeq === wasmSeq) wasmError.value = errMsg(err);
    } finally {
        if (mySeq === wasmSeq) wasmLoading.value = false;
    }
}

let wasmDebounce;
watch(wasmQ, () => {
    clearTimeout(wasmDebounce);
    wasmDebounce = setTimeout(() => loadWasm(1), 250);
});
watch(wasmSort, () => loadWasm(1));
onMounted(() => loadWasm(1));

function downloadGif(e) {
    downloadFile('/public/' + e.slug, (e.name || e.slug) + '.gif');
}
function downloadWasm(w) {
    downloadFile('/public/wasm/' + w.slug, (w.name || w.slug) + '.wasm');
}

const wasmStarBusy = ref({});
async function toggleWasmStar(w) {
    if (wasmStarBusy.value[w.slug]) return;
    wasmStarBusy.value[w.slug] = true;
    wasmError.value = '';
    try {
        const res = await api(`/public/wasm/${w.slug}/star`, { method: w.starred ? 'DELETE' : 'POST' });
        const data = await res.json();
        w.stars = data.stars;
        w.starred = data.starred;
    } catch (err) {
        wasmError.value = errMsg(err);
    } finally {
        wasmStarBusy.value[w.slug] = false;
    }
}
</script>

<template>
  <div class="flex flex-col gap-6">
    <div class="grid grid-cols-1 lg:grid-cols-2 gap-6">
      <!-- GIF -->
      <div class="flex flex-col gap-4">
        <PageHeader icon="compass" title="Khám phá" compact/>

        <div class="flex gap-2">
          <label class="input input-bordered input-xs flex items-center gap-1 flex-1 min-w-0">
            <Icon name="search" :size="12" class="opacity-50 shrink-0"/>
            <input v-model="q" type="text" placeholder="Tên/tag..." class="grow bg-transparent min-w-0"/>
          </label>
          <label class="input input-bordered input-xs flex items-center gap-1 flex-1 min-w-0">
            <Icon name="user" :size="12" class="opacity-50 shrink-0"/>
            <input v-model="user" type="text" placeholder="Người chia sẻ..." class="grow bg-transparent min-w-0"/>
          </label>
          <select v-model="sort" class="select select-bordered select-xs shrink-0" title="Sắp xếp">
            <option value="new">Mới nhất</option>
            <option value="stars">Nhiều star nhất</option>
          </select>
        </div>

        <div v-if="error" class="alert alert-error text-sm py-2">{{ error }}</div>

        <div v-if="loading" class="flex justify-center py-12"><span class="loading loading-spinner loading-lg text-primary"></span></div>

        <div v-else-if="!items.length" class="empty-state">
          <Icon name="globe" :size="40" class="opacity-40"/>
          <p>{{ q || user ? 'Không tìm thấy GIF nào khớp.' : 'Chưa có GIF nào được chia sẻ công khai.' }}</p>
        </div>

        <div v-else class="grid grid-cols-[repeat(auto-fill,minmax(150px,1fr))] gap-3">
          <div v-for="e in items" :key="e.slug" class="card bg-base-100 gif-card">
            <div class="card-body p-2.5 gap-2">
              <div class="relative flex justify-center">
                <GifImage :cache-key="'public:' + e.slug" :path="'/public/' + e.slug" size="w-full h-20"/>
                <span class="badge badge-xs absolute top-1 left-1 badge-success">công khai</span>
                <StarButton class="star-overlay" :starred="e.starred" :count="e.stars || 0" :busy="!!starBusy[e.slug]"
                  :title="e.starred ? 'Bỏ star' : 'Star GIF này'" @toggle="toggleStar(e)"/>
              </div>
              <div class="min-w-0">
                <p class="font-bold text-sm truncate">{{ e.name }}</p>
                <p v-if="e.tags" class="text-xs text-base-content/60 truncate">{{ tagList(e.tags) }}</p>
                <p class="text-xs text-base-content/60 truncate">bởi {{ e.username }}</p>
              </div>
              <div class="flex gap-1.5">
                <button type="button" class="btn btn-ghost border-2 border-neutral btn-xs flex-1 gap-1" title="Tải xuống" @click="downloadGif(e)">
                  <Icon name="download" :size="12"/> Tải xuống
                </button>
              </div>
            </div>
          </div>
        </div>

        <Pager :page="page" :total="total" @change="load"/>
      </div>

      <!-- WASM -->
      <div class="flex flex-col gap-4">
        <PageHeader icon="box" title="Adapter WASM" compact/>

        <div class="flex gap-2">
          <label class="input input-bordered input-xs flex items-center gap-1 flex-1 min-w-0">
            <Icon name="search" :size="12" class="opacity-50 shrink-0"/>
            <input v-model="wasmQ" type="text" placeholder="Tên/tag..." class="grow bg-transparent min-w-0"/>
          </label>
          <select v-model="wasmSort" class="select select-bordered select-xs shrink-0" title="Sắp xếp">
            <option value="new">Mới nhất</option>
            <option value="stars">Nhiều star nhất</option>
          </select>
        </div>

        <div v-if="wasmError" class="alert alert-error text-sm py-2">{{ wasmError }}</div>

        <div v-if="wasmLoading" class="flex justify-center py-12"><span class="loading loading-spinner loading-lg text-primary"></span></div>

        <div v-else-if="!wasmItems.length" class="empty-state">
          <Icon name="box" :size="40" class="opacity-40"/>
          <p>{{ wasmQ ? 'Không tìm thấy adapter nào khớp.' : 'Chưa có adapter WASM nào được chia sẻ công khai.' }}</p>
        </div>

        <div v-else class="grid grid-cols-[repeat(auto-fill,minmax(150px,1fr))] gap-3">
          <WasmCard v-for="w in wasmItems" :key="w.slug" :item="w" :mine="false" :busy="!!wasmStarBusy[w.slug]" @star="toggleWasmStar(w)"/>
        </div>

        <Pager :page="wasmPage" :total="wasmTotal" @change="loadWasm"/>
      </div>
    </div>
  </div>
</template>
