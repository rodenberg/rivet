import { Component } from '@angular/core';
import { Service as Network, type ScriptSettings } from '@backend/features/network';
import { NumberField } from './number-field';
import { SettingsDraft } from './settings-draft';

/** How long a script may run and whether it may send requests. */
@Component({
  selector: 'app-script-settings',
  imports: [NumberField],
  template: `
    <section>
      <div class="card">
        <div class="row">
          <span class="row-text"><span class="row-label">Script timeout</span><span class="row-hint">A script running longer is stopped and the send fails</span></span>
          <app-number-field [value]="values().timeoutMilliseconds" [minimum]="100" [maximum]="600000" [step]="100" unit="ms" label="Script timeout" (changed)="draft.change({ timeoutMilliseconds: $event })" />
        </div>
        <label class="row">
          <span class="row-text"><span class="row-label">Allow scripts to send requests</span><span class="row-hint">bru.sendRequest and bru.runRequest</span></span>
          <input type="checkbox" class="switch" [checked]="values().allowRequests" (change)="draft.change({ allowRequests: $any($event.target).checked })" />
        </label>
      </div>
    </section>
    <p class="muted note">Whether a collection's scripts run at all is asked the first time it is opened, and can be changed in its settings.</p>
  `,
  styleUrls: ['./settings-section.css', './settings-card.css'],
  styles: `
    .note {
      font-size: var(--text-sm);
    }
  `,
})
export class ScriptSettingsPage {
  protected readonly draft = new SettingsDraft<ScriptSettings>({ timeoutMilliseconds: 10000, allowRequests: true }, () => Network.ScriptSettings(), async (values) => {
    await Network.SaveScriptSettings(values);
    return values;
  });
  protected readonly values = this.draft.values;
}
