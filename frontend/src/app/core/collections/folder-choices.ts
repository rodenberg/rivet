import { ItemKind, type Item } from '@backend/domain';

/** A folder a request can go in, indented by depth for a select. */
export interface FolderChoice {
  path: string;
  label: string;
}

/** The collection root and its folders, in tree order. */
export function folderChoices(root: Item | undefined): FolderChoice[] {
  const choices: FolderChoice[] = [{ path: '', label: '(the collection root)' }];
  const walk = (item: Item, depth: number) => {
    for (const child of item.children ?? []) {
      if (child.kind !== ItemKind.ItemFolder) continue;
      choices.push({ path: child.relativePath, label: `${'\u00a0\u00a0'.repeat(depth)}${child.name}` });
      walk(child, depth + 1);
    }
  };
  if (root) walk(root, 0);
  return choices;
}

/** The folder name a collection name becomes, as the backend makes it. */
export function safeFolderName(name: string): string {
  return name.trim().replace(/[/\\:*?"<>|\u0000-\u001f]/g, '-').replace(/^\.+/, '') || 'Untitled';
}
