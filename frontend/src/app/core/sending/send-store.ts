import { Injectable, inject, signal } from '@angular/core';
import { Service as Sending } from '@backend/features/sending';
import { Service as History } from '@backend/features/history';
import type {
  SendFinishedEvent,
  SendProgressEvent,
  SendResult,
  SendStartedEvent,
  StreamEvent,
  StreamEventEvent,
} from '@backend/domain';
import { onRuntimeEvent } from '@core/runtime/runtime-events';
import { TabsStore, type WorkspaceTab } from '@core/tabs/tabs-store';
import { ToastStore } from '@core/notifications/toast-store';

/** The send state of one tab. */
export interface TabSend {
  sending: boolean;
  sendIdentifier: string;
  startedAt: number;
  bytesReceived: number;
  result?: SendResult;
  streamEvents: StreamEvent[];
  /** An earlier response picked from the clock menu, shown read-only. */
  viewingHistory?: SendResult;
}

const STREAM_EVENTS_SHOWN = 1000;

/**
 * Sends the request of a tab and keeps its last result. The last response
 * of each tab comes back at launch from the history.
 */
@Injectable({ providedIn: 'root' })
export class SendStore {
  private readonly tabs = inject(TabsStore);
  private readonly toasts = inject(ToastStore);

  readonly states = signal<Record<string, TabSend>>({});
  /** Set when the last send logged a script error, for the console dot. */
  readonly scriptErrorPending = signal(false);

  constructor() {
    onRuntimeEvent<SendStartedEvent>('requests:send-started', (event) =>
      this.update(event.tabIdentifier, (state) => ({ ...state, sending: true, sendIdentifier: event.sendIdentifier, bytesReceived: 0, streamEvents: [] })),
    );
    onRuntimeEvent<SendProgressEvent>('requests:send-progress', (event) =>
      this.update(event.tabIdentifier, (state) => ({ ...state, bytesReceived: event.bytesReceived })),
    );
    onRuntimeEvent<StreamEventEvent>('requests:stream-event', (event) =>
      this.update(event.tabIdentifier, (state) => ({ ...state, streamEvents: [...state.streamEvents, event.event].slice(-STREAM_EVENTS_SHOWN) })),
    );
    onRuntimeEvent<SendFinishedEvent>('requests:send-finished', (event) => this.finished(event.tabIdentifier, event.result));
  }

  state(tabIdentifier: string): TabSend {
    return this.states()[tabIdentifier] ?? { sending: false, sendIdentifier: '', startedAt: 0, bytesReceived: 0, streamEvents: [] };
  }

  private update(tabIdentifier: string, change: (state: TabSend) => TabSend): void {
    this.states.update((states) => ({ ...states, [tabIdentifier]: change(this.state(tabIdentifier)) }));
  }

  /** Sends a tab's request, or cancels it when one is in flight. */
  async sendOrCancel(given: WorkspaceTab | undefined): Promise<void> {
    // A view may still hold the tab as it was before the last keystroke
    // (change detection has not run yet): send what the store holds now.
    const tab = given ? (this.tabs.find(given.identifier) ?? given) : undefined;
    if (!tab?.draft) return;
    if (this.state(tab.identifier).sending) {
      await Sending.Cancel(tab.identifier);
      return;
    }
    if (!tab.draft.url.trim()) {
      this.toasts.show('Type a URL first.', 'warning');
      return;
    }
    this.update(tab.identifier, (state) => ({ ...state, sending: true, startedAt: Date.now(), bytesReceived: 0, streamEvents: [], viewingHistory: undefined }));
    try {
      const result = await Sending.Send({
        tabIdentifier: tab.identifier,
        collectionIdentifier: tab.kind === 'request' ? tab.collectionIdentifier : '',
        relativePath: tab.kind === 'request' ? tab.relativePath : '',
        request: tab.draft,
      });
      this.finished(tab.identifier, result);
    } catch (error) {
      this.update(tab.identifier, (state) => ({ ...state, sending: false }));
      this.toasts.showFailure(error);
    }
  }

  async cancel(tabIdentifier: string): Promise<void> {
    await Sending.Cancel(tabIdentifier);
  }

  private finished(tabIdentifier: string, result: SendResult): void {
    if (!tabIdentifier) return;
    this.update(tabIdentifier, (state) => ({
      ...state,
      sending: false,
      result,
      sendIdentifier: result.identifier,
      streamEvents: result.streamEvents?.length ? result.streamEvents : state.streamEvents,
    }));
    this.tabs.setLastSend(tabIdentifier, result.identifier);
    if ((result.scriptErrors ?? []).length) this.scriptErrorPending.set(true);
  }

  /** Restores the last response of a tab from the history. */
  async restore(tab: WorkspaceTab): Promise<void> {
    if (!tab.lastSendIdentifier || this.states()[tab.identifier]?.result) return;
    try {
      const entry = await History.Read(tab.lastSendIdentifier);
      this.update(tab.identifier, (state) => (state.result ? state : { ...state, result: entry.result, sendIdentifier: entry.result.identifier }));
    } catch {
      // The entry was pruned: the tab shows no response.
    }
  }

  /** Shows an earlier response of the request, read-only. */
  async showHistory(tabIdentifier: string, historyIdentifier: string | undefined): Promise<void> {
    if (!historyIdentifier) {
      this.update(tabIdentifier, (state) => ({ ...state, viewingHistory: undefined }));
      return;
    }
    const entry = await History.Read(historyIdentifier);
    this.update(tabIdentifier, (state) => ({ ...state, viewingHistory: entry.result }));
  }

  clear(tabIdentifier: string): void {
    this.update(tabIdentifier, (state) => ({ ...state, result: undefined, streamEvents: [], viewingHistory: undefined }));
    this.tabs.setLastSend(tabIdentifier, '');
  }
}
