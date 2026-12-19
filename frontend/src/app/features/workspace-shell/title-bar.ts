import { Component, inject } from '@angular/core';
import { Window } from '@wailsio/runtime';
import { PanelsStore } from '@core/workspace/panels-store';
import { ConsoleStore } from '@core/sending/console-store';
import { IconButton } from '@shared/icon-button';
import { KeyboardHint } from '@shared/keyboard-hint';
import { inDesktopHost, onWindows } from '@core/runtime/desktop-host';
import { EnvironmentSelector } from '@features/environments/environment-selector';
import { WindowControls } from './window-controls';

/** Whether a double click maximises the window: on a frameless window only. */
export function maximisesOnDoubleClick(frameless: boolean, draggable: string): boolean {
  return frameless && draggable.trim() === 'drag';
}

/** The draggable top bar: brand, palette entry, environment and three buttons. */
@Component({
  selector: 'app-title-bar',
  imports: [IconButton, KeyboardHint, WindowControls, EnvironmentSelector],
  template: `
    <span class="brand" aria-label="Rivet">
      <img class="brand-mark" src="logo.png" alt="" width="32" height="32" />
      <span>Rivet</span>
    </span>
    <button type="button" class="palette-entry" (click)="panels.openPalette()">
      <span>Search requests, collections and commands</span>
      <app-keyboard-hint shortcut="Mod+K" />
    </button>
    <div class="actions">
      <app-environment-selector />
      <span class="with-badge">
        <app-icon-button icon="terminal" label="Console (Cmd+J)" [active]="panels.consoleOpen()" (pressed)="toggleConsole()" />
        @if (console.unreadErrors() > 0 && !panels.consoleOpen()) {
          <span class="red-dot"></span>
        }
      </span>
      <app-icon-button icon="cookie" label="Cookies" (pressed)="panels.cookiesOpen.set(true)" />
      <app-icon-button icon="settings" label="Settings (Cmd+,)" (pressed)="panels.openSettings()" />
    </div>
    @if (withWindowControls) {
      <app-window-controls />
    }
  `,
  styleUrl: './title-bar.css',
  host: {
    '[class.with-window-controls]': 'withWindowControls',
    '(dblclick)': 'toggleMaximise($event)',
  },
})
export class TitleBar {
  protected readonly withWindowControls = inDesktopHost() && onWindows();
  protected readonly panels = inject(PanelsStore);
  protected readonly console = inject(ConsoleStore);

  protected toggleConsole(): void {
    this.panels.toggleConsole();
    this.console.markRead();
  }

  protected toggleMaximise(event: MouseEvent): void {
    const target = event.target instanceof Element ? event.target : undefined;
    const draggable = target ? getComputedStyle(target).getPropertyValue('--wails-draggable') : '';
    if (maximisesOnDoubleClick(this.withWindowControls, draggable)) {
      void Window.ToggleMaximise();
    }
  }
}
