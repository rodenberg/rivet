import { Component, computed, inject } from '@angular/core';
import { Service as History } from '@backend/features/history';
import { RequestType, type HistoryEntry, type Request } from '@backend/domain';
import { HistoryStore } from '@core/history/history-store';
import { TabsStore } from '@core/tabs/tabs-store';
import { ContextMenuStore } from '@core/dialogs/context-menu-store';
import { ConfirmationStore } from '@core/dialogs/confirmation-store';
import { ToastStore } from '@core/notifications/toast-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { applyURL, emptyRequest } from '@core/requests/request-model';
import { MethodBadge } from '@shared/method-badge';
import { EmptyState } from '@shared/empty-state';
import { copyText } from '@shared/clipboard';
import { curlCommand } from '@features/code/code-targets';

/** The history, grouped by day: Today, Yesterday, then dates. */
@Component({
  selector: 'app-history-list',
  imports: [MethodBadge, EmptyState],
  template: `
    @for (group of groups(); track group.title) {
      <h4>{{ group.title }}</h4>
      @for (entry of group.entries; track entry.identifier) {
        <button type="button" class="row" [title]="entry.url" (click)="open(entry)" (contextmenu)="menu($event, entry)">
          <app-method-badge [method]="entry.method" [type]="entry.requestType" [width]="40" />
          <span class="path">{{ path(entry) }}</span>
          <span class="status" [attr.data-tone]="tone(entry)">{{ entry.status || 'ERR' }}</span>
          <span class="time">{{ time(entry.sentAt) }}</span>
        </button>
      }
    } @empty {
      <app-empty-state icon="history" [title]="store.query() ? 'Nothing matches' : 'No history yet'" [description]="store.query() ? 'Search by URL, method, status or request name.' : 'Every request you send is kept here for 30 days.'" />
    }
  `,
  styles: `
    h4 {
      margin: var(--space-5) var(--space-6) var(--space-2);
      color: var(--color-text-subtle);
      font-size: var(--text-xs);
      font-weight: 600;
      letter-spacing: 0.06em;
      text-transform: uppercase;
    }
    .row {
      display: flex;
      align-items: center;
      gap: var(--space-4);
      width: calc(100% - var(--space-6));
      height: 32px;
      margin: 0 var(--space-3);
      padding: 0 var(--space-4);
      border: none;
      border-radius: var(--radius-md);
      background: none;
      color: var(--color-text);
      font-size: var(--text-sm);
      text-align: left;
      cursor: default;
    }
    .row:hover {
      background: var(--color-hover);
    }
    .path {
      flex: 1;
      min-width: 0;
      overflow: hidden;
      font-family: var(--font-mono);
      text-overflow: ellipsis;
      white-space: nowrap;
    }
    .status {
      font-size: var(--text-xs);
      font-weight: 600;
    }
    .status[data-tone='success'] {
      color: var(--color-success);
    }
    .status[data-tone='info'] {
      color: var(--color-info);
    }
    .status[data-tone='warning'] {
      color: var(--color-warning);
    }
    .status[data-tone='danger'] {
      color: var(--color-danger);
    }
    .time {
      color: var(--color-text-subtle);
      font-size: var(--text-xs);
    }
  `,
})
export class HistoryList {
  protected readonly store = inject(HistoryStore);
  private readonly tabs = inject(TabsStore);
  private readonly menus = inject(ContextMenuStore);
  private readonly confirmation = inject(ConfirmationStore);
  private readonly toasts = inject(ToastStore);
  private readonly panels = inject(PanelsStore);

  protected readonly groups = computed(() => {
    const groups: { title: string; entries: HistoryEntry[] }[] = [];
    const today = new Date().toDateString();
    const yesterday = new Date(Date.now() - 86400000).toDateString();
    for (const entry of this.store.entries()) {
      const day = new Date(entry.sentAt).toDateString();
      const title = day === today ? 'Today' : day === yesterday ? 'Yesterday' : new Date(entry.sentAt).toLocaleDateString(undefined, { weekday: 'long', month: 'long', day: 'numeric' });
      const group = groups.at(-1);
      if (group?.title === title) group.entries.push(entry);
      else groups.push({ title, entries: [entry] });
    }
    return groups;
  });

  protected path(entry: HistoryEntry): string {
    try {
      const url = new URL(entry.url);
      return url.pathname + url.search;
    } catch {
      return entry.url;
    }
  }

  protected tone(entry: HistoryEntry): string {
    if (!entry.status) return 'danger';
    return entry.status < 300 ? 'success' : entry.status < 400 ? 'info' : entry.status < 500 ? 'warning' : 'danger';
  }

  protected time(value: string): string {
    return new Date(value).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
  }

  /** Opens the entry as an unsaved request with its recorded response. */
  protected async open(entry: HistoryEntry): Promise<void> {
    const recorded = await History.Read(entry.identifier);
    const result = recorded.result;
    let request: Request = { ...emptyRequest(entry.requestName || this.path(entry)), method: result.request.method, type: (entry.requestType as RequestType) || RequestType.RequestHTTP };
    request = applyURL(request, result.request.url);
    request.headers = (result.request.headers ?? []).filter((header) => !['host', 'content-length', 'user-agent', 'accept-encoding'].includes(header.name.toLowerCase())).map((header) => ({ name: header.name, value: header.value, description: '', disabled: false }));
    if (result.request.body) {
      request.body = { ...request.body, type: (result.request.bodyType || 'text') as never, text: result.request.body };
    }
    this.tabs.openHistory(entry.identifier, request, entry.identifier);
  }

  protected menu(event: MouseEvent, entry: HistoryEntry): void {
    this.menus.openAt(event, [
      { label: 'Open', icon: 'external', run: () => void this.open(entry) },
      {
        label: 'Save to a collection',
        icon: 'save',
        run: async () => {
          await this.open(entry);
          const tab = this.tabs.focused();
          if (tab) this.panels.saveTarget.set({ tabIdentifier: tab.identifier });
        },
      },
      { label: 'Copy as cURL', icon: 'terminal', run: () => void this.copyCurl(entry) },
      {},
      { label: 'Delete', icon: 'trash', tone: 'danger', run: () => void this.store.delete(entry.identifier) },
      { label: 'Delete everything older', icon: 'broom', tone: 'danger', run: () => void this.deleteOlder(entry) },
    ]);
  }

  private async copyCurl(entry: HistoryEntry): Promise<void> {
    const recorded = await History.Read(entry.identifier);
    await copyText(curlCommand(recorded.result.request));
    this.toasts.show('Copied as cURL. Secrets are shortened in the history.', 'success');
  }

  private async deleteOlder(entry: HistoryEntry): Promise<void> {
    const confirmed = await this.confirmation.ask({ title: 'Delete the older history?', message: `Every send before ${new Date(entry.sentAt).toLocaleString()} is deleted with its response.`, confirmLabel: 'Delete', tone: 'danger' });
    if (confirmed) await this.store.deleteOlderThan(entry.identifier);
  }
}
