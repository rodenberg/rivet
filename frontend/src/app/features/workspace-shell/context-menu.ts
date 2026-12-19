import {
  Component,
  type ElementRef,
  computed,
  effect,
  inject,
  linkedSignal,
  viewChild,
} from '@angular/core';
import { ContextMenuStore, type MenuItem, type OpenMenu } from '@core/dialogs/context-menu-store';
import { Icon } from '@shared/icon';
import { TranslatePipe } from '@shared/i18n/translate-pipe';

const WINDOW_MARGIN_PIXELS = 8;
const ITEM_HEIGHT_PIXELS = 30;
const SEARCH_HEIGHT_PIXELS = 40;
const FILTERS_HEIGHT_PIXELS = 34;

/**
 * The open context menu; a click outside or Escape closes it. A menu with a
 * search field filters its items as the user types, and the arrows and Enter
 * choose among them.
 */
@Component({
  selector: 'app-context-menu',
  imports: [TranslatePipe, Icon],
  template: `
    @if (store.menu(); as menu) {
      <div
        class="backdrop"
        (click)="store.close()"
        (contextmenu)="$event.preventDefault(); store.close()"
      ></div>
      <div
        class="menu"
        role="menu"
        [class.fixed]="menu.searchPlaceholder"
        [style.left.px]="position().x"
        [style.--menu-x]="position().x + 'px'"
        [style.top.px]="position().y"
      >
        @if (menu.searchPlaceholder) {
          <div class="search">
            <app-icon name="search" [size]="14" />
            <input
              #search
              type="text"
              spellcheck="false"
              autocomplete="off"
              [attr.aria-label]="menu.searchPlaceholder | t"
              [placeholder]="menu.searchPlaceholder | t"
              [value]="query()"
              (input)="query.set($any($event.target).value)"
              (keydown)="navigate($event)"
            />
          </div>
        }
        @if (menu.filters?.length) {
          <div class="filters" role="radiogroup" [attr.aria-label]="'Filter' | t">
            <button
              type="button"
              role="radio"
              class="filter"
              [attr.aria-checked]="group() === undefined"
              (click)="group.set(undefined)"
            >
              {{ 'All' | t }}
            </button>
            @for (filter of menu.filters; track filter.group) {
              <button
                type="button"
                role="radio"
                class="filter"
                [attr.aria-checked]="group() === filter.group"
                (click)="group.set(filter.group)"
              >
                {{ filter.label | t }}
              </button>
            }
          </div>
        }
        <div class="items">
          @for (item of visibleItems(); track $index) {
            @if (item.label) {
              <button
                type="button"
                role="menuitem"
                [disabled]="item.disabled"
                [class.danger]="item.tone === 'danger'"
                [class.active]="item === activeItem()"
                (click)="choose(item)"
              >
                <span class="icon">
                  @if (item.icon) {
                    <app-icon [name]="item.icon" [size]="15" />
                  }
                </span>
                <span class="label" [title]="item.label | t">{{ item.label | t }}</span>
                @if (item.hint) {
                  <span class="hint" [title]="item.hint | t">{{ item.hint | t }}</span>
                }
              </button>
            } @else {
              <hr />
            }
          } @empty {
            <p class="empty">{{ 'Nothing matches' | t }}</p>
          }
        </div>
      </div>
    }
  `,
  host: { '(document:keydown.escape)': 'closeOnEscape($event)' },
  styleUrl: './context-menu.css',
})
export class ContextMenu {
  protected readonly store = inject(ContextMenuStore);
  private readonly searchField = viewChild<ElementRef<HTMLInputElement>>('search');

  /** What the user typed in the search field; empty for each new menu. */
  protected readonly query = linkedSignal({
    source: this.store.menu,
    computation: () => '',
  });
  /** The group the filters keep, undefined for every item; reset for each new menu. */
  protected readonly group = linkedSignal<OpenMenu | undefined, string | undefined>({
    source: this.store.menu,
    computation: () => undefined,
  });

  /** The items of the chosen group, without a separator left at an end or doubled. */
  private readonly filteredItems = computed<MenuItem[]>(() => {
    const items = this.store.menu()?.items ?? [];
    const group = this.group();
    if (group === undefined) {
      return items;
    }
    const kept = items.filter((item) => !item.label || !item.group || item.group === group);
    return kept.filter(
      (item, index) =>
        item.label || (index > 0 && index < kept.length - 1 && kept[index + 1]?.label),
    );
  });

  /** The items whose label or hint holds every word typed, without separators. */
  protected readonly visibleItems = computed<MenuItem[]>(() => {
    const items = this.filteredItems();
    const words = this.query().toLowerCase().split(/\s+/).filter(Boolean);
    if (words.length === 0) {
      return items;
    }
    return items.filter((item) => {
      const text = `${item.label ?? ''} ${item.hint ?? ''}`.toLowerCase();
      return item.label && words.every((word) => text.includes(word));
    });
  });

  /** The items the keyboard can choose. */
  private readonly choices = computed(() =>
    this.visibleItems().filter((item) => item.label && !item.disabled),
  );

  /** The choice the arrows point at, the first one after each keystroke. */
  private readonly activeIndex = linkedSignal({
    source: this.choices,
    computation: () => 0,
  });
  protected readonly activeItem = computed(() =>
    this.store.menu()?.searchPlaceholder ? this.choices()[this.activeIndex()] : undefined,
  );

  /** Keeps the menu inside the window. */
  protected readonly position = computed(() => {
    const menu = this.store.menu();
    if (!menu) {
      return { x: 0, y: 0 };
    }
    const estimatedHeight =
      menu.items.length * ITEM_HEIGHT_PIXELS +
      (menu.searchPlaceholder ? SEARCH_HEIGHT_PIXELS : 0) +
      (menu.filters?.length ? FILTERS_HEIGHT_PIXELS : 0);
    return {
      x: menu.x,
      y: Math.max(
        WINDOW_MARGIN_PIXELS,
        Math.min(menu.y, window.innerHeight - estimatedHeight - WINDOW_MARGIN_PIXELS),
      ),
    };
  });

  constructor() {
    // The search field takes the keyboard as soon as the menu opens.
    effect(() => this.searchField()?.nativeElement.focus());
  }

  /** Escape closes the menu alone, not the dialog it opened from. */
  protected closeOnEscape(event: Event): void {
    if (this.store.menu()) {
      event.preventDefault();
      this.store.close();
    }
  }

  protected navigate(event: KeyboardEvent): void {
    const count = this.choices().length;
    switch (event.key) {
      case 'ArrowDown':
        event.preventDefault();
        if (count > 0) {
          this.activeIndex.update((index) => (index + 1) % count);
        }
        break;
      case 'ArrowUp':
        event.preventDefault();
        if (count > 0) {
          this.activeIndex.update((index) => (index - 1 + count) % count);
        }
        break;
      case 'Enter': {
        event.preventDefault();
        const item = this.activeItem();
        if (item) {
          this.choose(item);
        }
        break;
      }
    }
  }

  protected choose(item: MenuItem): void {
    this.store.close();
    item.run?.();
  }
}
