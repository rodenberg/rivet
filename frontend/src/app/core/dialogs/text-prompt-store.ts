import { Injectable, signal } from '@angular/core';

/** A question that wants one line of text. */
export interface TextPrompt {
  title: string;
  label: string;
  value: string;
  confirmLabel: string;
  placeholder?: string;
  monospace?: boolean;
  /** Returns a problem to show, or undefined when the text is fine. */
  validate?: (value: string) => string | undefined;
  resolve: (value: string | undefined) => void;
}

/** Asks for a name or a value in a small dialog. */
@Injectable({ providedIn: 'root' })
export class TextPromptStore {
  readonly pending = signal<TextPrompt | undefined>(undefined);

  ask(options: Omit<TextPrompt, 'resolve'>): Promise<string | undefined> {
    return new Promise((resolve) => this.pending.set({ ...options, resolve }));
  }

  answer(value: string | undefined): void {
    this.pending()?.resolve(value);
    this.pending.set(undefined);
  }
}
