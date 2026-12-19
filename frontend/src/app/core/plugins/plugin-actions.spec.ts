import { describe, expect, it } from 'vitest';
import type { Action, UserInterface } from '@backend/features/plugins';
import {
  acceptedShortcut,
  pluginCommandIdentifier,
  pluginCommands,
  pluginStatusBarItems,
} from './plugin-actions';

function action(partial: Partial<Action>): Action {
  return {
    identifier: 'docs',
    title: 'Docs',
    tooltip: '',
    icon: '',
    url: '',
    command: '',
    shortcut: '',
    ...partial,
  };
}

function plugin(partial: Partial<UserInterface>): UserInterface {
  return {
    pluginIdentifier: 'glow',
    pluginName: 'Glow',
    styles: [],
    statusBarItems: [],
    commands: [],
    ...partial,
  };
}

describe('pluginCommandIdentifier', () => {
  it('names the command after the plugin and the action', () => {
    expect(pluginCommandIdentifier('glow', 'docs')).toBe('plugin.glow.docs');
  });
});

describe('pluginStatusBarItems', () => {
  it('lists the items of every plugin in order, with a tooltip and a known icon', () => {
    const items = pluginStatusBarItems([
      plugin({ statusBarItems: [action({ url: 'https://example.com', icon: 'globe' })] }),
      plugin({
        pluginIdentifier: 'night',
        pluginName: 'Night',
        statusBarItems: [action({ identifier: 'home', title: 'Home', tooltip: 'Go home', icon: 'nothing' })],
      }),
      plugin({ pluginIdentifier: 'empty', statusBarItems: null }),
    ]);
    expect(items.map((item) => item.identifier)).toEqual(['plugin.glow.docs', 'plugin.night.home']);
    expect(items[0].tooltip).toBe('Docs');
    expect(items[0].icon).toBe('globe');
    expect(items[1].tooltip).toBe('Go home');
    expect(items[1].icon).toBeUndefined();
  });
});

describe('pluginCommands', () => {
  it('keeps the action and the plugin name, for the palette group', () => {
    const commands = pluginCommands([
      plugin({ commands: [action({ command: 'settings.open', shortcut: 'Mod+Alt+G' })] }),
    ]);
    expect(commands).toHaveLength(1);
    expect(commands[0].pluginName).toBe('Glow');
    expect(commands[0].shortcut).toBe('Mod+Alt+G');
    expect(commands[0].action.command).toBe('settings.open');
  });
});

describe('acceptedShortcut', () => {
  it('accepts a shortcut with Mod or Control that is free', () => {
    expect(acceptedShortcut('Mod+Alt+G', ['Mod+S'])).toBe('Mod+Alt+G');
    expect(acceptedShortcut('Control+G', [])).toBe('Control+G');
  });

  it('refuses a shortcut that would swallow typing', () => {
    expect(acceptedShortcut('G', [])).toBeUndefined();
    expect(acceptedShortcut('Alt+G', [])).toBeUndefined();
    expect(acceptedShortcut('Shift+G', [])).toBeUndefined();
  });

  it('refuses a shortcut the application uses, whatever its case', () => {
    expect(acceptedShortcut('mod+s', ['Mod+S'])).toBeUndefined();
  });

  it('gives nothing for no shortcut', () => {
    expect(acceptedShortcut(undefined, [])).toBeUndefined();
    expect(acceptedShortcut('', [])).toBeUndefined();
  });
});
