import {
  afterRenderEffect,
  Component,
  DestroyRef,
  ElementRef,
  inject,
  input,
  model,
  signal,
  viewChild,
} from '@angular/core';
import { Icon, type IconName } from './icon';
import { I18nStore } from './i18n/i18n-store';
import { TranslatePipe } from './i18n/translate-pipe';

/** An option of a segmented control. */
export interface SegmentOption<Value extends string> {
  value: Value;
  label: string;
  icon?: IconName;
  /** A dot on the icon, for what calls the user there, told by its label. */
  dot?: { status: string; label: string };
}

/** Where the thumb sits, under the chosen option. */
interface ThumbPosition {
  left: number;
  width: number;
}

/**
 * A compact group of mutually exclusive buttons. A thumb under the chosen
 * option slides to the next one, unless the animations are off.
 */
@Component({
  selector: 'app-segmented-control',
  imports: [TranslatePipe, Icon],
  template: `
    <div role="radiogroup" #group [class.sliding]="!!thumb()">
      @if (thumb(); as thumb) {
        <span
          class="thumb"
          aria-hidden="true"
          [class.moving]="moving()"
          [style.width.px]="thumb.width"
          [style.transform]="'translateX(' + thumb.left + 'px)'"
        ></span>
      }
      @for (option of options(); track option.value) {
        <button
          type="button"
          role="radio"
          [attr.aria-checked]="option.value === value()"
          [attr.aria-label]="name(option)"
          [title]="compact() && option.value !== value() ? name(option) : ''"
          (click)="value.set(option.value)"
        >
          @if (option.icon) {
            <app-icon [name]="option.icon" [size]="14" />
            @if (option.dot; as dot) {
              <span class="dot" [attr.data-status]="dot.status"></span>
            }
          }
          @if (!compact() || !option.icon || option.value === value()) {
            <span class="label" [class.unfolding]="compact() && !!option.icon">{{
              option.label | t
            }}</span>
          }
        </button>
      }
    </div>
  `,
  styles: `
    [role='radiogroup'] {
      position: relative;
      display: inline-flex;
      padding: 2px;
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: var(--color-background);
    }
    .thumb {
      position: absolute;
      top: 2px;
      bottom: 2px;
      left: 0;
      border-radius: var(--radius-sm);
      background: var(--color-surface);
      box-shadow: var(--shadow-raised);
      pointer-events: none;
    }
    /* Only once in place: the first position appears without sliding in. */
    .thumb.moving {
      transition:
        transform var(--duration-slow, 320ms) var(--ease-spring, ease-out),
        width var(--duration-slow, 320ms) var(--ease-spring, ease-out);
    }
    button {
      position: relative;
      display: inline-flex;
      align-items: center;
      gap: var(--space-3);
      height: 24px;
      padding: 0 var(--space-4);
      border: none;
      border-radius: var(--radius-sm);
      background: none;
      color: var(--color-text-muted);
      font-size: var(--text-sm);
      white-space: nowrap;
      cursor: pointer;
      transition: color var(--duration-medium, 200ms);
    }
    .dot {
      position: absolute;
      top: 2px;
      right: 4px;
      width: 7px;
      height: 7px;
      border: 1px solid var(--color-background);
      border-radius: 50%;
      background: var(--color-status-completed);
    }
    .dot[data-status='waitingForInput'] {
      background: var(--color-status-waiting);
    }
    .dot[data-status='failed'] {
      background: var(--color-status-failed);
    }
    button:hover {
      color: var(--color-text);
    }
    button[aria-checked='true'] {
      background: var(--color-surface);
      box-shadow: var(--shadow-raised);
      color: var(--color-text-strong);
    }
    /* The thumb draws the chosen option once it is measured. */
    .sliding button[aria-checked='true'] {
      background: none;
      box-shadow: none;
    }
    /* In a compact control, the label of the chosen option unfolds. */
    .label.unfolding {
      animation: unfold var(--duration-slow, 320ms) var(--ease-out-soft, ease-out);
    }
    @keyframes unfold {
      from {
        opacity: 0;
        transform: translateX(-4px);
      }
    }
  `,
})
export class SegmentedControl<Value extends string> {
  readonly options = input.required<SegmentOption<Value>[]>();
  readonly value = model.required<Value>();
  /** Only the chosen option shows its label; the others show their icon. */
  readonly compact = input(false);

  private readonly i18n = inject(I18nStore);
  private readonly group = viewChild.required<ElementRef<HTMLElement>>('group');
  protected readonly thumb = signal<ThumbPosition | undefined>(undefined);
  /** Whether the thumb slides: not on its first placement. */
  protected readonly moving = signal(false);

  constructor() {
    // Measured after each render: the chosen option, its label and the
    // translations change the widths.
    afterRenderEffect(() => {
      this.value();
      this.options();
      this.compact();
      this.place();
    });
    if (typeof ResizeObserver === 'undefined') {
      return;
    }
    const observer = new ResizeObserver(() => this.place());
    afterRenderEffect(() => observer.observe(this.group().nativeElement));
    inject(DestroyRef).onDestroy(() => observer.disconnect());
  }

  protected name(option: SegmentOption<Value>): string {
    const label = this.i18n.t(option.label);
    return option.dot ? `${label}: ${this.i18n.t(option.dot.label)}` : label;
  }

  private place(): void {
    const chosen = this.group().nativeElement.querySelector<HTMLElement>('[aria-checked="true"]');
    if (!chosen || chosen.offsetWidth === 0) {
      this.thumb.set(undefined);
      return;
    }
    const position = { left: chosen.offsetLeft, width: chosen.offsetWidth };
    const current = this.thumb();
    if (current?.left === position.left && current.width === position.width) {
      return;
    }
    if (current && !this.moving()) {
      this.moving.set(true);
    }
    this.thumb.set(position);
  }
}
