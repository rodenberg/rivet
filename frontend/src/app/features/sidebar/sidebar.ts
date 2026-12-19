import { Component, ElementRef, effect, inject, viewChild } from '@angular/core';
import { PanelsStore, type SidebarView } from '@core/workspace/panels-store';
import { HistoryStore } from '@core/history/history-store';
import { ContextMenuStore } from '@core/dialogs/context-menu-store';
import { SegmentedControl, type SegmentOption } from '@shared/segmented-control';
import { IconButton } from '@shared/icon-button';
import { Icon } from '@shared/icon';
import { CollectionTree } from './collection-tree';
import { HistoryList } from './history-list';
import { CollectionActions } from './collection-actions';

/** The sidebar: Collections or History, the add menu and the filter. */
@Component({
  selector: 'app-sidebar',
  imports: [SegmentedControl, IconButton, Icon, CollectionTree, HistoryList],
  template: `
    <div class="head">
      <app-segmented-control [options]="views" [value]="panels.sidebarView()" (valueChange)="panels.setSidebarView($event)" />
      <app-icon-button icon="plus" label="Add" (pressed)="add($event)" />
      <app-icon-button icon="sidebar" label="Hide the sidebar (Cmd+B)" (pressed)="panels.toggleSidebar()" />
    </div>
    <label class="filter">
      <app-icon name="search" [size]="14" />
      <input
        #filter
        [placeholder]="panels.sidebarView() === 'history' ? 'Search the history' : 'Filter the requests'"
        [value]="panels.sidebarView() === 'history' ? history.query() : panels.sidebarFilter()"
        (input)="filterChanged($any($event.target).value)"
        (keydown.escape)="filterChanged('')"
      />
    </label>
    <div class="body">
      @if (panels.sidebarView() === 'history') {
        <app-history-list />
      } @else {
        <app-collection-tree />
      }
    </div>
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      min-height: 0;
      height: 100%;
    }
    .head {
      display: flex;
      align-items: center;
      gap: var(--space-2);
      padding: var(--space-3) var(--space-4);
    }
    .head app-segmented-control {
      margin-right: auto;
    }
    .filter {
      display: flex;
      align-items: center;
      gap: var(--space-3);
      height: 34px;
      margin: var(--space-2) var(--space-4) var(--space-4);
      padding: 0 var(--space-5);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: var(--color-background);
      color: var(--color-text-subtle);
    }
    .filter:focus-within {
      border-color: var(--color-accent);
    }
    .filter input {
      flex: 1;
      min-width: 0;
      border: none;
      background: none;
      color: var(--color-text-strong);
      outline: none;
    }
    .body {
      flex: 1;
      min-height: 0;
      overflow: auto;
    }
  `,
})
export class Sidebar {
  protected readonly panels = inject(PanelsStore);
  protected readonly history = inject(HistoryStore);
  private readonly menus = inject(ContextMenuStore);
  private readonly actions = inject(CollectionActions);
  private readonly filterField = viewChild<ElementRef<HTMLInputElement>>('filter');
  protected readonly views: SegmentOption<SidebarView>[] = [
    { value: 'collections', label: 'Collections', icon: 'stack' },
    { value: 'history', label: 'History', icon: 'history' },
  ];

  constructor() {
    effect(() => {
      if (this.panels.filterFocusRequest() > 0) this.filterField()?.nativeElement.focus();
    });
  }

  protected filterChanged(value: string): void {
    if (this.panels.sidebarView() === 'history') this.history.search(value);
    else this.panels.sidebarFilter.set(value);
  }

  protected add(event: MouseEvent): void {
    this.menus.openBelow(event, this.actions.addMenu());
  }
}
