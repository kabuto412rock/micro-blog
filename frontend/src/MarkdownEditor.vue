<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from "vue";

// 網站和桌面版共用，轉換 Markdown 的方式由使用的一方提供
const props = defineProps<{
  id: string;
  placeholder?: string;
  render: (source: string, signal: AbortSignal) => Promise<string>;
}>();
const content = defineModel<string>({ required: true });

// 窄螢幕一次只顯示一邊，寬螢幕兩邊並排
const showPreview = ref(false);
const html = ref("");
const failed = ref(false);
let timer: ReturnType<typeof setTimeout> | undefined;
let pending: AbortController | undefined;

watch(
  content,
  (source, previous) => {
    clearTimeout(timer);
    pending?.abort();
    if (!source.trim()) {
      html.value = "";
      failed.value = false;
      return;
    }
    // 開啟既有文章時立即顯示，輸入時稍等停頓再更新
    timer = setTimeout(() => void update(source), previous === undefined ? 0 : 300);
  },
  { immediate: true },
);

onBeforeUnmount(() => {
  clearTimeout(timer);
  pending?.abort();
});

async function update(source: string): Promise<void> {
  const controller = new AbortController();
  pending = controller;
  try {
    const result = await props.render(source, controller.signal);
    if (controller.signal.aborted) return;
    html.value = result;
    failed.value = false;
  } catch {
    if (!controller.signal.aborted) failed.value = true;
  }
}
</script>

<template>
  <div class="markdown-editor" :class="{ 'is-previewing': showPreview }">
    <div class="editor-switch" role="group" aria-label="切換編輯與預覽">
      <button type="button" :aria-pressed="!showPreview" @click="showPreview = false">編輯</button>
      <button type="button" :aria-pressed="showPreview" @click="showPreview = true">預覽</button>
    </div>
    <div class="editor-panes">
      <div class="editor-source">
        <label class="sr-only" :for="id">內容</label>
        <textarea :id="id" v-model="content" rows="14" :placeholder="placeholder" required></textarea>
      </div>
      <section class="editor-preview" aria-label="文章預覽">
        <div class="editor-preview-scroll" tabindex="0">
          <p v-if="failed" class="editor-preview-note" role="status">預覽暫時無法更新，不影響你正在寫的內容。</p>
          <!-- Go 產生的 HTML，與公開文章頁相同，已將文章裡的標籤轉成文字 -->
          <div v-if="html" class="article-prose" v-html="html"></div>
          <p v-else-if="!failed" class="editor-preview-note">預覽會顯示在這裡。</p>
        </div>
      </section>
    </div>
  </div>
</template>
