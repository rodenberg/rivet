import { Component, inject } from '@angular/core';
import { ConfirmationStore } from '@core/dialogs/confirmation-store';
import { DialogFrame } from '@shared/dialog-frame';
import { Autofocus } from '@shared/autofocus';
import { TranslatePipe } from '@shared/i18n/translate-pipe';

/** Asks the pending confirmation of the confirmation store. */
@Component({
  selector: 'app-confirmation-dialog',
  imports: [TranslatePipe, DialogFrame, Autofocus],
  template: `
    @if (confirmations.pending(); as pending) {
      <app-dialog-frame
        [title]="pending.title"
        [width]="440"
        (closed)="confirmations.answer(false)"
      >
        <p>{{ pending.message | t }}</p>
        <ng-container dialog-footer>
          @if (!pending.acknowledgeOnly) {
            <button type="button" class="button" (click)="confirmations.answer(false)">
              {{ 'Cancel' | t }}
            </button>
          }
          @if (pending.alternativeLabel) {
            <button type="button" class="button" (click)="confirmations.settle('alternative')">
              {{ pending.alternativeLabel | t }}
            </button>
          }
          <button
            type="button"
            class="button"
            autofocus
            [class.danger]="pending.tone === 'danger'"
            [class.primary]="pending.tone === 'primary'"
            (click)="confirmations.answer(true)"
          >
            {{ pending.confirmLabel | t }}
          </button>
        </ng-container>
      </app-dialog-frame>
    }
  `,
  styles: `
    p {
      margin: 0;
      color: var(--color-text-muted);
    }
  `,
})
export class ConfirmationDialog {
  protected readonly confirmations = inject(ConfirmationStore);
}
