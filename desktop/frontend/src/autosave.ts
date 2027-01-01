export interface Draft {
  id: string;
  title: string;
  content: string;
}

export type SaveState = "idle" | "waiting" | "saving" | "saved" | "failed";

const blank = (draft: Draft) => !draft.id && !draft.title.trim() && !draft.content.trim();

// Autosave 依序儲存同一篇紀錄的修改。儲存期間的新修改會在完成後再存一次，
// 避免同時送出兩次而新增兩篇，或讓舊內容蓋過新內容。
export class Autosave {
  private draft: Draft;
  private save: (draft: Draft) => Promise<{ id: string }>;
  private report: (state: SaveState, error?: unknown) => void;
  private delay: number;
  private dirty = false;
  private timer: ReturnType<typeof setTimeout> | undefined;
  private running: Promise<boolean> | undefined;

  constructor(
    draft: Draft,
    save: (draft: Draft) => Promise<{ id: string }>,
    report: (state: SaveState, error?: unknown) => void,
    delay = 500,
  ) {
    this.draft = draft;
    this.save = save;
    this.report = report;
    this.delay = delay;
  }

  changed(): void {
    this.dirty = true;
    if (!this.running) this.report("waiting");
    clearTimeout(this.timer);
    this.timer = setTimeout(() => void this.flush(), this.delay);
  }

  // flush 立即儲存所有修改，失敗時回傳 false 並保留修改
  flush(): Promise<boolean> {
    clearTimeout(this.timer);
    this.running ??= this.drain().finally(() => (this.running = undefined));
    return this.running;
  }

  // discard 放棄尚未儲存的修改，並等待進行中的儲存結束
  async discard(): Promise<void> {
    clearTimeout(this.timer);
    this.dirty = false;
    await this.running;
  }

  private async drain(): Promise<boolean> {
    while (this.dirty) {
      this.dirty = false;
      if (blank(this.draft)) {
        this.report("idle");
        break;
      }
      this.report("saving");
      try {
        this.draft.id = (await this.save({ ...this.draft })).id;
        this.report("saved");
      } catch (error) {
        this.dirty = true;
        this.report("failed", error);
        return false;
      }
    }
    return true;
  }
}
