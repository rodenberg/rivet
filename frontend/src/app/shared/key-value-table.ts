import { Component, computed, input, output, signal } from '@angular/core';
import type { KeyValue } from '@backend/domain';
import { VariableField } from './editor/variable-field';
import { IconButton } from './icon-button';
import { Icon } from './icon';
import { bulkToRows, moveRow, rowsToBulk } from './key-value-rows';

/**
 * A table of name and value rows with an enabled box: parameters, headers,
 * form fields, variables. The last row is always an empty "add" row. Values
 * take {{variables}}. Rows can be dragged to reorder, or edited as text.
 */
@Component({
  selector: 'app-key-value-table',
  imports: [VariableField, IconButton, Icon],
  template: `
    @if (bulk()) {
      <textarea
        class="bulk"
        spellcheck="false"
        [value]="bulkText()"
        (input)="bulkChanged($any($event.target).value)"
        [attr.aria-label]="label() + ' as text'"
      ></textarea>
    } @else {
      <div class="table" role="table" [attr.aria-label]="label()" [class.with-description]="showDescription()">
        <div class="head" role="row">
          <span></span>
          <span role="columnheader">{{ nameHeader() }}</span>
          <span role="columnheader">{{ valueHeader() }}</span>
          @if (showDescription()) {
            <span role="columnheader">Description</span>
          }
          <span></span>
        </div>
        @for (row of rows(); track $index; let index = $index) {
          <div
            class="row"
            role="row"
            [class.disabled]="row.disabled"
            [class.drop-target]="dropIndex() === index"
            (dragover)="dragOver($event, index)"
            (drop)="drop($event, index)"
          >
            <span class="grip" draggable="true" (dragstart)="dragStart($event, index)" (dragend)="dragIndex.set(-1)" aria-hidden="true">
              <input type="checkbox" [checked]="!row.disabled" [disabled]="!togglable()" (change)="update(index, { disabled: !$any($event.target).checked })" [attr.aria-label]="'Send ' + (row.name || 'this row')" />
            </span>
            <app-variable-field bare [value]="row.name" [label]="nameHeader()" [placeholder]="nameHeader()" (valueChange)="update(index, { name: $event })" />
            <app-variable-field bare [value]="row.value" [label]="valueHeader()" [placeholder]="valuePlaceholder()" [masked]="masked()" (valueChange)="update(index, { value: $event })" />
            @if (showDescription()) {
              <input class="description" [value]="row.description" placeholder="Description" (input)="update(index, { description: $any($event.target).value })" />
            }
            <app-icon-button icon="trash" label="Delete the row" [size]="14" (pressed)="remove(index)" />
          </div>
        }
        <div class="row add" role="row">
          <span class="grip"><app-icon name="plus" [size]="12" /></span>
          <input class="adder" [placeholder]="addLabel()" [value]="''" (input)="add($any($event.target))" [attr.aria-label]="addLabel()" />
          <span></span>
          @if (showDescription()) {
            <span></span>
          }
          <span></span>
        </div>
      </div>
    }
  `,
  styles: `
    :host {
      display: block;
      min-width: 0;
    }
    .table {
      display: grid;
      grid-template-columns: 28px minmax(120px, 1fr) minmax(140px, 1.6fr) 28px;
    }
    .table.with-description {
      grid-template-columns: 28px minmax(110px, 1fr) minmax(130px, 1.4fr) minmax(100px, 1fr) 28px;
    }
    .head,
    .row {
      display: contents;
    }
    .head > span {
      padding: var(--space-3) var(--space-3);
      color: var(--color-text-subtle);
      font-size: var(--text-xs);
      font-weight: 600;
      letter-spacing: 0.04em;
      text-transform: uppercase;
      border-bottom: 1px solid var(--color-border);
    }
    .row > * {
      display: flex;
      align-items: center;
      min-width: 0;
      border-bottom: 1px solid var(--color-border);
      padding: 2px 0;
    }
    .row.disabled > app-variable-field,
    .row.disabled > .description {
      opacity: 0.5;
    }
    .row.drop-target > * {
      box-shadow: inset 0 2px 0 var(--color-accent);
    }
    .grip {
      justify-content: center;
      cursor: grab;
      color: var(--color-text-subtle);
    }
    .grip input {
      margin: 0;
      accent-color: var(--color-accent);
      cursor: pointer;
    }
    .description,
    .adder {
      width: 100%;
      padding: 4px var(--space-3);
      border: 1px solid transparent;
      border-radius: var(--radius-sm);
      background: transparent;
      color: var(--color-text);
      font-size: var(--text-sm);
    }
    .adder {
      font-family: var(--font-mono);
      font-style: italic;
    }
    .description:focus,
    .adder:focus {
      outline: none;
      border-color: var(--color-accent);
      background: var(--color-field);
    }
    .bulk {
      width: 100%;
      min-height: 180px;
      padding: var(--space-4);
      border: 1px solid var(--color-border-strong);
      border-radius: var(--radius-md);
      background: var(--color-field);
      color: var(--color-text-strong);
      font-family: var(--font-mono);
      font-size: var(--text-sm);
      line-height: 1.6;
      resize: vertical;
    }
    .bulk:focus {
      outline: none;
      border-color: var(--color-accent);
    }
  `,
})
export class KeyValueTable {
  readonly rows = input.required<KeyValue[]>();
  readonly label = input('Rows');
  readonly nameHeader = input('Name');
  readonly valueHeader = input('Value');
  readonly valuePlaceholder = input('Value');
  readonly addLabel = input('Add a row');
  readonly showDescription = input(true);
  readonly masked = input(false);
  readonly togglable = input(true);
  readonly bulk = input(false);
  readonly rowsChange = output<KeyValue[]>();

  protected readonly dragIndex = signal(-1);
  protected readonly dropIndex = signal(-1);
  protected readonly bulkText = computed(() => rowsToBulk(this.rows()));

  protected update(index: number, change: Partial<KeyValue>): void {
    this.rowsChange.emit(this.rows().map((row, position) => (position === index ? { ...row, ...change } : row)));
  }

  protected remove(index: number): void {
    this.rowsChange.emit(this.rows().filter((_, position) => position !== index));
  }

  protected add(input: HTMLInputElement): void {
    const name = input.value;
    input.value = '';
    this.rowsChange.emit([...this.rows(), { name, value: '', description: '', disabled: false }]);
    // The new row's name field takes the focus on the next frame.
    requestAnimationFrame(() => {
      const fields = input.closest('.table')?.querySelectorAll<HTMLElement>('.row:not(.add) app-variable-field');
      const field = fields?.[fields.length - 2]?.querySelector<HTMLElement>('.cm-content');
      field?.focus();
      const selection = window.getSelection();
      if (field && selection) {
        selection.selectAllChildren(field);
        selection.collapseToEnd();
      }
    });
  }

  protected bulkChanged(text: string): void {
    this.rowsChange.emit(bulkToRows(text, this.rows()));
  }

  protected dragStart(event: DragEvent, index: number): void {
    this.dragIndex.set(index);
    event.dataTransfer?.setData('text/plain', String(index));
  }

  protected dragOver(event: DragEvent, index: number): void {
    if (this.dragIndex() < 0) return;
    event.preventDefault();
    this.dropIndex.set(index);
  }

  protected drop(event: DragEvent, index: number): void {
    event.preventDefault();
    const from = this.dragIndex();
    this.dragIndex.set(-1);
    this.dropIndex.set(-1);
    if (from >= 0 && from !== index) this.rowsChange.emit(moveRow(this.rows(), from, index));
  }
}
