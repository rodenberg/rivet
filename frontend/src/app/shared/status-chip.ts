import { Component, computed, input } from '@angular/core';
import { statusTone } from '@core/requests/request-model';

/** A status code in its color: green 2xx, blue 3xx, amber 4xx, red 5xx. */
@Component({
  selector: 'app-status-chip',
  template: `{{ status() || 'ERR' }}{{ text() ? ' ' + text() : '' }}`,
  host: { '[attr.data-tone]': 'tone()' },
  styles: `
    :host {
      display: inline-flex;
      align-items: center;
      height: 22px;
      padding: 0 var(--space-4);
      border-radius: 999px;
      font-size: var(--text-sm);
      font-weight: 500;
      white-space: nowrap;
    }
    :host([data-tone='success']) {
      background: color-mix(in srgb, var(--color-success) 16%, transparent);
      color: var(--color-success);
    }
    :host([data-tone='info']) {
      background: color-mix(in srgb, var(--color-info) 16%, transparent);
      color: var(--color-info);
    }
    :host([data-tone='warning']) {
      background: color-mix(in srgb, var(--color-warning) 16%, transparent);
      color: var(--color-warning);
    }
    :host([data-tone='danger']) {
      background: color-mix(in srgb, var(--color-danger) 16%, transparent);
      color: var(--color-danger);
    }
  `,
})
export class StatusChip {
  readonly status = input<number | undefined>(undefined);
  readonly text = input('');
  protected readonly tone = computed(() => statusTone(this.status()));
}
