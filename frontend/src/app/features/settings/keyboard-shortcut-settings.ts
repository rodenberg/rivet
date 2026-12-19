import { Component, DestroyRef, computed, inject, signal } from '@angular/core';
import { CommandRegistry } from '@core/shortcuts/command-registry';
import { shortcutOf } from '@core/shortcuts/shortcut-format';
import { IconButton } from '@shared/icon-button';
import { KeyboardHint } from '@shared/keyboard-hint';
import { TranslatePipe } from '@shared/i18n/translate-pipe';

/**
 * The commands that come with a shortcut, each one changeable or turned off
 * on this computer, such as to leave a key to another application.
 */
@Component({
  selector: 'app-keyboard-shortcut-settings',
  imports: [TranslatePipe, IconButton, KeyboardHint],
  template: `
    @for (group of groups(); track group.label) {
      <h3 class="card-title">{{ group.label | t }}</h3>
      <div class="card">
        @for (command of group.commands; track command.identifier) {
          <div class="row">
            <span class="row-text">
              <span class="row-label">{{ command.title | t }}</span>
            </span>
            <span class="controls">
              <button
                type="button"
                class="button small"
                [attr.aria-label]="'Change the shortcut' | t"
                (click)="recording.set(command.identifier)"
                (blur)="recording.set(undefined)"
              >
                @if (recording() === command.identifier) {
                  {{ 'Press the keys…' | t }}
                } @else if (command.shortcut) {
                  <app-keyboard-hint [shortcut]="command.shortcut" />
                } @else {
                  {{ 'None' | t }}
                }
              </button>
              @if (command.shortcut) {
                <app-icon-button
                  icon="close"
                  label="Turn the shortcut off"
                  [size]="14"
                  (pressed)="registry.changeShortcut(command.identifier, '')"
                />
              }
              @if (command.shortcut !== registry.defaultShortcut(command.identifier)) {
                <app-icon-button
                  icon="refresh"
                  label="Restore the default shortcut"
                  [size]="14"
                  (pressed)="registry.changeShortcut(command.identifier, undefined)"
                />
              }
            </span>
          </div>
        }
      </div>
    }
  `,
  styleUrl: './settings-card.css',
  styles: `
    .card + .card-title {
      margin-top: var(--space-8);
    }
    .controls {
      display: flex;
      align-items: center;
      gap: var(--space-2);
    }
  `,
})
export class KeyboardShortcutSettings {
  protected readonly registry = inject(CommandRegistry);
  /** The command whose new shortcut the next keys make. */
  protected readonly recording = signal<string | undefined>(undefined);
  protected readonly groups = computed(() => {
    const changeable = this.registry
      .commands()
      .filter((command) => this.registry.defaultShortcut(command.identifier));
    const labels = [...new Set(changeable.map((command) => command.group))];
    return labels.map((label) => ({
      label,
      commands: changeable.filter((command) => command.group === label),
    }));
  });

  constructor() {
    // Before the registry, so the keys being recorded run no command.
    const listener = (event: KeyboardEvent) => this.record(event);
    window.addEventListener('keydown', listener, { capture: true });
    inject(DestroyRef).onDestroy(() =>
      window.removeEventListener('keydown', listener, { capture: true }),
    );
  }

  private record(event: KeyboardEvent): void {
    const identifier = this.recording();
    if (!identifier) {
      return;
    }
    event.preventDefault();
    event.stopPropagation();
    if (event.key === 'Escape') {
      this.recording.set(undefined);
      return;
    }
    const shortcut = shortcutOf(event);
    // A key without Ctrl, Alt or Command would be taken from every text field.
    const withModifier = event.ctrlKey || event.metaKey || event.altKey;
    if (!shortcut || !withModifier) {
      return;
    }
    this.registry.changeShortcut(identifier, shortcut);
    this.recording.set(undefined);
  }
}
