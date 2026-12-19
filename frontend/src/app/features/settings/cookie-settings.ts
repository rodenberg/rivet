import { Component, inject } from '@angular/core';
import { Service as Cookies, type Settings } from '@backend/features/cookies';
import { PanelsStore } from '@core/workspace/panels-store';
import { SettingsDraft } from './settings-draft';

/** Store, send, clear on exit, and the cookie jar. */
@Component({
  selector: 'app-cookie-settings',
  template: `
    <section>
      <div class="card">
        <label class="row">
          <span class="row-text"><span class="row-label">Store cookies</span><span class="row-hint">Keeps the cookies that responses set, like a browser</span></span>
          <input type="checkbox" class="switch" [checked]="values().store" (change)="draft.change({ store: $any($event.target).checked })" />
        </label>
        <label class="row">
          <span class="row-text"><span class="row-label">Send cookies</span><span class="row-hint">Adds the stored cookies that match a request</span></span>
          <input type="checkbox" class="switch" [checked]="values().send" (change)="draft.change({ send: $any($event.target).checked })" />
        </label>
        <label class="row">
          <span class="row-text"><span class="row-label">Clear the cookies on exit</span></span>
          <input type="checkbox" class="switch" [checked]="values().clearOnExit" (change)="draft.change({ clearOnExit: $any($event.target).checked })" />
        </label>
        <div class="row">
          <span class="row-text"><span class="row-label">Open the cookie jar</span><span class="row-hint">See, edit and delete the stored cookies</span></span>
          <button type="button" class="button" (click)="openJar()">Cookies...</button>
        </div>
      </div>
    </section>
  `,
  styleUrls: ['./settings-section.css', './settings-card.css'],
})
export class CookieSettings {
  private readonly panels = inject(PanelsStore);
  protected readonly draft = new SettingsDraft<Settings>({ store: true, send: true, clearOnExit: false }, () => Cookies.Settings(), async (values) => {
    await Cookies.SaveSettings(values);
    return values;
  });
  protected readonly values = this.draft.values;

  protected openJar(): void {
    this.panels.settingsOpen.set(false);
    this.panels.cookiesOpen.set(true);
  }
}
