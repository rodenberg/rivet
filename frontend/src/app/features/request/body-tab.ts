import { Component, computed, inject, input, output } from '@angular/core';
import { ApplicationService } from '@backend/app';
import { BodyType, FieldKind, RequestType, type Body, type FormField, type KeyValue, type Request } from '@backend/domain';
import { BODY_TYPE_LABELS } from '@core/requests/request-model';
import { ToastStore } from '@core/notifications/toast-store';
import { CollectionsStore } from '@core/collections/collections-store';
import { SelectMenu, type SelectMenuOption } from '@shared/select-menu';
import { CodeEditor } from '@shared/editor/code-editor';
import { KeyValueTable } from '@shared/key-value-table';
import { VariableField } from '@shared/editor/variable-field';
import { IconButton } from '@shared/icon-button';
import { Icon } from '@shared/icon';
import type { EditorLanguage } from '@shared/editor/editor-setup';
import { formatJSON, formatXML } from './body-format';
import { GraphQLBody } from './graphql-body';

const LANGUAGES: Record<string, EditorLanguage> = {
  [BodyType.BodyJSON]: 'json',
  [BodyType.BodyXML]: 'xml',
  [BodyType.BodyText]: 'text',
  [BodyType.BodySPARQL]: 'text',
};

/** The body of a request: its type and the editor for that type. */
@Component({
  selector: 'app-body-tab',
  imports: [SelectMenu, CodeEditor, KeyValueTable, VariableField, IconButton, Icon, GraphQLBody],
  template: `
    @if (graphQL()) {
      <app-graphql-body [request]="request()" [collectionIdentifier]="collectionIdentifier()" [relativePath]="relativePath()" (requestChange)="requestChange.emit($event)" />
    } @else {
      <div class="toolbar">
        <app-select-menu label="Body type" [options]="types" [value]="body().type" (valueChange)="setType($event)" />
        <span class="spacer"></span>
        @if (formattable()) {
          <button class="button ghost small" type="button" (click)="format()">Format</button>
        }
      </div>
      @switch (body().type) {
        @case ('none') {
          <p class="empty">This request sends no body.</p>
        }
        @case ('form-urlencoded') {
          <app-key-value-table label="Form fields" addLabel="Add a field" [rows]="body().form ?? []" (rowsChange)="setForm($event)" />
        }
        @case ('multipart-form') {
          <div class="multipart">
            <div class="head"><span></span><span>Name</span><span>Type</span><span>Value</span><span>Content type</span><span></span></div>
            @for (field of body().form ?? []; track $index; let index = $index) {
              <div class="row" [class.disabled]="field.disabled">
                <span class="check"><input type="checkbox" [checked]="!field.disabled" (change)="updateField(index, { disabled: !$any($event.target).checked })" /></span>
                <app-variable-field bare [value]="field.name" label="Name" placeholder="Name" (valueChange)="updateField(index, { name: $event })" />
                <span>
                  <select class="kind" [value]="field.kind" (change)="updateField(index, { kind: $any($event.target).value })">
                    <option value="text">Text</option>
                    <option value="file">File</option>
                  </select>
                </span>
                @if (field.kind === 'file') {
                  <span class="files">
                    @for (file of field.files ?? []; track file) {
                      <span class="file chip" [title]="file">{{ fileName(file) }}</span>
                    }
                    <button class="button small" type="button" (click)="chooseFiles(index)">Choose…</button>
                  </span>
                } @else {
                  <app-variable-field bare [value]="field.value" label="Value" placeholder="Value" (valueChange)="updateField(index, { value: $event })" />
                }
                <input class="content-type" [value]="field.contentType" placeholder="auto" (input)="updateField(index, { contentType: $any($event.target).value })" />
                <app-icon-button icon="trash" label="Delete the field" [size]="14" (pressed)="removeField(index)" />
              </div>
            }
            <button class="button ghost small add" type="button" (click)="addField()"><app-icon name="plus" [size]="12" /> Add a field</button>
          </div>
        }
        @case ('file') {
          <div class="file-body">
            @if (body().file?.path) {
              <app-icon name="file" [size]="20" />
              <span class="monospace">{{ body().file?.path }}</span>
            } @else {
              <span class="muted">No file chosen. The file is read from disk when the request is sent.</span>
            }
            <button class="button small" type="button" (click)="chooseBodyFile()">Choose…</button>
            <label class="field inline">
              <span class="field-label">Content type</span>
              <input class="text-input monospace" [value]="body().file?.contentType ?? ''" placeholder="Guessed from the extension" (input)="setFileContentType($any($event.target).value)" />
            </label>
          </div>
        }
        @default {
          <app-code-editor class="editor" [value]="body().text" [language]="language()" label="Body" (valueChange)="setText($event)" />
        }
      }
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      min-height: 0;
      height: 100%;
    }
    .toolbar {
      display: flex;
      align-items: center;
      gap: var(--space-4);
      margin-bottom: var(--space-4);
    }
    .editor {
      flex: 1;
      min-height: 160px;
      margin: 0 calc(var(--space-6) * -1);
    }
    .empty {
      color: var(--color-text-subtle);
      font-size: var(--text-sm);
    }
    .multipart {
      display: grid;
      grid-template-columns: 28px minmax(100px, 1fr) 80px minmax(140px, 1.6fr) 110px 28px;
      align-items: center;
    }
    .head,
    .row {
      display: contents;
    }
    .head > span {
      padding: var(--space-3);
      border-bottom: 1px solid var(--color-border);
      color: var(--color-text-subtle);
      font-size: var(--text-xs);
      font-weight: 600;
      text-transform: uppercase;
    }
    .row > * {
      display: flex;
      align-items: center;
      gap: var(--space-2);
      min-width: 0;
      padding: 2px 0;
      border-bottom: 1px solid var(--color-border);
    }
    .row.disabled > * {
      opacity: 0.55;
    }
    .check {
      justify-content: center;
    }
    .kind,
    .content-type {
      width: 100%;
      padding: 3px var(--space-2);
      border: 1px solid transparent;
      border-radius: var(--radius-sm);
      background: transparent;
      font-size: var(--text-sm);
    }
    .content-type {
      font-family: var(--font-mono);
    }
    .files {
      flex-wrap: wrap;
    }
    .file {
      max-width: 160px;
      overflow: hidden;
      text-overflow: ellipsis;
    }
    .add {
      grid-column: 1 / -1;
      justify-self: start;
      margin-top: var(--space-3);
    }
    .file-body {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--space-5);
    }
    .field.inline {
      flex-basis: 100%;
      max-width: 360px;
    }
  `,
})
export class BodyTab {
  readonly request = input.required<Request>();
  readonly collectionIdentifier = input('');
  readonly relativePath = input('');
  readonly requestChange = output<Request>();
  private readonly toasts = inject(ToastStore);
  private readonly collections = inject(CollectionsStore);

  protected readonly types: SelectMenuOption<BodyType>[] = Object.entries(BODY_TYPE_LABELS).map(([value, label]) => ({ value: value as BodyType, label }));
  protected readonly body = computed(() => this.request().body);
  protected readonly graphQL = computed(() => this.request().type === RequestType.RequestGraphQL);
  protected readonly language = computed<EditorLanguage>(() => LANGUAGES[this.body().type] ?? 'text');
  protected readonly formattable = computed(() => this.body().type === BodyType.BodyJSON || this.body().type === BodyType.BodyXML);

  private change(body: Partial<Body>): void {
    this.requestChange.emit({ ...this.request(), body: { ...this.body(), ...body } });
  }

  protected setType(type: BodyType): void {
    this.change({ type });
  }

  protected setText(text: string): void {
    this.change({ text });
  }

  protected setForm(rows: KeyValue[]): void {
    this.change({ form: rows.map((row) => ({ ...row, kind: FieldKind.FieldText, files: [], contentType: '' })) });
  }

  protected format(): void {
    const text = this.body().text;
    const formatted = this.body().type === BodyType.BodyJSON ? formatJSON(text) : formatXML(text);
    if (formatted === undefined) {
      this.toasts.show(`The body is not valid ${this.body().type === BodyType.BodyJSON ? 'JSON' : 'XML'}, so it was left as it is.`, 'warning');
      return;
    }
    this.setText(formatted);
  }

  protected updateField(index: number, change: Partial<FormField>): void {
    this.change({ form: (this.body().form ?? []).map((field, position) => (position === index ? { ...field, ...change } : field)) });
  }

  protected removeField(index: number): void {
    this.change({ form: (this.body().form ?? []).filter((_, position) => position !== index) });
  }

  protected addField(): void {
    this.change({ form: [...(this.body().form ?? []), { name: '', value: '', description: '', disabled: false, kind: FieldKind.FieldText, files: [], contentType: '' }] });
  }

  protected async chooseFiles(index: number): Promise<void> {
    const files = (await ApplicationService.ChooseFiles('Choose files to send')) ?? [];
    if (files.length) this.updateField(index, { files: files.map((file) => this.relative(file)) });
  }

  protected async chooseBodyFile(): Promise<void> {
    const path = await ApplicationService.ChooseFile('Choose the file to send', '');
    if (path) this.change({ file: { path: this.relative(path), contentType: this.body().file?.contentType ?? '' } });
  }

  protected setFileContentType(contentType: string): void {
    this.change({ file: { path: this.body().file?.path ?? '', contentType } });
  }

  /** A file inside the collection is stored relative to it. */
  private relative(path: string): string {
    const folder = this.collections.summary(this.collectionIdentifier())?.path;
    return folder && path.startsWith(folder + '/') ? path.slice(folder.length + 1) : path;
  }

  protected fileName(path: string): string {
    return path.split('/').pop() ?? path;
  }
}
