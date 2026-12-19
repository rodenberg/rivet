import { Component, inject } from '@angular/core';
import { PluginInterfaceStore } from '@core/plugins/plugin-interface-store';
import { Icon } from '@shared/icon';

/** The status bar items the enabled plugins add. */
@Component({
  selector: 'app-plugin-status-items',
  imports: [Icon],
  template: `
    @for (item of plugins.statusBarItems(); track item.identifier) {
      <button type="button" class="item" [attr.data-plugin-item]="item.identifier" [attr.title]="item.tooltip" (click)="plugins.run(item.action)">
        @if (item.icon) {
          <app-icon [name]="item.icon" [size]="13" />
        }
        {{ item.title }}
      </button>
    }
  `,
  styles: `
    :host {
      display: contents;
    }
    .item {
      display: inline-flex;
      align-items: center;
      gap: var(--space-3);
      padding: 0;
      border: none;
      background: none;
      color: inherit;
      font-size: var(--text-xs);
      cursor: pointer;
    }
    .item:hover {
      color: var(--color-text-strong);
    }
  `,
})
export class PluginStatusItems {
  protected readonly plugins = inject(PluginInterfaceStore);
}
