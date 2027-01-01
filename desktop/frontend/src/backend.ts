// 對應 desktop/app.go 的公開方法，由 Wails 在視窗裡提供

export interface Note {
  id: string;
  title: string;
  content: string;
  createdAt: string;
  updatedAt: string;
}

export interface Summary {
  id: string;
  title: string;
  excerpt: string;
  updatedAt: string;
}

interface Backend {
  DataPath(): Promise<string>;
  List(query: string): Promise<Summary[]>;
  Get(id: string): Promise<Note>;
  Save(id: string, title: string, content: string): Promise<Note>;
  Delete(id: string): Promise<void>;
  Preview(source: string): Promise<string>;
  Export(): Promise<{ folder: string; count: number }>;
  OpenLink(link: string): Promise<void>;
  Quit(): Promise<void>;
  KeepOpen(): Promise<void>;
}

declare global {
  interface Window {
    go: { main: { App: Backend } };
    runtime: { EventsOn(name: string, callback: () => void): () => void };
  }
}

export const backend = window.go.main.App;
export const onClosing = (callback: () => void) => window.runtime.EventsOn("closing", callback);

// Wails 以字串回傳 Go 的錯誤
export function messageFor(cause: unknown): string {
  return cause instanceof Error ? cause.message : String(cause);
}
