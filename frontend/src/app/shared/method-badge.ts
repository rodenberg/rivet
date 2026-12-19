import { Component, computed, input } from '@angular/core';
import { methodColor, methodLabel } from '@core/requests/request-model';

/** A method in its color: GET, POST, DEL, GQL. */
@Component({
  selector: 'app-method-badge',
  template: '{{ text() }}',
  host: { '[style.color]': 'color()', '[style.min-width.px]': 'width()' },
  styles: `
    :host {
      display: inline-block;
      flex: none;
      font-family: var(--font-mono);
      font-size: var(--text-xs);
      font-weight: 700;
      letter-spacing: 0.02em;
    }
  `,
})
export class MethodBadge {
  readonly method = input.required<string>();
  readonly type = input<string | undefined>(undefined);
  readonly width = input(0);
  protected readonly text = computed(() => methodLabel(this.method(), this.type()));
  protected readonly color = computed(() => methodColor(this.method(), this.type()));
}
