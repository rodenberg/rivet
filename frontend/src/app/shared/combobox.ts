import { Component, ElementRef, computed, input, model, signal, viewChild } from '@angular/core';
import { TranslatePipe } from './i18n/translate-pipe';

/** A suggestion of a combobox. */
export interface ComboboxOption {
  value: string;
  /** A short note shown after the value, such as "remote". */
  detail?: string;
}

const MAXIMUM_VISIBLE_OPTIONS = 50;
const LIST_GAP_PIXELS = 4;

/**
 * A text field with a list of suggestions, filtered as the user types; any
 * other text is accepted too. It replaces native selects and datalists, which
 * look foreign in the application.
 */
@Component({
  selector: 'app-combobox',
  imports: [TranslatePipe],
  template: `
    <input
      #field
      class="text-input"
      role="combobox"
      autocomplete="off"
      spellcheck="false"
      aria-autocomplete="list"
      [class.monospace]="monospace()"
      [attr.aria-label]="label() | t"
      [attr.aria-expanded]="open()"
      [placeholder]="placeholder() | t"
      [value]="value()"
      (focus)="show()"
      (click)="show()"
      (blur)="open.set(false)"
      (input)="type($any($event.target).value)"
      (keydown)="navigate($event)"
    />
    <span class="caret" aria-hidden="true"></span>
    @if (open() && visible().length > 0) {
      <ul
        role="listbox"
        [style.left.px]="position().left"
        [style.top.px]="position().top"
        [style.width.px]="position().width"
      >
        @for (option of visible(); track option.value; let index = $index) {
          <li
            role="option"
            [attr.aria-selected]="index === highlighted()"
            [class.current]="option.value === value()"
            (mousedown)="$event.preventDefault(); choose(option)"
            (mouseenter)="highlighted.set(index)"
          >
            <span class="value" [class.monospace]="monospace()">{{ option.value }}</span>
            @if (option.detail) {
              <span class="detail">{{ option.detail | t }}</span>
            }
          </li>
        }
      </ul>
    }
  `,
  styles: `
    :host {
      position: relative;
      display: block;
    }
    input {
      padding-right: var(--space-7);
    }
    .caret {
      position: absolute;
      top: 50%;
      right: var(--space-4);
      width: 6px;
      height: 6px;
      border-right: 1.5px solid var(--color-text-muted);
      border-bottom: 1.5px solid var(--color-text-muted);
      transform: translateY(-70%) rotate(45deg);
      pointer-events: none;
    }
    ul {
      position: fixed;
      z-index: 140;
      max-height: 240px;
      margin: 0;
      padding: var(--space-2);
      overflow-y: auto;
      border: 1px solid var(--color-border-strong);
      border-radius: var(--radius-md);
      background: var(--color-surface-raised);
      box-shadow: var(--shadow-overlay);
      list-style: none;
    }
    li {
      display: flex;
      align-items: center;
      gap: var(--space-4);
      min-height: 28px;
      padding: 0 var(--space-4);
      border-radius: var(--radius-sm);
      color: var(--color-text-strong);
      cursor: pointer;
    }
    li[aria-selected='true'] {
      background: var(--color-hover);
    }
    li.current .value {
      color: var(--color-accent);
    }
    .value {
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
    }
    .detail {
      margin-left: auto;
      color: var(--color-text-subtle);
      font-size: var(--text-xs);
    }
  `,
})
export class Combobox {
  readonly options = input.required<ComboboxOption[]>();
  readonly value = model.required<string>();
  readonly label = input('');
  readonly placeholder = input('');
  readonly monospace = input(false);

  private readonly field = viewChild.required<ElementRef<HTMLInputElement>>('field');
  protected readonly open = signal(false);
  /** What the user typed since the list opened; the whole list shows before. */
  private readonly query = signal('');
  protected readonly highlighted = signal(-1);
  protected readonly position = signal({ left: 0, top: 0, width: 0 });

  protected readonly visible = computed(() => {
    const query = this.query().trim().toLowerCase();
    return this.options()
      .filter((option) => option.value.toLowerCase().includes(query))
      .slice(0, MAXIMUM_VISIBLE_OPTIONS);
  });

  /** Sets the focus on the field. */
  focus(): void {
    this.field().nativeElement.focus();
  }

  protected show(): void {
    // The list is fixed so the scrolling dialog content does not clip it.
    const bounds = this.field().nativeElement.getBoundingClientRect();
    this.position.set({
      left: bounds.left,
      top: bounds.bottom + LIST_GAP_PIXELS,
      width: bounds.width,
    });
    this.query.set('');
    this.highlighted.set(this.visible().findIndex((option) => option.value === this.value()));
    this.open.set(true);
  }

  protected type(text: string): void {
    this.value.set(text);
    if (!this.open()) {
      this.show();
    }
    this.query.set(text);
    this.highlighted.set(this.visible().length > 0 ? 0 : -1);
  }

  protected choose(option: ComboboxOption): void {
    this.value.set(option.value);
    this.open.set(false);
  }

  protected navigate(event: KeyboardEvent): void {
    const count = this.visible().length;
    switch (event.key) {
      case 'ArrowDown':
      case 'ArrowUp': {
        event.preventDefault();
        if (!this.open()) {
          this.show();
          return;
        }
        const step = event.key === 'ArrowDown' ? 1 : -1;
        this.highlighted.set((this.highlighted() + step + count) % Math.max(count, 1));
        return;
      }
      case 'Enter': {
        const option = this.visible()[this.highlighted()];
        if (this.open() && option) {
          event.preventDefault();
          this.choose(option);
        }
        return;
      }
      case 'Escape':
        if (this.open()) {
          // Closes the list, not the dialog around it.
          event.stopPropagation();
          this.open.set(false);
        }
        return;
    }
  }
}
