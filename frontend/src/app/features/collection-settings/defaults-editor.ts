import { Component, input, output } from '@angular/core';
import type { Defaults, KeyValue, Variable } from '@backend/domain';
import { KeyValueTable } from '@shared/key-value-table';
import { VariablesTable } from '@shared/variables-table';
import { DocsEditor } from '@shared/docs-editor';
import { AuthForm } from '@features/request/auth-form';
import { ScriptTab, TestsTab } from '@features/request/script-and-tests';

/** One section of what a collection or folder hands down. */
@Component({
  selector: 'app-defaults-editor',
  imports: [KeyValueTable, VariablesTable, DocsEditor, AuthForm, ScriptTab, TestsTab],
  template: `
    @switch (section()) {
      @case ('headers') {
        <p class="hint">Sent with every request {{ scopeText() }}. A request header with the same name replaces it.</p>
        <app-key-value-table label="Headers" addLabel="Add a header" [rows]="defaults().headers ?? []" (rowsChange)="change({ headers: $event })" />
      }
      @case ('auth') {
        <p class="hint">Requests {{ scopeText() }} set to Inherit use this.</p>
        <app-auth-form [auth]="defaults().auth" [collectionIdentifier]="collectionIdentifier()" [relativePath]="relativePath()" [inheritable]="relativePath() !== ''" (authChange)="change({ auth: $event })" />
      }
      @case ('vars') {
        <h3>Before the request</h3>
        <app-variables-table [rows]="defaults().variables.beforeRequest ?? []" [showLocal]="false" (rowsChange)="setVariables('beforeRequest', $event)" />
        <h3>From the response</h3>
        <app-variables-table [rows]="defaults().variables.fromResponse ?? []" valueHeader="Expression" valuePlaceholder="res.body.id" (rowsChange)="setVariables('fromResponse', $event)" />
      }
      @case ('script') {
        <p class="hint">Runs for every request {{ scopeText() }}, in the order of the collection's script flow.</p>
        <app-script-tab [scripts]="defaults().scripts" (scriptsChange)="change({ scripts: $event })" />
      }
      @case ('tests') {
        <app-tests-tab [assertions]="defaults().assertions ?? []" [tests]="defaults().scripts.tests" (assertionsChange)="change({ assertions: $event })" (testsChange)="change({ scripts: { ...defaults().scripts, tests: $event } })" />
      }
      @case ('docs') {
        <app-docs-editor [value]="defaults().docs" (valueChange)="change({ docs: $event })" />
      }
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: var(--space-4);
      height: 100%;
      min-height: 0;
    }
    .hint {
      margin: 0;
      color: var(--color-text-subtle);
      font-size: var(--text-sm);
    }
    h3 {
      margin: var(--space-4) 0 0;
      color: var(--color-text-muted);
      font-size: var(--text-xs);
      font-weight: 600;
      letter-spacing: 0.06em;
      text-transform: uppercase;
    }
    app-script-tab,
    app-tests-tab,
    app-docs-editor {
      flex: 1;
      min-height: 0;
    }
  `,
})
export class DefaultsEditor {
  readonly defaults = input.required<Defaults>();
  readonly section = input.required<string>();
  readonly collectionIdentifier = input.required<string>();
  readonly relativePath = input('');
  readonly defaultsChange = output<Defaults>();

  protected scopeText(): string {
    return this.relativePath() ? 'in this folder' : 'in this collection';
  }

  protected change(change: Partial<Defaults>): void {
    this.defaultsChange.emit({ ...this.defaults(), ...change });
  }

  protected setVariables(table: 'beforeRequest' | 'fromResponse', rows: Variable[]): void {
    this.change({ variables: { ...this.defaults().variables, [table]: rows } });
  }

  protected setHeaders(rows: KeyValue[]): void {
    this.change({ headers: rows });
  }
}

/** Fills the nulls the backend sends for empty lists. */
export function normalizeDefaults(defaults: Defaults): Defaults {
  return {
    ...defaults,
    headers: defaults.headers ?? [],
    auth: defaults.auth?.mode ? defaults.auth : { mode: 'inherit' as never } as never,
    variables: { beforeRequest: defaults.variables?.beforeRequest ?? [], fromResponse: defaults.variables?.fromResponse ?? [] },
    scripts: defaults.scripts ?? { beforeRequest: '', afterResponse: '', tests: '' },
    tags: defaults.tags ?? [],
    docs: defaults.docs ?? '',
    assertions: defaults.assertions ?? [],
  };
}
