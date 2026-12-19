import { computed, effect, Injectable, signal } from '@angular/core';
import type { Appearance, AppearancePreference, ThemeDefinition } from './theme-definition';

const PREFERENCE_STORAGE_KEY = 'rivet.appearance';
const THEME_STORAGE_KEYS: Record<Appearance, string> = {
  light: 'rivet.theme.light',
  dark: 'rivet.theme.dark',
};
/** The single custom theme remembered by earlier versions. */
const LEGACY_THEME_STORAGE_KEY = 'rivet.custom-theme';
const DARK_MEDIA_QUERY = '(prefers-color-scheme: dark)';

/**
 * Applies the chosen appearance through a `data-theme` attribute on the
 * document, which the design tokens read, and overlays the tokens of a custom
 * theme. One theme is remembered for each appearance, so going back to dark
 * brings back the dark theme the user chose. The choices stay on this computer.
 */
@Injectable({ providedIn: 'root' })
export class ThemeStore {
  readonly preference = signal<AppearancePreference>(readPreference());
  readonly customThemes = signal<ThemeDefinition[]>([]);
  /** The theme chosen for each appearance; empty for the default one. */
  readonly chosenThemes = signal<Record<Appearance, string>>({
    light: readStoredValue(THEME_STORAGE_KEYS.light),
    dark: readStoredValue(THEME_STORAGE_KEYS.dark),
  });

  private readonly systemPrefersDark = signal(
    window.matchMedia?.(DARK_MEDIA_QUERY).matches ?? false,
  );
  private appliedTokenNames: string[] = [];

  /** The appearance on screen: the preference, or the system's. */
  readonly appearance = computed<Appearance>(() => {
    const preference = this.preference();
    if (preference === 'system') {
      return this.systemPrefersDark() ? 'dark' : 'light';
    }
    return preference;
  });

  readonly customTheme = computed(() => {
    const appearance = this.appearance();
    const identifier = this.chosenThemes()[appearance];
    return this.customThemes().find(
      (theme) => theme.identifier === identifier && theme.appearance === appearance,
    );
  });

  constructor() {
    window.matchMedia?.(DARK_MEDIA_QUERY).addEventListener('change', (event) => {
      this.systemPrefersDark.set(event.matches);
    });
    // Follows the preference, the chosen themes and the system alike.
    effect(() => this.apply(this.appearance(), this.customTheme()));
  }

  setPreference(preference: AppearancePreference): void {
    this.preference.set(preference);
    storeValue(PREFERENCE_STORAGE_KEY, preference);
  }

  /**
   * Chooses the theme of an appearance, empty for its default, and shows it:
   * the appearance switches to it unless the system already gives it.
   */
  chooseTheme(appearance: Appearance, identifier: string): void {
    this.chosenThemes.update((chosen) => ({
      ...chosen,
      [appearance]: identifier,
    }));
    storeValue(THEME_STORAGE_KEYS[appearance], identifier);
    if (this.appearance() !== appearance) {
      this.setPreference(appearance);
    }
  }

  setCustomThemes(themes: ThemeDefinition[]): void {
    this.customThemes.set(themes);
    this.adoptLegacyTheme(themes);
  }

  /** Cycles light, dark and system, for the keyboard shortcut. */
  cyclePreference(): void {
    const order: AppearancePreference[] = ['light', 'dark', 'system'];
    const next = order[(order.indexOf(this.preference()) + 1) % order.length];
    this.setPreference(next);
  }

  /** Files the theme of earlier versions under its appearance, once. */
  private adoptLegacyTheme(themes: ThemeDefinition[]): void {
    const legacy = readStoredValue(LEGACY_THEME_STORAGE_KEY);
    const theme = themes.find((candidate) => candidate.identifier === legacy);
    if (!theme) {
      return;
    }
    if (!this.chosenThemes()[theme.appearance]) {
      this.chosenThemes.update((chosen) => ({
        ...chosen,
        [theme.appearance]: theme.identifier,
      }));
      storeValue(THEME_STORAGE_KEYS[theme.appearance], theme.identifier);
    }
    storeValue(LEGACY_THEME_STORAGE_KEY, '');
  }

  private apply(appearance: Appearance, custom: ThemeDefinition | undefined): void {
    const root = document.documentElement;
    if (this.preference() === 'system' && !custom) {
      delete root.dataset['theme'];
    } else {
      root.dataset['theme'] = appearance;
    }

    for (const name of this.appliedTokenNames) {
      root.style.removeProperty(name);
    }
    const tokens = custom?.tokens ?? {};
    this.appliedTokenNames = Object.keys(tokens).filter((name) => name.startsWith('--'));
    for (const name of this.appliedTokenNames) {
      root.style.setProperty(name, tokens[name]);
    }
  }
}

function readPreference(): AppearancePreference {
  const stored = readStoredValue(PREFERENCE_STORAGE_KEY);
  return stored === 'light' || stored === 'dark' ? stored : 'system';
}

function readStoredValue(key: string): string {
  try {
    return localStorage.getItem(key) ?? '';
  } catch {
    return '';
  }
}

function storeValue(key: string, value: string): void {
  try {
    localStorage.setItem(key, value);
  } catch {
    // The choice still applies to this session.
  }
}
