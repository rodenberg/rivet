import { Injectable, signal } from '@angular/core';
import { Service as Prompts } from '@backend/features/prompts';
import type { PromptRequestedEvent, PromptResolvedEvent } from '@backend/domain';
import { onRuntimeEvent } from '@core/runtime/runtime-events';

/**
 * The questions a send asks in the middle: an untrusted certificate, a
 * prompt variable, a file outside the collection. One shows at a time.
 */
@Injectable({ providedIn: 'root' })
export class PromptsStore {
  readonly pending = signal<PromptRequestedEvent[]>([]);

  constructor() {
    void Prompts.Pending().then((prompts) => this.pending.set(prompts ?? []));
    onRuntimeEvent<PromptRequestedEvent>('prompts:requested', (prompt) => this.pending.update((list) => [...list, prompt]));
    onRuntimeEvent<PromptResolvedEvent>('prompts:resolved', (event) =>
      this.pending.update((list) => list.filter((prompt) => prompt.identifier !== event.identifier)),
    );
  }

  async answer(identifier: string, choice: string, values: Record<string, string> = {}): Promise<void> {
    this.pending.update((list) => list.filter((prompt) => prompt.identifier !== identifier));
    try {
      await Prompts.Answer(identifier, { choice, values });
    } catch {
      // The send stopped waiting meanwhile.
    }
  }
}
