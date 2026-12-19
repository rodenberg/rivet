import { Component, computed, effect, inject, input, output, signal } from '@angular/core';
import { Service as GraphQL, type Schema } from '@backend/features/graphql';
import type { Request } from '@backend/domain';
import { ToastStore } from '@core/notifications/toast-store';
import { readFailure } from '@core/runtime/failure';
import { CodeEditor } from '@shared/editor/code-editor';
import { ResizeHandle } from '@shared/resize-handle';
import { SchemaExplorer } from './schema-explorer';
import { schemaFrom } from './graphql-schema';
import { formatJSON } from './body-format';

/** The query of a GraphQL request, its variables, and the schema. */
@Component({
  selector: 'app-graphql-body',
  imports: [CodeEditor, ResizeHandle, SchemaExplorer],
  template: `
    <div class="toolbar">
      <span class="label">Query</span>
      <span class="spacer"></span>
      @if (schemaInfo(); as info) {
        <span class="muted small">Schema from {{ info.source === 'file' ? 'a file' : 'introspection' }}, {{ fetchedAt() }}</span>
      }
      <button class="button ghost small" type="button" (click)="formatQuery()">Format</button>
      <button class="button small" type="button" [class.primary]="explorerOpen()" (click)="explorerOpen.set(!explorerOpen())">Schema</button>
    </div>
    <div class="columns">
      <div class="editors">
        <app-code-editor class="query" language="graphql" label="GraphQL query" [schema]="schema()" [value]="request().body.query" (valueChange)="setQuery($event)" [style.flex-basis.%]="queryShare() * 100" />
        <app-resize-handle axis="vertical" label="Resize the variables" (moved)="resize($event)" (reset)="queryShare.set(0.7)" />
        <div class="variables-head"><span class="label">Variables</span>
          <button class="button ghost small" type="button" (click)="formatVariables()">Format</button>
        </div>
        <app-code-editor class="variables" language="json" label="GraphQL variables" [value]="request().body.variables" (valueChange)="setVariables($event)" placeholder="{ }" />
      </div>
      @if (explorerOpen()) {
        <app-schema-explorer
          [schema]="schema()"
          [loading]="loading()"
          (introspect)="introspect()"
          (loadFile)="loadFile()"
          (fieldAdded)="setQuery($event($any(request().body.query)))"
        />
      }
    </div>
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      height: 100%;
      min-height: 0;
    }
    .toolbar,
    .variables-head {
      display: flex;
      align-items: center;
      gap: var(--space-4);
      margin-bottom: var(--space-3);
    }
    .variables-head {
      margin-top: var(--space-3);
    }
    .label {
      color: var(--color-text-muted);
      font-size: var(--text-xs);
      font-weight: 600;
      letter-spacing: 0.06em;
      text-transform: uppercase;
    }
    .small {
      font-size: var(--text-xs);
    }
    .columns {
      display: flex;
      flex: 1;
      min-height: 0;
      gap: var(--space-5);
    }
    .editors {
      position: relative;
      display: flex;
      flex: 1;
      flex-direction: column;
      min-width: 0;
      min-height: 0;
    }
    .query {
      flex-grow: 0;
      flex-shrink: 0;
      min-height: 80px;
    }
    .variables {
      flex: 1;
      min-height: 60px;
    }
    app-resize-handle {
      position: relative;
      height: 6px;
    }
  `,
})
export class GraphQLBody {
  readonly request = input.required<Request>();
  readonly collectionIdentifier = input('');
  readonly relativePath = input('');
  readonly requestChange = output<Request>();
  private readonly toasts = inject(ToastStore);

  protected readonly explorerOpen = signal(false);
  protected readonly loading = signal(false);
  protected readonly queryShare = signal(0.7);
  protected readonly schemaInfo = signal<Schema | null>(null);
  protected readonly schema = computed(() => {
    const info = this.schemaInfo();
    return info ? schemaFrom(info.format, info.text) : undefined;
  });
  protected readonly fetchedAt = computed(() => {
    const info = this.schemaInfo();
    return info ? new Date(info.fetchedAt).toLocaleString() : '';
  });

  constructor() {
    effect(() => {
      const url = this.request().url;
      const collection = this.collectionIdentifier();
      void GraphQL.Schema(collection, url).then((schema) => this.schemaInfo.set(schema));
    });
  }

  protected setQuery(query: string): void {
    this.requestChange.emit({ ...this.request(), body: { ...this.request().body, query } });
  }

  protected setVariables(variables: string): void {
    this.requestChange.emit({ ...this.request(), body: { ...this.request().body, variables } });
  }

  protected resize(delta: number): void {
    this.queryShare.update((share) => Math.min(0.9, Math.max(0.2, share + delta / 600)));
  }

  protected async formatQuery(): Promise<void> {
    try {
      const { parse, print } = await import('graphql');
      this.setQuery(print(parse(this.request().body.query)));
    } catch (error) {
      this.toasts.show(`The query does not parse: ${(error as Error).message}`, 'warning');
    }
  }

  protected formatVariables(): void {
    const formatted = formatJSON(this.request().body.variables || '{}');
    if (formatted) this.setVariables(formatted);
    else this.toasts.show('The variables are not valid JSON.', 'warning');
  }

  protected async introspect(): Promise<void> {
    this.loading.set(true);
    try {
      this.schemaInfo.set(await GraphQL.Introspect(this.collectionIdentifier(), this.relativePath(), this.request().url, JSON.stringify(this.request())));
      this.toasts.show('The schema is loaded.', 'success');
    } catch (error) {
      this.toasts.show(readFailure(error).message, 'error');
    } finally {
      this.loading.set(false);
    }
  }

  protected async loadFile(): Promise<void> {
    try {
      const schema = await GraphQL.LoadSchemaFile(this.collectionIdentifier(), this.request().url);
      if (schema) this.schemaInfo.set(schema);
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }
}
