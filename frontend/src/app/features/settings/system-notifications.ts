import { Component, DestroyRef, inject, signal } from '@angular/core';
import { Service as NotificationsService, type SystemState } from '@backend/features/notifications';
import { ToastStore } from '@core/notifications/toast-store';
import { TranslatePipe } from '@shared/i18n/translate-pipe';

/** Whether the system lets the notifications through, with a way to check. */
@Component({
  selector: 'app-system-notifications',
  imports: [TranslatePipe],
  template: `
    @if (state(); as state) {
      <div class="card">
        <div class="row">
          <span class="row-text">
            <span class="row-label">{{ 'System permission' | t }}</span>
            @if (state.allowed) {
              <span class="row-hint">{{ 'The system lets notifications through' | t }}</span>
            } @else {
              <span class="row-hint blocked" role="alert">
                {{
                  'The system blocks notifications. Allow Rivet in its notification settings.'
                    | t
                }}
              </span>
            }
          </span>
          <span class="actions">
            @if (state.allowed) {
              <button type="button" class="button" (click)="test()">
                {{ 'Send a test' | t }}
              </button>
            } @else if (state.hasSettings) {
              <button type="button" class="button" (click)="openSettings()">
                {{ 'Open system settings' | t }}
              </button>
            }
          </span>
        </div>
      </div>
    }
  `,
  styleUrl: './settings-card.css',
  styles: `
    :host {
      display: block;
    }
    .blocked {
      color: var(--color-warning);
    }
    .actions {
      display: flex;
      gap: var(--space-4);
    }
  `,
})
export class SystemNotifications {
  private readonly toasts = inject(ToastStore);
  protected readonly state = signal<SystemState | undefined>(undefined);

  constructor() {
    // The user comes back from the system settings: read the answer again.
    const refresh = () => void this.refresh();
    window.addEventListener('focus', refresh);
    inject(DestroyRef).onDestroy(() => window.removeEventListener('focus', refresh));
    refresh();
  }

  protected async test(): Promise<void> {
    try {
      await NotificationsService.SendTest();
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  protected async openSettings(): Promise<void> {
    try {
      await NotificationsService.OpenSystemSettings();
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  private async refresh(): Promise<void> {
    this.state.set(await NotificationsService.SystemState());
  }
}
