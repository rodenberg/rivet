import { Injectable, computed, effect, inject, signal } from '@angular/core';
import { Variables, type VariableEntry } from '@backend/features/sending';
import { TabsStore } from '@core/tabs/tabs-store';
import { onRuntimeEvent } from '@core/runtime/runtime-events';

const RESOLVE_DELAY_MILLISECONDS = 250;

/** A variable as the fields show it: its value and where it comes from. */
export interface KnownVariable {
  name: string;
  value: string;
  scope: string;
  label: string;
  secret: boolean;
  overridden: VariableEntry[];
}

/**
 * The variables that apply to the focused tab, for highlighting in fields,
 * hover cards and autocomplete. Recomputed as the request, the active
 * environment or the runtime variables change.
 */
@Injectable({ providedIn: 'root' })
export class VariablesStore {
  private readonly tabs = inject(TabsStore);
  readonly entries = signal<VariableEntry[]>([]);
  readonly dynamicNames = signal<string[]>([]);
  private readonly version = signal(0);
  private timer: ReturnType<typeof setTimeout> | undefined;

  /** The winning variables by name. */
  readonly known = computed(() => {
    const byName = new Map<string, KnownVariable>();
    for (const entry of this.entries()) {
      const existing = byName.get(entry.name);
      if (!existing) {
        byName.set(entry.name, { name: entry.name, value: entry.value, scope: entry.scope, label: entry.label, secret: entry.secret, overridden: [] });
      } else {
        existing.overridden.push(entry);
      }
    }
    return byName;
  });

  constructor() {
    void Variables.DynamicNames().then((names) => this.dynamicNames.set(names ?? []));
    effect(() => {
      const tab = this.tabs.focused();
      this.version();
      clearTimeout(this.timer);
      if (!tab?.draft) {
        this.entries.set([]);
        return;
      }
      const draft = tab.draft;
      const collection = tab.kind === 'request' ? tab.collectionIdentifier : '';
      const path = tab.kind === 'request' ? tab.relativePath : '';
      this.timer = setTimeout(async () => {
        try {
          this.entries.set((await Variables.Resolve(collection, path, draft)) ?? []);
        } catch {
          this.entries.set([]);
        }
      }, RESOLVE_DELAY_MILLISECONDS);
    });
    for (const event of ['environments:changed', 'variables:runtime-changed', 'collections:changed', 'collections:registry-changed']) {
      onRuntimeEvent(event, () => this.refresh());
    }
  }

  refresh(): void {
    this.version.update((value) => value + 1);
  }

  /** Whether an expression inside {{ }} has a value. */
  resolves(expression: string): boolean {
    const name = expression.trim();
    if (name.startsWith('$')) return name.startsWith('$oauth2.') || this.dynamicNames().includes(name.slice(1));
    if (name.startsWith('process.env.') || name.startsWith('?')) return true;
    if (this.known().has(name)) return true;
    const base = name.split(/[.[]/)[0];
    return base !== name && this.known().has(base);
  }
}
