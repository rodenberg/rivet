import { Injectable, signal } from '@angular/core';

/** What the user answered: the main action, the alternative one, or nothing. */
export type ConfirmationChoice = 'confirmed' | 'alternative' | 'cancelled';

/** A question asked before a destructive action. */
export interface Confirmation {
  title: string;
  message: string;
  confirmLabel: string;
  tone: 'primary' | 'danger';
  /** Only an acknowledgement button, for a warning. */
  acknowledgeOnly?: boolean;
  /** A second way forward, offered beside the main action. */
  alternativeLabel?: string;
  resolve: (choice: ConfirmationChoice) => void;
}

/** Asks the user to confirm an action through the confirmation dialog. */
@Injectable({ providedIn: 'root' })
export class ConfirmationStore {
  readonly pending = signal<Confirmation | undefined>(undefined);

  async ask(options: Omit<Confirmation, 'resolve' | 'alternativeLabel'>): Promise<boolean> {
    return (await this.choose(options)) === 'confirmed';
  }

  /** Asks with an alternative action besides the main one. */
  choose(options: Omit<Confirmation, 'resolve'>): Promise<ConfirmationChoice> {
    return new Promise((resolve) => this.pending.set({ ...options, resolve }));
  }

  answer(confirmed: boolean): void {
    this.settle(confirmed ? 'confirmed' : 'cancelled');
  }

  settle(choice: ConfirmationChoice): void {
    this.pending()?.resolve(choice);
    this.pending.set(undefined);
  }
}
