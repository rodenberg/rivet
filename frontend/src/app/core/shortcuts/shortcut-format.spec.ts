import { describe, expect, it } from 'vitest';
import { formatShortcut, matchesShortcut, shortcutOf } from './shortcut-format';

function press(key: string, modifiers: Partial<KeyboardEvent> = {}): KeyboardEvent {
  return {
    key,
    ctrlKey: false,
    metaKey: false,
    altKey: false,
    shiftKey: false,
    ...modifiers,
  } as KeyboardEvent;
}

// The tests run outside macOS: Mod is Control.
describe('formatShortcut', () => {
  it('names each key, Mod as Ctrl outside macOS', () => {
    expect(formatShortcut('Mod+Shift+K')).toEqual(['Ctrl', 'Shift', 'K']);
    expect(formatShortcut('Mod+,')).toEqual(['Ctrl', ',']);
  });
});

describe('matchesShortcut', () => {
  it('matches the same key and modifiers, whatever the case', () => {
    expect(matchesShortcut(press('k', { ctrlKey: true }), 'Mod+K')).toBe(true);
    expect(matchesShortcut(press('K', { ctrlKey: true, shiftKey: true }), 'Mod+Shift+K')).toBe(
      true,
    );
  });

  it('refuses a missing or an extra modifier', () => {
    expect(matchesShortcut(press('k'), 'Mod+K')).toBe(false);
    expect(matchesShortcut(press('k', { ctrlKey: true, shiftKey: true }), 'Mod+K')).toBe(false);
    expect(matchesShortcut(press('j', { ctrlKey: true }), 'Mod+K')).toBe(false);
  });

  it('matches a punctuation key such as the comma of the settings', () => {
    expect(matchesShortcut(press(',', { ctrlKey: true }), 'Mod+,')).toBe(true);
  });
});

describe('shortcutOf', () => {
  it('writes a shortcut the same keys match again', () => {
    const event = press('b', { ctrlKey: true, altKey: true });
    const shortcut = shortcutOf(event);
    expect(shortcut).toBe('Mod+Alt+B');
    expect(matchesShortcut(event, shortcut!)).toBe(true);
    expect(matchesShortcut(press('b', { ctrlKey: true }), shortcut!)).toBe(false);
  });

  it('waits for a key other than a modifier, and refuses the plus', () => {
    expect(shortcutOf(press('Control', { ctrlKey: true }))).toBeUndefined();
    expect(shortcutOf(press('+', { ctrlKey: true }))).toBeUndefined();
  });
});
