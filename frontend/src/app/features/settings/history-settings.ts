import { Component, inject } from '@angular/core';
import { Service as History, type Settings } from '@backend/features/history';
import { Service as Runner, type Settings as RunnerSettings } from '@backend/features/runner';
import { ConfirmationStore } from '@core/dialogs/confirmation-store';
import { ToastStore } from '@core/notifications/toast-store';
import { NumberField } from './number-field';
import { SettingsDraft } from './settings-draft';

const MEGABYTE = 1024 * 1024;

/** What is kept of sent requests and runs. */
@Component({
  selector: 'app-history-settings',
  imports: [NumberField],
  template: `
    <section>
      <h3 class="card-title">Requests</h3>
      <div class="card">
        <label class="row">
          <span class="row-text"><span class="row-label">Keep a history</span><span class="row-hint">Every send, with its response</span></span>
          <input type="checkbox" class="switch" [checked]="values().enabled" (change)="draft.change({ enabled: $any($event.target).checked })" />
        </label>
        <div class="row">
          <span class="row-text"><span class="row-label">Keep for</span><span class="row-hint">0 keeps entries until the limit below</span></span>
          <app-number-field [value]="values().retentionDays" [maximum]="3650" unit="days" label="Keep for" (changed)="draft.change({ retentionDays: $event })" />
        </div>
        <div class="row">
          <span class="row-text"><span class="row-label">Most entries</span></span>
          <app-number-field [value]="values().maximumEntries" [minimum]="10" [maximum]="100000" [step]="10" label="Most entries" (changed)="draft.change({ maximumEntries: $event })" />
        </div>
        <label class="row">
          <span class="row-text"><span class="row-label">Keep response bodies</span><span class="row-hint">Off keeps only the status, headers and timing</span></span>
          <input type="checkbox" class="switch" [checked]="values().keepBodies" (change)="draft.change({ keepBodies: $any($event.target).checked })" />
        </label>
        @if (values().keepBodies) {
          <div class="row">
            <span class="row-text"><span class="row-label">Largest body kept</span></span>
            <app-number-field [value]="megabytes(values().bodyLimitBytes)" [minimum]="1" [maximum]="1024" unit="MB" label="Largest body kept" (changed)="draft.change({ bodyLimitBytes: $event * mega })" />
          </div>
        }
        <div class="row">
          <span class="row-text"><span class="row-label">Clear the history</span><span class="row-hint">Deletes every entry and stored body</span></span>
          <button type="button" class="button danger" (click)="clear()">Clear</button>
        </div>
      </div>
    </section>
    <section>
      <h3 class="card-title">Runs</h3>
      <div class="card">
        <div class="row">
          <span class="row-text"><span class="row-label">Runs kept per collection</span></span>
          <app-number-field [value]="runner.values().keptRuns" [minimum]="1" [maximum]="1000" label="Runs kept per collection" (changed)="runner.change({ keptRuns: $event })" />
        </div>
        <label class="row">
          <span class="row-text"><span class="row-label">Keep response bodies of runs</span></span>
          <input type="checkbox" class="switch" [checked]="runner.values().keepBodies" (change)="runner.change({ keepBodies: $any($event.target).checked })" />
        </label>
      </div>
    </section>
  `,
  styleUrls: ['./settings-section.css', './settings-card.css'],
})
export class HistorySettings {
  private readonly confirmation = inject(ConfirmationStore);
  private readonly toasts = inject(ToastStore);
  protected readonly mega = MEGABYTE;
  protected readonly draft = new SettingsDraft<Settings>({ enabled: true, retentionDays: 30, maximumEntries: 1000, keepBodies: true, bodyLimitBytes: 5 * MEGABYTE }, () => History.Settings(), async (values) => {
    await History.SaveSettings(values);
    return values;
  });
  protected readonly values = this.draft.values;
  protected readonly runner = new SettingsDraft<RunnerSettings>({ keepBodies: false, keptRuns: 20 }, () => Runner.Settings(), async (values) => {
    await Runner.SaveSettings(values);
    return values;
  });

  protected megabytes(bytes: number): number {
    return Math.round(bytes / MEGABYTE);
  }

  protected async clear(): Promise<void> {
    if (await this.confirmation.ask({ title: 'Clear the history?', message: 'Every entry and its stored response is deleted. This cannot be undone.', confirmLabel: 'Clear', tone: 'danger' })) {
      await History.Clear();
      this.toasts.show('The history is cleared.', 'success');
    }
  }
}
