import { Component, computed, input, output, signal } from '@angular/core';
import { ParameterKind, type KeyValue, type Parameter, type Request } from '@backend/domain';
import { applyPathRows, applyQueryRows } from '@core/requests/request-model';
import { KeyValueTable } from '@shared/key-value-table';
import { VariableField } from '@shared/editor/variable-field';
import { MissingVariables } from './missing-variables';

/** The query table and the path table of a request. */
@Component({
  selector: 'app-params-tab',
  imports: [KeyValueTable, VariableField, MissingVariables],
  template: `
    <app-missing-variables [request]="request()" />
    <div class="section-head">
      <h3>Query</h3>
      <button class="link-button" type="button" (click)="bulk.set(!bulk())">{{ bulk() ? 'Table' : 'Bulk edit' }}</button>
    </div>
    <app-key-value-table
      label="Query parameters"
      addLabel="Add a parameter"
      [rows]="query()"
      [bulk]="bulk()"
      (rowsChange)="queryChanged($event)"
    />
    @if (paths().length) {
      <div class="section-head"><h3>Path</h3></div>
      <div class="paths">
        @for (row of paths(); track row.name; let index = $index) {
          <span class="name monospace">:{{ row.name }}</span>
          <app-variable-field bare [value]="row.value" [label]="row.name" placeholder="Value" (valueChange)="pathChanged(index, { value: $event })" />
          <input class="description" [value]="row.description" placeholder="Description" (input)="pathChanged(index, { description: $any($event.target).value })" />
        }
      </div>
    }
  `,
  styles: `
    .section-head {
      display: flex;
      align-items: center;
      justify-content: space-between;
      margin: var(--space-2) 0 var(--space-3);
    }
    .section-head:not(:first-of-type) {
      margin-top: var(--space-7);
    }
    h3 {
      margin: 0;
      color: var(--color-text-muted);
      font-size: var(--text-xs);
      font-weight: 600;
      letter-spacing: 0.06em;
      text-transform: uppercase;
    }
    .paths {
      display: grid;
      grid-template-columns: minmax(100px, 0.7fr) minmax(140px, 1.6fr) minmax(100px, 1fr);
      align-items: center;
      border-top: 1px solid var(--color-border);
    }
    .paths > * {
      min-width: 0;
      padding: 3px 0;
      border-bottom: 1px solid var(--color-border);
    }
    .name {
      padding-left: var(--space-4) !important;
      color: var(--color-accent);
    }
    .description {
      width: 100%;
      padding: 4px var(--space-3);
      border: 1px solid transparent;
      border-radius: var(--radius-sm);
      background: transparent;
      color: var(--color-text);
      font-size: var(--text-sm);
    }
    .description:focus {
      outline: none;
      border-color: var(--color-accent);
    }
  `,
})
export class ParamsTab {
  readonly request = input.required<Request>();
  readonly requestChange = output<Request>();
  protected readonly bulk = signal(false);

  protected readonly query = computed<KeyValue[]>(() => (this.request().parameters ?? []).filter((row) => row.kind === ParameterKind.ParameterQuery));
  protected readonly paths = computed<Parameter[]>(() => (this.request().parameters ?? []).filter((row) => row.kind === ParameterKind.ParameterPath));

  protected queryChanged(rows: KeyValue[]): void {
    this.requestChange.emit(applyQueryRows(this.request(), rows.map((row) => ({ ...row, kind: ParameterKind.ParameterQuery }))));
  }

  protected pathChanged(index: number, change: Partial<Parameter>): void {
    this.requestChange.emit(applyPathRows(this.request(), this.paths().map((row, position) => (position === index ? { ...row, ...change } : row))));
  }
}
