import { Component, computed, input, output, signal } from '@angular/core';

/** A JSON value as a tree whose objects and arrays open and close. */
@Component({
  selector: 'app-json-tree',
  imports: [JsonTree],
  template: `
    @if (isContainer()) {
      <button type="button" class="toggle" (click)="open.set(!open())">{{ open() ? '▾' : '▸' }}</button>
      @if (name() !== undefined) {
        <span class="key" (contextmenu)="menu($event)">{{ name() }}:</span>
      }
      <span class="summary">{{ summary() }}</span>
      @if (open()) {
        <div class="children">
          @for (entry of entries(); track entry.key) {
            <app-json-tree [value]="entry.value" [name]="entry.key" [path]="childPath(entry.key)" [depth]="depth() + 1" (assert)="assert.emit($event)" />
          }
        </div>
      }
    } @else {
      <span class="leaf" (contextmenu)="menu($event)">
        @if (name() !== undefined) {
          <span class="key">{{ name() }}:</span>
        }
        <span class="value" [attr.data-type]="type()">{{ display() }}</span>
      </span>
    }
  `,
  styles: `
    :host {
      display: block;
      padding-left: 14px;
      font-family: var(--font-mono);
      font-size: var(--text-sm);
      line-height: 1.7;
      user-select: text;
    }
    .toggle {
      width: 14px;
      margin-left: -14px;
      padding: 0;
      border: none;
      background: none;
      color: var(--color-text-subtle);
      cursor: pointer;
    }
    .key {
      color: var(--color-info);
      margin-right: 6px;
    }
    .summary {
      color: var(--color-text-subtle);
    }
    .value[data-type='string'] {
      color: var(--method-get);
    }
    .value[data-type='number'],
    .value[data-type='boolean'],
    .value[data-type='null'] {
      color: var(--color-warning);
    }
  `,
})
export class JsonTree {
  readonly value = input.required<unknown>();
  readonly name = input<string | undefined>(undefined);
  readonly path = input('res.body');
  readonly depth = input(0);
  /** A right click on a value: its expression and value. */
  readonly assert = output<{ expression: string; value: string; event: MouseEvent }>();

  protected readonly open = signal(true);
  protected readonly isContainer = computed(() => this.value() !== null && typeof this.value() === 'object');
  protected readonly entries = computed(() => {
    const value = this.value() as Record<string, unknown> | unknown[];
    return Array.isArray(value) ? value.map((item, index) => ({ key: String(index), value: item })) : Object.entries(value).map(([key, item]) => ({ key, value: item }));
  });
  protected readonly summary = computed(() => {
    const value = this.value();
    if (Array.isArray(value)) return `[${value.length}]`;
    return `{${Object.keys(value as object).length}}`;
  });
  protected readonly type = computed(() => (this.value() === null ? 'null' : typeof this.value()));
  protected readonly display = computed(() => JSON.stringify(this.value()));

  constructor() {
    queueMicrotask(() => {
      if (this.depth() > 2) this.open.set(false);
    });
  }

  protected childPath(key: string): string {
    if (Array.isArray(this.value())) return `${this.path()}[${key}]`;
    return /^[A-Za-z_$][\w$]*$/.test(key) ? `${this.path()}.${key}` : `${this.path()}['${key}']`;
  }

  protected menu(event: MouseEvent): void {
    event.preventDefault();
    const value = this.value();
    this.assert.emit({ expression: this.path(), value: typeof value === 'string' ? value : JSON.stringify(value), event });
  }
}
