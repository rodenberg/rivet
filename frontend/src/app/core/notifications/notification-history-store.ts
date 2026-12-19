import { computed, Injectable, signal } from '@angular/core';
import type { Notification } from '@backend/domain';
import { Service as NotificationsService } from '@backend/features/notifications';
import { onRuntimeEvent } from '@core/runtime/runtime-events';

/** Holds the notification history for the bell of the status bar. */
@Injectable({ providedIn: 'root' })
export class NotificationHistoryStore {
  readonly entries = signal<Notification[]>([]);
  readonly unread = computed(() => this.entries().filter((entry) => !entry.read).length);

  constructor() {
    void this.refresh();
    onRuntimeEvent('notifications:changed', () => void this.refresh());
  }

  async refresh(): Promise<void> {
    this.entries.set((await NotificationsService.History()) ?? []);
  }

  async markAllRead(): Promise<void> {
    await NotificationsService.MarkAllRead();
  }

  async clear(): Promise<void> {
    await NotificationsService.ClearHistory();
  }
}
