import { describe, expect, it } from 'vitest';
import type { Request } from '@backend/domain';
import type { Preview } from '@backend/features/importing';
import { contentsOf, defaultTarget, importLabel, NEW_COLLECTION, type ImportEntry } from './import-plan';

function entry(partial: Partial<Preview>): ImportEntry {
  const preview: Preview = { format: '', name: 'x', requests: 0, folders: 0, environments: 0, translated: 0, notes: [], request: null, summary: '', ...partial };
  return { key: 'x', input: { path: '/x', url: '', text: '' }, preview };
}
const api = entry({ requests: 48, folders: 6 });
const environment = entry({ environments: 1 });
const curl = entry({ requests: 1, request: {} as Request });

describe('defaultTarget', () => {
  it('puts a whole API in a new collection, even with one in focus', () => {
    expect(defaultTarget([api], 'c1', ['c1'])).toBe(NEW_COLLECTION);
    expect(defaultTarget([api, environment], 'c1', ['c1'])).toBe(NEW_COLLECTION);
  });

  it('does not use a collection in focus that cannot be written', () => {
    expect(defaultTarget([curl], 'missing', [])).toBe(NEW_COLLECTION);
    expect(defaultTarget([curl], 'missing', ['c1'])).toBe('c1');
  });

  it('puts a cURL command in an open collection', () => {
    expect(defaultTarget([curl], 'c2', ['c1', 'c2'])).toBe('c2');
    expect(defaultTarget([curl], '', ['c1', 'c2'])).toBe('c1');
    expect(defaultTarget([curl, environment], 'c2', ['c1', 'c2'])).toBe('c2');
  });
});

describe('texts', () => {
  it('adds up what is imported', () => {
    expect(importLabel([api, environment])).toBe('Import 48 requests and 1 environment');
    expect(importLabel([curl])).toBe('Import 1 request');
    expect(importLabel([])).toBe('Import');
  });

  it('says what an entry holds', () => {
    expect(contentsOf(api.preview)).toBe('48 requests, 6 folders');
    expect(contentsOf(entry({}).preview)).toBe('Empty');
  });
});
