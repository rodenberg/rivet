import { Injectable, signal } from '@angular/core';
import type { Found } from '@backend/features/importing';

/** The sidebar views. */
export type SidebarView = 'collections' | 'history';

/** Where the response sits: beside the request or below it. */
export type ResponseLayout = 'side' | 'stacked';

/** Scopes of the command palette. */
export type PaletteScope = 'all' | 'requests' | 'collections' | 'environments' | 'commands';

/** What a code dialog shows: a tab's request. */
export interface CodeTarget {
  tabIdentifier: string;
}

/** Where "Save to a collection" puts a request. */
export interface SaveTarget {
  tabIdentifier: string;
}

/** Where "New request" creates one. */
export interface NewRequestTarget {
  collectionIdentifier: string;
  folderPath: string;
}

const KEYS = {
  sidebarWidth: 'rivet.sidebar.width',
  sidebarHidden: 'rivet.sidebar.hidden',
  sidebarView: 'rivet.sidebar.view',
  layout: 'rivet.layout.response',
  split: 'rivet.split.ratio',
  consoleOpen: 'rivet.console.open',
  consoleHeight: 'rivet.console.height',
  newestFirst: 'rivet.console.newest_first',
  hiddenTabs: 'rivet.request.hidden_tabs',
};

const DEFAULT_SIDEBAR_WIDTH = 264;
const DEFAULT_CONSOLE_HEIGHT = 286;
const DEFAULT_SPLIT = 0.5;

/**
 * Holds what the window shows besides the tabs: the sidebar, the console,
 * the layout of a request, the palette, the settings and the dialogs. View
 * preferences stay on this computer, in localStorage.
 */
@Injectable({ providedIn: 'root' })
export class PanelsStore {
  readonly sidebarWidth = signal<number>(read(KEYS.sidebarWidth, DEFAULT_SIDEBAR_WIDTH));
  readonly sidebarHidden = signal<boolean>(read(KEYS.sidebarHidden, false));
  readonly sidebarView = signal<SidebarView>(read(KEYS.sidebarView, 'collections'));
  readonly sidebarFilter = signal('');
  readonly filterFocusRequest = signal(0);
  /** Asks the tree to scroll to a row. */
  readonly treeRequest = signal<{ key: string; at: number } | undefined>(undefined);

  readonly layout = signal<ResponseLayout>(read(KEYS.layout, 'side'));
  readonly splitRatio = signal<number>(read(KEYS.split, DEFAULT_SPLIT));
  readonly consoleOpen = signal<boolean>(read(KEYS.consoleOpen, false));
  readonly consoleHeight = signal<number>(read(KEYS.consoleHeight, DEFAULT_CONSOLE_HEIGHT));
  readonly consoleNewestFirst = signal<boolean>(read(KEYS.newestFirst, false));
  readonly hiddenRequestTabs = signal<string[]>(read(KEYS.hiddenTabs, []));

  readonly paletteOpen = signal(false);
  readonly paletteScope = signal<PaletteScope>('all');
  readonly paletteQuery = signal('');
  readonly settingsOpen = signal(false);
  readonly settingsSection = signal<string>('general');

  readonly importOpen = signal(false);
  readonly importText = signal('');
  /** The files the import dialog starts with, such as dropped ones. */
  readonly importFiles = signal<Found[]>([]);
  readonly cookiesOpen = signal(false);
  readonly variablesOpen = signal(false);
  readonly newCollectionOpen = signal(false);
  readonly codeTarget = signal<CodeTarget | undefined>(undefined);
  readonly saveTarget = signal<SaveTarget | undefined>(undefined);
  readonly newRequestTarget = signal<NewRequestTarget | undefined>(undefined);
  /** Asks the URL bar of the focused tab to take the focus: the time of the ask. */
  readonly urlFocusRequest = signal(0);
  /** Asks the request editor to show a tab ("body", "auth", ...). */
  readonly requestTabRequest = signal<{ tab: string; at: number } | undefined>(undefined);

  toggleSidebar(): void {
    this.sidebarHidden.update((hidden) => !hidden);
    write(KEYS.sidebarHidden, this.sidebarHidden());
  }

  setSidebarWidth(width: number): void {
    this.sidebarWidth.set(width);
    write(KEYS.sidebarWidth, width);
  }

  setSidebarView(view: SidebarView): void {
    this.sidebarView.set(view);
    write(KEYS.sidebarView, view);
    if (this.sidebarHidden()) this.toggleSidebar();
  }

  showInTree(key: string): void {
    this.treeRequest.set({ key, at: Date.now() });
  }

  focusFilter(): void {
    if (this.sidebarHidden()) this.toggleSidebar();
    this.filterFocusRequest.update((value) => value + 1);
  }

  toggleLayout(): void {
    this.layout.update((layout) => (layout === 'side' ? 'stacked' : 'side'));
    write(KEYS.layout, this.layout());
  }

  setSplitRatio(ratio: number): void {
    this.splitRatio.set(Math.min(0.85, Math.max(0.15, ratio)));
    write(KEYS.split, this.splitRatio());
  }

  toggleConsole(): void {
    this.consoleOpen.update((open) => !open);
    write(KEYS.consoleOpen, this.consoleOpen());
  }

  setConsoleHeight(height: number): void {
    this.consoleHeight.set(Math.min(700, Math.max(120, height)));
    write(KEYS.consoleHeight, this.consoleHeight());
  }

  setNewestFirst(newestFirst: boolean): void {
    this.consoleNewestFirst.set(newestFirst);
    write(KEYS.newestFirst, newestFirst);
  }

  setHiddenRequestTabs(tabs: string[]): void {
    this.hiddenRequestTabs.set(tabs);
    write(KEYS.hiddenTabs, tabs);
  }

  openPalette(scope: PaletteScope = 'all', query = ''): void {
    this.paletteScope.set(scope);
    this.paletteQuery.set(query);
    this.paletteOpen.set(true);
  }

  openSettings(section = 'general'): void {
    this.settingsSection.set(section);
    this.settingsOpen.set(true);
  }

  openImport(text = '', files: Found[] = []): void {
    this.importText.set(text);
    this.importFiles.set(files);
    this.importOpen.set(true);
  }

  focusURL(): void {
    this.urlFocusRequest.set(Date.now());
  }

  showRequestTab(tab: string): void {
    this.requestTabRequest.set({ tab, at: Date.now() });
  }
}

function read<Value>(key: string, fallback: Value): Value {
  try {
    const stored = localStorage.getItem(key);
    return stored === null ? fallback : (JSON.parse(stored) as Value);
  } catch {
    return fallback;
  }
}

function write(key: string, value: unknown): void {
  try {
    localStorage.setItem(key, JSON.stringify(value));
  } catch {
    // Storage full or disabled: the preference lasts until the window closes.
  }
}
