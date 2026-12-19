import { Component, computed, inject, input } from '@angular/core';
import { ContextMenuStore, type MenuItem } from '@core/dialogs/context-menu-store';
import { EnvironmentsStore, environmentColor, whereIfNeeded } from '@core/environments/environments-store';
import { Icon } from '@shared/icon';

/** A list longer than this gets a search field. */
const MENU_SEARCH_FROM = 12;

/**
 * The pill naming the environment in use. Its menu lists every environment
 * to switch to, and opens the dialog.
 */
@Component({
  selector: 'app-environment-selector',
  imports: [Icon],
  template: `
    <button type="button" class="pill" [class.compact]="compact()" [class.none]="!active()" (click)="open($event)" title="Switch the environment (Cmd+Shift+E)">
      @if (active()) {
        <span class="swatch" [style.background]="color()"></span>
      }
      <span class="name">{{ active()?.name ?? 'No environment' }}</span>
      @if (!compact()) {
        <app-icon name="chevronDown" [size]="12" />
      }
    </button>
  `,
  styles: `
    .pill {
      display: inline-flex;
      align-items: center;
      gap: var(--space-3);
      height: 30px;
      padding: 0 var(--space-5);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: var(--color-background);
      color: var(--color-text-strong);
      font-size: var(--text-sm);
      cursor: pointer;
    }
    .pill.none {
      color: var(--color-text-subtle);
    }
    .pill.compact {
      height: auto;
      padding: 0;
      border: none;
      background: none;
      font-size: var(--text-xs);
      color: var(--color-text-muted);
    }
    .swatch {
      width: 9px;
      height: 9px;
      border-radius: 2px;
    }
    .pill:hover:not(.compact) {
      border-color: var(--color-border-strong);
    }
  `,
})
export class EnvironmentSelector {
  readonly compact = input(false);
  private readonly menus = inject(ContextMenuStore);
  private readonly environments = inject(EnvironmentsStore);

  protected readonly active = this.environments.active;
  protected readonly color = computed(() => environmentColor(this.active()?.color));

  /** Opens the menu under this pill: every environment, then none. */
  open(event: MouseEvent): void {
    const list = this.environments.list();
    const items: MenuItem[] = list.map((environment) => ({
      label: environment.name,
      icon: environment.active ? 'check' : undefined,
      hint: whereIfNeeded(environment, list),
      disabled: !!environment.problem,
      run: () => void this.environments.use(environment),
    }));
    items.push({ label: 'No environment', icon: this.active() ? undefined : 'check', run: () => void this.environments.use(undefined) });
    items.push({});
    items.push({ label: 'New environment…', icon: 'plus', run: () => this.environments.openDialog(true) });
    items.push({ label: 'Edit the environments…', icon: 'edit', hint: '⌘E', run: () => this.environments.openDialog() });
    this.menus.openBelow(event, items, list.length > MENU_SEARCH_FROM ? { searchPlaceholder: 'Search the environments' } : {});
  }
}
