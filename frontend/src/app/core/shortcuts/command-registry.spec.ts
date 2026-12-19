import { signal } from '@angular/core';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { CommandRegistry, type Command } from './command-registry';

const STORAGE_KEY = 'rivet.shortcuts';

function command(identifier: string, partial: Partial<Command> = {}): Command {
  return {
    identifier,
    title: identifier,
    group: 'Test',
    run: vi.fn(),
    ...partial,
  };
}

function pressCtrl(key: string): KeyboardEvent {
  const event = new KeyboardEvent('keydown', {
    key,
    ctrlKey: true,
    bubbles: true,
    cancelable: true,
  });
  document.body.dispatchEvent(event);
  return event;
}

describe('CommandRegistry', () => {
  beforeEach(() => localStorage.clear());

  it('registers commands, replaces one of the same identifier, and removes them', () => {
    const registry = new CommandRegistry();
    const remove = registry.register(command('first'), command('second'));
    registry.register(command('first', { title: 'Replaced' }));
    expect(
      registry
        .commands()
        .map((candidate) => candidate.title)
        .sort(),
    ).toEqual(['Replaced', 'second']);
    remove();
    expect(registry.commands()).toEqual([]);
  });

  it('runs the available command whose shortcut is pressed', () => {
    const registry = new CommandRegistry();
    const open = command('palette.open', { shortcut: 'Mod+K' });
    registry.register(open);
    const event = pressCtrl('k');
    expect(open.run).toHaveBeenCalledOnce();
    expect(event.defaultPrevented).toBe(true);
  });

  it('leaves the keys of an unavailable command alone', () => {
    const registry = new CommandRegistry();
    const share = command('file.shareLink', {
      shortcut: 'Mod+L',
      available: () => false,
    });
    registry.register(share);
    const event = pressCtrl('l');
    expect(share.run).not.toHaveBeenCalled();
    expect(event.defaultPrevented).toBe(false);
    registry.run('file.shareLink');
    expect(share.run).not.toHaveBeenCalled();
  });

  it('lists every command with its availability and the reason it is off', () => {
    const registry = new CommandRegistry();
    const selected = signal(false);
    registry.register(
      command('file.info', {
        available: selected,
        reason: () => 'Needs a selected entry',
      }),
      command('settings.open'),
    );
    const byIdentifier = (identifier: string) =>
      registry.withAvailability().find((item) => item.command.identifier === identifier);
    expect(byIdentifier('file.info')).toMatchObject({
      available: false,
      reason: 'Needs a selected entry',
    });
    expect(byIdentifier('settings.open')).toMatchObject({
      available: true,
      reason: undefined,
    });
    selected.set(true);
    expect(byIdentifier('file.info')).toMatchObject({
      available: true,
      reason: undefined,
    });
    expect(registry.available().map((candidate) => candidate.identifier)).toContain('file.info');
  });

  it('changes, turns off and restores a shortcut, kept on this computer', () => {
    const registry = new CommandRegistry();
    registry.register(command('transfers.toggle', { shortcut: 'Mod+J' }));
    const shortcut = () => registry.commands()[0].shortcut;

    registry.changeShortcut('transfers.toggle', 'Mod+Shift+T');
    expect(shortcut()).toBe('Mod+Shift+T');
    expect(JSON.parse(localStorage.getItem(STORAGE_KEY)!)).toEqual({
      'transfers.toggle': 'Mod+Shift+T',
    });

    registry.changeShortcut('transfers.toggle', '');
    expect(shortcut()).toBe('');

    registry.changeShortcut('transfers.toggle', undefined);
    expect(shortcut()).toBe('Mod+J');
    expect(registry.defaultShortcut('transfers.toggle')).toBe('Mod+J');
  });

  it('applies the overrides stored by an earlier launch', () => {
    localStorage.setItem(STORAGE_KEY, JSON.stringify({ 'palette.open': 'Mod+P' }));
    const registry = new CommandRegistry();
    registry.register(command('palette.open', { shortcut: 'Mod+K' }));
    expect(registry.commands()[0].shortcut).toBe('Mod+P');
    expect(registry.defaultShortcut('palette.open')).toBe('Mod+K');
  });

  it('runs no command for a shortcut turned off', () => {
    localStorage.setItem(STORAGE_KEY, JSON.stringify({ 'palette.open': '' }));
    const registry = new CommandRegistry();
    const open = command('palette.open', { shortcut: 'Mod+K' });
    registry.register(open);
    pressCtrl('k');
    expect(open.run).not.toHaveBeenCalled();
  });
});
