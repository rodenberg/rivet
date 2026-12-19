import { Component, computed, effect, input, output, signal } from '@angular/core';
import { Service as Sending, type HeaderPreview } from '@backend/features/sending';
import type { KeyValue, Request } from '@backend/domain';
import { KeyValueTable } from '@shared/key-value-table';
import { Icon } from '@shared/icon';

const PREVIEW_DELAY_MILLISECONDS = 400;

/** The headers of a request, and those Rivet adds or the request inherits. */
@Component({
  selector: 'app-headers-tab',
  imports: [KeyValueTable, Icon],
  template: `
    <div class="head">
      <span></span>
      <button class="link-button" type="button" (click)="bulk.set(!bulk())">{{ bulk() ? 'Table' : 'Bulk edit' }}</button>
    </div>
    <app-key-value-table label="Headers" addLabel="Add a header" [rows]="request().headers ?? []" [bulk]="bulk()" (rowsChange)="setHeaders($event)" />
    @if (preview(); as preview) {
      <button class="summary" type="button" (click)="expanded.set(!expanded())">
        <app-icon [name]="expanded() ? 'chevronDown' : 'chevronRight'" [size]="12" />
        {{ preview.added?.length ?? 0 }} headers added by Rivet, {{ preview.inherited?.length ?? 0 }} inherited
        @if (preview.cookies?.length) {
          , {{ preview.cookies?.length }} cookies from the jar
        }
      </button>
      @if (expanded()) {
        <div class="computed">
          @for (header of all(); track $index) {
            <span class="name" [class.overridden]="overridden(header.name)">{{ header.name }}</span>
            <span class="value" [class.overridden]="overridden(header.name)">{{ header.value }}</span>
            <span class="source">{{ header.source }}</span>
          }
          @for (cookie of preview.cookies ?? []; track cookie) {
            <span class="name">Cookie</span>
            <span class="value">{{ cookie }}=…</span>
            <span class="source">cookie jar</span>
          }
        </div>
        <p class="hint">Add a row with the same name to override one, or add it unchecked to remove it. Host and Content-Length are always sent.</p>
      }
    }
  `,
  styles: `
    .head {
      display: flex;
      justify-content: space-between;
      margin-bottom: var(--space-3);
    }
    .summary {
      display: flex;
      align-items: center;
      gap: var(--space-3);
      margin-top: var(--space-5);
      padding: 0;
      border: none;
      background: none;
      color: var(--color-text-muted);
      font-size: var(--text-sm);
      cursor: pointer;
    }
    .computed {
      display: grid;
      grid-template-columns: minmax(120px, max-content) minmax(0, 1fr) max-content;
      gap: var(--space-3) var(--space-6);
      margin-top: var(--space-4);
      padding-left: var(--space-6);
      font-size: var(--text-sm);
    }
    .name,
    .value {
      font-family: var(--font-mono);
      word-break: break-all;
    }
    .name {
      color: var(--color-text-strong);
    }
    .source {
      color: var(--color-text-subtle);
    }
    .overridden {
      text-decoration: line-through;
      opacity: 0.6;
    }
    .hint {
      padding-left: var(--space-6);
      color: var(--color-text-subtle);
      font-size: var(--text-xs);
    }
  `,
})
export class HeadersTab {
  readonly request = input.required<Request>();
  readonly collectionIdentifier = input('');
  readonly relativePath = input('');
  readonly requestChange = output<Request>();

  protected readonly bulk = signal(false);
  protected readonly expanded = signal(false);
  protected readonly preview = signal<HeaderPreview | undefined>(undefined);
  protected readonly all = computed(() => [...(this.preview()?.added ?? []), ...(this.preview()?.inherited ?? [])]);
  private timer: ReturnType<typeof setTimeout> | undefined;

  constructor() {
    effect(() => {
      const input = { tabIdentifier: '', collectionIdentifier: this.collectionIdentifier(), relativePath: this.relativePath(), request: this.request() };
      clearTimeout(this.timer);
      this.timer = setTimeout(() => void Sending.PreviewHeaders(input).then((preview) => this.preview.set(preview), () => undefined), PREVIEW_DELAY_MILLISECONDS);
    });
  }

  protected overridden(name: string): boolean {
    return (this.request().headers ?? []).some((header) => header.name.toLowerCase() === name.toLowerCase());
  }

  protected setHeaders(headers: KeyValue[]): void {
    this.requestChange.emit({ ...this.request(), headers });
  }
}
