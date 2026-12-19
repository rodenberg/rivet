import {
  Component,
  DestroyRef,
  ElementRef,
  afterNextRender,
  inject,
  input,
  model,
  output,
  signal,
  viewChild,
} from '@angular/core';
import { Icon, type IconName } from './icon';

/** A tab of a tab strip. */
export interface TabDefinition {
  identifier: string;
  label: string;
  icon?: IconName;
  count?: number | string;
  /** A dot after the label: the tab has content. */
  dot?: boolean;
  /** The count in the danger color, as failed tests. */
  alert?: boolean;
}

/**
 * A row of tabs; the selected tab is a two-way binding. Reorderable, its
 * tabs are dragged to a new place; a right click asks for a menu. The tabs
 * that have an icon drop their label only when the labels do not all fit,
 * so a strip with few tabs keeps them even when it is narrow.
 */
@Component({
  selector: 'app-tab-strip',
  imports: [Icon],
  host: { '[class.compact]': 'compact()' },
  template: `
    <!-- The tabs with all their labels, unseen, tell the width they need. -->
    <div class="measure" aria-hidden="true">
      <div class="row" #measure>
        @for (tab of tabs(); track tab.identifier) {
          <span class="tab">
            @if (tab.icon) {
              <app-icon [name]="tab.icon" [size]="14" />
            }
            <span>{{ tab.label }}</span>
            @if (tab.count) {
              <span class="count">{{ tab.count }}</span>
            }
          </span>
        }
      </div>
    </div>
    <div role="tablist" #list (contextmenu)="menuRequested.emit({ event: $event, identifier: '' })">
      @for (tab of tabs(); track tab.identifier) {
        <button
          type="button"
          role="tab"
          [attr.aria-selected]="tab.identifier === selected()"
          [attr.draggable]="reorderable()"
          [class.dragged]="dragged() === tab.identifier"
          [class.drop-before]="dropTarget()?.identifier === tab.identifier && dropTarget()?.before"
          [class.drop-after]="dropTarget()?.identifier === tab.identifier && !dropTarget()?.before"
          (dragstart)="startDrag($event, tab.identifier)"
          (dragover)="dragOver($event, tab.identifier)"
          (drop)="drop($event)"
          (dragend)="endDrag()"
          (contextmenu)="requestMenu($event, tab.identifier)"
          [attr.aria-label]="tab.label"
          [title]="tab.label"
          (click)="selected.set(tab.identifier)"
        >
          @if (tab.icon) {
            <app-icon [name]="tab.icon" [size]="14" />
          }
          <span class="label" [class.optional]="tab.icon">{{ tab.label }}</span>
          @if (tab.count) {
            <span class="count" [class.alert]="tab.alert">{{ tab.count }}</span>
          }
          @if (tab.dot) {
            <span class="dot"></span>
          }
        </button>
      }
      <span class="trailing" #trailing><ng-content /></span>
    </div>
  `,
  styles: `
    :host {
      position: relative;
      display: block;
    }
    .measure {
      position: absolute;
      top: 0;
      left: 0;
      width: 0;
      height: 0;
      overflow: hidden;
      visibility: hidden;
      pointer-events: none;
    }
    .measure .row {
      display: inline-flex;
      gap: var(--space-2);
      white-space: nowrap;
    }
    [role='tablist'] {
      display: flex;
      gap: var(--space-2);
      padding: 0 var(--space-4);
      overflow-x: auto;
      border-bottom: 1px solid var(--color-border);
    }
    button,
    .tab {
      display: inline-flex;
      flex: none;
      align-items: center;
      gap: var(--space-3);
      height: 34px;
      padding: 0 var(--space-4);
      border: none;
      border-bottom: 2px solid transparent;
      background: none;
      color: var(--color-text-muted);
      font-size: var(--text-sm);
      font-weight: 500;
      cursor: pointer;
    }
    button:hover {
      color: var(--color-text-strong);
    }
    button[aria-selected='true'] {
      border-bottom-color: var(--color-accent);
      color: var(--color-text-strong);
    }
    /* When the labels do not fit, the icons stay; the labels show as tooltips. */
    :host(.compact) .label.optional {
      display: none;
    }
    :host(.compact) button {
      padding: 0 var(--space-3);
    }
    .dragged {
      opacity: 0.4;
    }
    .drop-before {
      box-shadow: inset 2px 0 0 var(--color-accent);
    }
    .drop-after {
      box-shadow: inset -2px 0 0 var(--color-accent);
    }
    .trailing {
      display: inline-flex;
      align-items: center;
      margin-left: auto;
    }
    .count {
      color: var(--color-accent);
      font-size: var(--text-xs);
      font-weight: 600;
    }
    .count.alert {
      color: var(--color-danger);
    }
    .dot {
      width: 6px;
      height: 6px;
      border-radius: 50%;
      background: var(--color-accent);
    }
  `,
})
export class TabStrip {
  readonly tabs = input.required<TabDefinition[]>();
  readonly selected = model.required<string>();
  /** Whether the tabs can be dragged to a new place. */
  readonly reorderable = input(false);
  /** The identifiers of the tabs in their new order, after a drag. */
  readonly reordered = output<string[]>();
  /** A right click on a tab, or on the strip with an empty identifier. */
  readonly menuRequested = output<{ event: MouseEvent; identifier: string }>();

  /** Whether the labels of the tabs with an icon are hidden, for lack of room. */
  protected readonly compact = signal(false);
  private readonly measure = viewChild.required<ElementRef<HTMLElement>>('measure');
  private readonly list = viewChild.required<ElementRef<HTMLElement>>('list');
  private readonly trailing = viewChild.required<ElementRef<HTMLElement>>('trailing');

  constructor() {
    const observer = new ResizeObserver(() => this.fit());
    afterNextRender(() => {
      // The strip, the labels and the trailing tools each change its fit.
      observer.observe(this.list().nativeElement);
      observer.observe(this.measure().nativeElement);
      observer.observe(this.trailing().nativeElement);
    });
    inject(DestroyRef).onDestroy(() => observer.disconnect());
  }

  /** Hides the labels when the tabs with them and the trailing tools overflow the strip. */
  private fit(): void {
    const list = this.list().nativeElement;
    const style = getComputedStyle(list);
    const available =
      list.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight);
    const trailing = this.trailing().nativeElement.offsetWidth;
    const needed =
      this.measure().nativeElement.offsetWidth +
      (trailing > 0 ? trailing + parseFloat(style.columnGap || '0') : 0);
    this.compact.set(needed > available);
  }

  protected readonly dragged = signal('');
  protected readonly dropTarget = signal<{ identifier: string; before: boolean } | undefined>(
    undefined,
  );

  protected requestMenu(event: MouseEvent, identifier: string): void {
    event.stopPropagation();
    this.menuRequested.emit({ event, identifier });
  }

  protected startDrag(event: DragEvent, identifier: string): void {
    if (!this.reorderable()) {
      return;
    }
    this.dragged.set(identifier);
    event.dataTransfer?.setData('text/plain', identifier);
    if (event.dataTransfer) {
      event.dataTransfer.effectAllowed = 'move';
    }
  }

  protected dragOver(event: DragEvent, identifier: string): void {
    if (!this.dragged()) {
      return;
    }
    event.preventDefault();
    const bounds = (event.currentTarget as HTMLElement).getBoundingClientRect();
    const before = event.clientX < bounds.left + bounds.width / 2;
    this.dropTarget.set(identifier === this.dragged() ? undefined : { identifier, before });
  }

  protected drop(event: DragEvent): void {
    const dragged = this.dragged();
    const target = this.dropTarget();
    event.preventDefault();
    this.endDrag();
    if (!dragged || !target) {
      return;
    }
    const order = this.tabs()
      .map((tab) => tab.identifier)
      .filter((identifier) => identifier !== dragged);
    const index = order.indexOf(target.identifier) + (target.before ? 0 : 1);
    order.splice(index, 0, dragged);
    this.reordered.emit(order);
  }

  protected endDrag(): void {
    this.dragged.set('');
    this.dropTarget.set(undefined);
  }
}
