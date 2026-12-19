import { describe, expect, it } from 'vitest';
import { bulkToRows, moveRow, rowsToBulk } from './key-value-rows';

describe('bulk edit', () => {
  const rows = [
    { name: 'Accept', value: 'application/json', description: 'What we read', disabled: false },
    { name: 'X-Debug', value: '1', description: '', disabled: true },
  ];

  it('writes one row per line, commented when off', () => {
    expect(rowsToBulk(rows)).toBe('Accept: application/json\n// X-Debug: 1');
  });

  it('reads the lines back and keeps descriptions by name', () => {
    expect(bulkToRows(rowsToBulk(rows), rows)).toEqual(rows);
  });

  it('keeps colons in values and skips blank lines', () => {
    expect(bulkToRows('\nAuthorization: Bearer a:b\n\n//\nflag', [])).toEqual([
      { name: 'Authorization', value: 'Bearer a:b', description: '', disabled: false },
      { name: 'flag', value: '', description: '', disabled: false },
    ]);
  });
});

describe('moveRow', () => {
  it('moves a row without changing the input', () => {
    const input = ['a', 'b', 'c', 'd'];
    expect(moveRow(input, 0, 2)).toEqual(['b', 'c', 'a', 'd']);
    expect(moveRow(input, 3, 0)).toEqual(['d', 'a', 'b', 'c']);
    expect(input).toEqual(['a', 'b', 'c', 'd']);
  });
});
