<script setup>
import { ref, reactive, computed, onMounted } from 'vue';
import Icon from '@theme/components/Icon.vue';
import Pager from '@theme/components/Pager.vue';
import PageHeader from '@theme/components/PageHeader.vue';
import StarButton from '@theme/components/StarButton.vue';
import { confirmDialog } from '@theme/modal.js';
import GifCanvas from '../components/GifCanvas.vue';
import { t } from '../i18n.js';
import { account, serverApi, loadMe, cachedGif, forgetGif, pullToWidget, tagList, PAGE_SIZE } from '../account.js';
import { toast, toastError } from '../toast.js';

const items = ref([]);
const total = ref(0);
const page = ref(1);
const loading = ref(true);

const drafts = reactive({});
function draft(id) {
    if (!drafts[id]) drafts[id] = { name: '', tags: '' };
    return drafts[id];
}

// Tags are the only thing settable at wasm-share time (name/description/
// author/version come from the module's own info()), same as GIFs let you
// set name+tags on share.
const wasmDrafts = reactive({});
function wasmDraft(id) {
    if (!wasmDrafts[id]) wasmDrafts[id] = { tags: '' };
    return wasmDrafts[id];
}

const quota = computed(() => account.me?.gifQuota ?? null);
const full = computed(() => quota.value !== null && total.value >= quota.value);

function report(err) { if (err.message !== '401') toastError(err); }

async function load(p = page.value) {
    try {
        const res = await serverApi(`/me/gifs?page=${p}&pageSize=${PAGE_SIZE}`);
        const data = await res.json();
        if (!data.items.length && p > 1) return load(p - 1);
        items.value = data.items;
        total.value = data.total;
        page.value = p;
    } catch (err) {
        report(err);
    } finally {
        loading.value = false;
    }
}

onMounted(() => {
    loadMe().catch(() => {});
    load(1);
});

async function run(fn, okMsg) {
    try {
        await fn();
        if (okMsg) toast(okMsg, 'success');
        await load();
    } catch (err) {
        report(err);
    }
}

async function use(g, target = 'normal') {
    const isHover = target === 'hover';
    if (!(await confirmDialog(t(isHover ? 'confirmPullHover' : 'confirmPull'), { confirmText: t(isHover ? 'useThisHover' : 'useThis'), cancelText: t('modalCancel') }))) return;
    try {
        await pullToWidget(`/me/gifs/${g.id}/image`, target);
        toast(t(isHover ? 'toastPulledHover' : 'toastPulled'), 'success');
    } catch (err) {
        report(err);
    }
}

function share(g) {
    const d = draft(g.id);
    if (!d.name.trim()) { toast(t('errShareName'), 'error'); return; }
    run(() => serverApi(`/me/gifs/${g.id}/share`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name: d.name, tags: d.tags }),
    }), t('toastShared'));
}

async function unshare(g) {
    if (!(await confirmDialog(t('confirmUnshare'), { confirmText: t('unshareBtn'), cancelText: t('modalCancel') }))) return;
    run(() => serverApi(`/me/gifs/${g.id}/unshare`, { method: 'POST' }), t('toastUnshared'));
}

async function remove(g) {
    if (!(await confirmDialog(t('confirmDelete'), { confirmText: t('deleteBtn'), cancelText: t('modalCancel') }))) return;
    run(async () => {
        await serverApi(`/me/gifs/${g.id}`, { method: 'DELETE' });
        forgetGif('me:' + g.id);
    }, t('toastDeleted'));
}

// ---------- upload a file straight into the server library ----------
const fileInput = ref(null);
const uploading = ref(false);
const dragOver = ref(false);

async function upload(file) {
    if (!file) return;
    if (!/\.gif$/i.test(file.name) && file.type !== 'image/gif') { toast(t('errGifOnly'), 'error'); return; }
    uploading.value = true;
    const form = new FormData();
    form.append('gif', file);
    try {
        await serverApi('/me/gifs', { method: 'POST', body: form });
        toast(t('toastUploaded'), 'success');
        await load();
    } catch (err) {
        if (/quota|toi da/i.test(err.message)) toast(t('toastQuotaFull'), 'error');
        else report(err);
    } finally {
        uploading.value = false;
        if (fileInput.value) fileInput.value.value = '';
    }
}
function onDrop(e) {
    dragOver.value = false;
    if (!full.value) upload(e.dataTransfer.files[0]);
}

// ---------- WASM adapter library (own paging/state, below the GIF section) ----------
import { pullWasmToLocal } from '../account.js';

const wasmItems = ref([]);
const wasmTotal = ref(0);
const wasmPage = ref(1);
const wasmLoading = ref(true);

async function loadWasm(p = wasmPage.value) {
    try {
        const res = await serverApi(`/me/wasm-adapters?page=${p}&pageSize=${PAGE_SIZE}`);
        const data = await res.json();
        if (!data.items.length && p > 1) return loadWasm(p - 1);
        wasmItems.value = data.items;
        wasmTotal.value = data.total;
        wasmPage.value = p;
    } catch (err) {
        report(err);
    } finally {
        wasmLoading.value = false;
    }
}

onMounted(() => loadWasm(1));

async function runWasm(fn, okMsg) {
    try {
        await fn();
        if (okMsg) toast(okMsg, 'success');
        await loadWasm();
    } catch (err) {
        report(err);
    }
}

async function useWasm(w) {
    if (!(await confirmDialog(t('confirmWasmPull'), { confirmText: t('wasmUseBtn'), cancelText: t('modalCancel') }))) return;
    try {
        await pullWasmToLocal(`/me/wasm-adapters/${w.id}/file`);
        toast(t('toastWasmImported'), 'success');
    } catch (err) {
        report(err);
    }
}

function shareWasm(w) {
    const tags = wasmDraft(w.id).tags;
    runWasm(() => serverApi(`/me/wasm-adapters/${w.id}/share`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ tags }),
    }), t('toastWasmShared'));
}
async function unshareWasm(w) {
    if (!(await confirmDialog(t('confirmWasmUnshare'), { confirmText: t('unshareBtn'), cancelText: t('modalCancel') }))) return;
    runWasm(() => serverApi(`/me/wasm-adapters/${w.id}/unshare`, { method: 'POST' }), t('toastWasmUnshared'));
}
async function removeWasm(w) {
    if (!(await confirmDialog(t('confirmWasmDelete'), { confirmText: t('deleteBtn'), cancelText: t('modalCancel') }))) return;
    runWasm(() => serverApi(`/me/wasm-adapters/${w.id}`, { method: 'DELETE' }), t('toastWasmDeleted'));
}

const wasmFileInput = ref(null);
const wasmUploading = ref(false);
const wasmDragOver = ref(false);

async function uploadWasm(file) {
    if (!file) return;
    if (!/\.wasm$/i.test(file.name)) { toast(t('errWasmOnly'), 'error'); return; }
    wasmUploading.value = true;
    const form = new FormData();
    form.append('wasm', file);
    try {
        await serverApi('/me/wasm-adapters', { method: 'POST', body: form });
        toast(t('toastWasmUploaded'), 'success');
        await loadWasm();
    } catch (err) {
        // server's quota message contains "so wasm adapter" - matched
        // narrowly so it doesn't also catch errWasmTooLarge's "...toi da
        // 5MB" size-error text (that regex used to be /quota|toi da/i).
        if (/so wasm adapter/i.test(err.message)) toast(t('wasmQuotaFull'), 'error');
        else report(err);
    } finally {
        wasmUploading.value = false;
        if (wasmFileInput.value) wasmFileInput.value.value = '';
    }
}
function onWasmDrop(e) {
    wasmDragOver.value = false;
    uploadWasm(e.dataTransfer.files[0]);
}
</script>

<template>
  <div class="flex flex-col gap-6">
    <div class="grid grid-cols-1 lg:grid-cols-2 gap-6">
      <!-- GIF -->
      <div class="flex flex-col gap-4">
        <PageHeader icon="images" :title="t('libraryTitle')" compact>
          <div class="quota-chip quota-chip-sm" :class="{ 'is-full': full }">
            <span class="text-2xl font-extrabold">{{ total }}</span>
            <span class="text-base-content/60">/ {{ quota ?? '–' }} GIF</span>
          </div>
        </PageHeader>

        <div v-if="!full" class="dropzone" :class="{ 'is-over': dragOver }"
          @click="fileInput?.click()" @dragover.prevent="dragOver = true" @dragleave="dragOver = false" @drop.prevent="onDrop">
          <input ref="fileInput" type="file" accept=".gif,image/gif" class="hidden" @change="upload($event.target.files[0])"/>
          <span v-if="uploading" class="loading loading-spinner"></span>
          <Icon v-else name="upload" :size="28" class="text-primary"/>
          <div>
            <p class="font-bold">{{ t('libraryDropTitle') }}</p>
            <p class="text-xs text-base-content/60">{{ t('dropzoneOr') }}</p>
          </div>
        </div>
        <div v-else class="alert alert-warning text-sm">{{ t('quotaFull', { quota }) }}</div>

        <div v-if="loading" class="flex justify-center py-12"><span class="loading loading-spinner loading-lg text-primary"></span></div>

        <div v-else-if="!items.length" class="empty-state">
          <Icon name="image" :size="40" class="opacity-40"/>
          <p>{{ t('libraryEmpty') }}</p>
        </div>

        <div v-else class="grid grid-cols-[repeat(auto-fill,minmax(150px,1fr))] gap-3">
          <div v-for="g in items" :key="g.id" class="card bg-base-100 gif-card">
            <div class="card-body p-2.5 gap-2">
              <div class="relative flex justify-center">
                <GifCanvas :load="() => cachedGif('me:' + g.id, `/me/gifs/${g.id}/image`)" :cache-key="'me:' + g.id" size="w-full h-20"/>
                <span class="badge badge-xs absolute top-1 left-1" :class="g.isPublic ? 'badge-success' : 'badge-neutral'">
                  {{ g.isPublic ? t('badgePublic') : t('badgePrivate') }}
                </span>
                <StarButton v-if="g.isPublic" readonly class="star-overlay" :count="g.stars || 0" :title="t('starsReceived')"/>
              </div>

              <div class="flex gap-1.5">
                <button class="btn btn-primary btn-xs flex-1" :title="t('useThis')" @click="use(g, 'normal')"><Icon name="download" :size="12"/></button>
                <button class="btn btn-primary btn-xs flex-1" :title="t('useThisHover')" @click="use(g, 'hover')"><Icon name="mouse-pointer-2" :size="12"/></button>
              </div>

              <template v-if="g.isPublic">
                <div class="min-w-0">
                  <p class="font-bold text-sm truncate">{{ g.name }}</p>
                  <p v-if="g.tags" class="text-xs text-base-content/60 truncate">{{ tagList(g.tags) }}</p>
                </div>
                <div class="flex gap-1.5">
                  <button class="btn btn-warning btn-xs flex-1" @click="unshare(g)">{{ t('unshareBtn') }}</button>
                  <button class="btn btn-error btn-xs btn-square" :title="t('deleteBtn')" @click="remove(g)"><Icon name="trash-2" :size="12"/></button>
                </div>
              </template>

              <template v-else>
                <input v-model="draft(g.id).name" type="text" :placeholder="t('shareNamePlaceholder')" class="input input-bordered input-xs w-full"/>
                <input v-model="draft(g.id).tags" type="text" :placeholder="t('shareTagsPlaceholder')" class="input input-bordered input-xs w-full"/>
                <div class="flex gap-1.5">
                  <button class="btn btn-success btn-xs flex-1 gap-1" @click="share(g)"><Icon name="globe" :size="12"/> {{ t('shareBtn') }}</button>
                  <button class="btn btn-error btn-xs btn-square" :title="t('deleteBtn')" @click="remove(g)"><Icon name="trash-2" :size="12"/></button>
                </div>
              </template>
            </div>
          </div>
        </div>

        <Pager :page="page" :total="total" :page-size="PAGE_SIZE" :prev-label="t('pagerPrev')" :next-label="t('pagerNext')"
          :format-label="(p, n) => t('pagerLabel', { page: p, total: n })" @change="load"/>
      </div>

      <!-- WASM -->
      <div class="flex flex-col gap-4">
        <PageHeader icon="box" :title="t('wasmLibraryLabel')" compact>
          <div class="quota-chip quota-chip-sm">
            <span class="text-2xl font-extrabold">{{ wasmTotal }}</span>
            <span class="text-base-content/60">module</span>
          </div>
        </PageHeader>

        <div class="dropzone" :class="{ 'is-over': wasmDragOver }"
          @click="wasmFileInput?.click()" @dragover.prevent="wasmDragOver = true" @dragleave="wasmDragOver = false" @drop.prevent="onWasmDrop">
          <input ref="wasmFileInput" type="file" accept=".wasm" class="hidden" @change="uploadWasm($event.target.files[0])"/>
          <span v-if="wasmUploading" class="loading loading-spinner"></span>
          <Icon v-else name="upload" :size="28" class="text-primary"/>
          <div>
            <p class="font-bold">{{ t('wasmLibraryDropTitle') }}</p>
            <p class="text-xs text-base-content/60">{{ t('dropzoneOr') }}</p>
          </div>
        </div>

        <div v-if="wasmLoading" class="flex justify-center py-12"><span class="loading loading-spinner loading-lg text-primary"></span></div>

        <div v-else-if="!wasmItems.length" class="empty-state">
          <Icon name="box" :size="40" class="opacity-40"/>
          <p>{{ t('wasmLibraryEmpty') }}</p>
        </div>

        <div v-else class="grid grid-cols-[repeat(auto-fill,minmax(150px,1fr))] gap-3">
          <div v-for="w in wasmItems" :key="w.id" class="card bg-base-100 gif-card">
            <div class="card-body p-2.5 gap-2">
              <div class="relative flex items-start justify-between gap-2">
                <span class="badge badge-xs" :class="w.isPublic ? 'badge-success' : 'badge-neutral'">
                  {{ w.isPublic ? t('badgePublic') : t('badgePrivate') }}
                </span>
                <StarButton v-if="w.isPublic" readonly :count="w.stars || 0" :title="t('starsReceived')"/>
              </div>

              <div class="min-w-0">
                <p class="font-bold text-sm truncate">{{ w.name }}</p>
                <p v-if="w.description" class="text-xs text-base-content/60 truncate">{{ w.description }}</p>
                <p class="text-xs text-base-content/60 truncate">{{ t('wasmAuthorVersion', { author: w.author, version: w.version }) }}</p>
                <p v-if="w.tags" class="text-xs text-secondary truncate">{{ tagList(w.tags) }}</p>
              </div>

              <input v-if="!w.isPublic" v-model="wasmDraft(w.id).tags" type="text" :placeholder="t('shareTagsPlaceholder')" class="input input-bordered input-xs w-full"/>

              <button type="button" class="btn btn-ghost border-2 border-neutral btn-xs gap-1" @click="useWasm(w)"><Icon name="download" :size="12"/> {{ t('wasmUseBtn') }}</button>

              <div class="flex gap-1.5">
                <button v-if="w.isPublic" class="btn btn-warning btn-xs flex-1" @click="unshareWasm(w)">{{ t('unshareBtn') }}</button>
                <button v-else class="btn btn-success btn-xs flex-1 gap-1" @click="shareWasm(w)"><Icon name="globe" :size="12"/> {{ t('shareBtn') }}</button>
                <button class="btn btn-error btn-xs btn-square" :title="t('deleteBtn')" @click="removeWasm(w)"><Icon name="trash-2" :size="12"/></button>
              </div>
            </div>
          </div>
        </div>

        <Pager :page="wasmPage" :total="wasmTotal" :page-size="PAGE_SIZE" :prev-label="t('pagerPrev')" :next-label="t('pagerNext')"
          :format-label="(p, n) => t('pagerLabel', { page: p, total: n })" @change="loadWasm"/>
      </div>
    </div>
  </div>
</template>
