import { ItemKind, type Item } from '@backend/domain';
import type { Summary } from '@backend/features/collections';

/** A visible row of the sidebar tree. */
export interface TreeRow {
  key: string;
  kind: 'collection' | 'folder' | 'request';
  collectionIdentifier: string;
  relativePath: string;
  name: string;
  depth: number;
  expanded: boolean;
  method: string;
  type: string;
  count: number;
  broken: boolean;
  missing: boolean;
  unsupported: boolean;
}

/** Whether a request matches the filter by name, URL or method. */
function matches(item: Item, needle: string): boolean {
  return item.name.toLowerCase().includes(needle) || (item.url ?? '').toLowerCase().includes(needle) || (item.method ?? '').toLowerCase() === needle;
}

function countRequests(item: Item): number {
  return (item.children ?? []).reduce((total, child) => total + (child.kind === ItemKind.ItemRequest ? 1 : countRequests(child)), 0);
}

/**
 * Flattens the open collections into the rows to draw: closed folders hide
 * their content. With a filter, only matching requests show, with their
 * folders open.
 */
export function treeRows(collections: Summary[], trees: Record<string, Item>, filter: string): TreeRow[] {
  const needle = filter.trim().toLowerCase();
  const rows: TreeRow[] = [];
  for (const collection of collections) {
    const root = trees[collection.identifier];
    const childRows: TreeRow[] = [];
    if (root) addChildren(root, collection.identifier, 1, needle, childRows);
    if (needle && !childRows.length && !collection.name.toLowerCase().includes(needle)) continue;
    const expanded = needle ? true : collection.expanded;
    rows.push({
      key: collection.identifier,
      kind: 'collection',
      collectionIdentifier: collection.identifier,
      relativePath: '',
      name: collection.name,
      depth: 0,
      expanded,
      method: '',
      type: '',
      count: root ? countRequests(root) : collection.requestCount,
      broken: !!collection.problem && !collection.missing,
      missing: collection.missing,
      unsupported: false,
    });
    if (expanded) rows.push(...childRows);
  }
  return rows;
}

function addChildren(parent: Item, collection: string, depth: number, needle: string, rows: TreeRow[]): boolean {
  let any = false;
  for (const item of parent.children ?? []) {
    if (item.kind === ItemKind.ItemFolder) {
      const nested: TreeRow[] = [];
      const hasMatch = addChildren(item, collection, depth + 1, needle, nested);
      if (needle && !hasMatch && !item.name.toLowerCase().includes(needle)) continue;
      const expanded = needle ? true : item.expanded;
      rows.push({
        key: `${collection}:${item.relativePath}`,
        kind: 'folder',
        collectionIdentifier: collection,
        relativePath: item.relativePath,
        name: item.name,
        depth,
        expanded,
        method: '',
        type: '',
        count: countRequests(item),
        broken: false,
        missing: false,
        unsupported: false,
      });
      if (expanded) rows.push(...nested);
      any = true;
      continue;
    }
    if (needle && !matches(item, needle)) continue;
    rows.push({
      key: `${collection}:${item.relativePath}`,
      kind: 'request',
      collectionIdentifier: collection,
      relativePath: item.relativePath,
      name: item.name,
      depth,
      expanded: false,
      method: item.method,
      type: item.type,
      count: 0,
      broken: item.broken,
      missing: false,
      unsupported: item.unsupported,
    });
    any = true;
  }
  return any;
}
