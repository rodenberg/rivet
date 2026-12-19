import type { PaletteScope } from '@core/workspace/panels-store';
import type { IconName } from '@shared/icon';

/** A line of the palette: a request, a collection, an environment or a command. */
export interface PaletteEntry {
  identifier: string;
  title: string;
  detail: string;
  group: string;
  icon?: IconName;
  /** A request's method, shown as a badge in place of the icon. */
  method?: string;
  requestType?: string;
  /** Text matched besides the title and detail, such as a URL. */
  keywords?: string;
  shortcut?: string;
  /** Why the entry cannot run now; it shows greyed with this reason. */
  unavailable?: string;
  run: () => void;
  /** What Mod+Enter does. */
  runAlternative?: () => void;
}

/** Splits a query into lower case words. */
function wordsOf(query: string): string[] {
  return query.toLowerCase().split(/\s+/).filter(Boolean);
}

/**
 * How well a word matches a text: 3 at the start, 2 at the start of a word,
 * 1 inside, 0.5 as a subsequence of letters (fuzzy), 0 not at all.
 */
export function wordScore(text: string, word: string): number {
  const position = text.indexOf(word);
  if (position === 0) return 3;
  if (position > 0) return /[\s/._\-:]/.test(text[position - 1]) ? 2 : 1;
  let index = 0;
  for (const character of text) {
    if (character === word[index]) index++;
    if (index === word.length) return 0.5;
  }
  return 0;
}

/**
 * Keeps the entries that match every word of the query, best first:
 * matches in the title count double; unavailable entries go last.
 */
export function filterEntries(entries: PaletteEntry[], query: string): PaletteEntry[] {
  const words = wordsOf(query);
  if (words.length === 0) {
    return [...entries].sort((first, second) => Number(!!first.unavailable) - Number(!!second.unavailable));
  }
  const scored: { entry: PaletteEntry; score: number; index: number }[] = [];
  entries.forEach((entry, index) => {
    const title = entry.title.toLowerCase();
    const rest = `${entry.detail} ${entry.group} ${entry.keywords ?? ''}`.toLowerCase();
    let score = 0;
    for (const word of words) {
      const best = Math.max(wordScore(title, word) * 2, wordScore(rest, word));
      if (best === 0) return;
      score += best;
    }
    scored.push({ entry, score: entry.unavailable ? score - 100 : score, index });
  });
  return scored.sort((first, second) => second.score - first.score || first.index - second.index).map(({ entry }) => entry);
}

/** The scopes of the palette, in the order they show and Tab goes through them. */
export const PALETTE_SCOPES: readonly { scope: PaletteScope; label: string }[] = [
  { scope: 'all', label: 'All' },
  { scope: 'requests', label: 'Requests' },
  { scope: 'collections', label: 'Collections' },
  { scope: 'environments', label: 'Environments' },
  { scope: 'commands', label: 'Commands' },
];

const PREFIXES: Record<string, PaletteScope> = { '>': 'commands', '@': 'environments', '#': 'collections' };

/** A query's scope prefix: "> run" searches the commands for "run". */
export function readPrefix(query: string): { scope?: PaletteScope; query: string } {
  const scope = PREFIXES[query.charAt(0)];
  return scope ? { scope, query: query.slice(1).trim() } : { query };
}

/** The scope `offset` places after `current`, going round at either end. */
export function neighbourScope(current: PaletteScope, offset: number): PaletteScope {
  const index = PALETTE_SCOPES.findIndex((entry) => entry.scope === current);
  const count = PALETTE_SCOPES.length;
  return PALETTE_SCOPES[(((index + offset) % count) + count) % count].scope;
}
