import { Component, inject } from '@angular/core';
import type { Summary } from '@backend/features/collections';
import { CollectionsStore } from '@core/collections/collections-store';
import { initialsOf } from '@core/collections/initials';
import { ContextMenuStore } from '@core/dialogs/context-menu-store';
import { TabsStore } from '@core/tabs/tabs-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { IconButton } from '@shared/icon-button';
import { CollectionActions } from './collection-actions';

/**
 * What stays of the sidebar when it is hidden: a button that brings it back
 * and a badge for each collection, which opens the sidebar on it.
 */
@Component({
  selector: 'app-sidebar-rail',
  imports: [IconButton],
  template: `
    <app-icon-button icon="sidebar" label="Show the sidebar (Cmd+B)" (pressed)="panels.toggleSidebar()" />
    <div class="collections">
      @for (collection of collections.collections(); track collection.identifier) {
        <button
          type="button"
          class="badge"
          [class.current]="collection.identifier === tabs.focused()?.collectionIdentifier"
          [class.missing]="collection.missing"
          [title]="collection.missing ? collection.name + ' (the folder is missing)' : collection.name"
          [attr.aria-label]="collection.name"
          (click)="pick($event, collection)"
          (contextmenu)="menus.openAt($event, actions.collectionMenu(collection.identifier))"
        >
          {{ initials(collection.name) }}
        </button>
      }
    </div>
    <app-icon-button icon="plus" label="Add" (pressed)="menus.openBelow($event, actions.addMenu())" />
    <span class="spacer"></span>
    <app-icon-button icon="history" label="History" (pressed)="panels.setSidebarView('history')" />
  `,
  styles: `
    :host {
      display: flex;
      flex: 1;
      flex-direction: column;
      align-items: center;
      gap: var(--space-3);
      min-height: 0;
      padding: 11px 0 var(--space-4);
    }
    .collections {
      display: flex;
      flex-direction: column;
      align-items: center;
      gap: var(--space-3);
      width: 100%;
      min-height: 0;
      padding: 2px 0;
      overflow-y: auto;
      scrollbar-width: none;
    }
    .badge {
      flex: none;
      width: 32px;
      height: 32px;
      padding: 0;
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: var(--color-background);
      color: var(--color-text-muted);
      font-size: var(--text-sm);
      font-weight: 600;
      cursor: pointer;
    }
    .badge:hover {
      border-color: var(--color-border-strong);
      color: var(--color-text-strong);
    }
    .badge.current {
      border-color: var(--color-accent);
      color: var(--color-accent);
    }
    .badge.missing {
      border-style: dashed;
      color: var(--color-warning);
    }
  `,
})
export class SidebarRail {
  protected readonly panels = inject(PanelsStore);
  protected readonly collections = inject(CollectionsStore);
  protected readonly tabs = inject(TabsStore);
  protected readonly menus = inject(ContextMenuStore);
  protected readonly actions = inject(CollectionActions);
  protected readonly initials = initialsOf;

  protected pick(event: MouseEvent, collection: Summary): void {
    if (collection.missing) this.menus.openBelow(event, this.actions.collectionMenu(collection.identifier));
    else void this.actions.show(collection.identifier);
  }
}
