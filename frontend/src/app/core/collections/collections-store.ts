import { Injectable, inject, signal } from '@angular/core';
import { Service as Collections, type Summary } from '@backend/features/collections';
import { ApplicationService } from '@backend/app';
import { ItemKind, type CollectionsChangedEvent, type Item, type Request } from '@backend/domain';
import { onRuntimeEvent } from '@core/runtime/runtime-events';
import { ToastStore } from '@core/notifications/toast-store';
import { ConfirmationStore } from '@core/dialogs/confirmation-store';

/** A listener told when files of a collection change. */
export type ChangeListener = (event: CollectionsChangedEvent) => void;

/**
 * Holds the open collections and their trees. Trees load when a collection
 * is opened in the sidebar and reload when its files change on disk.
 */
@Injectable({ providedIn: 'root' })
export class CollectionsStore {
  private readonly toasts = inject(ToastStore);
  private readonly confirmation = inject(ConfirmationStore);

  readonly collections = signal<Summary[]>([]);
  readonly trees = signal<Record<string, Item>>({});
  readonly loaded = signal(false);
  private readonly listeners = new Set<ChangeListener>();

  constructor() {
    void this.load();
    onRuntimeEvent('collections:registry-changed', () => void this.load());
    onRuntimeEvent<CollectionsChangedEvent>('collections:changed', (event) => {
      void this.loadTree(event.collectionIdentifier);
      this.listeners.forEach((listener) => listener(event));
    });
  }

  /** Subscribes to file changes, as the tabs do. */
  onChange(listener: ChangeListener): () => void {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  }

  async load(): Promise<void> {
    const list = (await Collections.List()) ?? [];
    this.collections.set(list);
    this.loaded.set(true);
    await Promise.all(list.filter((collection) => !collection.missing).map((collection) => this.loadTree(collection.identifier)));
  }

  async loadTree(identifier: string): Promise<void> {
    try {
      const tree = await Collections.Tree(identifier);
      this.trees.update((trees) => ({ ...trees, [identifier]: tree }));
    } catch {
      // A missing collection has no tree; its row says why.
    }
  }

  summary(identifier: string): Summary | undefined {
    return this.collections().find((collection) => collection.identifier === identifier);
  }

  name(identifier: string): string {
    return this.summary(identifier)?.name ?? '';
  }

  /** Finds an item of a tree by path. */
  item(identifier: string, relativePath: string): Item | undefined {
    const root = this.trees()[identifier];
    return root ? findItem(root, relativePath) : undefined;
  }

  async toggleCollection(identifier: string): Promise<void> {
    const summary = this.summary(identifier);
    if (!summary) return;
    const expanded = !summary.expanded;
    this.collections.update((list) => list.map((item) => (item.identifier === identifier ? { ...item, expanded } : item)));
    await Collections.SetExpanded(identifier, expanded);
  }

  async setCollectionExpanded(identifier: string, expanded: boolean): Promise<void> {
    const summary = this.summary(identifier);
    if (!summary || summary.expanded === expanded) return;
    await this.toggleCollection(identifier);
  }

  async toggleFolder(identifier: string, relativePath: string, expanded?: boolean): Promise<void> {
    const root = this.trees()[identifier];
    const folder = root ? findItem(root, relativePath) : undefined;
    if (!folder) return;
    const next = expanded ?? !folder.expanded;
    this.trees.update((trees) => ({ ...trees, [identifier]: updateItem(trees[identifier], relativePath, { expanded: next }) }));
    await Collections.SetFolderExpanded(identifier, relativePath, next);
  }

  /** Opens the folders down to an item, for "Reveal in the sidebar". */
  async reveal(identifier: string, relativePath: string): Promise<void> {
    await this.setCollectionExpanded(identifier, true);
    const parts = relativePath.split('/');
    for (let index = 1; index < parts.length; index++) {
      await this.toggleFolder(identifier, parts.slice(0, index).join('/'), true);
    }
  }

  async create(name: string, parent: string): Promise<Summary | undefined> {
    try {
      const summary = await Collections.Create(name, parent);
      await this.load();
      return summary;
    } catch (error) {
      this.toasts.showFailure(error);
      return undefined;
    }
  }

  /** Asks for a folder and opens it as a collection. */
  async openFolder(): Promise<Summary | undefined> {
    const folder = await ApplicationService.ChooseFolder('Open a collection folder', '');
    if (!folder) return undefined;
    return this.open(folder);
  }

  async open(folder: string): Promise<Summary | undefined> {
    try {
      const summary = await Collections.Open(folder);
      await this.load();
      return summary;
    } catch (error) {
      this.toasts.showFailure(error);
      return undefined;
    }
  }

  async close(identifier: string): Promise<void> {
    await Collections.Close(identifier);
    await this.load();
  }

  async locate(identifier: string): Promise<void> {
    const folder = await ApplicationService.ChooseFolder('Locate the collection folder', '');
    if (!folder) return;
    try {
      await Collections.Locate(identifier, folder);
      await this.load();
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  async deleteFromDisk(identifier: string): Promise<boolean> {
    const summary = this.summary(identifier);
    if (!summary) return false;
    const first = await this.confirmation.ask({
      title: `Delete ${summary.name}?`,
      message: `The folder ${summary.path} and its ${summary.requestCount} requests are moved to the Trash.`,
      confirmLabel: 'Move to the Trash',
      tone: 'danger',
    });
    if (!first) return false;
    const second = await this.confirmation.ask({
      title: 'Are you sure?',
      message: `Other apps that use ${summary.path} lose it too. It stays in the Trash until you empty it.`,
      confirmLabel: 'Delete the collection',
      tone: 'danger',
    });
    if (!second) return false;
    try {
      await Collections.Delete(identifier);
      await this.load();
      return true;
    } catch (error) {
      this.toasts.showFailure(error);
      return false;
    }
  }

  async reorderCollections(identifiers: string[]): Promise<void> {
    this.collections.update((list) => identifiers.map((identifier) => list.find((item) => item.identifier === identifier)!).filter(Boolean));
    await Collections.Reorder(identifiers);
  }

  async createRequest(identifier: string, folderPath: string, request: Request): Promise<string | undefined> {
    try {
      const path = await Collections.CreateRequest(identifier, folderPath, request);
      if (folderPath) await this.toggleFolder(identifier, folderPath, true);
      await this.setCollectionExpanded(identifier, true);
      await this.loadTree(identifier);
      return path;
    } catch (error) {
      this.toasts.showFailure(error);
      return undefined;
    }
  }

  async createFolder(identifier: string, parentPath: string, name: string): Promise<string | undefined> {
    try {
      const path = await Collections.CreateFolder(identifier, parentPath, name);
      await this.setCollectionExpanded(identifier, true);
      await this.loadTree(identifier);
      return path;
    } catch (error) {
      this.toasts.showFailure(error);
      return undefined;
    }
  }

  async rename(identifier: string, relativePath: string, name: string): Promise<string | undefined> {
    try {
      const path = await Collections.Rename(identifier, relativePath, name);
      await this.loadTree(identifier);
      return path;
    } catch (error) {
      this.toasts.showFailure(error);
      return undefined;
    }
  }

  async clone(identifier: string, relativePath: string): Promise<string | undefined> {
    try {
      const path = await Collections.Clone(identifier, relativePath);
      await this.loadTree(identifier);
      return path;
    } catch (error) {
      this.toasts.showFailure(error);
      return undefined;
    }
  }

  async trash(identifier: string, relativePath: string): Promise<boolean> {
    const item = this.item(identifier, relativePath);
    const kind = item?.kind === ItemKind.ItemFolder ? 'folder' : 'request';
    const confirmed = await this.confirmation.ask({
      title: `Delete the ${kind} ${item?.name ?? relativePath}?`,
      message: item?.kind === ItemKind.ItemFolder ? 'The folder and everything in it are moved to the Trash.' : 'The file is moved to the Trash.',
      confirmLabel: 'Move to the Trash',
      tone: 'danger',
    });
    if (!confirmed) return false;
    try {
      await Collections.Trash(identifier, relativePath);
      await this.loadTree(identifier);
      return true;
    } catch (error) {
      this.toasts.showFailure(error);
      return false;
    }
  }

  async move(identifier: string, relativePath: string, targetIdentifier: string, targetFolder: string): Promise<string | undefined> {
    if (targetIdentifier !== identifier) {
      const confirmed = await this.confirmation.ask({
        title: `Move to ${this.name(targetIdentifier)}?`,
        message: 'Auth, headers and variables inherited from this collection do not move with it.',
        confirmLabel: 'Move',
        tone: 'primary',
      });
      if (!confirmed) return undefined;
    }
    try {
      const path = await Collections.Move(identifier, relativePath, targetIdentifier, targetFolder);
      await this.loadTree(identifier);
      if (targetIdentifier !== identifier) await this.loadTree(targetIdentifier);
      return path;
    } catch (error) {
      this.toasts.showFailure(error);
      return undefined;
    }
  }

  async reorderItems(identifier: string, folderPath: string, relativePaths: string[]): Promise<void> {
    try {
      await Collections.ReorderItems(identifier, folderPath, relativePaths);
      await this.loadTree(identifier);
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  async setScriptsAllowed(identifier: string, allowed: boolean): Promise<void> {
    await Collections.SetScriptsAllowed(identifier, allowed);
  }

  async revealInFinder(identifier: string, relativePath = ''): Promise<void> {
    await Collections.RevealInFinder(identifier, relativePath);
  }
}

/** Finds an item by its relative path. */
export function findItem(item: Item, relativePath: string): Item | undefined {
  if (item.relativePath === relativePath) return item;
  for (const child of item.children ?? []) {
    if (child.relativePath === relativePath) return child;
    if (child.kind === ItemKind.ItemFolder && relativePath.startsWith(child.relativePath + '/')) {
      return findItem(child, relativePath);
    }
  }
  return undefined;
}

function updateItem(root: Item, relativePath: string, change: Partial<Item>): Item {
  if (root.relativePath === relativePath) return { ...root, ...change };
  return {
    ...root,
    children: (root.children ?? []).map((child) =>
      child.relativePath === relativePath || relativePath.startsWith(child.relativePath + '/') ? updateItem(child, relativePath, change) : child,
    ),
  };
}

/** Counts the requests under an item. */
export function countRequests(item: Item): number {
  return (item.children ?? []).reduce((total, child) => total + (child.kind === ItemKind.ItemRequest ? 1 : countRequests(child)), 0);
}

/** The parent folder of a relative path, "" at the root. */
export function parentOf(relativePath: string): string {
  const index = relativePath.lastIndexOf('/');
  return index < 0 ? '' : relativePath.slice(0, index);
}
