import { onMacOS } from '@core/runtime/desktop-host';

/**
 * Shortcuts are written like "Mod+Shift+K": Mod is Command on macOS and
 * Control elsewhere.
 */
const MAC_SYMBOLS: Record<string, string> = {
  Mod: '⌘',
  Shift: '⇧',
  Alt: '⌥',
  Control: '⌃',
  Enter: '↵',
};
const OTHER_SYMBOLS: Record<string, string> = {
  Mod: 'Ctrl',
  Shift: 'Shift',
  Alt: 'Alt',
  Control: 'Ctrl',
  Enter: 'Enter',
};

/** Splits a shortcut into the labels of its keys. */
export function formatShortcut(shortcut: string): string[] {
  const symbols = onMacOS() ? MAC_SYMBOLS : OTHER_SYMBOLS;
  return shortcut.split('+').map((key) => symbols[key] ?? key.toUpperCase());
}

/** Reports whether a keyboard event matches a shortcut. */
export function matchesShortcut(event: KeyboardEvent, shortcut: string): boolean {
  const parts = shortcut.split('+');
  const key = parts[parts.length - 1].toLowerCase();
  const wantsMod = parts.includes('Mod');
  const wantsControl = parts.includes('Control');
  // Control is its own key on macOS only; elsewhere it is the Mod key.
  const modifiersMatch = onMacOS()
    ? event.metaKey === wantsMod && event.ctrlKey === wantsControl
    : event.ctrlKey === (wantsMod || wantsControl);
  return (
    (event.key.toLowerCase() === key || event.code === codeOf(key)) &&
    modifiersMatch &&
    event.shiftKey === parts.includes('Shift') &&
    event.altKey === parts.includes('Alt')
  );
}

/** The physical key of a character, for keys that Option or Shift change. */
const PUNCTUATION_CODES: Record<string, string> = {
  '[': 'BracketLeft',
  ']': 'BracketRight',
  '=': 'Equal',
  '-': 'Minus',
  ',': 'Comma',
  '.': 'Period',
  '/': 'Slash',
  ';': 'Semicolon',
  '\\': 'Backslash',
  '`': 'Backquote',
};

function codeOf(key: string): string {
  if (/^[0-9]$/.test(key)) return `Digit${key}`;
  if (/^[a-z]$/.test(key)) return `Key${key.toUpperCase()}`;
  return PUNCTUATION_CODES[key] ?? '';
}

const MODIFIER_KEYS = new Set(['Control', 'Shift', 'Alt', 'Meta']);

/**
 * Writes the shortcut a keyboard event presses, or nothing while only
 * modifiers are down. A plus cannot be told from the separator: it is refused.
 */
export function shortcutOf(event: KeyboardEvent): string | undefined {
  if (MODIFIER_KEYS.has(event.key) || event.key === '+') {
    return undefined;
  }
  const macOS = onMacOS();
  const modifiers = [
    (macOS ? event.metaKey : event.ctrlKey) && 'Mod',
    macOS && event.ctrlKey && 'Control',
    event.altKey && 'Alt',
    event.shiftKey && 'Shift',
  ].filter((modifier): modifier is string => modifier !== false);
  const key = event.key.length === 1 ? event.key.toUpperCase() : event.key;
  return [...modifiers, key].join('+');
}
