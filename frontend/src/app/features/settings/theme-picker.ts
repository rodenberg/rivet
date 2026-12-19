import { Component, computed, inject, input, signal } from '@angular/core';
import { Service as ThemesService } from '@backend/features/themes';
import { ThemeLoader } from '@core/theme/theme-loader';
import type { Appearance } from '@core/theme/theme-definition';
import { ThemeStore } from '@core/theme/theme-store';
import { Icon } from '@shared/icon';
import { IconButton } from '@shared/icon-button';
import { TranslatePipe } from '@shared/i18n/translate-pipe';

/** A theme as the picker shows it. */
interface ThemeChoice {
  identifier: string;
  name: string;
  background: string;
  accent: string;
}

/** The themes of styles.css, chosen with an empty identifier. */
const DEFAULT_THEMES: Record<Appearance, ThemeChoice> = {
  light: {
    identifier: '',
    name: 'Rivet light',
    background: '#f6f7f8',
    accent: '#6b4fd8',
  },
  dark: {
    identifier: '',
    name: 'Rivet dark',
    background: '#16181d',
    accent: '#a48bff',
  },
};

/** The bundled, user and plugin themes, with a preview of their colors. */
@Component({
  selector: 'app-theme-picker',
  imports: [TranslatePipe, Icon, IconButton],
  template: `
    @if (!compact()) {
      <div class="heading">
        <span class="field-label">{{ 'Themes' | t }}</span>
        <app-icon-button icon="refresh" label="Reload the themes" (pressed)="loader.refresh()" />
      </div>
    }
    @for (group of groups(); track group.appearance) {
      <div class="group">
        <span class="group-label">
          <app-icon [name]="group.appearance === 'dark' ? 'moon' : 'sun'" [size]="12" />
          {{ group.label | t }}
        </span>
        <div class="themes">
          @for (theme of group.themes; track theme.identifier) {
            <button
              type="button"
              [attr.aria-pressed]="themeStore.chosenThemes()[group.appearance] === theme.identifier"
              (click)="themeStore.chooseTheme(group.appearance, theme.identifier)"
            >
              <span class="swatch" [style.background]="theme.background">
                <span [style.background]="theme.accent"></span>
              </span>
              {{ theme.name | t }}
            </button>
          }
        </div>
      </div>
    }
    @if (!compact()) {
      <p class="field-hint">
        {{
          'One theme for each appearance: switching between light and dark brings back the one chosen. Drop a theme JSON file in'
            | t
        }}
        <span class="monospace">{{ directory() }}</span>{{ ', then reload.' | t }}
      </p>
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: var(--space-4);
    }
    .heading {
      display: flex;
      align-items: center;
      justify-content: space-between;
    }
    .group {
      display: flex;
      flex-direction: column;
      gap: var(--space-3);
    }
    .group-label {
      display: inline-flex;
      align-items: center;
      gap: var(--space-2);
      color: var(--color-text-subtle);
      font-size: var(--text-sm);
      font-weight: 500;
    }
    .themes {
      display: grid;
      grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
      gap: var(--space-4);
    }
    button {
      display: flex;
      align-items: center;
      gap: var(--space-4);
      padding: var(--space-4);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: var(--color-surface);
      cursor: pointer;
    }
    button[aria-pressed='true'] {
      border-color: var(--color-accent);
      box-shadow: 0 0 0 3px var(--color-accent-soft);
    }
    .swatch {
      display: flex;
      align-items: flex-end;
      justify-content: flex-end;
      width: 28px;
      height: 20px;
      padding: 4px;
      border: 1px solid var(--color-border);
      border-radius: var(--radius-sm);
    }
    .swatch span {
      width: 8px;
      height: 8px;
      border-radius: 50%;
    }
  `,
})
export class ThemePicker {
  /** Shows the themes alone, without the heading and the explanation. */
  readonly compact = input(false);
  protected readonly themeStore = inject(ThemeStore);
  /** The default theme of each appearance first, then the custom ones. */
  protected readonly groups = computed(() =>
    (['light', 'dark'] as const).map((appearance) => ({
      appearance,
      label: appearance === 'dark' ? 'Dark' : 'Light',
      themes: [
        DEFAULT_THEMES[appearance],
        ...this.themeStore
          .customThemes()
          .filter((theme) => theme.appearance === appearance)
          .map((theme) => ({
            identifier: theme.identifier,
            name: theme.name,
            background: theme.tokens['--color-background'],
            accent: theme.tokens['--color-accent'],
          })),
      ],
    })),
  );
  protected readonly loader = inject(ThemeLoader);
  protected readonly directory = signal('');

  constructor() {
    void ThemesService.Directory().then((directory) => this.directory.set(directory));
  }
}
