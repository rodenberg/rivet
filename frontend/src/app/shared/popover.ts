import { Component, ElementRef, inject, input, output } from '@angular/core';

/**
 * A panel under the control that opened it. A click outside or Escape
 * closes it; the parent places it (position: relative).
 */
@Component({
  selector: 'app-popover',
  host: {
    role: 'dialog',
    '[style.width.px]': 'width()',
    '[class.right]': 'align() === "right"',
    '(document:mousedown)': 'closeOutside($event)',
    '(document:keydown.escape)': 'closed.emit()',
  },
  template: `
    @if (title()) {
      <header>
        <strong>{{ title() }}</strong>
        <button type="button" class="link-button" (click)="closed.emit()">Done</button>
      </header>
    }
    <ng-content />
  `,
  styles: `
    :host {
      position: absolute;
      top: calc(100% + 6px);
      left: 0;
      z-index: 80;
      display: flex;
      flex-direction: column;
      gap: var(--space-4);
      max-height: 70vh;
      overflow: auto;
      padding: var(--space-5);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-lg);
      background: var(--color-surface-raised);
      box-shadow: var(--shadow-overlay);
    }
    :host(.right) {
      left: auto;
      right: 0;
    }
    header {
      display: flex;
      align-items: center;
      justify-content: space-between;
    }
    strong {
      color: var(--color-text-strong);
    }
  `,
})
export class Popover {
  readonly width = input(420);
  readonly title = input('');
  readonly align = input<'left' | 'right'>('left');
  readonly closed = output<void>();
  /** The control that opened it: a click on it toggles instead of closing twice. */
  readonly anchor = input<HTMLElement | undefined>(undefined);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);

  protected closeOutside(event: MouseEvent): void {
    const target = event.target as Node;
    if (this.host.nativeElement.contains(target) || this.anchor()?.contains(target)) {
      return;
    }
    this.closed.emit();
  }
}
