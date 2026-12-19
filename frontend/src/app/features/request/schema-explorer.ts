import { Component, computed, input, output, signal } from '@angular/core';
import type { GraphQLSchema } from 'graphql';
import { Icon } from '@shared/icon';
import { addField, fieldsOf, rootTypes, searchSchema, type ExplorerField } from './graphql-schema';

/** Browses the types and fields of a schema, and adds fields to the query. */
@Component({
  selector: 'app-schema-explorer',
  imports: [Icon],
  template: `
    @if (!schema()) {
      <div class="empty">
        <p>No schema yet. Load it from the server or from a file to get completion, validation and this explorer.</p>
        <button class="button primary small" type="button" [disabled]="loading()" (click)="introspect.emit()">{{ loading() ? 'Loading…' : 'Load from introspection' }}</button>
        <button class="button small" type="button" (click)="loadFile.emit()">Load from a file</button>
      </div>
    } @else {
      <div class="head">
        <nav class="crumbs">
          <button type="button" class="link-button" (click)="path.set([])">Root</button>
          @for (name of path(); track $index; let index = $index) {
            <app-icon name="chevronRight" [size]="10" />
            <button type="button" class="link-button" (click)="path.set(path().slice(0, index + 1))">{{ name }}</button>
          }
        </nav>
        <button class="link-button" type="button" (click)="introspect.emit()" title="Fetch the schema again"><app-icon name="refresh" [size]="14" /></button>
      </div>
      <input class="text-input search" placeholder="Search types and fields" [value]="query()" (input)="query.set($any($event.target).value)" />
      <div class="list">
        @if (query().trim()) {
          @for (result of results(); track $index) {
            <button type="button" class="entry" (click)="open(result.type); query.set('')">
              <span class="name">{{ result.field ?? result.type }}</span>
              @if (result.field) {
                <span class="type">{{ result.type }}</span>
              }
            </button>
          }
        } @else if (current(); as type) {
          @if (type.description) {
            <p class="description">{{ type.description }}</p>
          }
          @for (field of fields(); track field.name) {
            <div class="entry">
              @if (path().length && path()[0] !== 'Input') {
                <button type="button" class="add" title="Add to the query" (click)="add(field)"><app-icon name="plusCircle" [size]="14" /></button>
              }
              <span class="name">{{ field.name }}@if (field.arguments.length) {<span class="arguments">({{ argumentText(field) }})</span>}</span>
              @if (field.typeName) {
                <button type="button" class="type link-button" (click)="open(field.typeName)">{{ field.type }}</button>
              }
            </div>
          }
        } @else {
          @for (type of roots(); track type.name) {
            <button type="button" class="entry" (click)="open(type.name)"><span class="name">{{ type.name }}</span><app-icon name="chevronRight" [size]="12" /></button>
          }
        }
      </div>
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: var(--space-4);
      width: 300px;
      flex: none;
      min-height: 0;
      padding-left: var(--space-5);
      border-left: 1px solid var(--color-border);
    }
    .empty {
      display: flex;
      flex-direction: column;
      gap: var(--space-4);
      color: var(--color-text-muted);
      font-size: var(--text-sm);
    }
    .head {
      display: flex;
      align-items: center;
      justify-content: space-between;
    }
    .crumbs {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--space-2);
      font-size: var(--text-sm);
    }
    .list {
      flex: 1;
      min-height: 0;
      overflow: auto;
    }
    .entry {
      display: flex;
      align-items: baseline;
      gap: var(--space-3);
      width: 100%;
      padding: var(--space-3) var(--space-2);
      border: none;
      border-bottom: 1px solid var(--color-border);
      background: none;
      color: var(--color-text);
      font-family: var(--font-mono);
      font-size: var(--text-sm);
      text-align: left;
      cursor: default;
    }
    button.entry {
      cursor: pointer;
    }
    button.entry:hover {
      background: var(--color-hover);
    }
    .name {
      flex: 1;
      color: var(--color-text-strong);
      word-break: break-all;
    }
    .arguments {
      color: var(--color-text-subtle);
    }
    .type {
      color: var(--method-patch);
      font-family: var(--font-mono);
      font-size: var(--text-xs);
    }
    .add {
      border: none;
      background: none;
      color: var(--color-accent);
      cursor: pointer;
    }
    .description {
      color: var(--color-text-muted);
      font-size: var(--text-sm);
    }
  `,
})
export class SchemaExplorer {
  readonly schema = input<GraphQLSchema | undefined>(undefined);
  readonly loading = input(false);
  readonly introspect = output<void>();
  readonly loadFile = output<void>();
  /** A function that adds the field to a query. */
  readonly fieldAdded = output<(query: string) => string>();

  protected readonly path = signal<string[]>([]);
  protected readonly query = signal('');
  protected readonly roots = computed(() => (this.schema() ? rootTypes(this.schema()!) : []));
  protected readonly current = computed(() => {
    const name = this.path().at(-1);
    return name ? this.schema()?.getType(name) : undefined;
  });
  protected readonly fields = computed(() => (this.current() ? fieldsOf(this.current()!) : []));
  protected readonly results = computed(() => (this.schema() ? searchSchema(this.schema()!, this.query().trim()) : []));

  protected open(name: string): void {
    this.path.update((path) => [...path, name]);
  }

  protected add(field: ExplorerField): void {
    this.fieldAdded.emit((query) => addField(query, field));
  }

  protected argumentText(field: ExplorerField): string {
    return field.arguments.map((argument) => `${argument.name}: ${argument.type}`).join(', ');
  }
}
