import { Component, computed, input } from '@angular/core';
import { formatShortcut } from '@core/shortcuts/shortcut-format';

/** Shows a keyboard shortcut such as "⌘K". */
@Component({
  selector: 'app-keyboard-hint',
  template: `@for (key of keys(); track $index) {
    <kbd>{{ key }}</kbd>
  }`,
  styles: `
    :host {
      display: inline-flex;
      gap: 2px;
    }
    kbd {
      min-width: 18px;
      padding: 1px 4px;
      border: 1px solid var(--color-border);
      border-radius: var(--radius-sm);
      background: var(--color-background);
      color: var(--color-text-muted);
      font-family: var(--font-sans);
      font-size: var(--text-xs);
      text-align: center;
    }
  `,
})
export class KeyboardHint {
  readonly shortcut = input.required<string>();
  protected readonly keys = computed(() => formatShortcut(this.shortcut()));
}
