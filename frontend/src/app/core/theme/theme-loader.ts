import { inject, Injectable } from '@angular/core';
import { Appearance, type Theme } from '@backend/domain';
import { Service as ThemesService } from '@backend/features/themes';
import { onRuntimeEvent } from '@core/runtime/runtime-events';
import type { ThemeDefinition } from './theme-definition';
import { ThemeStore } from './theme-store';

/** Loads the bundled, user and plugin themes from the backend. */
@Injectable({ providedIn: 'root' })
export class ThemeLoader {
  private readonly themeStore = inject(ThemeStore);

  constructor() {
    void this.refresh();
    onRuntimeEvent('themes:changed', () => void this.refresh());
  }

  async refresh(): Promise<void> {
    const themes = (await ThemesService.List()) ?? [];
    this.themeStore.setCustomThemes(themes.map(toDefinition));
  }
}

function toDefinition(theme: Theme): ThemeDefinition {
  return {
    identifier: theme.identifier,
    name: theme.name,
    appearance: theme.appearance === Appearance.AppearanceDark ? 'dark' : 'light',
    tokens: definedValues(theme.tokens),
  };
}

function definedValues(
  values: Record<string, string | undefined> | null | undefined,
): Record<string, string> {
  const defined: Record<string, string> = {};
  for (const [name, value] of Object.entries(values ?? {})) {
    if (value !== undefined) {
      defined[name] = value;
    }
  }
  return defined;
}
