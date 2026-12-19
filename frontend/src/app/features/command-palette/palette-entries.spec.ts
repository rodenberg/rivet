import { describe, expect, it } from 'vitest';
import { filterEntries, neighbourScope, PALETTE_SCOPES, readPrefix, wordScore, type PaletteEntry } from './palette-entries';

function entry(title: string, partial: Partial<PaletteEntry> = {}): PaletteEntry {
  return { identifier: title, title, detail: '', group: 'Commands', run: () => undefined, ...partial };
}

const titles = (entries: PaletteEntry[]) => entries.map((candidate) => candidate.title);

describe('wordScore', () => {
  it('ranks a start above a word start above inside above fuzzy', () => {
    expect(wordScore('list orders', 'list')).toBe(3);
    expect(wordScore('list orders', 'ord')).toBe(2);
    expect(wordScore('list orders', 'ders')).toBe(1);
    expect(wordScore('list orders', 'lsto')).toBe(0.5);
    expect(wordScore('list orders', 'xyz')).toBe(0);
  });
});

describe('filterEntries', () => {
  const entries = [
    entry('Delete order', { detail: 'Orders API / Admin' }),
    entry('List orders', { detail: 'Orders API', keywords: '{{base}}/orders GET' }),
    entry('Send the request', { unavailable: 'No request' }),
    entry('Settings'),
  ];

  it('keeps every entry for an empty query, unavailable ones last', () => {
    expect(titles(filterEntries(entries, '  '))).toEqual(['Delete order', 'List orders', 'Settings', 'Send the request']);
  });

  it('needs every word, in any order, and ranks title matches first', () => {
    expect(titles(filterEntries(entries, 'orders list'))).toEqual(['List orders']);
    expect(titles(filterEntries(entries, 'order'))[0]).toBe('Delete order');
  });

  it('matches keywords such as the URL, and fuzzy words', () => {
    expect(titles(filterEntries(entries, '{{base}}'))).toEqual(['List orders']);
    expect(titles(filterEntries(entries, 'stngs'))).toEqual(['Settings']);
  });

  it('puts unavailable entries after available ones', () => {
    expect(titles(filterEntries(entries, 'sett'))).toEqual(['Settings', 'Send the request']);
  });
});

describe('prefixes and scopes', () => {
  it('reads > @ and # as scopes', () => {
    expect(readPrefix('> run')).toEqual({ scope: 'commands', query: 'run' });
    expect(readPrefix('@prod')).toEqual({ scope: 'environments', query: 'prod' });
    expect(readPrefix('#orders')).toEqual({ scope: 'collections', query: 'orders' });
    expect(readPrefix('list')).toEqual({ query: 'list' });
  });

  it('goes round the scopes both ways', () => {
    expect(neighbourScope('all', 1)).toBe('requests');
    expect(neighbourScope('all', -1)).toBe('commands');
    expect(neighbourScope('commands', 1)).toBe('all');
    expect(PALETTE_SCOPES).toHaveLength(5);
  });
});
