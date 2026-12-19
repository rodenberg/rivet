import { Component, signal } from '@angular/core';
import { ApplicationService, type About } from '@backend/app';

/** Version, licenses and the data folder. */
@Component({
  selector: 'app-about-settings',
  template: `
    <section>
      <div class="card">
        <div class="row">
          <span class="row-text"><span class="row-label">Version</span></span>
          <span class="monospace">{{ about().version }}</span>
        </div>
        <div class="row">
          <span class="row-text"><span class="row-label">Data folder</span><span class="row-hint monospace">{{ about().dataDirectory }}</span></span>
          <button type="button" class="button" (click)="reveal()">Show in Finder</button>
        </div>
        <div class="row">
          <span class="row-text"><span class="row-label">Logs</span><span class="row-hint monospace">{{ about().logs }}</span></span>
        </div>
        <div class="row stacked">
          <span class="row-text">
            <span class="row-label">Licenses</span>
            <span class="row-hint">Rivet is built on Wails, Angular, CodeMirror, goja and SQLite. The script libraries (chai, lodash, moment, crypto-js, tv4, ajv) keep their own licenses, listed in THIRD_PARTY_NOTICES.txt in the application. Collections use the OpenCollection format of Bruno.</span>
          </span>
        </div>
      </div>
    </section>
  `,
  styleUrls: ['./settings-section.css', './settings-card.css'],
})
export class AboutSettings {
  protected readonly about = signal<About>({ version: '', platform: '', dataDirectory: '', logs: '' });

  constructor() {
    void ApplicationService.About().then((about) => this.about.set(about));
  }

  protected reveal(): void {
    void ApplicationService.RevealDataFolder();
  }
}
