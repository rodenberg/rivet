import { Component, computed, effect, inject, signal } from '@angular/core';
import { Service as Network, type ProxySettings, type RequestSettings } from '@backend/features/network';
import { Service as Cookies } from '@backend/features/cookies';
import { NotificationHistoryStore } from '@core/notifications/notification-history-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { TabsStore } from '@core/tabs/tabs-store';
import { CollectionsStore } from '@core/collections/collections-store';
import { SendStore } from '@core/sending/send-store';
import { ConsoleStore } from '@core/sending/console-store';
import { onRuntimeEvent } from '@core/runtime/runtime-events';
import { Icon } from '@shared/icon';
import { IconButton } from '@shared/icon-button';
import { EnvironmentSelector } from '@features/environments/environment-selector';
import { UpdateStore } from '@core/updates/update-store';
import { NotificationPanel } from './notification-panel';
import { PluginStatusItems } from './plugin-status-items';

/**
 * The bottom bar: the environment, TLS and proxy state, where the focused
 * tab is saved, the cookies of its host, the console, a waiting update, the
 * items of plugins and the bell.
 */
@Component({
  selector: 'app-status-bar',
  imports: [Icon, IconButton, NotificationPanel, EnvironmentSelector, PluginStatusItems],
  template: `
    <app-environment-selector [compact]="true" />
    <span class="separator"></span>
    <button type="button" class="item" [class.warning]="!requests()?.verifyTls" (click)="panels.openSettings('requests')">
      <app-icon [name]="requests()?.verifyTls === false ? 'lockOpen' : 'lock'" [size]="13" />
      TLS verification {{ requests()?.verifyTls === false ? 'off' : 'on' }}
    </button>
    <button type="button" class="item" (click)="panels.openSettings('proxy')">
      <app-icon name="tree" [size]="13" /> {{ proxy()?.description ?? 'System proxy' }}
    </button>
    <span class="spacer"></span>
    @if (message()) {
      <span class="item static">{{ message() }}</span>
    }
    <button type="button" class="item" (click)="panels.cookiesOpen.set(true)">
      <app-icon name="cookie" [size]="13" /> {{ cookieCount() }} {{ cookieCount() === 1 ? 'cookie' : 'cookies' }}
    </button>
    <button type="button" class="item" [class.failed]="console.unreadErrors() > 0" (click)="toggleConsole()">
      <app-icon name="terminal" [size]="13" /> Console
    </button>
    @if (updates.hint(); as hint) {
      <button type="button" class="item accent" (click)="updates.openDialog()">
        <app-icon name="downloadSimple" [size]="13" /> {{ hint }}
      </button>
    }
    <app-plugin-status-items />
    <span class="bell">
      <app-icon-button icon="bell" label="Notifications" [size]="14" (pressed)="notificationsOpen.set(!notificationsOpen())" />
      @if (notifications.unread() > 0) {
        <span class="unread">{{ notifications.unread() }}</span>
      }
      @if (notificationsOpen()) {
        <app-notification-panel (closed)="closeNotifications()" />
      }
    </span>
  `,
  styles: `
    :host {
      position: relative;
      display: flex;
      align-items: center;
      gap: var(--space-6);
      height: var(--status-bar-height);
      padding: 0 var(--space-5) 0 var(--space-6);
      color: var(--color-text-muted);
      font-size: var(--text-sm);
      white-space: nowrap;
    }
    .item {
      display: inline-flex;
      align-items: center;
      gap: var(--space-3);
      padding: 0;
      border: none;
      background: none;
      color: inherit;
      font-size: var(--text-xs);
      cursor: pointer;
    }
    .item.static {
      cursor: default;
      overflow: hidden;
      text-overflow: ellipsis;
    }
    .item:hover:not(.static) {
      color: var(--color-text-strong);
    }
    .item.warning {
      color: var(--color-warning);
    }
    .item.failed {
      color: var(--color-danger);
    }
    .item.accent {
      color: var(--color-accent);
    }
    .separator {
      width: 1px;
      height: 14px;
      background: var(--color-border);
    }
    .spacer {
      flex: 1;
    }
    .bell {
      position: relative;
      display: inline-flex;
    }
    .unread {
      position: absolute;
      top: -2px;
      right: -4px;
      min-width: 13px;
      height: 13px;
      padding: 0 3px;
      border-radius: 999px;
      background: var(--color-accent);
      color: var(--color-on-accent);
      font-size: 9px;
      line-height: 13px;
      text-align: center;
      pointer-events: none;
    }
  `,
})
export class StatusBar {
  protected readonly panels = inject(PanelsStore);
  protected readonly notifications = inject(NotificationHistoryStore);
  protected readonly console = inject(ConsoleStore);
  protected readonly updates = inject(UpdateStore);
  private readonly tabs = inject(TabsStore);
  private readonly collections = inject(CollectionsStore);
  private readonly sends = inject(SendStore);
  protected readonly notificationsOpen = signal(false);
  protected readonly requests = signal<RequestSettings | undefined>(undefined);
  protected readonly proxy = signal<ProxySettings | undefined>(undefined);
  protected readonly cookieCount = signal(0);
  private readonly cookieVersion = signal(0);
  /** The last notable event, such as a finished run. */
  readonly event = signal('');

  protected readonly message = computed(() => {
    if (this.event()) return this.event();
    const tab = this.tabs.focused();
    if (!tab) return 'No account, no sync. Everything stays on this computer.';
    if (tab.kind === 'request') {
      const folder = this.collections.summary(tab.collectionIdentifier)?.path.replace(/^\/Users\/[^/]+/, '~') ?? '';
      return `${this.tabs.isDirty(tab) ? 'Unsaved changes' : 'Saved'} · ${folder}/${tab.relativePath}`;
    }
    if (tab.kind === 'scratch') return 'Not in a collection · Cmd+S saves it to one';
    return '';
  });

  constructor() {
    void this.loadSettings();
    onRuntimeEvent('settings:changed', () => void this.loadSettings());
    onRuntimeEvent('cookies:changed', () => this.cookieVersion.update((value) => value + 1));
    onRuntimeEvent<{ run: { collectionName: string; finishedAt: string } }>('runner:finished', () => this.event.set(`Run finished at ${new Date().toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}`));
    effect(() => {
      const draft = this.tabs.focused()?.draft;
      this.cookieVersion();
      const send = this.tabs.focused() ? this.sends.state(this.tabs.focused()!.identifier).result : undefined;
      const url = send?.request.url || draft?.url || '';
      if (!/^https?:\/\//.test(url)) {
        this.cookieCount.set(0);
        return;
      }
      void Cookies.CountFor(url).then((count) => this.cookieCount.set(count));
    });
    effect(() => {
      this.tabs.focusedIdentifier();
      this.event.set('');
    });
  }

  private async loadSettings(): Promise<void> {
    this.requests.set(await Network.RequestSettings());
    this.proxy.set(await Network.ProxySettings());
  }

  protected toggleConsole(): void {
    this.panels.toggleConsole();
    this.console.markRead();
  }

  protected closeNotifications(): void {
    this.notificationsOpen.set(false);
    void this.notifications.markAllRead();
  }
}
