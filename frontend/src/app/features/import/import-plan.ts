import type { Input, Preview } from '@backend/features/importing';

/** Something to import: a file, an address or pasted text, recognised. */
export interface ImportEntry {
  key: string;
  input: Input;
  preview: Preview;
}

/** Where an import goes, besides the identifier of an open collection. */
export const NEW_COLLECTION = '@new';

/** Whether an entry holds environments and no request. */
export function onlyEnvironments(entry: ImportEntry): boolean {
  return entry.preview.requests === 0 && entry.preview.environments > 0;
}

/**
 * Where the requests go unless the user says otherwise: a whole API in a
 * new collection of its own, a cURL command in the collection in focus.
 */
export function defaultTarget(entries: ImportEntry[], focused: string, collections: string[]): string {
  const requests = entries.filter((entry) => !onlyEnvironments(entry));
  if (requests.length > 0 && requests.every((entry) => entry.preview.request)) {
    return (collections.includes(focused) ? focused : collections[0]) ?? NEW_COLLECTION;
  }
  return NEW_COLLECTION;
}

/** The Import button: "Import 48 requests and 1 environment". */
export function importLabel(entries: ImportEntry[]): string {
  const requests = entries.reduce((total, entry) => total + entry.preview.requests, 0);
  const environments = entries.reduce((total, entry) => total + entry.preview.environments, 0);
  const parts = [plural(requests, 'request'), plural(environments, 'environment')].filter(Boolean);
  return parts.length ? `Import ${parts.join(' and ')}` : 'Import';
}

/** What an entry holds: "48 requests, 6 folders". */
export function contentsOf(preview: Preview): string {
  return [plural(preview.requests, 'request'), plural(preview.folders, 'folder'), plural(preview.environments, 'environment')].filter(Boolean).join(', ') || 'Empty';
}

function plural(count: number, noun: string): string {
  return count ? `${count} ${noun}${count === 1 ? '' : 's'}` : '';
}
