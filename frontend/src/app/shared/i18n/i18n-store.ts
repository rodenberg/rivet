import { Injectable, computed, effect, signal } from '@angular/core';

/** A language of the interface; system follows the computer. */
export type LanguageChoice = 'system' | 'en';
type Language = Exclude<LanguageChoice, 'system'>;

const LANGUAGE_STORAGE_KEY = 'rivet.language';
type Dictionary = Record<string, string>;
/** Each dictionary loads when its language is chosen, out of the initial bundle. */
const DICTIONARIES: Record<Language, () => Promise<Dictionary>> = {
  en: () => Promise.resolve({}),
};
const RIGHT_TO_LEFT: ReadonlySet<Language> = new Set();

/**
 * Translates the interface. English texts are the keys, so a text without
 * translation shows in English; placeholders such as {name} are filled in.
 */
@Injectable({ providedIn: 'root' })
export class I18nStore {
  readonly choice = signal<LanguageChoice>(readChoice());
  readonly language = computed<Language>(() => {
    const choice = this.choice();
    return choice === 'system' ? systemLanguage() : choice;
  });

  private readonly dictionary = signal<{
    language: Language;
    texts: Dictionary;
  }>({
    language: 'en',
    texts: {},
  });

  constructor() {
    effect(() => {
      const language = this.language();
      void DICTIONARIES[language]().then((texts) => {
        if (this.language() === language) {
          this.dictionary.set({ language, texts });
        }
      });
    });
    effect(() => {
      const language = this.language();
      document.documentElement.lang = language;
      document.documentElement.dir = RIGHT_TO_LEFT.has(language) ? 'rtl' : 'ltr';
    });
  }

  choose(choice: LanguageChoice): void {
    this.choice.set(choice);
    try {
      localStorage.setItem(LANGUAGE_STORAGE_KEY, choice);
    } catch {
      // The choice applies to this session only.
    }
  }

  /** The text in the language of the interface, with its placeholders filled. */
  t(text: string, values: Record<string, string | number> = {}): string {
    const translated = this.dictionary().texts[text] ?? text;
    return translated.replace(/\{(\w+)\}/g, (placeholder, name: string) =>
      name in values ? String(values[name]) : placeholder,
    );
  }
}

function readChoice(): LanguageChoice {
  try {
    const stored = localStorage.getItem(LANGUAGE_STORAGE_KEY);
    return stored && ['system', 'en'].includes(stored) ? (stored as LanguageChoice) : 'system';
  } catch {
    return 'system';
  }
}

function systemLanguage(): Language {
  const code = (navigator.language || 'en').slice(0, 2).toLowerCase();
  return code in DICTIONARIES ? (code as Language) : 'en';
}
