import { SETTINGS_INDEX } from './settings-index';
import { SETTINGS_SECTIONS, type SectionDefinition } from './settings-sections';

/** A page of the settings, or one of its settings when it has a label. */
export interface SettingsMatch {
  section: SectionDefinition;
  label?: string;
  tab?: string;
}

/** Lower case and without accents. */
function simplified(text: string): string {
  return text.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();
}

/**
 * The pages and settings whose texts hold every word typed, those named so
 * first. Texts match in the language of the interface and in English.
 */
export function searchSettings(
  query: string,
  translate: (text: string) => string = (text) => text,
): SettingsMatch[] {
  const words = simplified(query).split(/\s+/).filter(Boolean);
  if (words.length === 0) {
    return [];
  }
  const textOf = (...texts: (string | undefined)[]): string =>
    texts
      .filter((text): text is string => text !== undefined)
      .map((text) => simplified(`${text} ${translate(text)}`))
      .join(' ');
  const holds = (text: string): boolean => words.every((word) => text.includes(word));

  const named: SettingsMatch[] = [];
  const described: SettingsMatch[] = [];
  const sort = (match: SettingsMatch, name: string, description: string | undefined): void => {
    if (holds(textOf(name))) {
      named.push(match);
    } else if (holds(textOf(name, description))) {
      described.push(match);
    }
  };
  for (const section of SETTINGS_SECTIONS) {
    sort({ section }, section.label, section.description);
  }
  for (const section of SETTINGS_SECTIONS) {
    for (const { label, hint, tab } of SETTINGS_INDEX[section.identifier] ?? []) {
      sort({ section, label, tab }, label, hint);
    }
  }
  return [...named, ...described];
}
