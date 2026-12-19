import { Component, inject, output } from '@angular/core';
import { NotificationHistoryStore } from '@core/notifications/notification-history-store';
import { Service as Runner } from '@backend/features/runner';
import { TabsStore } from '@core/tabs/tabs-store';
import { formatDate } from '@shared/format';
import { TranslatePipe } from '@shared/i18n/translate-pipe';

/** The notification history, opened from the bell of the status bar. */
@Component({
  selector: 'app-notification-panel',
  imports: [TranslatePipe],
  host: { '(document:keydown.escape)': 'closed.emit()' },
  template: `
    <div class="backdrop" (click)="closed.emit()"></div>
    <section class="panel" role="dialog" [attr.aria-label]="'Notifications' | t">
      <header>
        <h3>{{ 'Notifications' | t }}</h3>
        @if (history.entries().length > 0) {
          <button type="button" class="link" (click)="history.clear()">
            {{ 'Clear' | t }}
          </button>
        }
      </header>
      @for (entry of history.entries(); track entry.id) {
        <button
          type="button"
          class="entry"
          [attr.data-kind]="entry.kind"
          (click)="open(entry.target)"
        >
          <span class="title">{{ entry.title }}</span>
          @if (entry.body) {
            <span class="body">{{ entry.body }}</span>
          }
          <span class="time">{{ date(entry.createdAt) }}</span>
        </button>
      } @empty {
        <p class="empty">{{ 'No notifications yet.' | t }}</p>
      }
    </section>
  `,
  styles: `
    .backdrop {
      position: fixed;
      inset: 0;
      z-index: 40;
    }
    .panel {
      position: absolute;
      right: 0;
      bottom: calc(100% + 8px);
      z-index: 41;
      width: 340px;
      max-height: 420px;
      overflow: auto;
      border: 1px solid var(--color-border);
      border-radius: var(--radius-lg);
      background: var(--color-surface-raised);
      box-shadow: var(--shadow-overlay);
      white-space: normal;
    }
    header {
      display: flex;
      align-items: center;
      justify-content: space-between;
      padding: var(--space-5) var(--space-6) var(--space-3);
    }
    h3 {
      margin: 0;
      color: var(--color-text-strong);
      font-size: var(--text-base);
    }
    .link {
      border: 0;
      background: none;
      color: var(--color-accent);
      cursor: pointer;
    }
    .entry {
      display: grid;
      gap: var(--space-1);
      width: 100%;
      padding: var(--space-4) var(--space-6);
      border: 0;
      border-top: 1px solid var(--color-border);
      background: none;
      color: var(--color-text);
      text-align: left;
      cursor: pointer;
    }
    .entry:hover {
      background: var(--color-hover);
    }
    .entry[data-kind='batchFailed'] .title,
    .entry[data-kind='runFinished'] .title {
      color: var(--color-danger);
    }
    .body,
    .time {
      color: var(--color-text-subtle);
      font-size: var(--text-xs);
    }
    .empty {
      padding: var(--space-5) var(--space-6);
      color: var(--color-text-subtle);
    }
  `,
})
export class NotificationPanel {
  protected readonly history = inject(NotificationHistoryStore);
  private readonly tabs = inject(TabsStore);
  readonly closed = output<void>();
  protected readonly date = (value: string) => formatDate(value);

  protected open(target: string): void {
    this.closed.emit();
    const [kind, identifier] = [target.slice(0, target.indexOf(':')), target.slice(target.indexOf(':') + 1)];
    if (kind === 'tab' && this.tabs.find(identifier)) {
      this.tabs.focus(identifier);
    } else if (kind === 'run' && identifier) {
      void Runner.Run(identifier).then((run) => this.tabs.openSettingsTab('runner', run.collectionIdentifier, run.scopePath, { runIdentifier: run.identifier }));
    }
  }
}
