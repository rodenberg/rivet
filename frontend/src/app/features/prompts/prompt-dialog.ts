import { Component, computed, inject, linkedSignal } from '@angular/core';
import { PromptsStore } from '@core/prompts/prompts-store';
import { DialogFrame } from '@shared/dialog-frame';
import { Icon } from '@shared/icon';

/**
 * A question a send asks in the middle: an untrusted certificate, prompt
 * variables, a file outside the collection, or an address to paste.
 */
@Component({
  selector: 'app-prompt-dialog',
  imports: [DialogFrame, Icon],
  template: `
    @if (prompt(); as prompt) {
      <app-dialog-frame [title]="prompt.title" [width]="540" (closed)="answer('cancel')">
        <p>{{ prompt.message }}</p>
        @switch (prompt.kind) {
          @case ('certificate') {
            <dl class="details">
              <dt>Subject</dt><dd>{{ prompt.details?.['subject'] }}</dd>
              <dt>Issuer</dt><dd>{{ prompt.details?.['issuer'] }}</dd>
              <dt>Valid</dt><dd>{{ day(prompt.details?.['notBefore']) }} to {{ day(prompt.details?.['notAfter']) }}</dd>
              <dt>SHA-256</dt><dd class="monospace small">{{ prompt.details?.['fingerprint'] }}</dd>
            </dl>
          }
          @case ('outsideFile') {
            <p class="monospace">{{ prompt.details?.['file'] }}</p>
          }
          @default {
            @for (question of prompt.questions ?? []; track question) {
              <label class="field">
                <span class="field-label">{{ question }}</span>
                <input class="text-input" [value]="values()[question] ?? ''" (input)="setValue(question, $any($event.target).value)" (keydown.enter)="answer('answer')" />
              </label>
            }
          }
        }
        <div dialog-footer>
          <button class="button" type="button" (click)="answer('cancel')">Cancel</button>
          @switch (prompt.kind) {
            @case ('certificate') {
              <button class="button" type="button" (click)="answer('once')">Send once anyway</button>
              <button class="button primary" type="button" (click)="answer('trust')"><app-icon name="shieldWarning" [size]="14" /> Trust for this host</button>
            }
            @case ('outsideFile') {
              <button class="button primary" type="button" (click)="answer('once')">Send it</button>
            }
            @default {
              <button class="button primary" type="button" data-save (click)="answer('answer')">Continue</button>
            }
          }
        </div>
      </app-dialog-frame>
    }
  `,
  styles: `
    .details {
      display: grid;
      grid-template-columns: max-content minmax(0, 1fr);
      gap: var(--space-3) var(--space-6);
      font-size: var(--text-sm);
    }
    dt {
      color: var(--color-text-muted);
    }
    dd {
      margin: 0;
      word-break: break-all;
    }
    .small {
      font-size: var(--text-xs);
    }
    .field {
      margin-top: var(--space-4);
    }
  `,
})
export class PromptDialog {
  private readonly store = inject(PromptsStore);
  protected readonly prompt = computed(() => this.store.pending()[0]);
  protected readonly values = linkedSignal<Record<string, string>>(() => {
    this.prompt();
    return {};
  });

  protected setValue(question: string, value: string): void {
    this.values.update((values) => ({ ...values, [question]: value }));
  }

  protected answer(choice: string): void {
    const prompt = this.prompt();
    if (prompt) void this.store.answer(prompt.identifier, choice, this.values());
  }

  protected day(value: string | undefined): string {
    return value ? new Date(value).toLocaleDateString() : '';
  }
}
