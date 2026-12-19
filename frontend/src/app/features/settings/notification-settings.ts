import { Component, inject, signal } from '@angular/core';
import { Service as NotificationsService } from '@backend/features/notifications';
import { ToastStore } from '@core/notifications/toast-store';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { SystemNotifications } from './system-notifications';
import { NumberField } from './number-field';
import { Service as General, type Settings as GeneralSettingsValues } from '@backend/features/general';
import { SettingsDraft } from './settings-draft';

/** The kinds of notifications, each with its switch. */
const KINDS: { kind: string; label: string; hint: string }[] = [
  { kind: 'runFinished', label: 'Run finished', hint: '"Orders API: 42 passed, 1 failed"' },
  { kind: 'requestFinished', label: 'Request finished', hint: 'A long request, when Rivet is in the background' },
];

/**
 * A switch per kind of notification, the system notifications, and how long
 * a request must take before its end is notified.
 */
@Component({
  selector: 'app-notification-settings',
  imports: [TranslatePipe, SystemNotifications, NumberField],
  template: `
    <section>
      <h3 class="card-title">{{ 'Notify me when' | t }}</h3>
      <div class="card">
        @for (entry of kinds; track entry.kind) {
          <label class="row">
            <span class="row-text">
              <span class="row-label">{{ entry.label | t }}</span>
              <span class="row-hint">{{ entry.hint | t }}</span>
            </span>
            <input
              type="checkbox"
              class="switch"
              [checked]="enabled()[entry.kind] ?? true"
              (change)="toggle(entry.kind, $any($event.target).checked)"
            />
          </label>
        }
      </div>
    </section>
    <section>
      <h3 class="card-title">{{ 'System notifications' | t }}</h3>
      <div class="card">
        <label class="row">
          <span class="row-text"><span class="row-label">System notifications</span><span class="row-hint">Only while Rivet is not the front window</span></span>
          <input type="checkbox" class="switch" [checked]="general.values().systemNotifications" (change)="general.change({ systemNotifications: $any($event.target).checked })" />
        </label>
        <div class="row">
          <span class="row-text"><span class="row-label">Long requests</span><span class="row-hint">A request taking longer notifies when it ends</span></span>
          <app-number-field [value]="general.values().longRequestSeconds" [minimum]="1" [maximum]="3600" unit="s" label="Long requests" (changed)="general.change({ longRequestSeconds: $event })" />
        </div>
      </div>
    </section>
    <app-system-notifications />
  `,
  styleUrls: ['./settings-section.css', './settings-card.css'],
})
export class NotificationSettings {
  private readonly toasts = inject(ToastStore);
  protected readonly kinds = KINDS;
  protected readonly enabled = signal<Record<string, boolean>>({});
  protected readonly general = new SettingsDraft<GeneralSettingsValues>(
    { restoreTabs: true, previewTabs: true, confirmCloseUnsaved: true, autoSave: false, autoSaveDelayMs: 1000, defaultCollectionFolder: '', language: 'en', systemNotifications: true, longRequestSeconds: 10 },
    () => General.Settings(),
    async (values) => {
      await General.SaveSettings(values);
      return values;
    },
  );

  constructor() {
    void NotificationsService.Kinds().then((kinds) => this.enabled.set(definedFlags(kinds)));
  }

  protected async toggle(kind: string, enabled: boolean): Promise<void> {
    this.enabled.update((current) => ({ ...current, [kind]: enabled }));
    try {
      await NotificationsService.SetKindEnabled(kind, enabled);
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }
}

function definedFlags(
  kinds: Record<string, boolean | undefined> | null | undefined,
): Record<string, boolean> {
  const flags: Record<string, boolean> = {};
  for (const [kind, enabled] of Object.entries(kinds ?? {})) {
    flags[kind] = enabled ?? true;
  }
  return flags;
}
