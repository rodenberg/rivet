import { describe, expect, it } from 'vitest';
import { SETTINGS_INDEX } from './settings-index';
import { searchSettings } from './settings-search';
import { SETTINGS_SECTIONS } from './settings-sections';

describe('searchSettings', () => {
  it('finds nothing without a word', () => {
    expect(searchSettings('   ')).toEqual([]);
  });

  it('finds a page by its name', () => {
    const [first] = searchSettings('proxy');
    expect(first.section.identifier).toBe('proxy');
    expect(first.label).toBeUndefined();
  });

  it('finds a setting by its label, on its page', () => {
    const match = searchSettings('maximum redirects').find((candidate) => candidate.label);
    expect(match?.label).toBe('Maximum redirects');
    expect(match?.section.identifier).toBe('requests');
  });

  it('finds a setting by its hint, after those named so', () => {
    const matches = searchSettings('oauth');
    expect(matches.map((match) => match.label ?? match.section.label)).toContain('Sign in through the system browser');
    const named = searchSettings('timeout');
    expect(named[0].label).toBe('Timeout');
  });

  it('ignores case and accents', () => {
    expect(searchSettings('CÉRTIFICATES')[0]?.section.identifier).toBe('certificates');
  });

  it('matches a translated text as well as the English one', () => {
    const translate = (text: string) => (text === 'History' ? 'Historique' : text);
    expect(searchSettings('historique', translate)[0]?.section.identifier).toBe('history');
  });

  it('indexes sections that exist only', () => {
    const identifiers = new Set(SETTINGS_SECTIONS.map((section) => section.identifier));
    for (const section of Object.keys(SETTINGS_INDEX)) {
      expect(identifiers.has(section as never)).toBe(true);
    }
  });
});
