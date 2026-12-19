import { Component, DestroyRef, inject, signal } from '@angular/core';
import { Window } from '@wailsio/runtime';
import { TranslatePipe } from '@shared/i18n/translate-pipe';

/**
 * The minimise, maximise and close buttons of the frameless window on
 * Windows, drawn with the system icon font so they look native.
 */
@Component({
  selector: 'app-window-controls',
  imports: [TranslatePipe],
  template: `
    <button type="button" [attr.aria-label]="'Minimise' | t" (click)="minimise()">&#xE921;</button>
    <button
      type="button"
      [attr.aria-label]="(maximised() ? 'Restore' : 'Maximise') | t"
      (click)="toggleMaximise()"
    >
      @if (maximised()) {
        &#xE923;
      } @else {
        &#xE922;
      }
    </button>
    <button type="button" class="close" [attr.aria-label]="'Close' | t" (click)="close()">
      &#xE8BB;
    </button>
  `,
  styles: `
    :host {
      display: flex;
      align-self: stretch;
      --wails-draggable: no-drag;
    }
    button {
      width: 46px;
      border: none;
      background: none;
      color: var(--color-text-strong);
      font-family: 'Segoe Fluent Icons', 'Segoe MDL2 Assets';
      font-size: 10px;
      cursor: default;
    }
    button:hover {
      background: var(--color-selection);
    }
    button.close:hover {
      background: #c42b1c;
      color: #fff;
    }
  `,
})
export class WindowControls {
  protected readonly maximised = signal(false);

  constructor() {
    const update = (): void => void this.readMaximised();
    update();
    window.addEventListener('resize', update);
    inject(DestroyRef).onDestroy(() => window.removeEventListener('resize', update));
  }

  protected minimise(): void {
    void Window.Minimise();
  }

  protected toggleMaximise(): void {
    void Window.ToggleMaximise();
  }

  protected close(): void {
    void Window.Close();
  }

  private async readMaximised(): Promise<void> {
    this.maximised.set(await Window.IsMaximised());
  }
}
