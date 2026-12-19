import { Injectable, signal } from '@angular/core';
import type { IconName } from '@shared/icon';

/** An entry of a context menu; a separator has no label. */
export interface MenuItem {
  label?: string;
  icon?: IconName;
  hint?: string;
  disabled?: boolean;
  tone?: 'neutral' | 'danger';
  /** The filter the item belongs to; an item without one shows under every filter. */
  group?: string;
  run?: () => void;
}

/** A filter of a menu, keeping the items of one group. */
export interface MenuFilter {
  group: string;
  label: string;
}

/** How a menu behaves beyond its items. */
export interface MenuOptions {
  /** Shows a field that filters the items by label and hint, such as for a long list of branches. */
  searchPlaceholder?: string;
  /** Filters shown under the search field, after one that keeps every item. */
  filters?: MenuFilter[];
}

/** The open menu and where it shows. */
export interface OpenMenu extends MenuOptions {
  items: MenuItem[];
  x: number;
  y: number;
}

/** Shows one menu at a time, at the pointer or under a button. */
@Injectable({ providedIn: 'root' })
export class ContextMenuStore {
  readonly menu = signal<OpenMenu | undefined>(undefined);

  /** Opens the menu at the pointer of a right click. */
  openAt(event: MouseEvent, items: MenuItem[]): void {
    event.preventDefault();
    event.stopPropagation();
    this.menu.set({ items, x: event.clientX, y: event.clientY });
  }

  /** Opens the menu under the element that was clicked. */
  openBelow(event: MouseEvent, items: MenuItem[], options: MenuOptions = {}): void {
    event.stopPropagation();
    this.openUnder(event.currentTarget as HTMLElement, items, options);
  }

  /**
   * Opens the menu under an element, for a menu whose items are read after
   * the click: the event no longer has its target by then.
   */
  openUnder(element: HTMLElement, items: MenuItem[], options: MenuOptions = {}): void {
    const bounds = element.getBoundingClientRect();
    this.menu.set({ ...options, items, x: bounds.left, y: bounds.bottom + 4 });
  }

  close(): void {
    this.menu.set(undefined);
  }
}
