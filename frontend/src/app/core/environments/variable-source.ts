import { Injectable, inject } from '@angular/core';
import type { VariableSource } from '@shared/editor/editor-setup';
import { VariablesStore } from './variables-store';

/** Gives editors the variables of the focused tab. */
@Injectable({ providedIn: 'root' })
export class VariableSourceProvider {
  private readonly store = inject(VariablesStore);

  readonly source: VariableSource = {
    resolves: (expression) => this.store.resolves(expression),
    describe: (expression) => {
      const known = this.store.known().get(expression.trim());
      if (!known) return undefined;
      return {
        value: known.value,
        scope: known.scope,
        label: known.label,
        secret: known.secret,
        overridden: known.overridden.map((entry) => ({ value: entry.secret ? '••••••••' : entry.value, scope: entry.scope, label: entry.label })),
      };
    },
    names: () => [...this.store.known().values()].map((entry) => ({ name: entry.name, value: entry.value, scope: entry.scope, secret: entry.secret })),
    dynamic: () => this.store.dynamicNames(),
  };
}
