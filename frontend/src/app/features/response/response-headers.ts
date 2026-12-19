import { Component, inject, input, signal } from '@angular/core';
import type { Header } from '@backend/domain';
import { ToastStore } from '@core/notifications/toast-store';
import { copyText } from '@shared/clipboard';

/** The response headers. A click copies a value; cookies stay masked. */
@Component({
  selector: 'app-response-headers',
  template: `
    <div class="table">
      @for (header of headers(); track $index) {
        <span class="name">{{ header.name }}</span>
        <button type="button" class="value" [class.masked]="masked(header) && revealed() !== $index" (mouseenter)="revealed.set($index)" (mouseleave)="revealed.set(-1)" (click)="copy(header.value)" title="Copy the value">
          {{ masked(header) && revealed() !== $index ? mask(header.value) : header.value }}
        </button>
      }
    </div>
  `,
  styles: `
    .table {
      display: grid;
      grid-template-columns: minmax(140px, max-content) minmax(0, 1fr);
      font-size: var(--text-sm);
    }
    .name,
    .value {
      padding: var(--space-3) var(--space-4);
      border-bottom: 1px solid var(--color-border);
      font-family: var(--font-mono);
    }
    .name {
      color: var(--color-info);
    }
    .value {
      border-top: none;
      border-left: none;
      border-right: none;
      background: none;
      color: var(--color-text-strong);
      text-align: left;
      word-break: break-all;
      cursor: copy;
    }
    .value:hover {
      background: var(--color-hover);
    }
  `,
})
export class ResponseHeaders {
  readonly headers = input.required<Header[]>();
  private readonly toasts = inject(ToastStore);
  protected readonly revealed = signal(-1);

  protected masked(header: Header): boolean {
    return header.name.toLowerCase() === 'set-cookie';
  }

  protected mask(value: string): string {
    const name = value.split('=')[0];
    const attributes = value.includes(';') ? value.slice(value.indexOf(';')) : '';
    return `${name}=••••••${attributes}`;
  }

  protected async copy(value: string): Promise<void> {
    await copyText(value);
    this.toasts.show('The value is copied.', 'success');
  }
}
