import { afterRenderEffect, Component, ElementRef, computed, inject, signal } from '@angular/core';
import { CollectionsStore, parentOf } from '@core/collections/collections-store';
import { treeRows, type TreeRow } from '@core/collections/tree-rows';
import { TabsStore } from '@core/tabs/tabs-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { ContextMenuStore } from '@core/dialogs/context-menu-store';
import { Icon } from '@shared/icon';
import { MethodBadge } from '@shared/method-badge';
import { EmptyState } from '@shared/empty-state';
import { CollectionActions } from './collection-actions';

/** How long a request to show a row still applies to a tree that opens. */
const TREE_REQUEST_LIFETIME_MILLISECONDS = 2000;

/** The collections, their folders and requests, as one tree. */
@Component({
  selector: 'app-collection-tree',
  imports: [Icon, MethodBadge, EmptyState],
  host: { '(keydown)': 'keydown($event)' },
  template: `
    @if (!rows().length && collections.loaded()) {
      @if (panels.sidebarFilter()) {
        <app-empty-state icon="search" title="Nothing matches" description="No request has this name, URL or method." />
      } @else {
        <app-empty-state icon="stack" title="No collections yet" description="A collection is a folder on this computer. Each request is one small text file in it." />
        <div class="empty-actions">
          <button class="button small" type="button" (click)="panels.newCollectionOpen.set(true)">New collection</button>
          <button class="button small" type="button" (click)="collections.openFolder()">Open a folder</button>
        </div>
      }
    }
    <div class="rows" role="tree" tabindex="0" aria-label="Collections">
      @for (row of rows(); track row.key) {
        <div
          class="row"
          [attr.data-key]="row.key"
          role="treeitem"
          [attr.aria-expanded]="row.kind === 'request' ? null : row.expanded"
          [class]="row.kind"
          [class.selected]="row.key === selectedKey()"
          [class.focused]="row.key === cursorKey()"
          [class.drop-inside]="dropKey() === row.key && dropMode() === 'inside'"
          [class.drop-before]="dropKey() === row.key && dropMode() === 'before'"
          [class.dimmed]="row.unsupported"
          [style.padding-left.px]="12 + row.depth * 16"
          [attr.draggable]="row.kind !== 'collection' || true"
          (click)="click(row, $event)"
          (dblclick)="doubleClick(row)"
          (contextmenu)="menu($event, row)"
          (dragstart)="dragStart($event, row)"
          (dragover)="dragOver($event, row)"
          (dragleave)="dropKey.set('')"
          (drop)="drop($event, row)"
          (dragend)="dragged.set(undefined)"
        >
          @switch (row.kind) {
            @case ('collection') {
              <app-icon class="caret" [name]="row.expanded ? 'chevronDown' : 'chevronRight'" [size]="12" />
              <app-icon class="kind" name="stack" [size]="16" />
            }
            @case ('folder') {
              <app-icon class="caret" [name]="row.expanded ? 'chevronDown' : 'chevronRight'" [size]="12" />
              <app-icon class="kind" [name]="row.expanded ? 'folderOpen' : 'folder'" [size]="15" />
            }
            @default {
              <app-method-badge class="badge" [method]="row.method" [type]="row.type" [width]="40" />
            }
          }
          @if (renaming() === row.key) {
            <input class="rename" [value]="row.name" (keydown.enter)="finishRename(row, $any($event.target).value)" (keydown.escape)="renaming.set('')" (blur)="finishRename(row, $any($event.target).value)" (click)="$event.stopPropagation()" />
          } @else {
            <span class="name" [class.italic]="row.unsupported" [title]="row.name">{{ row.name }}</span>
          }
          @if (row.missing || row.broken) {
            <app-icon class="warning" name="warning" [size]="14" [attr.title]="row.missing ? 'The folder is missing' : 'A file could not be read'" />
          } @else if (row.kind === 'collection' && !row.expanded) {
            <span class="count">{{ row.count }}</span>
          }
          @if (row.unsupported) {
            <span class="count">not supported yet</span>
          }
        </div>
      }
    </div>
  `,
  styles: `
    :host {
      display: block;
      outline: none;
    }
    .rows {
      outline: none;
      padding-bottom: var(--space-8);
    }
    .row {
      display: flex;
      align-items: center;
      gap: var(--space-3);
      height: 34px;
      margin: 0 var(--space-3);
      padding-right: var(--space-4);
      border-radius: var(--radius-md);
      color: var(--color-text);
      font-size: var(--text-md);
      cursor: default;
    }
    .row:hover {
      background: var(--color-hover);
    }
    .row.selected {
      background: var(--color-selection);
      color: var(--color-text-strong);
    }
    .row.focused {
      box-shadow: inset 0 0 0 1px var(--color-accent-soft);
    }
    .row.collection {
      color: var(--color-text-strong);
      font-weight: 600;
    }
    /* The name of a collection stays in view over its many requests. */
    .row.collection {
      position: sticky;
      top: 0;
      z-index: 1;
      background: var(--color-window);
    }
    .row.collection:hover {
      background: linear-gradient(var(--color-hover), var(--color-hover)), var(--color-window);
    }
    .row.collection.selected {
      background: linear-gradient(var(--color-selection), var(--color-selection)), var(--color-window);
    }
    .row.drop-inside {
      box-shadow: inset 0 0 0 2px var(--color-accent);
    }
    .row.drop-before {
      box-shadow: inset 0 2px 0 var(--color-accent);
    }
    .row.dimmed {
      opacity: 0.6;
    }
    .caret,
    .kind {
      color: var(--color-text-subtle);
    }
    .badge {
      margin-left: 4px;
    }
    .name {
      flex: 1;
      min-width: 0;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
    }
    .name.italic {
      font-style: italic;
    }
    .count {
      color: var(--color-text-subtle);
      font-size: var(--text-xs);
      font-weight: 400;
    }
    .warning {
      color: var(--color-warning);
    }
    .rename {
      flex: 1;
      min-width: 0;
      padding: 2px var(--space-3);
      border: 1px solid var(--color-accent);
      border-radius: var(--radius-sm);
      background: var(--color-field);
      font-size: var(--text-md);
    }
    .empty-actions {
      display: flex;
      justify-content: center;
      gap: var(--space-4);
    }
  `,
})
export class CollectionTree {
  protected readonly collections = inject(CollectionsStore);
  protected readonly panels = inject(PanelsStore);
  private readonly tabs = inject(TabsStore);
  private readonly menus = inject(ContextMenuStore);
  private readonly actions = inject(CollectionActions);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);

  protected readonly rows = computed(() => treeRows(this.collections.collections(), this.collections.trees(), this.panels.sidebarFilter()));
  protected readonly selectedKey = computed(() => {
    const tab = this.tabs.focused();
    if (!tab?.collectionIdentifier) return '';
    return tab.kind === 'collection' ? tab.collectionIdentifier : `${tab.collectionIdentifier}:${tab.relativePath}`;
  });
  protected readonly cursorKey = signal('');
  protected readonly renaming = signal('');
  protected readonly dragged = signal<TreeRow | undefined>(undefined);
  protected readonly dropKey = signal('');
  protected readonly dropMode = signal<'inside' | 'before'>('inside');

  constructor() {
    // Runs after the rows are drawn, also when the sidebar just opened.
    afterRenderEffect(() => {
      const request = this.panels.treeRequest();
      if (!request || Date.now() - request.at > TREE_REQUEST_LIFETIME_MILLISECONDS) return;
      this.cursorKey.set(request.key);
      this.host.nativeElement.querySelector(`[data-key="${CSS.escape(request.key)}"]`)?.scrollIntoView({ block: 'start' });
    });
    this.actions.renameInPlace = (collection, path) => {
      void this.collections.reveal(collection, path).then(() => this.renaming.set(`${collection}:${path}`));
    };
  }

  protected click(row: TreeRow, event?: MouseEvent): void {
    this.cursorKey.set(row.key);
    switch (row.kind) {
      case 'collection':
        if (row.missing) {
          // Nothing to expand: offer the ways out instead.
          if (event) this.menu(event, row);
          return;
        }
        void this.collections.toggleCollection(row.collectionIdentifier);
        return;
      case 'folder':
        void this.collections.toggleFolder(row.collectionIdentifier, row.relativePath);
        return;
      default:
        void this.tabs.openRequest(row.collectionIdentifier, row.relativePath, { preview: true });
    }
  }

  protected doubleClick(row: TreeRow): void {
    switch (row.kind) {
      case 'collection':
        if (!row.missing) this.tabs.openSettingsTab('collection', row.collectionIdentifier);
        return;
      case 'folder':
        this.tabs.openSettingsTab('folder', row.collectionIdentifier, row.relativePath);
        return;
      default:
        void this.tabs.openRequest(row.collectionIdentifier, row.relativePath, { preview: false });
    }
  }

  protected menu(event: MouseEvent, row: TreeRow): void {
    this.cursorKey.set(row.key);
    const items =
      row.kind === 'collection'
        ? this.actions.collectionMenu(row.collectionIdentifier)
        : row.kind === 'folder'
          ? this.actions.folderMenu(row.collectionIdentifier, row.relativePath)
          : this.actions.requestMenu(row.collectionIdentifier, row.relativePath);
    this.menus.openAt(event, items);
  }

  protected async finishRename(row: TreeRow, name: string): Promise<void> {
    if (this.renaming() !== row.key) return;
    this.renaming.set('');
    if (!name.trim() || name.trim() === row.name) return;
    await this.actions.rename(row.collectionIdentifier, row.relativePath, name.trim());
  }

  // ------------------------------------------------------------ drag and drop

  protected dragStart(event: DragEvent, row: TreeRow): void {
    if (row.kind === 'collection') {
      event.dataTransfer?.setData('application/x-rivet-collection', row.collectionIdentifier);
    }
    this.dragged.set(row);
    event.dataTransfer?.setData('text/plain', row.name);
    if (event.dataTransfer) event.dataTransfer.effectAllowed = 'move';
  }

  protected dragOver(event: DragEvent, row: TreeRow): void {
    const dragged = this.dragged();
    if (!dragged || dragged.key === row.key) return;
    if (dragged.kind === 'collection' && row.kind !== 'collection') return;
    if (dragged.kind !== 'collection' && dragged.collectionIdentifier === row.collectionIdentifier && row.relativePath.startsWith(dragged.relativePath + '/')) return;
    event.preventDefault();
    this.dropKey.set(row.key);
    this.dropMode.set(row.kind === 'request' || dragged.kind === 'collection' ? 'before' : 'inside');
  }

  protected async drop(event: DragEvent, row: TreeRow): Promise<void> {
    event.preventDefault();
    const dragged = this.dragged();
    this.dropKey.set('');
    this.dragged.set(undefined);
    if (!dragged || dragged.key === row.key) return;
    if (dragged.kind === 'collection') {
      const order = this.collections.collections().map((collection) => collection.identifier).filter((identifier) => identifier !== dragged.collectionIdentifier);
      order.splice(order.indexOf(row.collectionIdentifier), 0, dragged.collectionIdentifier);
      await this.collections.reorderCollections(order);
      return;
    }
    if (row.kind === 'request') {
      // Dropped on a request: placed before it, in its folder.
      const folder = parentOf(row.relativePath);
      let path = dragged.relativePath;
      if (dragged.collectionIdentifier !== row.collectionIdentifier || parentOf(dragged.relativePath) !== folder) {
        const moved = await this.collections.move(dragged.collectionIdentifier, dragged.relativePath, row.collectionIdentifier, folder);
        if (!moved) return;
        this.tabs.pathChanged(dragged.collectionIdentifier, dragged.relativePath, moved, row.collectionIdentifier);
        path = moved;
      }
      const siblings = this.siblings(row.collectionIdentifier, folder).filter((sibling) => sibling !== path);
      siblings.splice(siblings.indexOf(row.relativePath), 0, path);
      await this.collections.reorderItems(row.collectionIdentifier, folder, siblings);
      return;
    }
    const target = row.kind === 'collection' ? '' : row.relativePath;
    await this.actions.move(dragged.collectionIdentifier, dragged.relativePath, row.collectionIdentifier, target);
  }

  private siblings(collection: string, folder: string): string[] {
    const parent = folder ? this.collections.item(collection, folder) : this.collections.trees()[collection];
    return (parent?.children ?? []).map((child) => child.relativePath);
  }

  // ------------------------------------------------------------ keyboard

  protected keydown(event: KeyboardEvent): void {
    if ((event.target as HTMLElement).tagName === 'INPUT') return;
    const rows = this.rows();
    const index = rows.findIndex((row) => row.key === this.cursorKey());
    const row = rows[index];
    switch (event.key) {
      case 'ArrowDown':
        this.cursorKey.set(rows[Math.min(rows.length - 1, index + 1)]?.key ?? '');
        break;
      case 'ArrowUp':
        this.cursorKey.set(rows[Math.max(0, index - 1)]?.key ?? '');
        break;
      case 'ArrowRight':
        if (row && row.kind !== 'request' && !row.expanded) this.click(row);
        break;
      case 'ArrowLeft':
        if (row && row.kind !== 'request' && row.expanded) this.click(row);
        break;
      case 'Enter':
        if (row && row.kind !== 'collection') this.renaming.set(row.key);
        break;
      case ' ':
        if (row) this.click(row);
        break;
      case 'Backspace':
        if (row && row.kind !== 'collection' && (event.metaKey || event.ctrlKey)) void this.actions.trash(row.collectionIdentifier, row.relativePath);
        else return;
        break;
      case 'd':
        if (row && row.kind !== 'collection' && (event.metaKey || event.ctrlKey)) void this.actions.clone(row.collectionIdentifier, row.relativePath);
        else return;
        break;
      default:
        // Typing starts the filter.
        if (event.key.length === 1 && !event.metaKey && !event.ctrlKey && !event.altKey) {
          this.panels.sidebarFilter.update((filter) => filter + event.key);
          this.panels.focusFilter();
        }
        return;
    }
    event.preventDefault();
    this.host.nativeElement.querySelector<HTMLElement>('.row.focused')?.scrollIntoView({ block: 'nearest' });
  }
}
