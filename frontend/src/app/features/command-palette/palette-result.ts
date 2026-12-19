import { Component, ElementRef, effect, inject, input, output } from '@angular/core';
import { Icon } from '@shared/icon';
import { KeyboardHint } from '@shared/keyboard-hint';
import { MethodBadge } from '@shared/method-badge';
import type { PaletteEntry } from './palette-entries';

/** One line of the palette. */
@Component({
  selector: 'app-palette-result',
  imports: [Icon, KeyboardHint, MethodBadge],
  template: `
    <button
      type="button"
      role="option"
      [attr.aria-selected]="active()"
      [attr.aria-disabled]="!!entry().unavailable"
      [class.unavailable]="!!entry().unavailable"
      (click)="chosen.emit()"
      (mousemove)="hovered.emit()"
    >
      @if (entry().method) {
        <app-method-badge class="icon" [method]="entry().method!" [type]="entry().requestType" />
      } @else if (entry().icon; as icon) {
        <app-icon class="icon" [name]="icon" [size]="14" />
      }
      <span class="title">{{ entry().title }}</span>
      <span class="detail">{{ entry().unavailable ?? entry().detail }}</span>
      @if (entry().shortcut; as shortcut) {
        <app-keyboard-hint [shortcut]="shortcut" />
      }
    </button>
  `,
  styles: `
    button {
      display: flex;
      align-items: center;
      gap: var(--space-4);
      width: 100%;
      padding: var(--space-4) var(--space-5);
      border: none;
      border-radius: var(--radius-md);
      background: none;
      color: var(--color-text);
      text-align: left;
      cursor: pointer;
    }
    button[aria-selected='true'] {
      background: var(--color-selection);
      color: var(--color-text-strong);
    }
    .unavailable {
      opacity: 0.5;
      cursor: default;
    }
    .icon {
      width: 32px;
      color: var(--color-text-muted);
    }
    .title {
      white-space: nowrap;
    }
    .detail {
      flex: 1;
      overflow: hidden;
      color: var(--color-text-subtle);
      font-size: var(--text-sm);
      text-overflow: ellipsis;
      white-space: nowrap;
    }
  `,
})
export class PaletteResult {
  readonly entry = input.required<PaletteEntry>();
  readonly active = input(false);
  readonly chosen = output<void>();
  readonly hovered = output<void>();

  constructor() {
    const host = inject<ElementRef<HTMLElement>>(ElementRef);
    // The keyboard moves the active line out of a long list: keep it in view.
    effect(() => {
      if (this.active()) {
        host.nativeElement.scrollIntoView({ block: 'nearest' });
      }
    });
  }
}
