import { Component, input, output, signal } from '@angular/core';
import { CodeEditor } from './editor/code-editor';
import { DocsView } from './docs-markdown';
import { SegmentedControl, type SegmentOption } from './segmented-control';

/** Markdown notes with Edit and Preview. */
@Component({
  selector: 'app-docs-editor',
  imports: [CodeEditor, DocsView, SegmentedControl],
  template: `
    <div class="toolbar">
      <app-segmented-control [options]="modes" [value]="mode()" (valueChange)="mode.set($event)" />
    </div>
    @if (mode() === 'edit') {
      <app-code-editor class="editor framed" [value]="value()" label="Docs" [wrap]="true" [lineNumbers]="false" [variables]="false" placeholder="Notes in Markdown" (valueChange)="valueChange.emit($event)" />
    } @else if (value().trim()) {
      <app-docs-view [source]="value()" />
    } @else {
      <p class="muted">No notes yet.</p>
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: var(--space-5);
      min-height: 0;
      height: 100%;
    }
    .editor {
      flex: 1;
      min-height: 200px;
    }
  `,
})
export class DocsEditor {
  readonly value = input.required<string>();
  readonly valueChange = output<string>();
  protected readonly modes: SegmentOption<'edit' | 'preview'>[] = [
    { value: 'preview', label: 'Preview' },
    { value: 'edit', label: 'Edit' },
  ];
  protected readonly mode = signal<'edit' | 'preview'>('edit');
}
