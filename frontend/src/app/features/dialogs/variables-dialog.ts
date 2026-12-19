import { Component, computed, effect, inject, signal } from '@angular/core';
import { Variables, type RuntimeEntry } from '@backend/features/sending';
import { VariablesStore } from '@core/environments/variables-store';
import { TabsStore } from '@core/tabs/tabs-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { CollectionsStore } from '@core/collections/collections-store';
import { onRuntimeEvent } from '@core/runtime/runtime-events';
import { DialogFrame } from '@shared/dialog-frame';

const SCOPE_ORDER = ['runtime', 'request', 'folder', 'environment', 'collection', 'global', 'process', 'dotenv'];

/** Every variable the focused request sees, by scope, and which one wins. */
@Component({
  selector: 'app-variables-dialog',
  imports: [DialogFrame],
  template: `
    <app-dialog-frame title="Variables" [width]="820" (closed)="panels.variablesOpen.set(false)">
      <input class="text-input search" placeholder="Search the variables" [value]="search()" (input)="search.set($any($event.target).value)" />
      @if (!collectionIdentifier()) {
        <p class="muted">Open a request of a collection to see its variables.</p>
      } @else {
        <p class="muted small">{{ collectionName() }}. Nearest scope first; a crossed out value is overridden by a nearer one.</p>
        <div class="table">
          <span class="head">Name</span><span class="head">Value</span><span class="head">Scope</span>
          @for (entry of shown(); track entry.scope + entry.label + entry.name) {
            <span class="cell monospace" [class.overridden]="entry.overridden">{{ entry.name }}</span>
            <span class="cell monospace value" [class.overridden]="entry.overridden">{{ entry.secret ? '••••••' : entry.value }}</span>
            <span class="cell"><span class="scope">{{ entry.label || entry.scope }}</span></span>
          } @empty {
            <span class="cell muted wide">No variables.</span>
          }
        </div>
        <div class="runtime-head">
          <strong>Runtime variables</strong>
          <span class="muted small">Set by scripts and "from the response" values; cleared when the app quits.</span>
          <span class="spacer"></span>
          <button class="button small" type="button" [disabled]="!runtime().length" (click)="clearRuntime()">Clear</button>
        </div>
      }
      <div dialog-footer>
        <button class="button primary" type="button" (click)="panels.variablesOpen.set(false)">Done</button>
      </div>
    </app-dialog-frame>
  `,
  styles: `
    .search {
      width: 100%;
      margin-bottom: var(--space-4);
    }
    .small {
      font-size: var(--text-sm);
    }
    .table {
      display: grid;
      grid-template-columns: minmax(140px, 1fr) minmax(0, 2fr) max-content;
      max-height: 420px;
      overflow: auto;
    }
    .head {
      position: sticky;
      top: 0;
      padding: var(--space-3);
      border-bottom: 1px solid var(--color-border);
      background: var(--color-surface);
      color: var(--color-text-subtle);
      font-size: var(--text-xs);
      font-weight: 600;
    }
    .cell {
      padding: var(--space-3);
      border-bottom: 1px solid var(--color-border);
      font-size: var(--text-sm);
      overflow-wrap: anywhere;
    }
    .wide {
      grid-column: 1 / -1;
    }
    .overridden {
      color: var(--color-text-subtle);
      text-decoration: line-through;
    }
    .scope {
      padding: 1px var(--space-3);
      border-radius: var(--radius-sm);
      background: var(--color-surface-sunken);
      font-size: var(--text-xs);
    }
    .runtime-head {
      display: flex;
      align-items: center;
      gap: var(--space-4);
      margin-top: var(--space-5);
    }
  `,
})
export class VariablesDialog {
  protected readonly panels = inject(PanelsStore);
  private readonly variables = inject(VariablesStore);
  private readonly tabs = inject(TabsStore);
  private readonly collections = inject(CollectionsStore);
  protected readonly search = signal('');
  protected readonly runtime = signal<RuntimeEntry[]>([]);
  protected readonly collectionIdentifier = computed(() => this.tabs.focused()?.collectionIdentifier ?? '');
  protected readonly collectionName = computed(() => this.collections.name(this.collectionIdentifier()));
  protected readonly shown = computed(() => {
    const query = this.search().toLowerCase();
    return [...this.variables.entries()]
      .filter((entry) => !query || entry.name.toLowerCase().includes(query) || (!entry.secret && entry.value.toLowerCase().includes(query)))
      .sort((left, right) => rank(left.scope) - rank(right.scope) || left.name.localeCompare(right.name));
  });
  private readonly version = signal(0);

  constructor() {
    this.variables.refresh();
    effect(() => {
      const identifier = this.collectionIdentifier();
      this.version();
      if (identifier) void Variables.Runtime(identifier).then((entries) => this.runtime.set(entries ?? []));
    });
    onRuntimeEvent('variables:runtime-changed', () => this.version.update((value) => value + 1));
  }

  protected async clearRuntime(): Promise<void> {
    await Variables.ClearRuntime(this.collectionIdentifier());
    this.version.update((value) => value + 1);
    this.variables.refresh();
  }
}

function rank(scope: string): number {
  const position = SCOPE_ORDER.indexOf(scope);
  return position < 0 ? SCOPE_ORDER.length : position;
}
