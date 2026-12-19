import { Injectable, inject } from '@angular/core';
import { Service as Sending } from '@backend/features/sending';
import { Service as Exporting } from '@backend/features/exporting';
import { ItemKind } from '@backend/domain';
import { CollectionsStore, parentOf } from '@core/collections/collections-store';
import { TabsStore } from '@core/tabs/tabs-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { TextPromptStore } from '@core/dialogs/text-prompt-store';
import { ToastStore } from '@core/notifications/toast-store';
import { EnvironmentsStore } from '@core/environments/environments-store';
import { ContextMenuStore, type MenuItem } from '@core/dialogs/context-menu-store';
import { SendStore } from '@core/sending/send-store';
import { Service as CollectionsService } from '@backend/features/collections';
import { copyText } from '@shared/clipboard';
import { normalizeRequest } from '@core/requests/request-model';
import { curlCommand } from '@features/code/code-targets';

/**
 * What can be done to collections, folders and requests: the context menus
 * of the sidebar, and the commands of the palette.
 */
@Injectable({ providedIn: 'root' })
export class CollectionActions {
  private readonly collections = inject(CollectionsStore);
  private readonly tabs = inject(TabsStore);
  private readonly panels = inject(PanelsStore);
  private readonly prompts = inject(TextPromptStore);
  private readonly toasts = inject(ToastStore);
  private readonly environments = inject(EnvironmentsStore);
  private readonly menus = inject(ContextMenuStore);
  private readonly sends = inject(SendStore);

  /** Starts renaming a row in place; the tree sets this. */
  renameInPlace: (collection: string, path: string) => void = (collection, path) => void this.renameWithPrompt(collection, path);

  /** Shows a collection in the sidebar, opening both if needed. */
  async show(collection: string): Promise<void> {
    this.panels.sidebarFilter.set('');
    this.panels.setSidebarView('collections');
    await this.collections.setCollectionExpanded(collection, true);
    this.panels.showInTree(collection);
  }

  /** The menu of the "+" button: what can be added. */
  addMenu(): MenuItem[] {
    const collection = this.tabs.focused()?.collectionIdentifier || this.collections.collections()[0]?.identifier;
    const usable = !!collection && !this.collections.summary(collection)?.missing;
    return [
      { label: 'New request', icon: 'plus', hint: '⌘N', disabled: !usable, run: () => collection && this.newRequest(collection) },
      { label: 'New folder', icon: 'folderPlus', disabled: !usable, run: () => collection && void this.newFolder(collection) },
      { label: 'New environment', icon: 'globe', run: () => this.environments.openDialog(true) },
      { label: 'New collection', icon: 'stack', run: () => this.panels.newCollectionOpen.set(true) },
      { label: 'Open a collection folder', icon: 'folderOpen', run: () => void this.collections.openFolder() },
      { label: 'Import', icon: 'download', hint: '⌘O', run: () => this.panels.openImport() },
    ];
  }

  newRequest(collection: string, folder = ''): void {
    this.panels.newRequestTarget.set({ collectionIdentifier: collection, folderPath: folder });
  }

  async newFolder(collection: string, parent = ''): Promise<void> {
    const name = await this.prompts.ask({ title: 'New folder', label: 'Name', value: '', confirmLabel: 'Create' });
    if (!name) return;
    const path = await this.collections.createFolder(collection, parent, name);
    if (path && parent) await this.collections.toggleFolder(collection, parent, true);
  }

  async renameWithPrompt(collection: string, path: string): Promise<void> {
    const item = this.collections.item(collection, path);
    const name = await this.prompts.ask({ title: 'Rename', label: 'Name', value: item?.name ?? '', confirmLabel: 'Rename' });
    if (name) await this.rename(collection, path, name);
  }

  async rename(collection: string, path: string, name: string): Promise<void> {
    const newPath = await this.collections.rename(collection, path, name);
    if (newPath !== undefined) {
      this.tabs.pathChanged(collection, path, newPath);
      for (const tab of this.tabs.tabs().filter((candidate) => candidate.kind === 'request' && candidate.collectionIdentifier === collection && candidate.relativePath === newPath)) {
        if (tab.draft && !this.tabs.isDirty(tab)) this.tabs.patch(tab.identifier, (current) => ({ ...current, draft: current.draft ? { ...current.draft, name } : current.draft }));
      }
    }
  }

  async renameCollection(collection: string): Promise<void> {
    const name = await this.prompts.ask({ title: 'Rename the collection', label: 'Name', value: this.collections.name(collection), confirmLabel: 'Rename' });
    if (!name) return;
    try {
      const settings = await CollectionsService.ReadCollection(collection);
      await CollectionsService.SaveCollection(collection, { ...settings, name });
      await this.collections.load();
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  async clone(collection: string, path: string): Promise<void> {
    const newPath = await this.collections.clone(collection, path);
    if (newPath && this.collections.item(collection, newPath)?.kind !== ItemKind.ItemFolder) await this.tabs.openRequest(collection, newPath);
  }

  async trash(collection: string, path: string): Promise<void> {
    if (await this.collections.trash(collection, path)) {
      for (const tab of this.tabs.tabs().filter((candidate) => candidate.collectionIdentifier === collection && (candidate.relativePath === path || candidate.relativePath.startsWith(path + '/')))) {
        this.tabs.patch(tab.identifier, (current) => ({ ...current, deletedOnDisk: true }));
      }
    }
  }

  async copyAsCurl(collection: string, path: string): Promise<void> {
    try {
      const file = await CollectionsService.ReadRequest(collection, path);
      const resolved = await Sending.Resolved({ tabIdentifier: '', collectionIdentifier: collection, relativePath: path, request: normalizeRequest(file.request) }, { fillVariables: true, showSecrets: false });
      await copyText(curlCommand(resolved));
      this.toasts.show('Copied as cURL.', 'success');
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  async moveTo(collection: string, path: string): Promise<void> {
    const targets: MenuItem[] = [];
    for (const summary of this.collections.collections()) {
      targets.push({ label: summary.name, icon: 'stack', run: () => void this.move(collection, path, summary.identifier, '') });
      const walk = (items: { kind: string; relativePath: string; name: string; children: unknown }[], depth: number) => {
        for (const item of items) {
          if (item.kind !== ItemKind.ItemFolder || item.relativePath === path || item.relativePath.startsWith(path + '/')) continue;
          targets.push({ label: `${'  '.repeat(depth)}${item.name}`, icon: 'folder', run: () => void this.move(collection, path, summary.identifier, item.relativePath) });
          walk((item.children as typeof items) ?? [], depth + 1);
        }
      };
      walk((this.collections.trees()[summary.identifier]?.children ?? []) as never, 1);
    }
    const anchor = document.querySelector<HTMLElement>('app-sidebar .filter') ?? document.body;
    this.menus.openUnder(anchor, targets, { searchPlaceholder: 'Search the folders' });
  }

  async move(collection: string, path: string, targetCollection: string, targetFolder: string): Promise<void> {
    if (targetCollection === collection && parentOf(path) === targetFolder) return;
    const newPath = await this.collections.move(collection, path, targetCollection, targetFolder);
    if (newPath) this.tabs.pathChanged(collection, path, newPath, targetCollection);
  }

  run(collection: string, scope = ''): void {
    this.tabs.openSettingsTab('runner', collection, scope);
  }

  async exportCollection(collection: string): Promise<void> {
    try {
      const path = await Exporting.ZipCollection(collection);
      if (path) this.toasts.show(`Exported to ${path}`, 'success');
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  /** The context menu of a request row. */
  requestMenu(collection: string, path: string): MenuItem[] {
    return [
      { label: 'Open in a new tab', icon: 'external', run: () => void this.tabs.openRequest(collection, path, { preview: false }) },
      { label: 'Run', icon: 'play', run: () => void this.runOne(collection, path) },
      {},
      { label: 'Rename', icon: 'edit', hint: '↵', run: () => this.renameInPlace(collection, path) },
      { label: 'Clone', icon: 'copy', hint: '⌘D', run: () => void this.clone(collection, path) },
      { label: 'Copy as cURL', icon: 'terminal', run: () => void this.copyAsCurl(collection, path) },
      { label: 'Generate code', icon: 'code', run: () => void this.generateCode(collection, path) },
      { label: 'Move to…', icon: 'right', run: () => void this.moveTo(collection, path) },
      { label: 'Show in Finder', icon: 'folderOpen', run: () => void this.collections.revealInFinder(collection, path) },
      {},
      { label: 'Delete', icon: 'trash', tone: 'danger', hint: '⌘⌫', run: () => void this.trash(collection, path) },
    ];
  }

  /** The context menu of a folder row. */
  folderMenu(collection: string, path: string): MenuItem[] {
    return [
      { label: 'New request', icon: 'plus', run: () => this.newRequest(collection, path) },
      { label: 'New folder', icon: 'folderPlus', run: () => void this.newFolder(collection, path) },
      { label: 'Run the folder', icon: 'play', run: () => this.run(collection, path) },
      { label: 'Settings', icon: 'sliders', run: () => this.tabs.openSettingsTab('folder', collection, path) },
      {},
      { label: 'Rename', icon: 'edit', run: () => this.renameInPlace(collection, path) },
      { label: 'Clone', icon: 'copy', run: () => void this.clone(collection, path) },
      { label: 'Move to…', icon: 'right', run: () => void this.moveTo(collection, path) },
      { label: 'Show in Finder', icon: 'folderOpen', run: () => void this.collections.revealInFinder(collection, path) },
      {},
      { label: 'Delete', icon: 'trash', tone: 'danger', run: () => void this.trash(collection, path) },
    ];
  }

  /** The context menu of a collection row. */
  collectionMenu(collection: string): MenuItem[] {
    const summary = this.collections.summary(collection);
    if (summary?.missing) {
      return [
        { label: 'Locate…', icon: 'search', run: () => void this.collections.locate(collection) },
        { label: 'Remove from the sidebar', icon: 'close', run: () => void this.collections.close(collection) },
      ];
    }
    return [
      { label: 'New request', icon: 'plus', run: () => this.newRequest(collection) },
      { label: 'New folder', icon: 'folderPlus', run: () => void this.newFolder(collection) },
      { label: 'Run', icon: 'play', run: () => this.run(collection) },
      { label: 'Settings', icon: 'sliders', run: () => this.tabs.openSettingsTab('collection', collection) },
      {},
      { label: 'Rename', icon: 'edit', run: () => void this.renameCollection(collection) },
      { label: 'Export as a zip', icon: 'export', run: () => void this.exportCollection(collection) },
      { label: 'Show in Finder', icon: 'folderOpen', run: () => void this.collections.revealInFinder(collection) },
      {},
      { label: 'Close the collection', icon: 'close', run: () => void this.closeCollection(collection) },
      { label: 'Delete from disk', icon: 'trash', tone: 'danger', run: () => void this.collections.deleteFromDisk(collection) },
    ];
  }

  async closeCollection(collection: string): Promise<void> {
    for (const tab of this.tabs.tabs().filter((candidate) => candidate.collectionIdentifier === collection)) {
      if (!(await this.tabs.close(tab.identifier))) return;
    }
    await this.collections.close(collection);
  }

  private async runOne(collection: string, path: string): Promise<void> {
    const tab = await this.tabs.openRequest(collection, path, { preview: false });
    await this.sends.sendOrCancel(this.tabs.find(tab.identifier));
  }

  private async generateCode(collection: string, path: string): Promise<void> {
    const tab = await this.tabs.openRequest(collection, path, { preview: false });
    this.panels.codeTarget.set({ tabIdentifier: tab.identifier });
  }
}
