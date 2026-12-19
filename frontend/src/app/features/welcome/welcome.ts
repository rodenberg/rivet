import { Component, inject, signal } from '@angular/core';
import { Service as Collections, type Summary } from '@backend/features/collections';
import { Service as Importing } from '@backend/features/importing';
import { CollectionsStore } from '@core/collections/collections-store';
import { TabsStore } from '@core/tabs/tabs-store';
import { SendStore } from '@core/sending/send-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { ToastStore } from '@core/notifications/toast-store';
import { applyURL, emptyRequest, normalizeRequest } from '@core/requests/request-model';
import { ContextMenuStore } from '@core/dialogs/context-menu-store';
import { CollectionActions } from '@features/sidebar/collection-actions';
import { Icon } from '@shared/icon';
import { KeyboardHint } from '@shared/keyboard-hint';

/** Shown when no tab is open: a quick request, and ways to start. */
@Component({
  selector: 'app-welcome',
  imports: [Icon, KeyboardHint],
  template: `
    <div class="center">
      <app-icon class="mark" name="send" [size]="40" />
      <h1>Send a request</h1>
      <div class="quick">
        <span class="method">GET</span>
        <input
          #quick
          class="url"
          placeholder="Type a URL or paste a cURL command, then press Enter"
          [value]="url()"
          (input)="url.set($any($event.target).value)"
          (keydown.enter)="send()"
          (paste)="paste($event)"
          spellcheck="false"
          autofocus
        />
        <button class="button primary" type="button" [disabled]="!url().trim()" (click)="send()">Send</button>
      </div>
      <div class="cards">
        <button type="button" class="card" (click)="panels.newCollectionOpen.set(true)">
          <app-icon name="stack" [size]="22" />
          <strong>New collection</strong>
          <span>A folder of request files</span>
        </button>
        <button type="button" class="card" (click)="collections.openFolder()">
          <app-icon name="folderOpen" [size]="22" />
          <strong>Open a collection</strong>
          <span>Made by Rivet or by Bruno</span>
        </button>
        <button type="button" class="card" (click)="panels.openImport()">
          <app-icon name="download" [size]="22" />
          <strong>Import</strong>
          <span>Postman, OpenAPI, cURL</span>
        </button>
      </div>
      <div class="hints">
        <span><app-keyboard-hint shortcut="Mod+T" /> New tab</span>
        <span><app-keyboard-hint shortcut="Mod+K" /> Palette</span>
        <span><app-keyboard-hint shortcut="Mod+E" /> Environments</span>
        <span><app-keyboard-hint shortcut="Mod+O" /> Import</span>
      </div>
      @if (collections.collections().length) {
        <div class="recent">
          <h3>Your collections</h3>
          @for (collection of collections.collections(); track collection.identifier) {
            <button type="button" class="recent-row" (click)="pick($event, collection)">
              <app-icon [name]="collection.missing ? 'warning' : 'stack'" [size]="14" />
              <span class="name">{{ collection.name }}</span>
              <span class="muted">{{ collection.missing ? 'The folder is missing' : collection.requestCount + (collection.requestCount === 1 ? ' request' : ' requests') }}</span>
              <span class="spacer"></span>
              <app-icon name="right" [size]="12" />
            </button>
          }
        </div>
      }
      @if (recent().length) {
        <div class="recent">
          <h3>Recently closed</h3>
          @for (collection of recent(); track collection.identifier) {
            <button type="button" class="recent-row" [disabled]="collection.missing" (click)="collections.open(collection.path)">
              <app-icon name="stack" [size]="14" /> <span>{{ collection.name }}</span> <span class="muted">{{ collection.path }}</span>
            </button>
          }
        </div>
      }
    </div>
  `,
  styles: `
    :host {
      display: flex;
      /* Centered, but scrolls from the top when it does not fit. */
      align-items: safe center;
      justify-content: center;
      height: 100%;
      overflow: auto;
    }
    .center {
      display: flex;
      flex-direction: column;
      align-items: center;
      gap: var(--space-6);
      width: min(720px, 90%);
      padding: var(--space-8) 0;
    }
    .mark {
      color: var(--color-accent);
    }
    h1 {
      margin: 0;
      color: var(--color-text-strong);
      font-size: var(--text-xl);
      font-weight: 600;
    }
    .quick {
      display: flex;
      align-items: center;
      gap: var(--space-3);
      width: 100%;
      height: 44px;
      padding: 0 var(--space-3) 0 var(--space-5);
      border: 1px solid var(--color-border-strong);
      border-radius: var(--radius-lg);
      background: var(--color-field);
    }
    .quick:focus-within {
      border-color: var(--color-accent);
      box-shadow: 0 0 0 3px var(--color-accent-soft);
    }
    .method {
      color: var(--method-get);
      font-family: var(--font-mono);
      font-size: var(--text-sm);
      font-weight: 700;
    }
    .url {
      flex: 1;
      border: none;
      background: none;
      color: var(--color-text-strong);
      font-family: var(--font-mono);
      font-size: var(--text-md);
      outline: none;
    }
    .cards {
      display: grid;
      grid-template-columns: repeat(3, 1fr);
      gap: var(--space-5);
      width: 100%;
    }
    .card {
      display: flex;
      flex-direction: column;
      align-items: flex-start;
      gap: var(--space-3);
      padding: var(--space-6);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-lg);
      background: var(--color-surface);
      color: var(--color-text-muted);
      text-align: left;
      cursor: pointer;
    }
    .card:hover {
      border-color: var(--color-border-strong);
    }
    .card app-icon {
      color: var(--color-accent);
    }
    .card strong {
      color: var(--color-text-strong);
    }
    .card span {
      font-size: var(--text-sm);
    }
    .hints {
      display: flex;
      flex-wrap: wrap;
      justify-content: center;
      gap: var(--space-7);
      color: var(--color-text-muted);
      font-size: var(--text-sm);
    }
    .recent {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
      width: 100%;
    }
    .recent h3 {
      margin: 0 0 var(--space-2);
      color: var(--color-text-subtle);
      font-size: var(--text-xs);
      text-transform: uppercase;
      letter-spacing: 0.06em;
    }
    .recent-row {
      display: flex;
      align-items: center;
      gap: var(--space-3);
      padding: var(--space-3) var(--space-4);
      border: none;
      border-radius: var(--radius-md);
      background: none;
      color: var(--color-text);
      text-align: left;
      cursor: pointer;
    }
    .recent-row:hover {
      background: var(--color-hover);
    }
    .recent-row .name {
      color: var(--color-text-strong);
      white-space: nowrap;
    }
    .recent-row .muted {
      overflow: hidden;
      font-size: var(--text-xs);
      text-overflow: ellipsis;
      white-space: nowrap;
    }
  `,
})
export class Welcome {
  protected readonly collections = inject(CollectionsStore);
  protected readonly panels = inject(PanelsStore);
  private readonly tabs = inject(TabsStore);
  private readonly menus = inject(ContextMenuStore);
  private readonly actions = inject(CollectionActions);
  private readonly sends = inject(SendStore);
  private readonly toasts = inject(ToastStore);
  protected readonly url = signal('');
  protected readonly recent = signal<Summary[]>([]);

  constructor() {
    void Collections.RecentlyClosed().then((list) => this.recent.set(list ?? []));
  }

  protected pick(event: MouseEvent, collection: Summary): void {
    if (collection.missing) this.menus.openBelow(event, this.actions.collectionMenu(collection.identifier));
    else void this.actions.show(collection.identifier);
  }

  protected async send(): Promise<void> {
    const text = this.url().trim();
    if (!text) return;
    const request = /^curl\s/i.test(text) ? normalizeRequest(await Importing.ParseCurl(text)) : applyURL(emptyRequest(nameOf(text)), text);
    const tab = await this.tabs.openScratch(request);
    this.url.set('');
    await this.sends.sendOrCancel(this.tabs.find(tab.identifier));
  }

  protected async paste(event: ClipboardEvent): Promise<void> {
    const text = event.clipboardData?.getData('text/plain')?.trim() ?? '';
    if (!/^curl\s/i.test(text)) return;
    event.preventDefault();
    try {
      const request = normalizeRequest(await Importing.ParseCurl(text));
      await this.tabs.openScratch(request);
      this.toasts.show('The cURL command opened as a new request.', 'success');
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }
}

function nameOf(url: string): string {
  const path = url.replace(/^[a-z]+:\/\//i, '').split(/[?#]/)[0];
  const parts = path.split('/').filter(Boolean);
  return parts.at(-1) ?? parts[0] ?? 'Untitled';
}
