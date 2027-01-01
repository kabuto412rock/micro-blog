<script setup lang="ts">
import { computed, nextTick, onMounted, reactive, ref } from "vue";
import {
  ApiError,
  createArticle,
  deleteArticle,
  getArticles,
  getCSRFToken,
  getProfile,
  previewMarkdown,
  updateArticle,
  type Article,
  type ArticlePage,
  type UserProfile,
} from "./api";
import MarkdownEditor from "./MarkdownEditor.vue";

const pageSize = 6;
const pageIndex = ref(1);
const page = ref<ArticlePage>();
const user = ref<UserProfile>();
const loading = ref(true);
const saving = ref(false);
const deleting = ref(false);
const loggingOut = ref(false);
const csrfToken = ref("");
const logoutForm = ref<HTMLFormElement>();
const notice = ref("");
const error = ref("");
const editingId = ref<number>();
const deleteCandidate = ref<Article>();
const deleteDialog = ref<HTMLDialogElement>();
const composerOpen = ref(false);
const draft = reactive({ title: "", content: "", public: true });
const editDraft = reactive({ title: "", content: "", public: false, note: "" });
const totalPages = computed(() => Math.ceil((page.value?.totalCount ?? 0) / pageSize));
const visiblePages = computed(() => {
  const count = totalPages.value;
  const start = Math.max(1, Math.min(pageIndex.value - 2, count - 4));
  return Array.from({ length: Math.min(5, count) }, (_, index) => start + index);
});
const firstArticleNumber = computed(() => {
  if (!page.value?.totalCount) return 0;
  return (page.value.pageIndex - 1) * pageSize + 1;
});
const lastArticleNumber = computed(() =>
  Math.min(pageIndex.value * pageSize, page.value?.totalCount ?? 0),
);

onMounted(async () => {
  try {
    user.value = await getProfile();
  } catch (cause) {
    error.value = messageFor(cause, "目前無法載入帳號資料。");
  }
  await loadPage();
});

async function loadPage(targetPage = pageIndex.value): Promise<boolean> {
  loading.value = true;
  error.value = "";
  try {
    const result = await getArticles(targetPage, pageSize);
    page.value = result;
    pageIndex.value = result.pageIndex;
  } catch (cause) {
    error.value = messageFor(cause, "文章載入失敗，請檢查連線後再試。 ");
    return false;
  } finally {
    loading.value = false;
  }
  return true;
}

function messageFor(cause: unknown, fallback: string): string {
  if (cause instanceof ApiError) return cause.message;
  if (cause instanceof Error && cause.message) return cause.message;
  return fallback;
}

async function goToPage(next: number): Promise<void> {
  if (next < 1 || next > totalPages.value || next === pageIndex.value) return;
  cancelEdit();
  if (await loadPage(next)) {
    document.querySelector("#article-feed")?.scrollIntoView({ behavior: "smooth", block: "start" });
  }
}

function resetComposer(): void {
  draft.title = "";
  draft.content = "";
  draft.public = true;
  composerOpen.value = false;
}

async function publish(): Promise<void> {
  const title = draft.title.trim();
  const content = draft.content.trim();
  if (!title || !content || saving.value) return;

  saving.value = true;
  notice.value = "";
  error.value = "";
  try {
    await createArticle({ title, content, public: draft.public });
    resetComposer();
    if (pageIndex.value !== 1) pageIndex.value = 1;
    const refreshed = await loadPage();
    notice.value = refreshed ? "文章已發佈。" : "文章已發佈，但列表更新失敗；請重新載入。";
  } catch (cause) {
    error.value = messageFor(cause, "無法發佈文章，內容仍保留在編輯區。 ");
  } finally {
    saving.value = false;
  }
}

function startEdit(article: Article): void {
  editingId.value = article.article_id;
  editDraft.title = article.title;
  editDraft.content = article.content;
  editDraft.public = article.public;
  editDraft.note = "";
  notice.value = "";
  error.value = "";
}

function cancelEdit(): void {
  editingId.value = undefined;
  editDraft.title = "";
  editDraft.content = "";
  editDraft.public = false;
  editDraft.note = "";
}

async function saveEdit(article: Article): Promise<void> {
  const title = editDraft.title.trim();
  const content = editDraft.content.trim();
  if (!title || !content || saving.value) return;

  saving.value = true;
  notice.value = "";
  error.value = "";
  try {
    await updateArticle(article.article_id, { title, content, public: editDraft.public, note: editDraft.note.trim() });
    cancelEdit();
    const refreshed = await loadPage();
    notice.value = refreshed ? "修改已儲存。" : "修改已儲存，但列表更新失敗；請重新載入。";
  } catch (cause) {
    error.value = messageFor(cause, "無法儲存修改，編輯內容仍保留。 ");
  } finally {
    saving.value = false;
  }
}

function askDelete(article: Article): void {
  deleteCandidate.value = article;
  deleteDialog.value?.showModal();
}

async function confirmDelete(): Promise<void> {
  if (!deleteCandidate.value || deleting.value) return;

  deleting.value = true;
  notice.value = "";
  error.value = "";
  try {
    await deleteArticle(deleteCandidate.value.article_id);
    deleteDialog.value?.close();
    deleteCandidate.value = undefined;
    const isLastItemOnPage = page.value?.articles.length === 1 && pageIndex.value > 1;
    if (isLastItemOnPage) pageIndex.value -= 1;
    const refreshed = await loadPage();
    notice.value = refreshed ? "文章已刪除。" : "文章已刪除，但列表更新失敗；請重新載入。";
  } catch (cause) {
    error.value = messageFor(cause, "無法刪除文章，請稍後再試。 ");
  } finally {
    deleting.value = false;
  }
}

// 送出前才取得 token，確保它符合目前的 session
async function logout(): Promise<void> {
  if (loggingOut.value) return;

  loggingOut.value = true;
  notice.value = "";
  error.value = "";
  try {
    csrfToken.value = await getCSRFToken();
    await nextTick();
    logoutForm.value?.submit();
  } catch (cause) {
    error.value = messageFor(cause, "無法登出，請稍後再試。");
  } finally {
    loggingOut.value = false;
  }
}

function formatDate(value: string): string {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "";
  return new Intl.DateTimeFormat("zh-TW", {
    year: "numeric",
    month: "long",
    day: "numeric",
  }).format(date);
}
</script>

<template>
  <div class="app-shell">
    <header class="topbar">
      <a class="brand" href="/list" aria-label="MicroBlog 文章工作區">
        <span class="brand-mark" aria-hidden="true">M</span>
        <span>microblog</span>
      </a>
      <nav class="account-nav" aria-label="帳號">
        <a class="account-link" href="/">公開首頁</a>
        <span v-if="user" class="account-name">{{ user.user_name }}</span>
        <a class="account-link" href="/account/email">電子郵件設定</a>
        <form ref="logoutForm" class="logout-form" method="post" action="/logout" @submit.prevent="logout">
          <input type="hidden" name="_csrf" :value="csrfToken" />
          <button class="logout-link" type="submit" :disabled="loggingOut">登出</button>
        </form>
      </nav>
    </header>

    <main class="workspace">
      <section class="welcome-row" aria-labelledby="page-title">
        <div>
          <h1 id="page-title">文章工作區</h1>
        </div>
      </section>

      <div class="layout-grid">
        <section id="article-feed" class="feed-column" aria-labelledby="feed-heading">
          <div class="feed-heading-row">
            <div>
              <h2 id="feed-heading">文章列表</h2>
              <p class="feed-count">共 {{ page?.totalCount ?? (loading ? "…" : 0) }} 篇</p>
            </div>
            <button
              class="button button-primary compose-toggle"
              type="button"
              :aria-expanded="composerOpen"
              aria-controls="article-composer"
              @click="composerOpen = !composerOpen; error = ''; notice = ''"
            >
              <span aria-hidden="true">＋</span>
              {{ composerOpen ? "收起" : "新增文章" }}
            </button>
          </div>

          <section v-if="composerOpen" id="article-composer" class="composer-card" aria-labelledby="composer-heading">
            <div class="composer-heading">
              <span class="composer-icon" aria-hidden="true">✎</span>
              <h3 id="composer-heading">把想法寫下來</h3>
            </div>
            <form class="article-form" @submit.prevent="publish">
              <label class="sr-only" for="new-title">標題</label>
              <input
                id="new-title"
                v-model="draft.title"
                class="title-input"
                maxlength="255"
                placeholder="給這篇文章一個標題"
                required
              />
              <MarkdownEditor :render="previewMarkdown" id="new-content" v-model="draft.content" placeholder="今天想記下什麼？可以使用 Markdown。" />
              <div class="form-footer">
                <label class="visibility-option">
                  <input v-model="draft.public" type="checkbox" />
                  公開，不用登入也能閱讀
                </label>
                <div class="form-actions">
                  <button class="button button-quiet" type="button" @click="resetComposer">取消</button>
                  <button class="button button-primary" type="submit" :disabled="saving || !draft.title.trim() || !draft.content.trim()">
                    {{ saving ? "發佈中…" : "發佈文章" }}
                  </button>
                </div>
              </div>
            </form>
          </section>

          <div v-if="notice" class="status-banner status-success" role="status">
            <span class="status-icon" aria-hidden="true">✓</span>{{ notice }}
          </div>
          <div v-if="error" class="status-banner status-error" role="alert">
            <span class="status-icon" aria-hidden="true">!</span>
            <span>{{ error }}</span>
            <button class="text-button" type="button" @click="loadPage()">重新載入</button>
          </div>

          <div v-if="loading && !page" class="feed-state" role="status" aria-live="polite">
            <span class="loading-mark" aria-hidden="true"></span>
            <p>正在整理你的文章…</p>
          </div>
          <div v-else-if="!loading && error && !page" class="feed-state feed-state-error">
            <div class="state-icon" aria-hidden="true">↻</div>
            <h3>暫時看不到文章</h3>
            <p>請確認連線後再試一次。</p>
            <button class="button button-secondary" type="button" @click="loadPage()">重新載入</button>
          </div>
          <div v-else-if="!loading && page?.totalCount === 0" class="feed-state feed-state-empty">
            <div class="empty-illustration" aria-hidden="true">
              <span class="empty-sheet"></span>
              <span class="empty-pencil">✎</span>
            </div>
            <h3>這裡還沒有文章</h3>
            <p>從一個小小的想法開始吧。</p>
            <button class="button button-primary" type="button" @click="composerOpen = true">寫下第一篇</button>
          </div>

          <template v-else-if="page">
            <p class="results-line">
              顯示 {{ firstArticleNumber }}–{{ lastArticleNumber }} 篇
              <span v-if="loading" class="refreshing-label">更新中</span>
            </p>
            <TransitionGroup v-if="page.articles.length" name="list" tag="div" class="article-list">
              <article v-for="article in page.articles" :key="article.article_id" class="article-card">
                <template v-if="editingId === article.article_id">
                  <form class="edit-form" @submit.prevent="saveEdit(article)">
                    <div class="card-topline">
                      <span class="article-category">編輯文章</span>
                      <span class="article-date">{{ formatDate(article.edit_time) }}</span>
                    </div>
                    <label class="sr-only" :for="`edit-title-${article.article_id}`">標題</label>
                    <input :id="`edit-title-${article.article_id}`" v-model="editDraft.title" class="title-input" maxlength="255" required />
                    <MarkdownEditor :render="previewMarkdown" :id="`edit-content-${article.article_id}`" v-model="editDraft.content" />
                    <div class="note-field">
                      <label :for="`edit-note-${article.article_id}`">為什麼改變想法？（選填，會顯示在版本紀錄）</label>
                      <input :id="`edit-note-${article.article_id}`" v-model="editDraft.note" maxlength="200" />
                    </div>
                    <label class="visibility-option">
                      <input v-model="editDraft.public" type="checkbox" />
                      公開，不用登入也能閱讀
                    </label>
                    <div class="form-actions edit-actions">
                      <button class="button button-quiet" type="button" @click="cancelEdit">取消</button>
                      <button class="button button-primary" type="submit" :disabled="saving || !editDraft.title.trim() || !editDraft.content.trim()">
                        {{ saving ? "儲存中…" : "儲存變更" }}
                      </button>
                    </div>
                  </form>
                </template>
                <template v-else>
                  <div class="card-topline">
                    <time class="article-date" :datetime="article.edit_time">{{ formatDate(article.edit_time) }}</time>
                    <a v-if="article.public" class="article-visibility" :href="`/articles/${article.article_id}`">公開閱讀頁</a>
                    <span v-else class="article-visibility">登入後可見</span>
                  </div>
                  <h3>{{ article.title }}</h3>
                  <!-- 伺服器產生的 HTML，與公開文章頁相同，已將文章裡的標籤轉成文字 -->
                  <div class="article-prose" v-html="article.content_html"></div>
                  <footer class="card-footer">
                    <div class="author-chip">
                      <span class="avatar" aria-hidden="true">{{ (article.user_name || "?").slice(0, 1) }}</span>
                      <span>{{ article.user_name || "已停用的帳號" }}</span>
                    </div>
                    <div v-if="article.user_id === user?.user_id" class="article-actions">
                      <a class="text-button history-link" :href="`/articles/${article.article_id}/history`">版本</a>
                      <span class="action-divider" aria-hidden="true">·</span>
                      <button class="text-button" type="button" @click="startEdit(article)">編輯</button>
                      <span class="action-divider" aria-hidden="true">·</span>
                      <button class="text-button text-danger" type="button" @click="askDelete(article)">刪除</button>
                    </div>
                  </footer>
                </template>
              </article>
            </TransitionGroup>

            <nav v-if="totalPages > 1" class="pagination" aria-label="文章分頁">
              <button class="page-control" type="button" :disabled="pageIndex <= 1 || loading" aria-label="上一頁" @click="goToPage(pageIndex - 1)">←</button>
              <button
                v-for="index in visiblePages"
                :key="index"
                class="page-number"
                :class="{ current: index === pageIndex }"
                type="button"
                :aria-current="index === pageIndex ? 'page' : undefined"
                :aria-label="`第 ${index} 頁`"
                :disabled="loading"
                @click="goToPage(index)"
              >{{ index }}</button>
              <button class="page-control" type="button" :disabled="pageIndex >= totalPages || loading" aria-label="下一頁" @click="goToPage(pageIndex + 1)">→</button>
            </nav>
          </template>
        </section>
      </div>
    </main>

    <dialog ref="deleteDialog" class="delete-dialog" aria-labelledby="delete-heading" @close="deleteCandidate = undefined">
      <div class="dialog-icon" aria-hidden="true">⌫</div>
      <p class="eyebrow">刪除文章</p>
      <h2 id="delete-heading">確定要刪除這篇文章嗎？</h2>
      <p v-if="deleteCandidate" class="dialog-summary">「{{ deleteCandidate.title }}」將會從文章列表移除。</p>
      <p class="dialog-note">這個動作無法復原。</p>
      <div class="dialog-actions">
        <button class="button button-quiet" type="button" :disabled="deleting" @click="deleteDialog?.close()">保留文章</button>
        <button class="button button-danger" type="button" :disabled="deleting" @click="confirmDelete">
          {{ deleting ? "刪除中…" : "確認刪除" }}
        </button>
      </div>
    </dialog>
  </div>
</template>
