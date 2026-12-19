import { Component, ElementRef, inject, input, output } from '@angular/core';
import { IconButton } from './icon-button';
import { isSaveShortcut } from './save-shortcut';
import { TranslatePipe } from './i18n/translate-pipe';

/**
 * A modal panel over a dimmed backdrop. Escape and the close button close it,
 * not a click on the backdrop, so a stray click loses nothing. Ctrl+S presses
 * the footer button marked `data-save`. The content and the footer are
 * projected.
 */
@Component({
  selector: 'app-dialog-frame',
  imports: [TranslatePipe, IconButton],
  host: {
    // The title input would otherwise stay on the element as a tooltip.
    '[attr.title]': 'null',
    '[class.flush]': 'flush()',
    '(document:keydown.escape)': 'closeOnEscape($event)',
    '(document:keydown)': 'save($event)',
  },
  template: `
    <div class="backdrop"></div>
    <div class="window-handle"></div>
    <section
      class="panel"
      role="dialog"
      aria-modal="true"
      [attr.aria-label]="title() | t"
      [style.width.px]="width()"
    >
      <header>
        <h2>{{ title() | t }}</h2>
        <app-icon-button icon="close" label="Close" (pressed)="closed.emit()" />
      </header>
      <div class="content"><ng-content /></div>
      <footer><ng-content select="[dialog-footer]" /></footer>
    </section>
  `,
  styleUrl: './dialog-frame.css',
})
export class DialogFrame {
  readonly title = input.required<string>();
  readonly width = input(520);
  /** The content goes to the edges and scrolls by itself. */
  readonly flush = input(false);
  readonly closed = output<void>();

  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);

  /** Dialogs draw in page order: the last one is in front. */
  private onTop(): boolean {
    return [...document.querySelectorAll('app-dialog-frame')].at(-1) === this.host.nativeElement;
  }

  protected save(event: KeyboardEvent): void {
    if (isSaveShortcut(event) && this.onTop()) {
      event.preventDefault();
      // A disabled button ignores the click.
      this.host.nativeElement.querySelector<HTMLButtonElement>('button[data-save]')?.click();
    }
  }

  /** Escape already handled, by a menu over the dialog, leaves it open. */
  protected closeOnEscape(event: Event): void {
    if (!event.defaultPrevented && this.onTop()) {
      // Whatever is under this dialog stays open.
      event.preventDefault();
      this.closed.emit();
    }
  }
}
