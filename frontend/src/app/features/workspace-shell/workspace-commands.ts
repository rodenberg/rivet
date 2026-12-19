import { Injectable, inject } from '@angular/core';
import { ApplicationService } from '@backend/app';
import { Variables } from '@backend/features/sending';
import { Service as Cookies } from '@backend/features/cookies';
import { Service as History } from '@backend/features/history';
import { Service as GraphQL } from '@backend/features/graphql';
import { Service as Importing } from '@backend/features/importing';
import { Service as OAuth } from '@backend/features/oauth';
import { Service as Sending } from '@backend/features/sending';
import { CommandRegistry, type Command } from '@core/shortcuts/command-registry';
import { ThemeStore } from '@core/theme/theme-store';
import { FontSizeStore } from '@core/theme/font-size-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { TabsStore } from '@core/tabs/tabs-store';
import { SendStore } from '@core/sending/send-store';
import { CollectionsStore } from '@core/collections/collections-store';
import { EnvironmentsStore } from '@core/environments/environments-store';
import { ConfirmationStore } from '@core/dialogs/confirmation-store';
import { ToastStore } from '@core/notifications/toast-store';
import { ConsoleStore } from '@core/sending/console-store';
import { UpdateStore } from '@core/updates/update-store';
import { normalizeRequest } from '@core/requests/request-model';
import { copyText } from '@shared/clipboard';
import { CollectionActions } from '@features/sidebar/collection-actions';
import { REQUEST_TABS } from '@features/request/request-editor';
import { curlCommand } from '@features/code/code-targets';

/**
 * Registers every command of plan section 12, with its default shortcut.
 * Every command shows in the palette and can be rebound in the settings.
 */
@Injectable({ providedIn: 'root' })
export class WorkspaceCommands {
  private readonly registry = inject(CommandRegistry);
  private readonly panels = inject(PanelsStore);
  private readonly themes = inject(ThemeStore);
  private readonly fontSize = inject(FontSizeStore);
  private readonly tabs = inject(TabsStore);
  private readonly sends = inject(SendStore);
  private readonly collections = inject(CollectionsStore);
  private readonly environments = inject(EnvironmentsStore);
  private readonly confirmation = inject(ConfirmationStore);
  private readonly toasts = inject(ToastStore);
  private readonly console = inject(ConsoleStore);
  private readonly actions = inject(CollectionActions);
  private readonly updates = inject(UpdateStore);

  constructor() {
    const focused = () => this.tabs.focused();
    const requestTab = () => !!focused()?.draft;
    const savedRequest = () => focused()?.kind === 'request';
    const collection = () => focused()?.collectionIdentifier || (this.collections.collections().length === 1 ? this.collections.collections()[0].identifier : '');
    const commands: Command[] = [
      // Request
      { identifier: 'request.send', title: 'Send the request, or cancel it', group: 'Request', icon: 'send', shortcut: 'Mod+Enter', available: requestTab, reason: () => 'No request is open', run: () => void this.sends.sendOrCancel(focused()) },
      { identifier: 'request.save', title: 'Save', group: 'Request', icon: 'save', shortcut: 'Mod+S', available: requestTab, run: () => void this.save() },
      { identifier: 'request.saveAll', title: 'Save all', group: 'Request', icon: 'save', shortcut: 'Mod+Shift+S', run: () => void this.tabs.saveAll() },
      { identifier: 'request.new', title: 'New request', group: 'Request', icon: 'plus', shortcut: 'Mod+N', run: () => (collection() ? this.actions.newRequest(collection(), this.folderOf()) : void this.tabs.openScratch()) },
      { identifier: 'request.focusURL', title: 'Focus the URL', group: 'Request', icon: 'link', shortcut: 'Mod+L', available: requestTab, run: () => this.panels.focusURL() },
      { identifier: 'request.copyCurl', title: 'Copy as cURL', group: 'Request', icon: 'terminal', shortcut: 'Mod+Shift+C', available: requestTab, run: () => void this.copyCurl() },
      { identifier: 'request.code', title: 'Generate code', group: 'Request', icon: 'code', shortcut: 'Mod+Shift+G', available: requestTab, run: () => this.panels.codeTarget.set({ tabIdentifier: focused()!.identifier }) },
      { identifier: 'request.clearResponse', title: 'Clear the response', group: 'Request', icon: 'broom', available: requestTab, run: () => this.sends.clear(focused()!.identifier) },
      { identifier: 'request.saveResponse', title: 'Save the response to a file', group: 'Request', icon: 'downloadSimple', available: () => !!focused() && !!this.sends.state(focused()!.identifier).result?.response, run: () => void this.saveResponse() },
      { identifier: 'request.pasteCurl', title: 'New request from the cURL command on the clipboard', group: 'Request', icon: 'terminal', run: () => void this.fromClipboard() },
      ...REQUEST_TABS.map((tab, index) => ({
        identifier: `request.tab.${tab}`,
        title: `Go to the ${tab[0].toUpperCase() + tab.slice(1)} tab`,
        group: 'Request',
        shortcut: `Alt+${index + 1}`,
        available: requestTab,
        run: () => this.panels.showRequestTab(tab),
      })),
      // Tabs
      { identifier: 'tabs.new', title: 'New scratch tab', group: 'Tabs', icon: 'plus', shortcut: 'Mod+T', run: () => void this.tabs.openScratch() },
      { identifier: 'tabs.close', title: 'Close the tab', group: 'Tabs', icon: 'close', shortcut: 'Mod+W', available: () => !!focused(), run: () => void this.tabs.close(focused()!.identifier) },
      { identifier: 'tabs.closeAll', title: 'Close all tabs', group: 'Tabs', icon: 'close', shortcut: 'Mod+Shift+W', run: () => void this.tabs.closeAll() },
      { identifier: 'tabs.reopen', title: 'Reopen the closed tab', group: 'Tabs', icon: 'undo', shortcut: 'Mod+Shift+T', run: () => void this.tabs.reopenClosed() },
      { identifier: 'tabs.next', title: 'Next tab', group: 'Tabs', shortcut: 'Mod+Shift+]', run: () => this.tabs.cycle(1) },
      { identifier: 'tabs.previous', title: 'Previous tab', group: 'Tabs', shortcut: 'Mod+Shift+[', run: () => this.tabs.cycle(-1) },
      { identifier: 'tabs.recent', title: 'Recently used tab', group: 'Tabs', shortcut: 'Control+Tab', run: () => this.tabs.cycleRecent() },
      ...[1, 2, 3, 4, 5, 6, 7, 8].map((position) => ({ identifier: `tabs.go${position}`, title: `Go to tab ${position}`, group: 'Tabs', shortcut: `Mod+${position}`, run: () => this.tabs.focusPosition(position - 1) })),
      { identifier: 'tabs.last', title: 'Go to the last tab', group: 'Tabs', shortcut: 'Mod+9', run: () => this.tabs.focusPosition(-1) },
      // Sidebar
      { identifier: 'sidebar.filter', title: 'Filter the sidebar', group: 'Sidebar', icon: 'search', shortcut: 'Mod+Shift+F', run: () => this.panels.focusFilter() },
      { identifier: 'sidebar.reveal', title: 'Reveal in the sidebar', group: 'Sidebar', icon: 'target', available: savedRequest, run: () => void this.reveal() },
      { identifier: 'sidebar.clone', title: 'Clone the request', group: 'Sidebar', icon: 'copy', available: savedRequest, run: () => void this.actions.clone(focused()!.collectionIdentifier, focused()!.relativePath) },
      { identifier: 'sidebar.showInFinder', title: 'Show in Finder', group: 'Sidebar', icon: 'folderOpen', available: () => !!focused()?.collectionIdentifier, run: () => void this.collections.revealInFinder(focused()!.collectionIdentifier, focused()!.relativePath) },
      // View
      { identifier: 'view.sidebar', title: 'Show or hide the sidebar', group: 'View', icon: 'sidebar', shortcut: 'Mod+B', run: () => this.panels.toggleSidebar() },
      { identifier: 'view.console', title: 'Show or hide the console', group: 'View', icon: 'terminal', shortcut: 'Mod+J', run: () => (this.panels.toggleConsole(), this.console.markRead()) },
      { identifier: 'view.layout', title: 'Response beside or below', group: 'View', icon: 'columns', shortcut: 'Mod+Shift+J', run: () => this.panels.toggleLayout() },
      { identifier: 'view.zoomIn', title: 'Zoom in', group: 'View', icon: 'magnifyingPlus', shortcut: 'Mod+=', run: () => this.fontSize.increase() },
      { identifier: 'view.zoomOut', title: 'Zoom out', group: 'View', shortcut: 'Mod+-', run: () => this.fontSize.decrease() },
      { identifier: 'view.zoomReset', title: 'Reset the zoom', group: 'View', shortcut: 'Mod+0', run: () => this.fontSize.reset() },
      { identifier: 'view.theme', title: 'Switch theme (light, dark, system)', group: 'View', icon: 'moon', run: () => this.themes.cyclePreference() },
      // Application
      { identifier: 'palette.open', title: 'Command palette', group: 'Application', icon: 'command', shortcut: 'Mod+K', run: () => (this.panels.paletteOpen() ? this.panels.paletteOpen.set(false) : this.panels.openPalette()) },
      { identifier: 'settings.open', title: 'Settings', group: 'Application', icon: 'settings', shortcut: 'Mod+,', run: () => this.panels.openSettings(this.panels.settingsSection()) },
      { identifier: 'import.open', title: 'Import', group: 'Application', icon: 'download', shortcut: 'Mod+O', run: () => this.panels.openImport() },
      { identifier: 'cookies.open', title: 'Cookies', group: 'Application', icon: 'cookie', shortcut: 'Mod+Shift+K', run: () => this.panels.cookiesOpen.set(true) },
      { identifier: 'collection.new', title: 'New collection', group: 'Application', icon: 'stack', run: () => this.panels.newCollectionOpen.set(true) },
      { identifier: 'collection.open', title: 'Open a collection', group: 'Application', icon: 'folderOpen', run: () => void this.collections.openFolder() },
      { identifier: 'collection.close', title: 'Close the collection', group: 'Application', icon: 'close', available: () => !!collection(), run: () => void this.actions.closeCollection(collection()) },
      { identifier: 'collection.newFolder', title: 'New folder', group: 'Application', icon: 'folderPlus', available: () => !!collection(), run: () => void this.actions.newFolder(collection(), this.folderOf()) },
      { identifier: 'collection.reload', title: 'Reload the collections', group: 'Application', icon: 'refresh', run: () => void ApplicationService.CheckForChanges().then(() => this.collections.load()) },
      { identifier: 'app.dataFolder', title: 'Open the data folder', group: 'Application', icon: 'folderOpen', run: () => void ApplicationService.RevealDataFolder() },
      { identifier: 'app.clearCookies', title: 'Clear the cookies', group: 'Application', icon: 'broom', run: () => void this.clearCookies() },
      { identifier: 'updates.check', title: 'Check for updates', group: 'Application', icon: 'downloadSimple', run: () => void this.updates.check() },
      { identifier: 'app.clearHistory', title: 'Clear the history', group: 'Application', icon: 'broom', run: () => void this.clearHistory() },
      // Environments
      { identifier: 'environments.edit', title: 'Edit the environments', group: 'Environments', icon: 'globe', shortcut: 'Mod+E', run: () => this.environments.openDialog() },
      { identifier: 'environments.switch', title: 'Switch the environment', group: 'Environments', icon: 'globe', shortcut: 'Mod+Shift+E', run: () => this.panels.openPalette('environments') },
      { identifier: 'variables.show', title: 'Show the variables', group: 'Environments', icon: 'variable', run: () => this.panels.variablesOpen.set(true) },
      { identifier: 'variables.clearRuntime', title: 'Clear the runtime variables', group: 'Environments', icon: 'broom', run: () => void Variables.ClearRuntime(collection()).then(() => this.toasts.show('The runtime variables are cleared.', 'success')) },
      // Auth
      { identifier: 'auth.newToken', title: 'Get a new token', group: 'Auth', icon: 'key', available: () => focused()?.draft?.auth.mode === 'oauth2', run: () => void this.newToken() },
      { identifier: 'auth.clearToken', title: 'Clear the token', group: 'Auth', icon: 'key', available: () => focused()?.draft?.auth.mode === 'oauth2', run: () => void OAuth.Clear(focused()!.collectionIdentifier, focused()!.draft!.auth.oauth2?.tokenIdentifier || 'credentials') },
      { identifier: 'graphql.loadSchema', title: 'Load the GraphQL schema', group: 'GraphQL', icon: 'graph', available: () => focused()?.draft?.type === 'graphql', run: () => void this.loadSchema() },
      // Runner
      { identifier: 'runner.run', title: 'Run the collection or folder', group: 'Runner', icon: 'play', shortcut: 'Mod+Shift+R', available: () => !!collection(), run: () => this.actions.run(collection(), this.folderOf()) },
    ];
    this.registry.register(...commands);
    window.addEventListener('focus', () => void ApplicationService.SetWindowFocused(true));
    window.addEventListener('blur', () => void ApplicationService.SetWindowFocused(false));
  }

  /** The folder of the focused tab, for "new" and "run". */
  private folderOf(): string {
    const tab = this.tabs.focused();
    if (!tab) return '';
    if (tab.kind === 'folder' || tab.kind === 'runner') return tab.relativePath;
    if (tab.kind === 'request') return tab.relativePath.includes('/') ? tab.relativePath.slice(0, tab.relativePath.lastIndexOf('/')) : '';
    return '';
  }

  private async save(): Promise<void> {
    const tab = this.tabs.focused();
    if (!tab) return;
    if (tab.kind === 'request') await this.tabs.save(tab.identifier);
    else if (tab.kind === 'scratch' || tab.kind === 'history') this.panels.saveTarget.set({ tabIdentifier: tab.identifier });
  }

  private async copyCurl(): Promise<void> {
    const tab = this.tabs.focused();
    if (!tab?.draft) return;
    const resolved = await Sending.Resolved({ tabIdentifier: tab.identifier, collectionIdentifier: tab.kind === 'request' ? tab.collectionIdentifier : '', relativePath: tab.kind === 'request' ? tab.relativePath : '', request: tab.draft }, { fillVariables: true, showSecrets: false });
    await copyText(curlCommand(resolved));
    this.toasts.show('Copied as cURL. Secrets stay as {{placeholders}}.', 'success');
  }

  private async saveResponse(): Promise<void> {
    const tab = this.tabs.focused();
    const result = tab ? this.sends.state(tab.identifier).result : undefined;
    if (!result) return;
    const path = await Sending.SaveBody(result.identifier, 'response');
    if (path) this.toasts.show(`Saved to ${path}`, 'success');
  }

  private async fromClipboard(): Promise<void> {
    try {
      const text = await navigator.clipboard.readText();
      if (!/^\s*curl\s/i.test(text)) {
        this.toasts.show('The clipboard holds no cURL command.', 'warning');
        return;
      }
      await this.tabs.openScratch(normalizeRequest(await Importing.ParseCurl(text.trim())));
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  private async reveal(): Promise<void> {
    const tab = this.tabs.focused();
    if (!tab?.collectionIdentifier) return;
    this.panels.setSidebarView('collections');
    await this.collections.reveal(tab.collectionIdentifier, tab.relativePath);
  }

  private async clearCookies(): Promise<void> {
    if (await this.confirmation.ask({ title: 'Clear the cookies?', message: 'Every cookie of the jar is deleted.', confirmLabel: 'Clear', tone: 'danger' })) {
      await Cookies.Clear();
      this.toasts.show('The cookies are cleared.', 'success');
    }
  }

  private async clearHistory(): Promise<void> {
    if (await this.confirmation.ask({ title: 'Clear the history?', message: 'Every send and its response is deleted. Runs keep theirs.', confirmLabel: 'Clear', tone: 'danger' })) {
      await History.Clear();
      this.toasts.show('The history is cleared.', 'success');
    }
  }

  private async newToken(): Promise<void> {
    const tab = this.tabs.focused();
    if (!tab?.draft) return;
    try {
      await Sending.FetchToken(tab.collectionIdentifier, tab.relativePath, tab.draft.auth);
      this.toasts.show('A new token is cached.', 'success');
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  private async loadSchema(): Promise<void> {
    const tab = this.tabs.focused();
    if (!tab?.draft) return;
    try {
      await GraphQL.Introspect(tab.collectionIdentifier, tab.relativePath, tab.draft.url, JSON.stringify(tab.draft));
      this.toasts.show('The schema is loaded. Reopen the Query tab to use it.', 'success');
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }
}
