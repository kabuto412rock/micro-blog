export interface UserProfile {
  user_id: string;
  user_name: string;
}

export interface Article {
  article_id: number;
  user_id: string;
  title: string;
  content: string;
  content_html: string;
  public: boolean;
  created_at: string;
  edit_time: string;
  user_name: string;
}

export interface ArticlePage {
  articles: Article[];
  pageIndex: number;
  pageSize: number;
  totalCount: number;
}

export interface ArticleInput {
  title: string;
  content: string;
  public: boolean;
}

interface TokenResponse {
  access_token: string;
  token_type: string;
  expires_in: number;
}

interface ErrorResponse {
  error?: string;
  detail?: string | { message?: string };
}

interface CachedToken {
  value: string;
  expiresAt: number;
}

export class ApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

let cachedToken: CachedToken | undefined;

async function request(path: string, options: RequestInit = {}, authenticated = false, redirect = true): Promise<Response> {
  const headers = new Headers(options.headers);
  headers.set("Accept", "application/json");

  if (authenticated) {
    const token = await getToken(redirect);
    headers.set("Authorization", `Bearer ${token.value}`);
  }

  let response = await fetch(path, {
    ...options,
    headers,
    credentials: "same-origin",
    cache: "no-store",
  });

  if (authenticated && response.status === 401 && cachedToken) {
    cachedToken = undefined;
    const token = await getToken(redirect);
    headers.set("Authorization", `Bearer ${token.value}`);
    response = await fetch(path, {
      ...options,
      headers,
      credentials: "same-origin",
      cache: "no-store",
    });
  }

  return response;
}

async function getToken(redirect: boolean): Promise<CachedToken> {
  if (cachedToken && cachedToken.expiresAt > Date.now()) {
    return cachedToken;
  }

  const response = await fetch("/api/v1/token", {
    credentials: "same-origin",
    cache: "no-store",
    headers: { Accept: "application/json" },
  });

  if (response.status === 401 && redirect) {
    redirectToLogin();
  }

  if (!response.ok) {
    throw await apiError(response, "目前無法確認登入狀態，請稍後再試。");
  }

  const token = (await response.json()) as TokenResponse;
  if (token.token_type !== "Bearer" || !token.access_token || !Number.isFinite(token.expires_in)) {
    throw new ApiError("登入回應格式不正確。", response.status);
  }

  cachedToken = {
    value: token.access_token,
    expiresAt: Date.now() + Math.max(0, token.expires_in - 30) * 1000,
  };
  return cachedToken;
}

function redirectToLogin(): never {
  cachedToken = undefined;
  window.location.assign("/login");
  throw new ApiError("登入已逾期，正在返回登入頁面。", 401);
}

async function apiError(response: Response, fallback: string): Promise<ApiError> {
  try {
    const body = (await response.json()) as ErrorResponse;
    const detail = typeof body.detail === "string" ? body.detail : body.detail?.message;
    return new ApiError(body.error?.trim() || detail?.trim() || fallback, response.status);
  } catch {
    return new ApiError(fallback, response.status);
  }
}

async function json<T>(path: string, options: RequestInit = {}, authenticated = true): Promise<T> {
  const response = await request(path, options, authenticated);
  if (!response.ok) {
    if (response.status === 401 && authenticated) {
      redirectToLogin();
    }
    throw await apiError(response, "目前無法完成操作，請稍後再試。");
  }
  return (await response.json()) as T;
}

export async function getCSRFToken(): Promise<string> {
  const body = await json<{ csrf_token?: string }>("/api/v1/csrf-token", {}, false);
  if (!body.csrf_token) throw new ApiError("目前無法登出，請稍後再試。", 200);
  return body.csrf_token;
}

export function getProfile(): Promise<UserProfile> {
  return json<UserProfile>("/api/v1/me");
}

export function getArticles(pageIndex: number, pageSize: number): Promise<ArticlePage> {
  const query = new URLSearchParams({ pageIndex: String(pageIndex), pageSize: String(pageSize) });
  return json<ArticlePage>(`/api/v1/articles?${query}`);
}

export function createArticle(input: ArticleInput): Promise<{ article: Article }> {
  return json<{ article: Article }>("/api/v1/articles", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
}

export function updateArticle(id: number, input: ArticleInput & { note?: string }): Promise<{ article: Article }> {
  return json<{ article: Article }>(`/api/v1/articles/${id}`, {
    method: "PATCH",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
}

export async function deleteArticle(id: number): Promise<void> {
  const response = await request(`/api/v1/articles/${id}`, { method: "DELETE" }, true);
  if (response.status === 401) {
    redirectToLogin();
  }
  if (!response.ok) {
    throw await apiError(response, "無法刪除文章，請稍後再試。");
  }
}

// 預覽會在輸入時自動送出。登入逾期時只回報錯誤，不離開頁面，以免遺失還沒儲存的內容。
export async function previewMarkdown(content: string, signal: AbortSignal): Promise<string> {
  const response = await request(
    "/api/v1/articles/preview",
    { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ content }), signal },
    true,
    false,
  );
  if (!response.ok) throw await apiError(response, "目前無法產生預覽。");
  return ((await response.json()) as { html: string }).html;
}
