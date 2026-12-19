import { Component, computed, input, output } from '@angular/core';
import type { Description } from '@backend/features/plugins';

/** A plugin with what it contributes and the switch that enables it. */
@Component({
  selector: 'app-plugin-list-item',
  template: `
    <label class="row">
      <span class="row-text">
        <span class="row-label">{{ plugin().name }} <span class="version">{{ plugin().version }}</span></span>
        @if (plugin().error) {
          <span class="error">{{ plugin().error }}</span>
        } @else {
          @if (plugin().description) {
            <span class="row-hint">{{ plugin().description }}</span>
          }
          <span class="row-hint contributions">{{ contributions() }}</span>
        }
        <span class="row-hint monospace folder" [attr.title]="plugin().directory">{{ plugin().directory }}</span>
      </span>
      <input
        type="checkbox"
        class="switch"
        [attr.aria-label]="'Enable ' + plugin().name"
        [checked]="plugin().enabled"
        [disabled]="!!plugin().error"
        (change)="toggled.emit($any($event.target).checked)"
      />
    </label>
  `,
  styleUrl: './settings-card.css',
  styles: `
    :host + :host .row {
      border-top: 1px solid var(--color-border);
    }
    .version,
    .contributions {
      color: var(--color-text-subtle);
      font-size: var(--text-xs);
      font-weight: 400;
    }
    .folder {
      overflow: hidden;
      font-size: var(--text-xs);
      text-overflow: ellipsis;
      white-space: nowrap;
    }
    .error {
      color: var(--color-danger);
      font-size: var(--text-sm);
    }
  `,
})
export class PluginListItem {
  readonly plugin = input.required<Description>();
  readonly toggled = output<boolean>();
  protected readonly contributions = computed(() => {
    const plugin = this.plugin();
    const parts = [
      [plugin.themeCount, 'theme'],
      [plugin.interfaceCount, 'interface change'],
    ]
      .filter(([count]) => (count as number) > 0)
      .map(([count, noun]) => `${count} ${noun}${count === 1 ? '' : 's'}`);
    return parts.join(' · ') || 'No contribution';
  });
}
