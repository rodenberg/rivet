import { Component, input, output } from '@angular/core';

/**
 * A number typed in a short field with its unit after it. The value is sent
 * when the field loses focus or Enter is pressed, clamped to its bounds.
 */
@Component({
  selector: 'app-number-field',
  template: `
    <input
      #field
      type="number"
      class="text-input"
      [min]="minimum()"
      [max]="maximum()"
      [step]="step()"
      [value]="value()"
      [attr.aria-label]="label()"
      (change)="commit(field)"
      (keydown.enter)="field.blur()"
    />
    @if (unit()) {
      <span class="unit">{{ unit() }}</span>
    }
  `,
  styles: `
    :host {
      display: inline-flex;
      align-items: center;
      gap: var(--space-3);
    }
    input {
      width: 96px;
      text-align: right;
      font-variant-numeric: tabular-nums;
    }
    .unit {
      color: var(--color-text-subtle);
      font-size: var(--text-sm);
    }
  `,
})
export class NumberField {
  readonly value = input.required<number>();
  readonly minimum = input(0);
  readonly maximum = input(Number.MAX_SAFE_INTEGER);
  readonly step = input(1);
  readonly unit = input('');
  readonly label = input('');
  readonly changed = output<number>();

  protected commit(field: HTMLInputElement): void {
    const parsed = Number(field.value);
    if (!Number.isFinite(parsed)) {
      field.value = String(this.value());
      return;
    }
    const clamped = Math.max(this.minimum(), Math.min(parsed, this.maximum()));
    field.value = String(clamped);
    if (clamped !== this.value()) {
      this.changed.emit(clamped);
    }
  }
}
