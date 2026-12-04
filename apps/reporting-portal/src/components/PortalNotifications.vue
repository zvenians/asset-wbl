<script setup lang="ts">
import {computed, onMounted, onUnmounted, ref} from 'vue';
import {Bell, Check, ChevronDown} from '@lucide/vue';

type Notice = {id: string; title: string; body: string; created_at: string; read_at: string | null};
type Feed = {items: Notice[]; unread: number; total: number; page_size: number};
const props = defineProps<{request: (path: string, options?: RequestInit) => Promise<unknown>}>();
const items = ref<Notice[]>([]);
const open = ref(false);
const loading = ref(false);
const error = ref('');
const pending = ref('');
const unread = ref(0);
const total = ref(0);
const page = ref(1);
const pageSize = ref(20);
const hasMore = computed(() => page.value * pageSize.value < total.value);
const lifetime = new AbortController();
const date = new Intl.DateTimeFormat('id-ID', {dateStyle: 'medium', timeStyle: 'short', timeZone: 'Asia/Makassar'});

async function load(nextPage = 1) {
  if (loading.value || pending.value) return;
  loading.value = true;
  error.value = '';
  try {
    const feed = await props.request('/notifications?page=' + nextPage, {signal: lifetime.signal}) as Feed;
    const previous = nextPage === 1 ? [] : items.value;
    items.value = [...previous, ...feed.items.filter(item => !previous.some(old => old.id === item.id))];
    unread.value = feed.unread;
    total.value = feed.total;
    page.value = nextPage;
    pageSize.value = feed.page_size;
  } catch (cause) {
    if (!lifetime.signal.aborted) error.value = (cause as Error).message;
  } finally {
    loading.value = false;
  }
}

async function markRead(id: string) {
  if (pending.value || loading.value) return;
  pending.value = id;
  error.value = '';
  try {
    await props.request('/notifications/' + id + '/read', {method: 'PATCH', signal: lifetime.signal});
    items.value = items.value.map(item => item.id === id ? {...item, read_at: new Date().toISOString()} : item);
    unread.value = Math.max(0, unread.value - 1);
  } catch (cause) {
    if (!lifetime.signal.aborted) error.value = (cause as Error).message;
  } finally {
    pending.value = '';
  }
}

function toggle() {
  open.value = !open.value;
  if (open.value) void load();
}

onMounted(() => void load());
onUnmounted(() => lifetime.abort());
</script>

<template>
  <section class="portal-notices" aria-label="Notifikasi saya">
    <button type="button" class="notice-trigger" :aria-expanded="open" aria-controls="portal-notice-list" @click="toggle">
      <Bell :size="18" aria-hidden="true"/>
      <span>Notifikasi<span v-if="unread" class="notice-count"> · {{ unread }} belum dibaca</span></span>
      <ChevronDown :size="16" aria-hidden="true" class="notice-chevron"/>
    </button>
    <div v-show="open" id="portal-notice-list" class="notice-body" :aria-busy="loading">
      <p v-if="loading && !items.length" role="status">Memuat notifikasi…</p>
      <div v-if="error" role="alert">
        <p>{{ error }}</p>
        <button type="button" @click="load()">Muat ulang notifikasi</button>
      </div>
      <p v-if="!loading && !error && !items.length">Belum ada pembaruan untuk laporan Anda.</p>
      <ul v-if="items.length">
        <li v-for="item in items" :key="item.id">
          <div>
            <strong>{{ item.title }}</strong>
            <p>{{ item.body }}</p>
            <time :datetime="item.created_at">{{ date.format(new Date(item.created_at)) }} WITA</time>
          </div>
          <button v-if="!item.read_at" type="button" :disabled="!!pending || loading" @click="markRead(item.id)">
            <Check :size="15" aria-hidden="true"/> {{ pending === item.id ? 'Menyimpan…' : 'Tandai dibaca' }}
          </button>
          <span v-else class="notice-read">Dibaca</span>
        </li>
      </ul>
      <button v-if="hasMore" type="button" :disabled="loading || !!pending" @click="load(page + 1)">
        {{ loading ? 'Memuat…' : 'Lihat notifikasi lebih lama' }}
      </button>
    </div>
  </section>
</template>

<style scoped>
.portal-notices{grid-column:1/-1;background:var(--color-surface);border:1px solid var(--color-line);border-radius:12px;min-width:0}
.notice-trigger{width:100%;display:flex;align-items:center;gap:10px;padding:10px 16px;min-height:44px;text-align:left;border:0;background:transparent;color:var(--color-ink)}
.notice-count{color:var(--color-primary);font-size:13px}
.notice-chevron{margin-inline-start:auto;flex:none;transition:transform .16s}
.notice-trigger[aria-expanded=true] .notice-chevron{transform:rotate(180deg)}
.notice-body{border-top:1px solid var(--color-line);padding:12px 16px;max-height:280px;overflow:auto}
.notice-body ul{list-style:none;margin:0;padding:0}
.notice-body li{display:flex;justify-content:space-between;align-items:start;gap:12px;padding-block:12px}
.notice-body li+li{border-top:1px solid var(--color-line)}
.notice-body p{margin:4px 0;overflow-wrap:anywhere}
.notice-body time,.notice-read{color:var(--color-muted);font-size:12px}
.notice-body button{display:inline-flex;align-items:center;gap:6px;min-height:44px;white-space:nowrap;color:var(--color-primary)}
@media(max-width:760px){.portal-notices{margin-bottom:16px}}
@media(max-width:460px){.notice-body li{flex-direction:column;gap:5px}}
@media(prefers-reduced-motion:reduce){.notice-chevron{transition:none}}
</style>
