import { Component, computed, inject, linkedSignal } from '@angular/core';
import { TextPromptStore } from '@core/dialogs/text-prompt-store';
import { DialogFrame } from '@shared/dialog-frame';
import { Autofocus } from '@shared/autofocus';

/** The dialog of the text prompts: one field, Cancel and a confirm button. */
@Component({
  selector: 'app-text-prompt-dialog',
  imports: [DialogFrame, Autofocus],
  template: `
    @if (store.pending(); as prompt) {
      <app-dialog-frame [title]="prompt.title" [width]="440" (closed)="store.answer(undefined)">
        <label class="field">
          <span class="field-label">{{ prompt.label }}</span>
          <input
            class="text-input"
            autofocus
            [class.monospace]="prompt.monospace"
            [value]="value()"
            [placeholder]="prompt.placeholder ?? ''"
            (input)="value.set($any($event.target).value)"
            (keydown.enter)="confirm()"
          />
          @if (problem()) {
            <span class="field-error">{{ problem() }}</span>
          }
        </label>
        <div dialog-footer>
          <button class="button" type="button" (click)="store.answer(undefined)">Cancel</button>
          <button class="button primary" type="button" data-save [disabled]="!!problem() || !value().trim()" (click)="confirm()">{{ prompt.confirmLabel }}</button>
        </div>
      </app-dialog-frame>
    }
  `,
})
export class TextPromptDialog {
  protected readonly store = inject(TextPromptStore);
  protected readonly value = linkedSignal(() => this.store.pending()?.value ?? '');
  protected readonly problem = computed(() => this.store.pending()?.validate?.(this.value()));

  protected confirm(): void {
    if (this.problem() || !this.value().trim()) return;
    this.store.answer(this.value().trim());
  }
}
