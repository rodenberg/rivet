import { Directive, output } from '@angular/core';

const MIDDLE_BUTTON = 1;

/** Tells a click of the mouse wheel, which closes a tab as in a browser. */
@Directive({
  selector: '[appMiddleClick]',
  host: {
    '(mousedown)': 'preventScrolling($event)',
    '(auxclick)': 'click($event)',
  },
})
export class MiddleClick {
  readonly appMiddleClick = output<MouseEvent>();

  /** On Windows, pressing the wheel over a bar that overflows starts scrolling it instead. */
  protected preventScrolling(event: MouseEvent): void {
    if (event.button === MIDDLE_BUTTON) {
      event.preventDefault();
    }
  }

  protected click(event: MouseEvent): void {
    if (event.button === MIDDLE_BUTTON) {
      event.preventDefault();
      this.appMiddleClick.emit(event);
    }
  }
}
