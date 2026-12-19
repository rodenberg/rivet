import { Injectable, signal } from '@angular/core';
import { Service as History } from '@backend/features/history';
import type { HistoryEntry } from '@backend/domain';
import { onRuntimeEvent } from '@core/runtime/runtime-events';

const SEARCH_DELAY_MILLISECONDS = 200;

/** The global history of sends, searchable. */
@Injectable({ providedIn: 'root' })
export class HistoryStore {
  readonly entries = signal<HistoryEntry[]>([]);
  readonly query = signal('');
  private timer: ReturnType<typeof setTimeout> | undefined;

  constructor() {
    void this.load();
    onRuntimeEvent('history:added', () => void this.load());
  }

  async load(): Promise<void> {
    const query = this.query().trim();
    this.entries.set((query ? await History.Search(query) : await History.List()) ?? []);
  }

  search(query: string): void {
    this.query.set(query);
    clearTimeout(this.timer);
    this.timer = setTimeout(() => void this.load(), SEARCH_DELAY_MILLISECONDS);
  }

  async delete(identifier: string): Promise<void> {
    await History.Delete(identifier);
    await this.load();
  }

  async deleteOlderThan(identifier: string): Promise<void> {
    await History.DeleteOlderThan(identifier);
    await this.load();
  }

  async clear(): Promise<void> {
    await History.Clear();
    await this.load();
  }
}
