import { Component, input, output } from '@angular/core';
import type { Assertion } from '@backend/domain';
import { VariableField } from './editor/variable-field';
import { IconButton } from './icon-button';
import { ASSERTION_OPERATORS, takesValue } from './assertion-operators';

/** Assertions: expression, operator and value, checked after the response. */
@Component({
  selector: 'app-assertion-table',
  imports: [VariableField, IconButton],
  template: `
    <datalist id="assertion-expressions">
      @for (suggestion of suggestions(); track suggestion) {
        <option [value]="suggestion"></option>
      }
    </datalist>
    <div class="table">
      <span class="head"></span>
      <span class="head">Expression</span>
      <span class="head">Operator</span>
      <span class="head">Value</span>
      <span class="head"></span>
      @for (row of rows(); track $index; let index = $index) {
        <span class="cell center"><input type="checkbox" [checked]="!row.disabled" (change)="update(index, { disabled: !$any($event.target).checked })" /></span>
        <span class="cell"><input class="plain monospace" list="assertion-expressions" [value]="row.expression" placeholder="res.status" (input)="update(index, { expression: $any($event.target).value })" /></span>
        <span class="cell">
          <select class="plain" [value]="row.operator" (change)="update(index, { operator: $any($event.target).value })">
            @for (operator of operators; track operator.value) {
              <option [value]="operator.value" [selected]="operator.value === row.operator">{{ operator.label }}</option>
            }
          </select>
        </span>
        <span class="cell">
          @if (takesValue(row.operator)) {
            <app-variable-field bare [value]="row.value" label="Value" placeholder="Value" (valueChange)="update(index, { value: $event })" />
          }
        </span>
        <span class="cell"><app-icon-button icon="trash" label="Delete the assertion" [size]="14" (pressed)="remove(index)" /></span>
      }
    </div>
    <button class="button ghost small" type="button" (click)="add()">+ Add an assertion</button>
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      align-items: flex-start;
      gap: var(--space-3);
    }
    .table {
      display: grid;
      grid-template-columns: 28px minmax(140px, 1.3fr) 140px minmax(120px, 1fr) 28px;
      width: 100%;
    }
    .head {
      padding: var(--space-3);
      border-bottom: 1px solid var(--color-border);
      color: var(--color-text-subtle);
      font-size: var(--text-xs);
      font-weight: 600;
      text-transform: uppercase;
    }
    .cell {
      display: flex;
      align-items: center;
      min-width: 0;
      padding: 2px 0;
      border-bottom: 1px solid var(--color-border);
    }
    .center {
      justify-content: center;
    }
    .plain {
      width: 100%;
      padding: 4px var(--space-3);
      border: 1px solid transparent;
      border-radius: var(--radius-sm);
      background: transparent;
      color: var(--color-text-strong);
      font-size: var(--text-sm);
    }
    .plain:focus {
      outline: none;
      border-color: var(--color-accent);
    }
  `,
})
export class AssertionTable {
  readonly rows = input.required<Assertion[]>();
  /** Expressions offered: res.status, res.body paths of the last response. */
  readonly suggestions = input<string[]>([]);
  readonly rowsChange = output<Assertion[]>();
  protected readonly operators = ASSERTION_OPERATORS;
  protected readonly takesValue = takesValue;

  protected update(index: number, change: Partial<Assertion>): void {
    this.rowsChange.emit(this.rows().map((row, position) => (position === index ? { ...row, ...change } : row)));
  }

  protected remove(index: number): void {
    this.rowsChange.emit(this.rows().filter((_, position) => position !== index));
  }

  protected add(): void {
    this.rowsChange.emit([...this.rows(), { expression: 'res.status', operator: 'eq', value: '200', disabled: false }]);
  }
}
