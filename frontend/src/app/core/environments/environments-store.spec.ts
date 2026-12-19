import { describe, expect, it } from 'vitest';
import type { Listed } from '@backend/features/environments';
import { environmentKey, whereIfNeeded } from './environments-store';

const listed = (name: string, collectionIdentifier = '', collectionName = ''): Listed => ({ name, collectionIdentifier, collectionName, color: '', extends: '', variableCount: 0, active: false, problem: '' });

describe('whereIfNeeded', () => {
  const list = [listed('Local'), listed('Production', 'c1', 'Orders'), listed('production', 'c2', 'Pets'), listed('Staging', 'c1', 'Orders'), listed('staging')];

  it('tells the collection only of names that are there twice', () => {
    expect(list.map((environment) => whereIfNeeded(environment, list))).toEqual(['', 'Orders', 'Pets', 'Orders', 'Rivet']);
  });

  it('keys them apart', () => {
    expect(new Set(list.map(environmentKey)).size).toBe(list.length);
  });
});
