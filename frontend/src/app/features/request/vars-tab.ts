import { Component, input, output } from '@angular/core';
import type { Request, Variable } from '@backend/domain';
import { VariablesTable } from '@shared/variables-table';

/** The two variable tables of a request. */
@Component({
  selector: 'app-vars-tab',
  imports: [VariablesTable],
  template: `
    <h3>Before the request</h3>
    <p class="hint">Set before the request is built, for this request and its scripts.</p>
    <app-variables-table [rows]="request().variables.beforeRequest ?? []" [showLocal]="false" (rowsChange)="set('beforeRequest', $event)" />
    <h3>From the response</h3>
    <p class="hint">An expression such as <code>res.body.id</code>, stored as a runtime variable after the response. "Local" keeps it to this request.</p>
    <app-variables-table [rows]="request().variables.fromResponse ?? []" valueHeader="Expression" valuePlaceholder="res.body.id" (rowsChange)="set('fromResponse', $event)" />
  `,
  styles: `
    h3 {
      margin: var(--space-2) 0 var(--space-1);
      color: var(--color-text-muted);
      font-size: var(--text-xs);
      font-weight: 600;
      letter-spacing: 0.06em;
      text-transform: uppercase;
    }
    h3:not(:first-child) {
      margin-top: var(--space-7);
    }
    .hint {
      margin: 0 0 var(--space-4);
      color: var(--color-text-subtle);
      font-size: var(--text-xs);
    }
    code {
      font-family: var(--font-mono);
    }
  `,
})
export class VarsTab {
  readonly request = input.required<Request>();
  readonly requestChange = output<Request>();

  protected set(table: 'beforeRequest' | 'fromResponse', rows: Variable[]): void {
    this.requestChange.emit({ ...this.request(), variables: { ...this.request().variables, [table]: rows } });
  }
}
