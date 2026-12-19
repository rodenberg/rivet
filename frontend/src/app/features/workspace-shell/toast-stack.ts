import { Component, inject } from '@angular/core';
import { ToastStore, type Toast } from '@core/notifications/toast-store';
import { Icon, type IconName } from '@shared/icon';
import { TranslatePipe } from '@shared/i18n/translate-pipe';

const TONE_ICONS: Record<Toast['tone'], IconName> = {
  information: 'bell',
  success: 'check',
  warning: 'warning',
  error: 'close',
};

/** The short messages at the bottom of the window. */
@Component({
  selector: 'app-toast-stack',
  imports: [TranslatePipe, Icon],
  template: `
    @for (toast of toasts.toasts(); track toast.identifier) {
      <div
        class="toast"
        [class.detailed]="toast.details"
        [attr.data-tone]="toast.tone"
        role="status"
        (click)="toasts.dismiss(toast.identifier)"
      >
        <app-icon class="tone" [name]="toneIcons[toast.tone]" [size]="14" />
        <div class="message">
          <span class="headline">{{ toast.message | t }}</span>
          @if (toast.details; as details) {
            @if (details.summary) {
              <p class="summary">{{ details.summary }}</p>
            }
            @for (row of details.rows; track $index) {
              <div class="row">
                <span class="label">{{ row.label }}</span>
                <span class="value">{{ row.value }}</span>
              </div>
            }
          }
        </div>
        @if (toast.action; as action) {
          <button
            type="button"
            class="action"
            (click)="$event.stopPropagation(); action.run(); toasts.dismiss(toast.identifier)"
          >
            {{ action.label | t }}
          </button>
        }
      </div>
    }
  `,
  styles: `
    :host {
      position: fixed;
      right: var(--space-6);
      bottom: calc(var(--status-bar-height) + var(--space-6));
      z-index: 150;
      display: flex;
      flex-direction: column;
      align-items: flex-end;
      gap: var(--space-3);
      max-width: 420px;
    }
    .toast {
      display: flex;
      align-items: flex-start;
      gap: var(--space-4);
      padding: var(--space-4) var(--space-5);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: var(--color-surface-raised);
      box-shadow: var(--shadow-overlay);
      cursor: pointer;
      user-select: text;
    }
    .message {
      flex: 1;
      min-width: 0;
    }
    .toast.detailed {
      width: 420px;
      max-width: 100%;
      padding: var(--space-5) var(--space-6);
    }
    .detailed .headline {
      color: var(--color-text-strong);
      font-weight: 600;
    }
    .summary {
      margin: var(--space-1) 0 var(--space-3);
      color: var(--color-text-muted);
      font-size: var(--text-sm);
    }
    .row {
      display: flex;
      gap: var(--space-5);
      justify-content: space-between;
      padding: var(--space-1) 0;
    }
    .label {
      min-width: 0;
      overflow-wrap: anywhere;
    }
    .value {
      flex: none;
      color: var(--color-text-strong);
      font-weight: 500;
      font-variant-numeric: tabular-nums;
    }
    .action {
      flex: none;
      padding: 0 var(--space-3);
      border: none;
      border-radius: var(--radius-sm);
      background: var(--color-active);
      color: var(--color-text-strong);
      font-size: var(--text-sm);
      font-weight: 500;
      cursor: pointer;
    }
    .action:hover {
      background: var(--color-hover);
    }
    /* The tone shows in a small icon, not in a coloured edge. */
    .tone {
      margin-top: 2px;
      color: var(--color-info);
    }
    .toast[data-tone='success'] .tone {
      color: var(--color-success);
    }
    .toast[data-tone='warning'] .tone {
      color: var(--color-warning);
    }
    .toast[data-tone='error'] .tone {
      color: var(--color-danger);
    }
  `,
})
export class ToastStack {
  protected readonly toasts = inject(ToastStore);
  protected readonly toneIcons = TONE_ICONS;
}
