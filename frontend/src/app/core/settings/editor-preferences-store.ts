import { Injectable, effect, signal } from '@angular/core';

/** How the code editors look and behave; kept on this computer. */
export interface EditorPreferences {
  fontSize: number;
  wrap: boolean;
  lineNumbers: boolean;
  tabSize: number;
  closeBrackets: boolean;
}

export const DEFAULT_EDITOR_PREFERENCES: EditorPreferences = {
  fontSize: 12,
  wrap: false,
  lineNumbers: true,
  tabSize: 2,
  closeBrackets: true,
};

const KEY = 'rivet.editor.preferences';

/** The editor preferences, applied to every editor as they change. */
@Injectable({ providedIn: 'root' })
export class EditorPreferencesStore {
  readonly preferences = signal<EditorPreferences>(read());

  constructor() {
    effect(() => {
      const preferences = this.preferences();
      document.documentElement.style.setProperty('--editor-font-size', `${preferences.fontSize}px`);
      try {
        localStorage.setItem(KEY, JSON.stringify(preferences));
      } catch {
        // Storage full: the preferences last until the window closes.
      }
    });
  }

  change(partial: Partial<EditorPreferences>): void {
    this.preferences.update((preferences) => ({ ...preferences, ...partial }));
  }
}

function read(): EditorPreferences {
  try {
    return { ...DEFAULT_EDITOR_PREFERENCES, ...JSON.parse(localStorage.getItem(KEY) ?? '{}') };
  } catch {
    return { ...DEFAULT_EDITOR_PREFERENCES };
  }
}
