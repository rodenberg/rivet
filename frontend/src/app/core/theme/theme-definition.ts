/** Whether a theme is light or dark. */
export type Appearance = 'light' | 'dark';

/** Theme chosen by the user; `system` follows the operating system. */
export type AppearancePreference = 'system' | Appearance;

/**
 * A theme loaded from a JSON file or a plugin. Tokens override the CSS custom
 * properties of `styles.css`, such as `--color-accent`.
 */
export interface ThemeDefinition {
  identifier: string;
  name: string;
  appearance: Appearance;
  tokens: Record<string, string>;
}
