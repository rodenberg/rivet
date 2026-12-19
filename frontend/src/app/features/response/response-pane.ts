import { Component, computed, effect, inject, input, signal } from '@angular/core';
import { Service as History } from '@backend/features/history';
import type { SendResult } from '@backend/domain';
import { SendStore } from '@core/sending/send-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { TabsStore, type WorkspaceTab } from '@core/tabs/tabs-store';
import { ContextMenuStore } from '@core/dialogs/context-menu-store';
import { formatBytes, formatDuration } from '@core/requests/request-model';
import { TabStrip, type TabDefinition } from '@shared/tab-strip';
import { StatusChip } from '@shared/status-chip';
import { IconButton } from '@shared/icon-button';
import { Icon } from '@shared/icon';
import { KeyboardHint } from '@shared/keyboard-hint';
import { ResponseBody } from './response-body';
import { ResponseHeaders } from './response-headers';
import { ResponseTimeline } from './response-timeline';
import { ResponseTests } from './response-tests';

/** The response side: its tabs, status, time and size, and its states. */
@Component({
  selector: 'app-response-pane',
  imports: [TabStrip, StatusChip, IconButton, Icon, KeyboardHint, ResponseBody, ResponseHeaders, ResponseTimeline, ResponseTests],
  template: `
    <app-tab-strip [tabs]="definitions()" [selected]="selected()" (selectedChange)="select($event)">
      @if (result(); as result) {
        <span class="meta">
          @if (result.response; as response) {
            @if (result.graphqlErrors) {
              <span class="chip warning">GraphQL errors</span>
            }
            <app-status-chip [status]="response.status" [text]="response.statusText" />
            <span class="figure" [title]="timingTitle()"><strong>{{ time(response.durationMs).split(' ')[0] }}</strong> {{ time(response.durationMs).split(' ')[1] }}</span>
            <span class="figure" [title]="sizeTitle()"><strong>{{ size(response.bodySize).split(' ')[0] }}</strong> {{ size(response.bodySize).split(' ')[1] }}</span>
          } @else if (result.failure) {
            <app-status-chip [status]="0" [text]="''" />
          }
          @if (hasHistory()) {
            <app-icon-button icon="history" label="Earlier responses" [size]="15" (pressed)="historyMenu($event)" />
          }
        </span>
      }
    </app-tab-strip>
    @if (state().sending) {
      <div class="progress"><span></span></div>
    }
    <div class="content">
      @if (viewingHistory()) {
        <div class="history-note">An earlier response, from {{ sentAt() }}. <button class="link-button" type="button" (click)="backToLatest()">Back to the latest</button></div>
      }
      @if (state().sending && !result() && state().streamEvents.length) {
        <div class="live">
          <div class="live-head">
            <span class="pulse"></span>
            <strong>{{ state().streamEvents.length }} events</strong>
            <span class="muted">{{ elapsed() }}</span>
            <span class="spacer"></span>
            <button class="button small" type="button" (click)="sends.cancel(tab().identifier)">Stop</button>
          </div>
          @for (event of state().streamEvents; track $index) {
            <div class="live-row">
              <span class="event">{{ event.event || 'message' }}</span>
              <span class="monospace data">{{ event.data }}</span>
            </div>
          }
        </div>
      } @else if (state().sending && !result()) {
        <div class="center">
          <p class="elapsed">{{ elapsed() }}</p>
          <p class="muted">{{ state().bytesReceived ? size(state().bytesReceived) + ' received' : 'Waiting for the server…' }}</p>
          <button class="button" type="button" (click)="sends.cancel(tab().identifier)">Cancel</button>
        </div>
      } @else if (!result()) {
        <div class="center hints">
          <p><app-keyboard-hint shortcut="Mod+Enter" /> to send</p>
          <p class="muted"><app-keyboard-hint shortcut="Mod+L" /> focus the URL · <app-keyboard-hint shortcut="Mod+S" /> save · <app-keyboard-hint shortcut="Mod+K" /> the palette</p>
        </div>
      } @else {
        @let current = result()!;
        @if (current.failure && !current.response) {
          <div class="failure">
            <app-icon name="warningCircle" [size]="18" />
            <div>
              <strong>{{ current.skipped ? 'Skipped' : current.failure.kind === 'cancelled' ? 'Cancelled' : 'The request failed' }}</strong>
              <p>{{ current.failure.message }}</p>
              @if (action(current); as action) {
                <button class="button small" type="button" (click)="action.run()">{{ action.label }}</button>
              }
            </div>
          </div>
        }
        @for (error of current.scriptErrors ?? []; track $index) {
          <div class="script-error">
            <strong>{{ error.message }}</strong>
            <span class="muted">{{ phase(error.phase) }} script of the {{ error.source }}{{ error.line ? ', line ' + error.line : '' }}</span>
            @if (error.excerpt) {
              <pre>{{ error.excerpt }}</pre>
            }
          </div>
        }
        @if (current.response; as response) {
          @switch (selected()) {
            @case ('response') {
              <app-response-body class="fill" [sendIdentifier]="current.identifier" [response]="response" [streamEvents]="streamEvents()" [tabIdentifier]="tab().identifier" />
            }
            @case ('headers') {
              <app-response-headers [headers]="response.headers ?? []" />
            }
            @case ('timeline') {
              <app-response-timeline [result]="current" />
            }
            @case ('tests') {
              <app-response-tests [result]="current" />
            }
          }
        } @else if (selected() === 'timeline') {
          <app-response-timeline [result]="current" />
        }
      }
    </div>
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      min-width: 0;
      min-height: 0;
      container-type: inline-size;
    }
    /* A narrow pane keeps the status and drops the figures, which the
       Timeline tab also shows. */
    @container (max-width: 540px) {
      .figure {
        display: none;
      }
    }
    .live {
      display: flex;
      flex-direction: column;
      overflow: auto;
    }
    .live-head {
      display: flex;
      align-items: center;
      gap: var(--space-4);
      padding: var(--space-4) var(--space-5);
      border-bottom: 1px solid var(--color-border);
    }
    .pulse {
      width: 8px;
      height: 8px;
      border-radius: 50%;
      background: var(--color-success);
      animation: pulse 1.2s ease-in-out infinite;
    }
    @keyframes pulse {
      50% {
        opacity: 0.3;
      }
    }
    .live-row {
      display: grid;
      grid-template-columns: 90px minmax(0, 1fr);
      gap: var(--space-4);
      padding: var(--space-3) var(--space-5);
      border-bottom: 1px solid var(--color-border);
      font-size: var(--text-sm);
    }
    .live-row .event {
      color: var(--color-accent);
    }
    .live-row .data {
      overflow-wrap: anywhere;
    }
    .meta {
      display: inline-flex;
      align-items: center;
      gap: var(--space-5);
      padding-left: var(--space-5);
      color: var(--color-text-muted);
      font-size: var(--text-sm);
      white-space: nowrap;
    }
    .figure strong {
      color: var(--color-text-strong);
    }
    .chip.warning {
      color: var(--color-warning);
    }
    .progress {
      height: 2px;
      overflow: hidden;
      background: var(--color-accent-soft);
    }
    .progress span {
      display: block;
      width: 30%;
      height: 100%;
      background: var(--color-accent);
      animation: slide 1.1s ease-in-out infinite;
    }
    @keyframes slide {
      from {
        transform: translateX(-100%);
      }
      to {
        transform: translateX(340%);
      }
    }
    .content {
      display: flex;
      flex: 1;
      flex-direction: column;
      min-height: 0;
      padding: var(--space-5) var(--space-6);
      overflow: auto;
    }
    .fill {
      flex: 1;
      min-height: 0;
    }
    .center {
      display: flex;
      flex-direction: column;
      align-items: center;
      justify-content: center;
      gap: var(--space-3);
      flex: 1;
      color: var(--color-text-muted);
      font-size: var(--text-sm);
    }
    .elapsed {
      margin: 0;
      color: var(--color-text-strong);
      font-size: var(--text-xl);
      font-variant-numeric: tabular-nums;
    }
    .failure {
      display: flex;
      gap: var(--space-5);
      padding: var(--space-5) var(--space-6);
      border-radius: var(--radius-md);
      background: color-mix(in srgb, var(--color-danger) 12%, transparent);
      color: var(--color-danger);
    }
    .failure strong {
      color: var(--color-text-strong);
    }
    .failure p {
      margin: var(--space-2) 0 var(--space-4);
      color: var(--color-text);
    }
    .script-error {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
      margin-bottom: var(--space-4);
      padding: var(--space-4) var(--space-5);
      border-left: 3px solid var(--color-danger);
      border-radius: var(--radius-sm);
      background: color-mix(in srgb, var(--color-danger) 8%, transparent);
      font-size: var(--text-sm);
    }
    .script-error strong {
      color: var(--color-danger);
    }
    .script-error pre {
      margin: var(--space-2) 0 0;
      font-family: var(--font-mono);
      font-size: var(--text-xs);
      white-space: pre-wrap;
    }
    .history-note {
      margin-bottom: var(--space-4);
      padding: var(--space-3) var(--space-5);
      border-radius: var(--radius-md);
      background: var(--color-accent-soft);
      font-size: var(--text-sm);
    }
    .history-note .link-button {
      color: var(--color-accent);
    }
  `,
})
export class ResponsePane {
  readonly tab = input.required<WorkspaceTab>();

  protected readonly sends = inject(SendStore);
  private readonly tabs = inject(TabsStore);
  private readonly panels = inject(PanelsStore);
  private readonly menus = inject(ContextMenuStore);
  protected readonly size = formatBytes;
  protected readonly time = formatDuration;
  private readonly now = signal(Date.now());
  protected readonly hasHistory = signal(false);

  protected readonly state = computed(() => this.sends.state(this.tab().identifier));
  protected readonly viewingHistory = computed(() => this.state().viewingHistory);
  protected readonly result = computed<SendResult | undefined>(() => this.state().viewingHistory ?? this.state().result);
  protected readonly streamEvents = computed(() => (this.state().sending || !this.state().viewingHistory ? this.state().streamEvents : (this.result()?.streamEvents ?? [])));
  protected readonly elapsed = computed(() => formatDuration(Math.max(0, this.now() - this.state().startedAt)));
  protected readonly sentAt = computed(() => (this.result() ? new Date(this.result()!.sentAt).toLocaleString() : ''));
  protected readonly selected = computed(() => this.tab().viewState.responseTab ?? 'response');

  protected readonly definitions = computed<TabDefinition[]>(() => {
    const result = this.result();
    const tests = result?.tests ?? [];
    const passed = tests.filter((test) => test.passed).length;
    return [
      { identifier: 'response', label: 'Response' },
      { identifier: 'headers', label: 'Headers', count: result?.response?.headers?.length || undefined },
      { identifier: 'timeline', label: 'Timeline' },
      { identifier: 'tests', label: 'Tests', count: tests.length ? `${passed}/${tests.length}` : undefined, alert: passed < tests.length },
    ];
  });

  protected readonly timingTitle = computed(() => {
    const timing = this.result()?.response?.timing;
    if (!timing) return '';
    return [
      `DNS lookup ${formatDuration(timing.dnsLookup)}`,
      `TCP connection ${timing.connectionReused ? 'reused' : formatDuration(timing.connection)}`,
      `TLS handshake ${timing.connectionReused ? 'reused' : formatDuration(timing.tlsHandshake)}`,
      `Waiting ${formatDuration(timing.waiting)}`,
      `Download ${formatDuration(timing.download)}`,
    ].join('\n');
  });

  protected readonly sizeTitle = computed(() => {
    const response = this.result()?.response;
    if (!response) return '';
    return [`Headers ${formatBytes(response.headersSize)}`, `Body ${formatBytes(response.bodySize)}`, `Body as received ${formatBytes(response.encodedBodySize)}`].join('\n');
  });

  constructor() {
    let ticker: ReturnType<typeof setInterval> | undefined;
    effect((cleanup) => {
      if (this.state().sending) {
        ticker = setInterval(() => this.now.set(Date.now()), 100);
        cleanup(() => clearInterval(ticker));
      }
    });
    effect(() => {
      const tab = this.tab();
      void this.sends.restore(tab);
    });
    effect(() => {
      const tab = this.tab();
      this.state().result;
      if (tab.kind !== 'request') {
        this.hasHistory.set(false);
        return;
      }
      void History.ForRequest(tab.collectionIdentifier, tab.relativePath).then((entries) => this.hasHistory.set((entries ?? []).length > 1));
    });
  }

  protected select(identifier: string): void {
    this.tabs.setViewState(this.tab().identifier, { responseTab: identifier });
  }

  protected async historyMenu(event: MouseEvent): Promise<void> {
    const anchor = event.currentTarget as HTMLElement;
    const tab = this.tab();
    const entries = (await History.ForRequest(tab.collectionIdentifier, tab.relativePath)) ?? [];
    this.menus.openUnder(
      anchor,
      entries.map((entry) => ({
        label: `${entry.status || 'ERR'} · ${new Date(entry.sentAt).toLocaleString()}`,
        hint: formatDuration(entry.durationMs),
        run: () => void this.sends.showHistory(tab.identifier, entry.identifier),
      })),
    );
  }

  protected backToLatest(): void {
    void this.sends.showHistory(this.tab().identifier, undefined);
  }

  protected phase(phase: string): string {
    return phase === 'before-request' ? 'Pre-request' : phase === 'after-response' ? 'Post-response' : 'Test';
  }

  protected action(result: SendResult): { label: string; run: () => void } | undefined {
    switch (result.failure?.action) {
      case 'openProxySettings':
        return { label: 'Open the proxy settings', run: () => this.panels.openSettings('proxy') };
      case 'openCertificateSettings':
        return { label: 'Open the certificate settings', run: () => this.panels.openSettings('certificates') };
      case 'openRequestSettings':
        return { label: 'Open the request settings', run: () => this.panels.openSettings('requests') };
      case 'openScriptSettings':
        return { label: 'Open the script settings', run: () => this.panels.openSettings('scripts') };
      case 'openAuth':
        return { label: 'Open the Auth tab', run: () => this.panels.showRequestTab('auth') };
      case 'chooseFile':
        return { label: 'Open the Body tab', run: () => this.panels.showRequestTab('body') };
    }
    return undefined;
  }
}
