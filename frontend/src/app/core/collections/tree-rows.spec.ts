import { describe, expect, it } from 'vitest';
import { ItemKind, RequestType, type Item } from '@backend/domain';
import type { Summary } from '@backend/features/collections';
import { treeRows } from './tree-rows';
import { countRequests, findItem, parentOf } from './collections-store';
import { folderChoices, safeFolderName } from './folder-choices';

function request(relativePath: string, name: string, method = 'GET', url = ''): Item {
  return { relativePath, kind: ItemKind.ItemRequest, name, type: RequestType.RequestHTTP, method, sequence: 0, tags: [], broken: false, problem: '', unsupported: false, hasScripts: false, expanded: false, url, children: null };
}

function folder(relativePath: string, name: string, children: Item[], expanded = false): Item {
  return { ...request(relativePath, name), kind: ItemKind.ItemFolder, method: '', expanded, children };
}

function summary(identifier: string, name: string, expanded = true): Summary {
  return { identifier, name, path: `/tmp/${name}`, position: 0, expanded, activeEnvironment: '', missing: false, problem: '', readOnly: false, requestCount: 0, hasScripts: false, scriptsAllowed: null, historyExcluded: false, defaultEnvironment: '' };
}

const tree = folder('', 'root', [
  request('List orders.yml', 'List orders', 'GET', '{{base}}/orders'),
  folder('Admin', 'Admin', [request('Admin/Delete order.yml', 'Delete order', 'DELETE', '{{base}}/orders/:id'), folder('Admin/Deep', 'Deep', [request('Admin/Deep/Ping.yml', 'Ping')])]),
]);

describe('treeRows', () => {
  it('hides the content of closed folders and collections', () => {
    const rows = treeRows([summary('c1', 'Orders')], { c1: tree }, '');
    expect(rows.map((row) => `${row.depth}:${row.kind}:${row.name}`)).toEqual(['0:collection:Orders', '1:request:List orders', '1:folder:Admin']);
    expect(rows[0].count).toBe(3);
    expect(treeRows([summary('c1', 'Orders', false)], { c1: tree }, '').length).toBe(1);
  });

  it('shows the content of an open folder', () => {
    const open = folder('', 'root', [folder('Admin', 'Admin', [request('Admin/Delete order.yml', 'Delete order')], true)]);
    const rows = treeRows([summary('c1', 'Orders')], { c1: open }, '');
    expect(rows.map((row) => row.name)).toEqual(['Orders', 'Admin', 'Delete order']);
    expect(rows[2].key).toBe('c1:Admin/Delete order.yml');
  });

  it('filters by name, URL or method and opens the folders on the way', () => {
    const byName = treeRows([summary('c1', 'Orders', false)], { c1: tree }, 'ping');
    expect(byName.map((row) => row.name)).toEqual(['Orders', 'Admin', 'Deep', 'Ping']);
    const byURL = treeRows([summary('c1', 'Orders')], { c1: tree }, ':id');
    expect(byURL.map((row) => row.name)).toEqual(['Orders', 'Admin', 'Delete order']);
    const byMethod = treeRows([summary('c1', 'Orders')], { c1: tree }, 'delete');
    expect(byMethod.map((row) => row.name)).toContain('Delete order');
  });

  it('drops a collection with no match', () => {
    expect(treeRows([summary('c1', 'Orders')], { c1: tree }, 'nothing here')).toEqual([]);
  });

  it('shows a collection whose tree is not loaded with its summary count', () => {
    const rows = treeRows([{ ...summary('c2', 'Missing'), missing: true, requestCount: 4 }], {}, '');
    expect(rows).toHaveLength(1);
    expect(rows[0].missing).toBe(true);
    expect(rows[0].count).toBe(4);
  });
});

describe('tree helpers', () => {
  it('finds items by path', () => {
    expect(findItem(tree, 'Admin/Deep/Ping.yml')?.name).toBe('Ping');
    expect(findItem(tree, 'Admin')?.kind).toBe('folder');
    expect(findItem(tree, 'Nope.yml')).toBeUndefined();
  });

  it('counts requests in nested folders', () => {
    expect(countRequests(tree)).toBe(3);
  });

  it('gives the parent folder of a path', () => {
    expect(parentOf('Admin/Deep/Ping.yml')).toBe('Admin/Deep');
    expect(parentOf('Ping.yml')).toBe('');
  });

  it('lists the root and every folder for a select', () => {
    expect(folderChoices(tree).map((choice) => choice.path)).toEqual(['', 'Admin', 'Admin/Deep']);
    expect(folderChoices(undefined)).toHaveLength(1);
  });

  it('makes a safe folder name', () => {
    expect(safeFolderName('Orders: v2/beta')).toBe('Orders- v2-beta');
    expect(safeFolderName('  ')).toBe('Untitled');
    expect(safeFolderName('..hidden')).toBe('hidden');
  });
});
