import { Injectable, signal } from '@angular/core';
import type { ConsoleEntry } from '@backend/domain';
import { onRuntimeEvent } from '@core/runtime/runtime-events';

const ENTRIES_KEPT = 2000;

/**
 * The console: sends, script output, warnings, errors and test summaries,
 * app-wide and in order. It lives in memory and starts empty at launch.
 */
@Injectable({ providedIn: 'root' })
export class ConsoleStore {
  readonly entries = signal<ConsoleEntry[]>([]);
  readonly unreadErrors = signal(0);

  constructor() {
    onRuntimeEvent<ConsoleEntry>('scripts:console', (entry) => {
      this.entries.update((entries) => [...entries, entry].slice(-ENTRIES_KEPT));
      if (entry.level === 'error') this.unreadErrors.update((count) => count + 1);
    });
  }

  clear(): void {
    this.entries.set([]);
    this.unreadErrors.set(0);
  }

  markRead(): void {
    this.unreadErrors.set(0);
  }
}
