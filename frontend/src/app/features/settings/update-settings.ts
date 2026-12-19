import { Component, computed, inject } from '@angular/core';
import { NOT_SET_UP_MESSAGE, UpdateStore } from '@core/updates/update-store';
import { SegmentedControl, type SegmentOption } from '@shared/segmented-control';
import { formatVersion } from '@shared/version-label';

/** Days a release waits before it is offered. */
const MINIMUM_AGES: SegmentOption<string>[] = [
  { value: '0', label: 'Right away' },
  { value: '1', label: '1 day' },
  { value: '3', label: '3 days' },
  { value: '7', label: '1 week' },
];

/** The version running, the check for a newer one, and when it is offered. */
@Component({
  selector: 'app-update-settings',
  imports: [SegmentedControl],
  template: `
    <section>
      <div class="card">
        <div class="row">
          <span class="row-text">
            <span class="row-label">Rivet {{ version() }}</span>
            <span class="row-hint" [class.available]="available()">{{ status() }}</span>
          </span>
          @if (updates.configured()) {
            @if (available()) {
              <button type="button" class="button primary" (click)="updates.openDialog()">See what's new</button>
            } @else {
              <button type="button" class="button" [disabled]="updates.phase() === 'checking'" (click)="updates.check()">Check now</button>
            }
          }
        </div>
        @if (updates.configured()) {
          <label class="row">
            <span class="row-text">
              <span class="row-label">Check for updates automatically</span>
              <span class="row-hint">Looks for a new version every few hours. This is the only request Rivet sends on its own</span>
            </span>
            <input type="checkbox" class="switch" [checked]="updates.automaticChecks()" (change)="updates.setAutomaticChecks($any($event.target).checked)" />
          </label>
          <div class="row">
            <span class="row-text">
              <span class="row-label">Wait before offering a release</span>
              <span class="row-hint">A release gets time to prove itself before it is offered</span>
            </span>
            <app-segmented-control [options]="minimumAges" [value]="minimumAge()" (valueChange)="updates.setMinimumReleaseAge(+$event)" />
          </div>
        }
      </div>
    </section>
  `,
  styleUrls: ['./settings-section.css', './settings-card.css'],
  styles: `
    .row-hint.available {
      color: var(--color-accent);
    }
  `,
})
export class UpdateSettings {
  protected readonly updates = inject(UpdateStore);
  protected readonly minimumAges = MINIMUM_AGES;
  protected readonly version = computed(() => formatVersion(this.updates.currentVersion()));
  protected readonly minimumAge = computed(() => String(this.updates.minimumReleaseAge()));
  protected readonly available = computed(() => this.updates.phase() === 'available');

  /** Where the check stands, in a few words. */
  protected readonly status = computed(() => {
    if (!this.updates.configured()) {
      return `${NOT_SET_UP_MESSAGE} Rivet never checks for a new version.`;
    }
    switch (this.updates.phase()) {
      case 'checking':
        return 'Checking…';
      case 'up-to-date':
        return 'Up to date';
      case 'available':
        return `${formatVersion(this.updates.release()?.version)} is available`;
      case 'downloading':
      case 'installing':
        return 'Updating…';
      case 'ready':
        return 'Restart to update';
      default:
        return 'Updates download in the background and apply when you restart';
    }
  });
}
