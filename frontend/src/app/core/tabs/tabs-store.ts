import { Injectable, computed, effect, inject, signal, untracked } from '@angular/core';
import { Service as Collections } from '@backend/features/collections';
import { Service as TabsService, type Tab } from '@backend/features/tabs';
import { Service as General } from '@backend/features/general';
import { RequestType, type CollectionsChangedEvent, type Request } from '@backend/domain';
import { CollectionsStore } from '@core/collections/collections-store';
import { ToastStore } from '@core/notifications/toast-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { ConfirmationStore } from '@core/dialogs/confirmation-store';
import { readFailure } from '@core/runtime/failure';
import { cloneRequest, emptyRequest, normalizeRequest, sameRequest } from '@core/requests/request-model';

export type TabKind = 'request' | 'scratch' | 'collection' | 'folder' | 'runner' | 'history';

/** What a tab remembers of its view. */
export interface ViewState {
  requestTab?: string;
  responseTab?: string;
  scriptPhase?: string;
  split?: number;
  historyIdentifier?: string;
  runIdentifier?: string;
  section?: string;
}

/** An open tab. */
export interface WorkspaceTab {
  identifier: string;
  kind: TabKind;
  collectionIdentifier: string;
  relativePath: string;
  scratchIdentifier: string;
  preview: boolean;
  saved?: Request;
  draft?: Request;
  fingerprint: string;
  loading: boolean;
  problem?: string;
  deletedOnDisk?: boolean;
  conflict?: boolean;
  viewState: ViewState;
  lastSendIdentifier: string;
  title?: string;
}

const PERSIST_DELAY_MILLISECONDS = 300;
const DRAFT_DELAY_MILLISECONDS = 1000;
const CLOSED_TABS_KEPT = 20;

/**
 * Holds the open tabs, shared across collections. Drafts of unsaved edits
 * are written to the database within a second, so a crash loses nothing.
 */
@Injectable({ providedIn: 'root' })
export class TabsStore {
  private readonly collections = inject(CollectionsStore);
  private readonly toasts = inject(ToastStore);
  private readonly confirmation = inject(ConfirmationStore);
  private readonly panels = inject(PanelsStore);

  readonly tabs = signal<WorkspaceTab[]>([]);
  readonly focusedIdentifier = signal<string>('');
  readonly restored = signal(false);
  readonly focused = computed(() => this.tabs().find((tab) => tab.identifier === this.focusedIdentifier()));
  readonly previewTabs = signal(true);
  readonly confirmClose = signal(true);
  readonly autoSave = signal(false);
  private autoSaveDelay = DRAFT_DELAY_MILLISECONDS;

  private recent: string[] = [];
  private closed: WorkspaceTab[] = [];
  private persistTimer: ReturnType<typeof setTimeout> | undefined;
  private draftTimers = new Map<string, ReturnType<typeof setTimeout>>();
  private autoSaveTimers = new Map<string, ReturnType<typeof setTimeout>>();

  constructor() {
    void this.restore();
    this.collections.onChange((event) => this.changedOnDisk(event));
    effect(() => {
      // Any change of the tabs or the focus is written, debounced.
      this.tabs();
      this.focusedIdentifier();
      untracked(() => this.schedulePersist());
    });
  }

  isDirty(tab: WorkspaceTab): boolean {
    if (tab.kind === 'request') {
      return !!tab.draft && !!tab.saved && !sameRequest(tab.saved, tab.draft);
    }
    if (tab.kind === 'scratch' || tab.kind === 'history') {
      return !!tab.draft && (tab.draft.url.trim() !== '' || tab.draft.body.text.trim() !== '');
    }
    return false;
  }

  /** The tab title: its request name, or the collection, folder or run. */
  title(tab: WorkspaceTab): string {
    if (tab.title) return tab.title;
    if (tab.draft) return tab.draft.name || 'Untitled';
    switch (tab.kind) {
      case 'collection':
        return this.collections.name(tab.collectionIdentifier);
      case 'folder':
        return this.collections.item(tab.collectionIdentifier, tab.relativePath)?.name ?? tab.relativePath;
      case 'runner': {
        const scope = tab.relativePath ? this.collections.item(tab.collectionIdentifier, tab.relativePath)?.name : this.collections.name(tab.collectionIdentifier);
        return `Runner: ${scope ?? ''}`;
      }
    }
    return tab.relativePath.split('/').pop()?.replace(/\.ya?ml$/, '') || 'Untitled';
  }

  // ------------------------------------------------------------ restore

  private async restore(): Promise<void> {
    const settings = await General.Settings();
    this.previewTabs.set(settings.previewTabs);
    this.confirmClose.set(settings.confirmCloseUnsaved);
    this.autoSave.set(settings.autoSave);
    this.autoSaveDelay = settings.autoSaveDelayMs;
    const session = await TabsService.Load();
    if (!settings.restoreTabs) {
      this.restored.set(true);
      return;
    }
    const drafts = new Map((session.drafts ?? []).map((draft) => [draft.tabIdentifier, draft]));
    const scratch = new Map((session.scratch ?? []).map((entry) => [entry.identifier, normalizeRequest(entry.request)]));
    const tabs: WorkspaceTab[] = [];
    let focused = '';
    for (const stored of session.tabs ?? []) {
      const tab = fromStored(stored);
      if (stored.focused) focused = tab.identifier;
      if (tab.kind === 'scratch') {
        const request = scratch.get(tab.scratchIdentifier);
        if (!request) continue;
        tab.draft = request;
        tab.saved = cloneRequest(request);
      }
      const draft = drafts.get(tab.identifier);
      if (draft && (tab.kind === 'request' || tab.kind === 'history')) {
        tab.draft = normalizeRequest(draft.request);
        tab.fingerprint = draft.baseFingerprint;
      }
      tabs.push(tab);
    }
    this.tabs.set(tabs);
    this.focusedIdentifier.set(focused || tabs[0]?.identifier || '');
    this.recent = tabs.map((tab) => tab.identifier);
    this.restored.set(true);
    await Promise.all(tabs.filter((tab) => tab.kind === 'request').map((tab) => this.loadFile(tab.identifier, !!tab.draft)));
  }

  /** Reads a request tab's file. A draft, when kept, stays the edit. */
  private async loadFile(identifier: string, keepDraft: boolean): Promise<void> {
    const tab = this.find(identifier);
    if (!tab) return;
    try {
      const file = await Collections.ReadRequest(tab.collectionIdentifier, tab.relativePath);
      const saved = normalizeRequest(file.request);
      this.patch(identifier, (current) => ({
        ...current,
        saved,
        draft: keepDraft && current.draft ? current.draft : cloneRequest(saved),
        fingerprint: keepDraft && current.draft && current.fingerprint ? current.fingerprint : file.fingerprint,
        conflict: keepDraft && !!current.fingerprint && current.fingerprint !== file.fingerprint && !sameRequest(saved, current.draft),
        loading: false,
        problem: undefined,
        deletedOnDisk: false,
      }));
    } catch (error) {
      const failure = readFailure(error);
      this.patch(identifier, (current) => ({
        ...current,
        loading: false,
        problem: failure.message,
        deletedOnDisk: failure.kind === 'notFound',
      }));
    }
  }

  // ------------------------------------------------------------ open

  /** Opens a request: in the preview tab on a single click, else in a tab. */
  async openRequest(collectionIdentifier: string, relativePath: string, options: { preview?: boolean; focus?: boolean } = {}): Promise<WorkspaceTab> {
    const existing = this.tabs().find((tab) => tab.kind === 'request' && tab.collectionIdentifier === collectionIdentifier && tab.relativePath === relativePath);
    if (existing) {
      if (options.preview === false && existing.preview) this.makePermanent(existing.identifier);
      this.focus(existing.identifier);
      return existing;
    }
    const preview = (options.preview ?? false) && this.previewTabs();
    const tab: WorkspaceTab = {
      identifier: crypto.randomUUID(),
      kind: 'request',
      collectionIdentifier,
      relativePath,
      scratchIdentifier: '',
      preview,
      fingerprint: '',
      loading: true,
      viewState: {},
      lastSendIdentifier: '',
    };
    this.insert(tab, preview);
    await this.loadFile(tab.identifier, false);
    return this.find(tab.identifier) ?? tab;
  }

  /** Opens a collection or folder settings tab, or a runner tab. */
  openSettingsTab(kind: 'collection' | 'folder' | 'runner', collectionIdentifier: string, relativePath = '', viewState: ViewState = {}): WorkspaceTab {
    const existing = this.tabs().find((tab) => tab.kind === kind && tab.collectionIdentifier === collectionIdentifier && tab.relativePath === relativePath);
    if (existing) {
      if (Object.keys(viewState).length) this.setViewState(existing.identifier, viewState);
      this.focus(existing.identifier);
      return existing;
    }
    const tab: WorkspaceTab = {
      identifier: crypto.randomUUID(),
      kind,
      collectionIdentifier,
      relativePath,
      scratchIdentifier: '',
      preview: false,
      fingerprint: '',
      loading: false,
      viewState,
      lastSendIdentifier: '',
    };
    this.insert(tab, false);
    return tab;
  }

  /** Opens a new scratch request, not in any collection. */
  async openScratch(request?: Request): Promise<WorkspaceTab> {
    const draft = normalizeRequest(request ?? emptyRequest());
    const scratchIdentifier = await TabsService.CreateScratch(draft);
    const tab: WorkspaceTab = {
      identifier: crypto.randomUUID(),
      kind: 'scratch',
      collectionIdentifier: '',
      relativePath: '',
      scratchIdentifier,
      preview: false,
      draft,
      saved: cloneRequest(draft),
      fingerprint: '',
      loading: false,
      viewState: {},
      lastSendIdentifier: '',
    };
    this.insert(tab, false);
    if (!request) this.panels.focusURL();
    return tab;
  }

  /** Opens a history entry: the request as sent, with its response. */
  openHistory(historyIdentifier: string, request: Request, sendIdentifier: string): WorkspaceTab {
    const existing = this.tabs().find((tab) => tab.kind === 'history' && tab.viewState.historyIdentifier === historyIdentifier);
    if (existing) {
      this.focus(existing.identifier);
      return existing;
    }
    const tab: WorkspaceTab = {
      identifier: crypto.randomUUID(),
      kind: 'history',
      collectionIdentifier: '',
      relativePath: '',
      scratchIdentifier: '',
      preview: false,
      draft: normalizeRequest(request),
      fingerprint: '',
      loading: false,
      viewState: { historyIdentifier },
      lastSendIdentifier: sendIdentifier,
    };
    this.insert(tab, false);
    return tab;
  }

  private insert(tab: WorkspaceTab, preview: boolean): void {
    this.tabs.update((tabs) => {
      const focusedIndex = tabs.findIndex((current) => current.identifier === this.focusedIdentifier());
      if (preview) {
        const previewIndex = tabs.findIndex((current) => current.preview && !this.isDirty(current));
        if (previewIndex >= 0) {
          const copy = [...tabs];
          copy[previewIndex] = tab;
          return copy;
        }
      }
      const copy = [...tabs];
      copy.splice(focusedIndex >= 0 ? focusedIndex + 1 : copy.length, 0, tab);
      return copy;
    });
    this.focus(tab.identifier);
  }

  find(identifier: string): WorkspaceTab | undefined {
    return this.tabs().find((tab) => tab.identifier === identifier);
  }

  patch(identifier: string, change: (tab: WorkspaceTab) => WorkspaceTab): void {
    this.tabs.update((tabs) => tabs.map((tab) => (tab.identifier === identifier ? change(tab) : tab)));
  }

  focus(identifier: string): void {
    this.focusedIdentifier.set(identifier);
    this.recent = [identifier, ...this.recent.filter((entry) => entry !== identifier)];
  }

  makePermanent(identifier: string): void {
    this.patch(identifier, (tab) => (tab.preview ? { ...tab, preview: false } : tab));
  }

  setViewState(identifier: string, change: Partial<ViewState>): void {
    this.patch(identifier, (tab) => ({ ...tab, viewState: { ...tab.viewState, ...change } }));
  }

  setLastSend(identifier: string, sendIdentifier: string): void {
    this.patch(identifier, (tab) => ({ ...tab, lastSendIdentifier: sendIdentifier }));
  }

  // ------------------------------------------------------------ edit

  /** Replaces a tab's draft. Editing makes a preview tab permanent. */
  updateDraft(identifier: string, update: (request: Request) => Request): void {
    this.patch(identifier, (tab) => (tab.draft ? { ...tab, draft: update(tab.draft), preview: false } : tab));
    const tab = this.find(identifier);
    if (!tab) return;
    this.scheduleDraft(tab);
    if (tab.kind === 'request' && this.autoSave()) {
      clearTimeout(this.autoSaveTimers.get(identifier));
      this.autoSaveTimers.set(identifier, setTimeout(() => void this.save(identifier, true), this.autoSaveDelay));
    }
  }

  private scheduleDraft(tab: WorkspaceTab): void {
    clearTimeout(this.draftTimers.get(tab.identifier));
    this.draftTimers.set(
      tab.identifier,
      setTimeout(() => {
        const current = this.find(tab.identifier);
        if (!current?.draft) return;
        if (current.kind === 'scratch') {
          void TabsService.SaveScratch(current.scratchIdentifier, current.draft);
        } else if (this.isDirty(current)) {
          void TabsService.SaveDraft(current.identifier, current.draft, current.fingerprint);
        } else {
          void TabsService.DiscardDraft(current.identifier);
        }
      }, DRAFT_DELAY_MILLISECONDS),
    );
  }

  /** Writes a request tab to its file. Returns false when it did not. */
  async save(identifier: string, quiet = false): Promise<boolean> {
    const tab = this.find(identifier);
    if (!tab?.draft) return false;
    if (tab.kind !== 'request') return false;
    if (tab.conflict && !quiet) {
      this.toasts.show(`${tab.draft.name} was changed on disk. Choose which version to keep first.`, 'warning');
      return false;
    }
    try {
      const file = await Collections.SaveRequest(tab.collectionIdentifier, tab.relativePath, tab.draft, tab.deletedOnDisk ? '' : tab.fingerprint);
      const saved = normalizeRequest(file.request);
      this.patch(identifier, (current) => ({ ...current, saved, fingerprint: file.fingerprint, conflict: false, deletedOnDisk: false, preview: false }));
      void TabsService.DiscardDraft(identifier);
      return true;
    } catch (error) {
      const failure = readFailure(error);
      if (failure.kind === 'file_conflict') {
        this.patch(identifier, (current) => ({ ...current, conflict: true }));
      }
      if (!quiet || failure.kind !== 'file_conflict') this.toasts.show(failure.message, 'error');
      return false;
    }
  }

  async saveAll(): Promise<void> {
    for (const tab of this.tabs().filter((candidate) => candidate.kind === 'request' && this.isDirty(candidate))) {
      await this.save(tab.identifier);
    }
  }

  /** Discards the edit and reloads the file, for "Load the new version". */
  async reload(identifier: string): Promise<void> {
    await TabsService.DiscardDraft(identifier);
    this.patch(identifier, (tab) => ({ ...tab, conflict: false, fingerprint: '' }));
    await this.loadFile(identifier, false);
  }

  /** Keeps the edit and takes the disk version as the base, for "Keep mine". */
  async keepMine(identifier: string): Promise<void> {
    const tab = this.find(identifier);
    if (!tab) return;
    const file = await Collections.ReadRequest(tab.collectionIdentifier, tab.relativePath);
    this.patch(identifier, (current) => ({ ...current, saved: normalizeRequest(file.request), fingerprint: file.fingerprint, conflict: false }));
  }

  /** Turns a scratch or history tab into a request of a collection. */
  async saveTo(identifier: string, collectionIdentifier: string, folderPath: string, name: string): Promise<boolean> {
    const tab = this.find(identifier);
    if (!tab?.draft) return false;
    const request = { ...tab.draft, name };
    const path = await this.collections.createRequest(collectionIdentifier, folderPath, request);
    if (!path) return false;
    if (tab.kind === 'scratch') void TabsService.DeleteScratch(tab.scratchIdentifier);
    this.patch(identifier, (current) => ({ ...current, kind: 'request', collectionIdentifier, relativePath: path, scratchIdentifier: '', viewState: { ...current.viewState, historyIdentifier: undefined }, loading: true }));
    await this.loadFile(identifier, false);
    return true;
  }

  // ------------------------------------------------------------ close

  /** Closes a tab, asking first when it has unsaved changes. */
  async close(identifier: string): Promise<boolean> {
    const tab = this.find(identifier);
    if (!tab) return true;
    if (this.isDirty(tab) && this.confirmClose()) {
      const name = tab.draft?.name ?? 'This request';
      const choice = await this.confirmation.choose({
        title: tab.kind === 'request' ? `Save the changes to ${name}?` : `Close ${name}?`,
        message: tab.kind === 'request' ? 'Your changes are lost if you do not save them.' : 'This request is in no collection. Closing it deletes it.',
        confirmLabel: tab.kind === 'request' ? 'Save' : 'Close and delete',
        alternativeLabel: tab.kind === 'request' ? 'Discard' : undefined,
        tone: tab.kind === 'request' ? 'primary' : 'danger',
      });
      if (choice === 'cancelled') return false;
      if (choice === 'confirmed' && tab.kind === 'request' && !(await this.save(identifier))) return false;
    }
    this.remove(identifier);
    return true;
  }

  private remove(identifier: string): void {
    const tab = this.find(identifier);
    if (!tab) return;
    if (tab.kind === 'scratch') void TabsService.DeleteScratch(tab.scratchIdentifier);
    if (tab.kind === 'request') {
      this.closed = [tab, ...this.closed].slice(0, CLOSED_TABS_KEPT);
    }
    void TabsService.DiscardDraft(identifier);
    const index = this.tabs().findIndex((candidate) => candidate.identifier === identifier);
    this.tabs.update((tabs) => tabs.filter((candidate) => candidate.identifier !== identifier));
    this.recent = this.recent.filter((entry) => entry !== identifier);
    if (this.focusedIdentifier() === identifier) {
      const next = this.recent.find((entry) => this.find(entry)) ?? this.tabs()[Math.max(0, index - 1)]?.identifier ?? '';
      this.focusedIdentifier.set(next);
    }
  }

  async closeOthers(identifier: string): Promise<void> {
    for (const tab of this.tabs().filter((candidate) => candidate.identifier !== identifier)) {
      if (!(await this.close(tab.identifier))) return;
    }
  }

  async closeToTheRight(identifier: string): Promise<void> {
    const index = this.tabs().findIndex((tab) => tab.identifier === identifier);
    for (const tab of this.tabs().slice(index + 1)) {
      if (!(await this.close(tab.identifier))) return;
    }
  }

  async closeSaved(): Promise<void> {
    for (const tab of this.tabs().filter((candidate) => !this.isDirty(candidate))) {
      this.remove(tab.identifier);
    }
  }

  async closeAll(): Promise<void> {
    for (const tab of [...this.tabs()]) {
      if (!(await this.close(tab.identifier))) return;
    }
  }

  async reopenClosed(): Promise<void> {
    const tab = this.closed.shift();
    if (tab) await this.openRequest(tab.collectionIdentifier, tab.relativePath);
  }

  reorder(identifiers: string[]): void {
    this.tabs.update((tabs) => identifiers.map((identifier) => tabs.find((tab) => tab.identifier === identifier)!).filter(Boolean));
  }

  /** Moves the focus to the next or previous tab by position. */
  cycle(step: number): void {
    const tabs = this.tabs();
    if (!tabs.length) return;
    const index = tabs.findIndex((tab) => tab.identifier === this.focusedIdentifier());
    this.focus(tabs[(index + step + tabs.length) % tabs.length].identifier);
  }

  /** Moves the focus to the most recently used other tab. */
  cycleRecent(): void {
    const next = this.recent.find((identifier) => identifier !== this.focusedIdentifier() && this.find(identifier));
    if (next) this.focus(next);
  }

  focusPosition(position: number): void {
    const tabs = this.tabs();
    const tab = position < 0 ? tabs[tabs.length - 1] : tabs[position];
    if (tab) this.focus(tab.identifier);
  }

  // ------------------------------------------------------------ disk

  /** Follows a rename or a move made in the app. */
  pathChanged(collectionIdentifier: string, oldPath: string, newPath: string, newCollection = collectionIdentifier): void {
    this.tabs.update((tabs) =>
      tabs.map((tab) => {
        if (tab.collectionIdentifier !== collectionIdentifier) return tab;
        if (tab.relativePath === oldPath) return { ...tab, relativePath: newPath, collectionIdentifier: newCollection };
        if (tab.relativePath.startsWith(oldPath + '/')) return { ...tab, relativePath: newPath + tab.relativePath.slice(oldPath.length), collectionIdentifier: newCollection };
        return tab;
      }),
    );
    for (const tab of this.tabs().filter((candidate) => candidate.kind === 'request' && candidate.relativePath === newPath)) {
      void this.loadFile(tab.identifier, this.isDirty(tab));
    }
  }

  private changedOnDisk(event: CollectionsChangedEvent): void {
    const changed = new Set([...(event.changed ?? []), ...(event.added ?? [])]);
    const removed = new Set(event.removed ?? []);
    for (const tab of this.tabs().filter((candidate) => candidate.kind === 'request' && candidate.collectionIdentifier === event.collectionIdentifier)) {
      if (removed.has(tab.relativePath)) {
        this.patch(tab.identifier, (current) => ({ ...current, deletedOnDisk: true }));
      } else if (changed.has(tab.relativePath) && event.external) {
        void this.loadFile(tab.identifier, this.isDirty(tab));
      } else if (changed.has(tab.relativePath) && tab.deletedOnDisk) {
        void this.loadFile(tab.identifier, this.isDirty(tab));
      }
    }
  }

  // ------------------------------------------------------------ persist

  private schedulePersist(): void {
    if (!this.restored()) return;
    clearTimeout(this.persistTimer);
    this.persistTimer = setTimeout(() => {
      const tabs: Tab[] = this.tabs().map((tab) => ({
        identifier: tab.identifier,
        kind: tab.kind,
        collectionIdentifier: tab.collectionIdentifier,
        relativePath: tab.relativePath,
        scratchIdentifier: tab.scratchIdentifier,
        preview: tab.preview,
        focused: tab.identifier === this.focusedIdentifier(),
        viewState: JSON.stringify(tab.viewState),
        lastSendIdentifier: tab.lastSendIdentifier,
      }));
      void TabsService.Save(tabs);
    }, PERSIST_DELAY_MILLISECONDS);
  }

  /** Whether the focused tab can be sent: a request with a URL. */
  readonly canSend = computed(() => {
    const tab = this.focused();
    return !!tab?.draft && tab.draft.url.trim() !== '' && tab.draft.type !== RequestType.RequestWebSocket && tab.draft.type !== RequestType.RequestGRPC;
  });
}

function fromStored(stored: Tab): WorkspaceTab {
  let viewState: ViewState = {};
  try {
    viewState = JSON.parse(stored.viewState || '{}') as ViewState;
  } catch {
    viewState = {};
  }
  return {
    identifier: stored.identifier,
    kind: stored.kind as TabKind,
    collectionIdentifier: stored.collectionIdentifier,
    relativePath: stored.relativePath,
    scratchIdentifier: stored.scratchIdentifier,
    preview: stored.preview,
    fingerprint: '',
    loading: stored.kind === 'request',
    viewState,
    lastSendIdentifier: stored.lastSendIdentifier,
  };
}
