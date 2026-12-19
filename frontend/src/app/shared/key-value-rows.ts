import type { KeyValue } from '@backend/domain';

/**
 * Bulk text of a table: one "name: value" per line, "//" in front of a
 * row that is turned off.
 */
export function rowsToBulk(rows: KeyValue[]): string {
  return rows.map((row) => `${row.disabled ? '// ' : ''}${row.name}: ${row.value}`).join('\n');
}

/** Reads bulk text back into rows, keeping descriptions by name. */
export function bulkToRows(text: string, previous: KeyValue[]): KeyValue[] {
  const descriptions = new Map(previous.map((row) => [row.name, row.description]));
  return text
    .split('\n')
    .map((line) => line.trim())
    .filter((line) => line !== '' && line !== '//')
    .map((line) => {
      const disabled = line.startsWith('//');
      const content = disabled ? line.slice(2).trim() : line;
      const colon = content.indexOf(':');
      const name = (colon < 0 ? content : content.slice(0, colon)).trim();
      const value = colon < 0 ? '' : content.slice(colon + 1).trim();
      return { name, value, description: descriptions.get(name) ?? '', disabled };
    });
}

/** Moves a row from one place to another. */
export function moveRow<Row>(rows: Row[], from: number, to: number): Row[] {
  const copy = [...rows];
  const [moved] = copy.splice(from, 1);
  copy.splice(to, 0, moved);
  return copy;
}
