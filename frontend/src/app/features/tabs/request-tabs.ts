import { Component, inject, signal } from '@angular/core';
import { TabsStore, type WorkspaceTab } from '@core/tabs/tabs-store';
import { ContextMenuStore } from '@core/dialogs/context-menu-store';
import { CollectionsStore } from '@core/collections/collections-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { ToastStore } from '@core/notifications/toast-store';
import { SendStore } from '@core/sending/send-store';
import { Icon, type IconName } from '@shared/icon';
import { IconButton } from '@shared/icon-button';
import { MethodBadge } from '@shared/method-badge';
import { copyText } from '@shared/clipboard';

/** The open tabs, shared across collections. */
@Component({
  selector: 'app-request-tabs',
  imports: [Icon, IconButton, MethodBadge],
  template: `
    <div class="strip" role="tablist">
      @for (tab of tabs.tabs(); track tab.identifier) {
        <div
          class="tab"
          role="tab"
          draggable="true"
          [attr.aria-selected]="tab.identifier === tabs.focusedIdentifier()"
          [class.preview]="tab.preview"
          [class.drop-before]="dropTarget() === tab.identifier"
          (click)="tabs.focus(tab.identifier)"
          (dblclick)="tabs.makePermanent(tab.identifier)"
          (auxclick)="middle($event, tab)"
          (contextmenu)="menu($event, tab)"
          (dragstart)="dragged.set(tab.identifier)"
          (dragover)="dragOver($event, tab.identifier)"
          (drop)="drop($event, tab.identifier)"
          (dragend)="dragged.set(''); dropTarget.set('')"
          [title]="tooltip(tab)"
        >
          @if (icon(tab); as icon) {
            <app-icon class="kind" [name]="icon" [size]="14" />
          } @else if (tab.draft) {
            <app-method-badge [method]="tab.draft.method" [type]="tab.draft.type" />
          }
          <span class="title">{{ tabs.title(tab) }}</span>
          @if (sends.state(tab.identifier).sending) {
            <span class="spinner"></span>
          }
          <span class="end">
            @if (tabs.isDirty(tab)) {
              <span class="dirty"></span>
            }
            <app-icon-button class="close" icon="close" [size]="12" label="Close the tab (Cmd+W)" (pressed)="close($event, tab)" />
          </span>
        </div>
      }
      <app-icon-button class="new" icon="plus" label="New scratch tab (Cmd+T)" (pressed)="tabs.openScratch()" />
    </div>
    @if (tabs.tabs().length > 6) {
      <app-icon-button class="overflow" icon="chevronDown" label="Every tab" (pressed)="list($event)" />
    }
  `,
  styles: `
    :host {
      display: flex;
      align-items: center;
      min-width: 0;
      height: 48px;
    }
    .strip {
      display: flex;
      flex: 1;
      align-items: center;
      gap: var(--space-2);
      min-width: 0;
      overflow-x: auto;
    }
    .tab {
      display: flex;
      flex: 0 1 220px;
      align-items: center;
      gap: var(--space-3);
      min-width: 110px;
      height: 36px;
      padding: 0 var(--space-3) 0 var(--space-5);
      border: 1px solid transparent;
      border-radius: var(--radius-md);
      color: var(--color-text-muted);
      font-size: var(--text-md);
      cursor: default;
    }
    .tab:hover {
      background: var(--color-hover);
    }
    .tab[aria-selected='true'] {
      border-color: var(--color-border);
      background: var(--color-background);
      color: var(--color-text-strong);
    }
    .tab.preview .title {
      font-style: italic;
    }
    .tab.drop-before {
      box-shadow: inset 2px 0 0 var(--color-accent);
    }
    .kind {
      color: var(--color-text-subtle);
    }
    .title {
      flex: 1;
      min-width: 0;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
    }
    .end {
      position: relative;
      display: inline-flex;
      align-items: center;
      justify-content: center;
      width: 22px;
      height: 22px;
    }
    .dirty {
      width: 8px;
      height: 8px;
      border-radius: 50%;
      background: var(--color-warning);
    }
    .end:has(.dirty) .close {
      position: absolute;
      opacity: 0;
    }
    .tab:hover .end:has(.dirty) .close {
      opacity: 1;
    }
    .tab:hover .dirty {
      display: none;
    }
    .close {
      opacity: 0.6;
    }
    .spinner {
      width: 10px;
      height: 10px;
      border: 2px solid var(--color-accent-soft);
      border-top-color: var(--color-accent);
      border-radius: 50%;
      animation: spin 0.8s linear infinite;
    }
    @keyframes spin {
      to {
        transform: rotate(360deg);
      }
    }
    .new {
      flex: none;
    }
  `,
})
export class RequestTabs {
  protected readonly tabs = inject(TabsStore);
  protected readonly sends = inject(SendStore);
  private readonly menus = inject(ContextMenuStore);
  private readonly collections = inject(CollectionsStore);
  private readonly panels = inject(PanelsStore);
  private readonly toasts = inject(ToastStore);
  protected readonly dragged = signal('');
  protected readonly dropTarget = signal('');

  protected icon(tab: WorkspaceTab): IconName | undefined {
    switch (tab.kind) {
      case 'collection':
        return 'stack';
      case 'folder':
        return 'folder';
      case 'runner':
        return 'play';
    }
    return undefined;
  }

  protected tooltip(tab: WorkspaceTab): string {
    if (tab.kind === 'request') return `${this.collections.name(tab.collectionIdentifier)} / ${tab.relativePath}`;
    if (tab.kind === 'scratch') return 'A scratch request, in no collection';
    if (tab.kind === 'history') return 'From the history';
    return this.tabs.title(tab);
  }

  protected close(event: MouseEvent, tab: WorkspaceTab): void {
    event.stopPropagation();
    void this.tabs.close(tab.identifier);
  }

  protected middle(event: MouseEvent, tab: WorkspaceTab): void {
    if (event.button === 1) {
      event.preventDefault();
      void this.tabs.close(tab.identifier);
    }
  }

  protected dragOver(event: DragEvent, identifier: string): void {
    if (!this.dragged() || this.dragged() === identifier) return;
    event.preventDefault();
    this.dropTarget.set(identifier);
  }

  protected drop(event: DragEvent, identifier: string): void {
    event.preventDefault();
    const dragged = this.dragged();
    this.dragged.set('');
    this.dropTarget.set('');
    if (!dragged || dragged === identifier) return;
    const order = this.tabs.tabs().map((tab) => tab.identifier).filter((entry) => entry !== dragged);
    order.splice(order.indexOf(identifier), 0, dragged);
    this.tabs.reorder(order);
  }

  protected menu(event: MouseEvent, tab: WorkspaceTab): void {
    this.menus.openAt(event, [
      { label: 'Close', hint: '⌘W', run: () => void this.tabs.close(tab.identifier) },
      { label: 'Close the others', run: () => void this.tabs.closeOthers(tab.identifier) },
      { label: 'Close to the right', run: () => void this.tabs.closeToTheRight(tab.identifier) },
      { label: 'Close the saved ones', run: () => void this.tabs.closeSaved() },
      {},
      {
        label: 'Reveal in the sidebar',
        icon: 'target',
        disabled: !tab.collectionIdentifier,
        run: () => {
          this.panels.setSidebarView('collections');
          void this.collections.reveal(tab.collectionIdentifier, tab.relativePath);
        },
      },
      { label: 'Clone', icon: 'copy', disabled: tab.kind !== 'request', run: () => void this.cloneTab(tab) },
      {
        label: 'Copy the URL',
        icon: 'link',
        disabled: !tab.draft,
        run: async () => {
          await copyText(tab.draft?.url ?? '');
          this.toasts.show('The URL is copied.', 'success');
        },
      },
    ]);
  }

  private async cloneTab(tab: WorkspaceTab): Promise<void> {
    const path = await this.collections.clone(tab.collectionIdentifier, tab.relativePath);
    if (path) await this.tabs.openRequest(tab.collectionIdentifier, path);
  }

  protected list(event: MouseEvent): void {
    this.menus.openBelow(
      event,
      this.tabs.tabs().map((tab) => ({ label: this.tabs.title(tab), icon: tab.identifier === this.tabs.focusedIdentifier() ? ('check' as const) : undefined, run: () => this.tabs.focus(tab.identifier) })),
      { searchPlaceholder: 'Search the tabs' },
    );
  }
}
