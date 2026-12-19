import { Injectable, signal } from '@angular/core';

/** The two fonts of the interface, named after their design token. */
export type FontRole = 'sans' | 'mono';

const STORAGE_KEYS: Record<FontRole, string> = {
  sans: 'rivet.font.sans',
  mono: 'rivet.font.mono',
};
/** What follows a chosen font, should it not be installed. */
const GENERIC_FAMILIES: Record<FontRole, string> = {
  sans: 'sans-serif',
  mono: 'monospace',
};

/** The fonts offered for each role; the empty one keeps the stack of styles.css. */
export const FONT_CHOICES: Record<FontRole, string[]> = {
  sans: ['', 'Inter', 'Segoe UI', 'Roboto', 'Helvetica Neue', 'Arial', 'Verdana'],
  mono: [
    '',
    'JetBrains Mono',
    'Fira Code',
    'Cascadia Code',
    'Consolas',
    'Source Code Pro',
    'IBM Plex Mono',
    'Menlo',
  ],
};

/**
 * Sets the fonts chosen in the settings on the body, where they override the
 * tokens of the root and of the custom themes. The choices stay on this computer.
 */
@Injectable({ providedIn: 'root' })
export class FontStore {
  readonly fonts = signal<Record<FontRole, string>>({
    sans: readStoredValue(STORAGE_KEYS.sans),
    mono: readStoredValue(STORAGE_KEYS.mono),
  });

  constructor() {
    const fonts = this.fonts();
    applyFont('sans', fonts.sans);
    applyFont('mono', fonts.mono);
  }

  /** Applied at once, so the terminals measure the new font when the signal changes. */
  choose(role: FontRole, font: string): void {
    applyFont(role, font);
    this.fonts.update((fonts) => ({ ...fonts, [role]: font }));
    try {
      localStorage.setItem(STORAGE_KEYS[role], font);
    } catch {
      // The choice still applies to this session.
    }
  }
}

function applyFont(role: FontRole, font: string): void {
  const token = `--font-${role}`;
  if (font) {
    document.body.style.setProperty(token, `'${font}', ${GENERIC_FAMILIES[role]}`);
  } else {
    document.body.style.removeProperty(token);
  }
}

function readStoredValue(key: string): string {
  try {
    return localStorage.getItem(key) ?? '';
  } catch {
    return '';
  }
}
