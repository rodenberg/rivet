import { Component, input, output } from '@angular/core';
import { ValueType, type Variable } from '@backend/domain';
import { VariableField } from './editor/variable-field';
import { IconButton } from './icon-button';

/**
 * A table of variables: "before the request" values, or "from the response"
 * expressions such as res.body.id. "Local" keeps a variable to the request.
 */
@Component({
  selector: 'app-variables-table',
  imports: [VariableField, IconButton],
  template: `
    <div class="table" [class.with-local]="showLocal()">
      <span class="head"></span>
      <span class="head">Name</span>
      <span class="head">{{ valueHeader() }}</span>
      @if (showLocal()) {
        <span class="head">Local</span>
      }
      <span class="head"></span>
      @for (row of rows(); track $index; let index = $index) {
        <span class="cell center"><input type="checkbox" [checked]="!row.disabled" (change)="update(index, { disabled: !$any($event.target).checked })" /></span>
        <span class="cell"><input class="plain monospace" [value]="row.name" placeholder="name" (input)="update(index, { name: $any($event.target).value })" /></span>
        <span class="cell"><app-variable-field bare [value]="row.value" [label]="valueHeader()" [placeholder]="valuePlaceholder()" (valueChange)="update(index, { value: $event })" /></span>
        @if (showLocal()) {
          <span class="cell center"><input type="checkbox" [checked]="row.local" (change)="update(index, { local: $any($event.target).checked })" /></span>
        }
        <span class="cell"><app-icon-button icon="trash" label="Delete the variable" [size]="14" (pressed)="remove(index)" /></span>
      }
    </div>
    <button class="button ghost small" type="button" (click)="add()">+ Add a variable</button>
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
      grid-template-columns: 28px minmax(110px, 0.8fr) minmax(160px, 1.6fr) 28px;
      width: 100%;
    }
    .table.with-local {
      grid-template-columns: 28px minmax(110px, 0.8fr) minmax(160px, 1.6fr) 56px 28px;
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
    }
    .plain:focus {
      outline: none;
      border-color: var(--color-accent);
    }
  `,
})
export class VariablesTable {
  readonly rows = input.required<Variable[]>();
  readonly valueHeader = input('Value');
  readonly valuePlaceholder = input('');
  readonly showLocal = input(true);
  readonly rowsChange = output<Variable[]>();

  protected update(index: number, change: Partial<Variable>): void {
    this.rowsChange.emit(this.rows().map((row, position) => (position === index ? { ...row, ...change } : row)));
  }

  protected remove(index: number): void {
    this.rowsChange.emit(this.rows().filter((_, position) => position !== index));
  }

  protected add(): void {
    this.rowsChange.emit([...this.rows(), { name: '', value: '', type: ValueType.ValueString, disabled: false, local: false }]);
  }
}
