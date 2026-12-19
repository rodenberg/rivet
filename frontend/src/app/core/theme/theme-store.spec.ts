import { TestBed } from '@angular/core/testing';
import { beforeEach, describe, expect, it } from 'vitest';
import type { ThemeDefinition } from './theme-definition';
import { ThemeStore } from './theme-store';

const theme = (identifier: string, appearance: 'light' | 'dark'): ThemeDefinition => ({
  identifier,
  name: identifier,
  appearance,
  tokens: { '--color-background': '#000000' },
});

describe('ThemeStore', () => {
  beforeEach(() => {
    localStorage.clear();
    TestBed.resetTestingModule();
  });

  it('cycles light, dark and system, and remembers the choice', () => {
    const store = TestBed.inject(ThemeStore);
    expect(store.preference()).toBe('system');
    store.cyclePreference();
    expect(store.preference()).toBe('light');
    store.cyclePreference();
    expect(store.preference()).toBe('dark');
    store.cyclePreference();
    expect(store.preference()).toBe('system');
    store.setPreference('dark');
    expect(localStorage.getItem('rivet.appearance')).toBe('dark');
  });

  it('brings back the dark theme chosen after a detour through light', () => {
    const store = TestBed.inject(ThemeStore);
    store.setCustomThemes([theme('ember', 'dark'), theme('clay', 'light')]);

    store.chooseTheme('dark', 'ember');
    expect(store.appearance()).toBe('dark');
    expect(store.customTheme()?.identifier).toBe('ember');

    store.setPreference('light');
    expect(store.customTheme()).toBeUndefined();

    store.setPreference('dark');
    expect(store.customTheme()?.identifier).toBe('ember');
  });

  it('goes back to the default theme of an appearance', () => {
    const store = TestBed.inject(ThemeStore);
    store.setCustomThemes([theme('ember', 'dark')]);
    store.chooseTheme('dark', 'ember');

    store.chooseTheme('dark', '');
    expect(store.customTheme()).toBeUndefined();
    expect(store.appearance()).toBe('dark');
  });

  it('applies the tokens of a custom theme and removes them after', () => {
    const store = TestBed.inject(ThemeStore);
    store.setCustomThemes([theme('ember', 'dark')]);
    store.chooseTheme('dark', 'ember');
    TestBed.tick();
    const root = document.documentElement;
    expect(root.dataset['theme']).toBe('dark');
    expect(root.style.getPropertyValue('--color-background')).toBe('#000000');

    store.chooseTheme('dark', '');
    TestBed.tick();
    expect(root.style.getPropertyValue('--color-background')).toBe('');
  });
});
