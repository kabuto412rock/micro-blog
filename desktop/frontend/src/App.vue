<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, reactive, ref, shallowRef, watch } from "vue";
import MarkdownEditor from "../../../frontend/src/MarkdownEditor.vue";
import { Autosave, type Draft, type SaveState } from "./autosave";
import { backend, messageFor, onClosing, type Summary } from "./backend";

const list = ref<Summary[]>([]);
const query = ref("");
const dataPath = ref("");
const error = ref("");
const notice = ref("");
const saveState = ref<SaveState>("idle");
const exporting = ref(false);
const unavailable = ref(false);
const deleteDialog = ref<HTMLDialogElement>();
const searchInput = ref<HTMLInputElement>();
// 換到另一篇時重新建立編輯器，避免短暫顯示上一篇的預覽
const editorKey = ref(0);
const draft = shallowRef<Draft>(reactive({ id: "", title: "", content: "" }));
let autosave = createAutosave(draft.value);
let closingFailed = false;
let searchTimer: ReturnType<typeof setTimeout> | undefined;
let listRequest = 0;
let openRequest = 0;

const saveLabels: Record<SaveState, string> = {
  idle: "",
  waiting: "尚未儲存",
  saving: "儲存中…",
  saved: "已儲存在這台電腦",
  failed: "尚未儲存",
};

const stopClosing = onClosing(async () => {
  if (await autosave.flush()) {
    await backend.Quit();
    return;
  }
  closingFailed = true;
  error.value = `最後的修改還沒儲存（${error.value}）。可以先複製內容；再關閉一次視窗會放棄這些修改。`;
});

onMounted(async () => {
  window.addEventListener("keydown", onKeydown);
  try {
    dataPath.value = await backend.DataPath();
  } catch (cause) {
    unavailable.value = true;
    error.value = `無法開啟紀錄：${messageFor(cause)}`;
    return;
  }
  await refresh();
  focusEditor();
});

onBeforeUnmount(() => {
  stopClosing();
  window.removeEventListener("keydown", onKeydown);
});

watch(query, () => {
  clearTimeout(searchTimer);
  searchTimer = setTimeout(() => void refresh(), 150);
});

function createAutosave(target: Draft): Autosave {
  return new Autosave(
    target,
    async (value) => {
      const saved = await backend.Save(value.id, value.title, value.content);
      void refresh();
      return saved;
    },
    (state, cause) => {
      saveState.value = state;
      if (state === "failed") error.value = `無法儲存：${messageFor(cause)}`;
      else if (state === "saved") error.value = "";
    },
  );
}

async function refresh(): Promise<void> {
  const request = ++listRequest;
  try {
    const result = await backend.List(query.value);
    if (request === listRequest) list.value = result;
  } catch (cause) {
    error.value = `無法讀取列表：${messageFor(cause)}`;
  }
}

function edit(changes: Partial<Draft>): void {
  Object.assign(draft.value, changes);
  notice.value = "";
  if (closingFailed) {
    closingFailed = false;
    void backend.KeepOpen();
  }
  autosave.changed();
}

function show(next: Draft): void {
  draft.value = reactive(next);
  autosave = createAutosave(draft.value);
  saveState.value = "idle";
  editorKey.value += 1;
}

// 先存好目前這篇才換到下一篇，儲存失敗時留在原處
async function open(id: string): Promise<void> {
  const request = ++openRequest;
  notice.value = "";
  if (id && id === draft.value.id) return;
  try {
    const next = id ? await backend.Get(id) : { id: "", title: "", content: "" };
    if (!(await autosave.flush()) || request !== openRequest) return;
    show({ id: next.id, title: next.title, content: next.content });
    if (!id) focusEditor();
  } catch (cause) {
    error.value = `無法開啟紀錄：${messageFor(cause)}`;
  }
}

async function remove(): Promise<void> {
  deleteDialog.value?.close();
  openRequest += 1;
  try {
    await autosave.discard();
    if (draft.value.id) await backend.Delete(draft.value.id);
    show({ id: "", title: "", content: "" });
    notice.value = "紀錄已刪除。";
    await refresh();
    focusEditor();
  } catch (cause) {
    // 刪除失敗時內容仍在畫面上，重新排入儲存
    autosave.changed();
    error.value = `無法刪除：${messageFor(cause)}`;
  }
}

async function exportAll(): Promise<void> {
  if (exporting.value) return;
  exporting.value = true;
  notice.value = "";
  try {
    if (!(await autosave.flush())) return;
    const result = await backend.Export();
    if (result.folder) notice.value = `已匯出 ${result.count} 篇到 ${result.folder}`;
  } catch (cause) {
    error.value = `無法匯出：${messageFor(cause)}`;
  } finally {
    exporting.value = false;
  }
}

function focusEditor(): void {
  void nextTick(() => document.querySelector<HTMLTextAreaElement>("#note-content")?.focus());
}

function onKeydown(event: KeyboardEvent): void {
  if (!(event.ctrlKey || event.metaKey) || event.altKey || event.shiftKey || unavailable.value) return;
  const actions: Record<string, () => void> = {
    n: () => void open(""),
    f: () => searchInput.value?.select(),
    s: () => void autosave.flush(),
  };
  const action = actions[event.key.toLowerCase()];
  if (!action || deleteDialog.value?.open) return;
  event.preventDefault();
  action();
}

// 紀錄裡的連結一律用瀏覽器開啟
function onLinkClick(event: MouseEvent): void {
  const link = (event.target as Element).closest?.("a[href]");
  if (!link) return;
  event.preventDefault();
  backend.OpenLink(link.getAttribute("href") ?? "").catch((cause) => (error.value = messageFor(cause)));
}

const dateFormat = new Intl.DateTimeFormat("zh-TW", { month: "numeric", day: "numeric", hour: "2-digit", minute: "2-digit", hour12: false });
const oldDateFormat = new Intl.DateTimeFormat("zh-TW", { year: "numeric", month: "numeric", day: "numeric" });
function formatDate(value: string): string {
  const date = new Date(value);
  return (date.getFullYear() === new Date().getFullYear() ? dateFormat : oldDateFormat).format(date);
}
</script>

<template>
  <div class="shell" @click="onLinkClick" @auxclick="onLinkClick">
    <aside class="sidebar" aria-label="紀錄列表">
      <div class="sidebar-top">
        <h1 class="brand"><span class="brand-mark" aria-hidden="true">M</span>紀錄</h1>
        <button class="button primary" type="button" title="Ctrl+N" :disabled="unavailable" @click="open('')">＋ 新紀錄</button>
      </div>
      <input ref="searchInput" v-model="query" class="search" type="search" aria-label="搜尋紀錄" placeholder="搜尋標題或內容" :disabled="unavailable" />
      <ul v-if="list.length" class="note-list">
        <li v-for="item in list" :key="item.id">
          <button type="button" class="note-item" :aria-current="item.id === draft.id ? 'true' : undefined" @click="open(item.id)">
            <span class="note-title">{{ item.title || item.excerpt || "（空白紀錄）" }}</span>
            <span v-if="item.title && item.excerpt" class="note-excerpt">{{ item.excerpt }}</span>
            <time class="note-date" :datetime="item.updatedAt">{{ formatDate(item.updatedAt) }}</time>
          </button>
        </li>
      </ul>
      <p v-else-if="!unavailable" class="list-empty">{{ query.trim() ? "找不到符合的紀錄。" : "還沒有紀錄，直接在右邊開始寫。" }}</p>
      <footer class="sidebar-footer">
        <button class="button" type="button" :disabled="exporting || unavailable || !list.length" @click="exportAll">匯出成 Markdown</button>
        <p v-if="dataPath" class="data-path">資料檔：<span>{{ dataPath }}</span></p>
      </footer>
    </aside>

    <main class="editor">
      <div v-if="error" class="banner banner-error" role="alert">
        <span>{{ error }}</span>
        <button v-if="saveState === 'failed'" class="button" type="button" @click="autosave.flush()">再試一次</button>
      </div>
      <div v-if="notice" class="banner" role="status">{{ notice }}</div>
      <template v-if="!unavailable">
        <label class="sr-only" for="note-title">標題</label>
        <input id="note-title" class="title-input" :value="draft.title" maxlength="255" placeholder="標題（可以不寫）" @input="edit({ title: ($event.target as HTMLInputElement).value })" />
        <MarkdownEditor
          id="note-content"
          :key="editorKey"
          :model-value="draft.content"
          :render="(source) => backend.Preview(source)"
          placeholder="今天想記下什麼？可以使用 Markdown，會自動儲存。"
          @update:model-value="edit({ content: $event })"
        />
        <footer class="editor-footer">
          <span class="save-state" role="status">{{ saveLabels[saveState] }}</span>
          <button v-if="draft.id" class="button danger" type="button" @click="deleteDialog?.showModal()">刪除</button>
        </footer>
      </template>
    </main>

    <dialog ref="deleteDialog" class="dialog" aria-labelledby="delete-heading">
      <h2 id="delete-heading">確定要刪除這篇紀錄嗎？</h2>
      <p>刪除後無法復原。</p>
      <div class="dialog-actions">
        <button class="button" type="button" @click="deleteDialog?.close()">保留</button>
        <button class="button danger-solid" type="button" @click="remove">刪除</button>
      </div>
    </dialog>
  </div>
</template>
